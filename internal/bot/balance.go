package bot

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/bwmarrin/discordgo"
	"gorm.io/gorm"

	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/teams"
)

var teamAssignments = make(map[string][]string)

var pendingPlayerSelections = make(map[string][]*discordgo.Member)

func (b *Bot) handleBalanceCommand(i *discordgo.InteractionCreate) {
	if i.Member == nil || i.Member.User == nil {
		b.respondError(i, "This command can only be used in a server")
		return
	}

	if !b.isAdmin(i.Member) {
		b.respondError(i, "This command requires server administrator permissions")
		return
	}

	guild, err := b.session.Guild(i.GuildID)
	if err != nil {
		b.respondError(i, "Failed to get guild information")
		return
	}

	userVoiceState := findUserVoiceState(guild.VoiceStates, i.Member.User.ID)
	if userVoiceState == nil {
		b.respondError(i, "You must be in a voice channel to use this command")
		return
	}

	channel, err := b.session.Channel(userVoiceState.ChannelID)
	if err != nil {
		b.respondError(i, "Failed to get voice channel information")
		return
	}

	var voiceMembers []*discordgo.Member
	for _, vs := range guild.VoiceStates {
		if vs.ChannelID == channel.ID {
			member, err := b.session.GuildMember(i.GuildID, vs.UserID)
			if err == nil && member.User != nil && !member.User.Bot {
				voiceMembers = append(voiceMembers, member)
			}
		}
	}

	if len(voiceMembers) < b.cfg.Teams.MinPlayers {
		b.respondError(i, fmt.Sprintf("Need at least %d players in the voice channel (found %d)",
			b.cfg.Teams.MinPlayers, len(voiceMembers)))
		return
	}

	players, guestCount, err := buildBalancePlayers(voiceMembers, b.defaultGuestMMR(), b.db.GetPlayerByDiscordID)
	if err != nil {
		b.respondError(i, "Failed to load player ratings")
		return
	}

	balancer := teams.NewBalancer(b.cfg.Teams)
	team1, team2, err := balancer.Balance(players)
	if err != nil {
		b.respondError(i, fmt.Sprintf("Failed to balance teams: %v", err))
		return
	}

	team1IDs := make([]string, len(team1))
	team2IDs := make([]string, len(team2))

	for i, p := range team1 {
		team1IDs[i] = p.DiscordID
	}
	for i, p := range team2 {
		team2IDs[i] = p.DiscordID
	}

	sessionKey := fmt.Sprintf("%s_%d", i.GuildID, time.Now().Unix())
	teamAssignments[sessionKey] = append(team1IDs, team2IDs...)

	var team1MMR, team2MMR int
	for _, p := range team1 {
		team1MMR += p.MMR
	}
	for _, p := range team2 {
		team2MMR += p.MMR
	}

	team1Avg := team1MMR / len(team1)
	team2Avg := team2MMR / len(team2)

	embed := &discordgo.MessageEmbed{
		Title:       "⚖️ Team Balance Results",
		Description: balanceDescription(len(players), guestCount, b.defaultGuestMMR()),
		Color:       0x00ff00,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   fmt.Sprintf("🟦 Team 1 (Avg MMR: %d)", team1Avg),
				Value:  formatTeamList(team1),
				Inline: true,
			},
			{
				Name:   fmt.Sprintf("🟥 Team 2 (Avg MMR: %d)", team2Avg),
				Value:  formatTeamList(team2),
				Inline: true,
			},
			{
				Name:   "📊 MMR Difference",
				Value:  fmt.Sprintf("%d", abs(team1Avg-team2Avg)),
				Inline: false,
			},
		},
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleStartCommand(i *discordgo.InteractionCreate) {
	if i.Member == nil || i.Member.User == nil {
		b.respondError(i, "This command can only be used in a server")
		return
	}

	if !b.isAdmin(i.Member) {
		b.respondError(i, "This command requires server administrator permissions")
		return
	}

	guild, err := b.session.Guild(i.GuildID)
	if err != nil {
		b.respondError(i, "Failed to get guild information")
		return
	}

	userVoiceState := findUserVoiceState(guild.VoiceStates, i.Member.User.ID)
	if userVoiceState == nil {
		b.respondError(i, "You must be in a voice channel to use this command")
		return
	}

	var team1ChannelID, team2ChannelID string
	for _, channel := range guild.Channels {
		if channel.Type == discordgo.ChannelTypeGuildVoice {
			name := channel.Name
			if name == "team-1" || name == "Team 1" {
				team1ChannelID = channel.ID
			} else if name == "team-2" || name == "Team 2" {
				team2ChannelID = channel.ID
			}
		}
	}

	if team1ChannelID == "" || team2ChannelID == "" {
		b.respondError(i, "Could not find team-1 and team-2 voice channels. Please create them first.")
		return
	}

	b.respondSuccess(i, "🎮 Moving players to team channels...")

	channel, _ := b.session.Channel(userVoiceState.ChannelID)
	if channel != nil {
		var team1Count, team2Count int
		for _, vs := range guild.VoiceStates {
			if vs.ChannelID == channel.ID {
				member, err := b.session.GuildMember(i.GuildID, vs.UserID)
				if err != nil || member.User == nil || member.User.Bot {
					continue
				}
				targetChannel := team1ChannelID
				if team1Count >= 5 {
					targetChannel = team2ChannelID
				}

				if err := b.session.GuildMemberMove(i.GuildID, vs.UserID, &targetChannel); err == nil {
					if targetChannel == team1ChannelID {
						team1Count++
					} else {
						team2Count++
					}
				}
			}
		}

		b.session.ChannelMessageSend(i.ChannelID,
			fmt.Sprintf("✅ Moved %d players to Team 1 and %d players to Team 2", team1Count, team2Count))
	}
}

func (b *Bot) respondSuccess(i *discordgo.InteractionCreate, message string) {
	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func findUserVoiceState(states []*discordgo.VoiceState, userID string) *discordgo.VoiceState {
	for _, vs := range states {
		if vs.UserID == userID {
			return vs
		}
	}
	return nil
}

func formatTeamList(players []teams.BalancePlayer) string {
	if len(players) == 0 {
		return "No players"
	}

	sort.Slice(players, func(i, j int) bool {
		return players[i].MMR > players[j].MMR
	})

	result := ""
	for _, p := range players {
		roleIndicator := ""
		if p.Role != "" {
			roleIndicator = fmt.Sprintf(" [%s]", p.Role)
		}
		coreIndicator := ""
		if p.CoreMember {
			coreIndicator = " ⭐"
		}
		guestIndicator := ""
		if p.Guest {
			guestIndicator = " [guest]"
		}
		result += fmt.Sprintf("• %s (%d)%s%s%s\n", p.Username, p.MMR, roleIndicator, coreIndicator, guestIndicator)
	}
	return result
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (b *Bot) showPlayerPicker(i *discordgo.InteractionCreate, members []*discordgo.Member) {
	selectMenuOptions := make([]discordgo.SelectMenuOption, 0, len(members))

	for _, member := range members {
		player, _ := b.db.GetPlayerByDiscordID(member.User.ID)
		label := member.User.Username
		mmrStr := fmt.Sprintf(" (Guest MMR: %d)", b.defaultGuestMMR())
		if player != nil {
			label = player.Username
			mmrStr = fmt.Sprintf(" (MMR: %d)", player.MMR)
		}

		description := member.User.Username
		if player != nil && player.Role != "" {
			description = fmt.Sprintf("%s | Role: %s", member.User.Username, player.Role)
		}

		emoji := &discordgo.ComponentEmoji{Name: "👤"}
		selectMenuOptions = append(selectMenuOptions, discordgo.SelectMenuOption{
			Label:       label + mmrStr,
			Value:       member.User.ID,
			Description: description,
			Emoji:       emoji,
		})
	}

	embed := &discordgo.MessageEmbed{
		Title:       "👥 Select Players for Match",
		Description: fmt.Sprintf("There are **%d** players in the voice channel. Please select exactly **10** players to form teams. Unregistered players use guest MMR %d.", len(members), b.defaultGuestMMR()),
		Color:       0x3498db,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "How to Select",
				Value:  "Use the dropdown menu below to select exactly 10 players. Core members are prioritized.",
				Inline: false,
			},
		},
	}

	components := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					CustomID:    "player_select_menu",
					Placeholder: "Select 10 players...",
					MinValues:   func() *int { i := 10; return &i }(),
					MaxValues:   10,
					Options:     selectMenuOptions,
				},
			},
		},
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to show player picker: %v\n", err)
	}

	key := fmt.Sprintf("%s_%s", i.GuildID, i.Member.User.ID)
	pendingPlayerSelections[key] = members
}

func (b *Bot) handlePlayerSelect(i *discordgo.InteractionCreate) {
	data := i.MessageComponentData()
	selectedUserIDs := data.Values

	if len(selectedUserIDs) != 10 {
		b.respondError(i, fmt.Sprintf("You must select exactly 10 players (you selected %d)", len(selectedUserIDs)))
		return
	}

	key := fmt.Sprintf("%s_%s", i.GuildID, i.Member.User.ID)
	allMembers, exists := pendingPlayerSelections[key]
	if !exists {
		b.respondError(i, "Selection session expired. Please try `/balance` again.")
		return
	}

	selectedMembers := make([]*discordgo.Member, 0, 10)
	for _, member := range allMembers {
		for _, selectedID := range selectedUserIDs {
			if member.User.ID == selectedID {
				selectedMembers = append(selectedMembers, member)
				break
			}
		}
	}

	delete(pendingPlayerSelections, key)

	if len(selectedMembers) != 10 {
		b.respondError(i, "Failed to match selected players. Please try again.")
		return
	}

	b.performBalance(i, selectedMembers)
}

func (b *Bot) performBalance(i *discordgo.InteractionCreate, members []*discordgo.Member) {
	players, guestCount, err := buildBalancePlayers(members, b.defaultGuestMMR(), b.db.GetPlayerByDiscordID)
	if err != nil {
		b.respondError(i, "Failed to load player ratings")
		return
	}

	balancer := teams.NewBalancer(b.cfg.Teams)
	team1, team2, err := balancer.Balance(players)
	if err != nil {
		b.respondError(i, fmt.Sprintf("Failed to balance teams: %v", err))
		return
	}

	team1IDs := make([]string, len(team1))
	team2IDs := make([]string, len(team2))

	for i, p := range team1 {
		team1IDs[i] = p.DiscordID
	}
	for i, p := range team2 {
		team2IDs[i] = p.DiscordID
	}

	sessionKey := fmt.Sprintf("%s_%d", i.GuildID, time.Now().Unix())
	teamAssignments[sessionKey] = append(team1IDs, team2IDs...)

	var team1MMR, team2MMR int
	for _, p := range team1 {
		team1MMR += p.MMR
	}
	for _, p := range team2 {
		team2MMR += p.MMR
	}

	team1Avg := team1MMR / len(team1)
	team2Avg := team2MMR / len(team2)

	embed := &discordgo.MessageEmbed{
		Title:       "⚖️ Team Balance Results",
		Description: balanceDescription(len(players), guestCount, b.defaultGuestMMR()),
		Color:       0x00ff00,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   fmt.Sprintf("🟦 Team 1 (Avg MMR: %d)", team1Avg),
				Value:  formatTeamList(team1),
				Inline: true,
			},
			{
				Name:   fmt.Sprintf("🟥 Team 2 (Avg MMR: %d)", team2Avg),
				Value:  formatTeamList(team2),
				Inline: true,
			},
			{
				Name:   "📊 MMR Difference",
				Value:  fmt.Sprintf("%d", abs(team1Avg-team2Avg)),
				Inline: false,
			},
		},
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

type playerLookup func(discordID string) (*database.Player, error)

func buildBalancePlayers(members []*discordgo.Member, guestMMR int, lookup playerLookup) ([]teams.BalancePlayer, int, error) {
	players := make([]teams.BalancePlayer, 0, len(members))
	guestCount := 0
	for _, member := range members {
		if member == nil || member.User == nil || member.User.Bot {
			continue
		}
		player, err := lookup(member.User.ID)
		if err == nil {
			players = append(players, teams.BalancePlayer{
				DiscordID: member.User.ID, Username: player.Username, MMR: player.MMR,
				Role: player.Role, CoreMember: player.CoreMember,
			})
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, err
		}
		guestCount++
		players = append(players, teams.BalancePlayer{
			DiscordID: member.User.ID, Username: discordDisplayName(member), MMR: guestMMR, Guest: true,
		})
	}
	return players, guestCount, nil
}

func (b *Bot) defaultGuestMMR() int {
	if b.cfg.MMR.BaseRating > 0 {
		return b.cfg.MMR.BaseRating
	}
	return 1000
}

func discordDisplayName(member *discordgo.Member) string {
	if member.Nick != "" {
		return member.Nick
	}
	if member.User.GlobalName != "" {
		return member.User.GlobalName
	}
	return member.User.Username
}

func balanceDescription(playerCount, guestCount, guestMMR int) string {
	description := fmt.Sprintf("Balanced %d players into two teams", playerCount)
	if guestCount > 0 {
		description += fmt.Sprintf(". %d unregistered guest(s) use default MMR %d", guestCount, guestMMR)
	}
	return description
}
