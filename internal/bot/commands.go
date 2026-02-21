package bot

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"

	"cs2-bot-go/internal/database"
)

func (b *Bot) registerCommands() error {
	commands := []*discordgo.ApplicationCommand{
		{
			Name:        "register",
			Description: "Register your SteamID64 with your Discord account",
		},
		{
			Name:        "balance",
			Description: "Balance teams from current voice channel",
		},
		{
			Name:        "start",
			Description: "Move players to team voice channels",
		},
		{
			Name:        "mapping",
			Description: "View your SteamID-Discord mapping",
		},
		{
			Name:        "updatesteam",
			Description: "Update your SteamID64",
		},
		{
			Name:        "link",
			Description: "Link a SteamID to a Discord user (self-serve or admin)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Discord user to link (yourself or another user if admin)",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "steamid",
					Description: "SteamID64 to link",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "username",
					Description: "In-game username",
					Required:    false,
				},
			},
		},
		{
			Name:        "unlink",
			Description: "[Admin] Unlink a SteamID from a Discord user",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Discord user to unlink",
					Required:    true,
				},
			},
		},
		{
			Name:        "mappings",
			Description: "[Admin] List all SteamID-Discord mappings",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionBoolean,
					Name:        "unmapped",
					Description: "Show only unmapped players from recent demos",
					Required:    false,
				},
			},
		},
		{
			Name:        "addcore",
			Description: "[Admin] Add player to core members",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Player to add to core",
					Required:    true,
				},
			},
		},
		{
			Name:        "removecore",
			Description: "[Admin] Remove player from core members",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Player to remove from core",
					Required:    true,
				},
			},
		},
		{
			Name:        "setrole",
			Description: "[Admin] Set player role (e.g., sniper, entry, support)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Player to set role for",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "role",
					Description: "Role name (e.g., sniper, entry, support, igl)",
					Required:    true,
				},
			},
		},
		{
			Name:        "removerole",
			Description: "[Admin] Remove player role",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Player to remove role from",
					Required:    true,
				},
			},
		},
		{
			Name:        "listcore",
			Description: "List all core members",
		},
		{
			Name:        "listroles",
			Description: "List players by roles",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "role",
					Description: "Filter by specific role",
					Required:    false,
				},
			},
		},
		{
			Name:        "leaderboard",
			Description: "View player rankings by MMR or matches played",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "sort",
					Description: "Sort by MMR or matches played",
					Required:    false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{
							Name:  "MMR (Rating)",
							Value: "mmr",
						},
						{
							Name:  "Matches Played",
							Value: "matches",
						},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionInteger,
					Name:        "limit",
					Description: "Number of players to show (default: 10)",
					Required:    false,
				},
			},
		},
	}

	for _, cmd := range commands {
		_, err := b.session.ApplicationCommandCreate(b.session.State.User.ID, b.cfg.Discord.GuildID, cmd)
		if err != nil {
			return fmt.Errorf("failed to create command %s: %w", cmd.Name, err)
		}
	}

	return nil
}

func (b *Bot) handleSlashCommand(i *discordgo.InteractionCreate) {
	switch i.ApplicationCommandData().Name {
	case "register":
		b.showRegistrationModal(i)
	case "balance":
		b.handleBalanceCommand(i)
	case "start":
		b.handleStartCommand(i)
	case "mapping":
		b.handleMappingCommand(i)
	case "updatesteam":
		b.showUpdateSteamModal(i)
	case "link":
		b.handleLinkCommand(i)
	case "unlink":
		b.handleUnlinkCommand(i)
	case "mappings":
		b.handleMappingsCommand(i)
	case "addcore":
		b.handleAddCoreCommand(i)
	case "removecore":
		b.handleRemoveCoreCommand(i)
	case "setrole":
		b.handleSetRoleCommand(i)
	case "removerole":
		b.handleRemoveRoleCommand(i)
	case "listcore":
		b.handleListCoreCommand(i)
	case "listroles":
		b.handleListRolesCommand(i)
	case "leaderboard":
		b.handleLeaderboardCommand(i)
	}
}

func (b *Bot) handlePrefixCommand(m *discordgo.MessageCreate) {
	content := strings.TrimPrefix(m.Content, b.cfg.Discord.CommandPrefix)
	parts := strings.Fields(content)

	if len(parts) == 0 {
		return
	}

	command := strings.ToLower(parts[0])

	switch command {
	case "mmr":
		b.handleMMRCommand(m, parts)
	case "stats":
		b.handleStatsCommand(m, parts)
	}
}

func (b *Bot) showRegistrationModal(i *discordgo.InteractionCreate) {
	modal := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: "registration_modal",
			Title:    "Register Your Steam Account",
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.TextInput{
							CustomID:    "steamid64",
							Label:       "Enter your SteamID64",
							Style:       discordgo.TextInputShort,
							Placeholder: "76561198xxxxxxxxxx",
							Required:    true,
							MinLength:   17,
							MaxLength:   17,
						},
					},
				},
			},
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, modal); err != nil {
		fmt.Printf("Failed to show modal: %v\n", err)
	}
}

func (b *Bot) handleModalSubmit(i *discordgo.InteractionCreate) {
	if i.ModalSubmitData().CustomID != "registration_modal" {
		return
	}

	var steamID64 string
	for _, comp := range i.ModalSubmitData().Components {
		if row, ok := comp.(discordgo.ActionsRow); ok {
			for _, c := range row.Components {
				if input, ok := c.(discordgo.TextInput); ok {
					if input.CustomID == "steamid64" {
						steamID64 = input.Value
					}
				}
			}
		}
	}

	if steamID64 == "" {
		b.respondError(i, "SteamID64 is required")
		return
	}

	member := i.Member
	if member == nil {
		b.respondError(i, "This command can only be used in a server")
		return
	}

	existingPlayer, _ := b.db.GetPlayerBySteamID(steamID64)
	if existingPlayer != nil {
		b.respondError(i, "This SteamID is already registered")
		return
	}

	existingPlayer, _ = b.db.GetPlayerByDiscordID(member.User.ID)
	if existingPlayer != nil {
		b.respondError(i, "Your Discord account is already registered")
		return
	}

	player := &database.Player{
		SteamID:     steamID64,
		DiscordID:   member.User.ID,
		DiscordName: member.User.Username,
		Username:    member.User.Username,
		MMR:         1000,
		RatingDev:   350,
		Volatility:  0.06,
	}

	if err := b.db.CreatePlayer(player); err != nil {
		b.respondError(i, "Failed to register player")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Successfully registered! Your SteamID64 (%s) is now linked to your Discord account.", steamID64),
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleMMRCommand(m *discordgo.MessageCreate, parts []string) {
	var targetUserID string
	var targetUsername string

	if len(parts) > 1 {
		username := parts[1]
		players, err := b.db.GetAllPlayers()
		if err != nil {
			b.session.ChannelMessageSend(m.ChannelID, "❌ Error fetching players")
			return
		}

		for _, p := range players {
			if strings.EqualFold(p.Username, username) {
				targetUserID = p.DiscordID
				targetUsername = p.Username
				break
			}
		}

		if targetUserID == "" {
			b.session.ChannelMessageSend(m.ChannelID, fmt.Sprintf("❌ Player '%s' not found", username))
			return
		}
	} else {
		targetUserID = m.Author.ID
		targetUsername = m.Author.Username
	}

	player, err := b.db.GetPlayerByDiscordID(targetUserID)
	if err != nil {
		b.session.ChannelMessageSend(m.ChannelID, fmt.Sprintf("❌ Player '%s' is not registered", targetUsername))
		return
	}

	roleText := ""
	if player.Role != "" {
		roleText = fmt.Sprintf(" | Role: %s", player.Role)
	}

	message := fmt.Sprintf("**%s** - MMR: %d%s | Matches: %d",
		player.Username,
		player.MMR,
		roleText,
		player.MatchesCount,
	)

	b.session.ChannelMessageSend(m.ChannelID, message)
}

func (b *Bot) handleStatsCommand(m *discordgo.MessageCreate, parts []string) {
	var targetUserID string

	if len(parts) > 1 && len(m.Mentions) > 0 {
		targetUserID = m.Mentions[0].ID
	} else {
		targetUserID = m.Author.ID
	}

	player, err := b.db.GetPlayerByDiscordID(targetUserID)
	if err != nil {
		b.session.ChannelMessageSend(m.ChannelID, "❌ You are not registered. Use `/register` first.")
		return
	}

	stats, err := b.db.GetPlayerMatchHistory(player.ID, 10)
	if err != nil {
		b.session.ChannelMessageSend(m.ChannelID, "❌ Error fetching match history")
		return
	}

	var totalKills, totalDeaths, totalAssists int
	for _, stat := range stats {
		totalKills += stat.KillsTotal
		totalDeaths += stat.DeathsTotal
		totalAssists += stat.AssistsTotal
	}

	kd := 0.0
	if totalDeaths > 0 {
		kd = float64(totalKills) / float64(totalDeaths)
	}

	var roleText string
	if player.Role != "" {
		roleText = fmt.Sprintf("\n🎯 Role: %s", player.Role)
	}

	var coreText string
	if player.CoreMember {
		coreText = "\n⭐ Core Member"
	}

	message := fmt.Sprintf("**Player Stats: %s**%s%s\n\n"+
		"📊 MMR: %d\n"+
		"📈 Rating Deviation: %.2f\n"+
		"🎮 Matches Played: %d\n"+
		"💀 K/D Ratio: %.2f\n"+
		"⚔️ Total Kills: %d\n"+
		"💀 Total Deaths: %d\n"+
		"🤝 Total Assists: %d",
		player.Username,
		roleText,
		coreText,
		player.MMR,
		player.RatingDev,
		player.MatchesCount,
		kd,
		totalKills,
		totalDeaths,
		totalAssists,
	)

	b.session.ChannelMessageSend(m.ChannelID, message)
}

func (b *Bot) handleMappingCommand(i *discordgo.InteractionCreate) {
	member := i.Member
	if member == nil {
		b.respondError(i, "This command can only be used in a server")
		return
	}

	player, err := b.db.GetPlayerByDiscordID(member.User.ID)
	if err != nil {
		b.respondError(i, "You are not registered. Use `/register` first.")
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🔗 Your Account Mapping",
		Description: "Current SteamID-Discord linkage",
		Color:       0x3498db,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "Discord",
				Value:  fmt.Sprintf("%s\nID: `%s`", player.DiscordName, player.DiscordID),
				Inline: true,
			},
			{
				Name:   "Steam",
				Value:  fmt.Sprintf("SteamID64: `%s`\nUsername: %s", player.SteamID, player.Username),
				Inline: true,
			},
			{
				Name:   "MMR Stats",
				Value:  fmt.Sprintf("MMR: %d\nRating Deviation: %.2f\nMatches: %d", player.MMR, player.RatingDev, player.MatchesCount),
				Inline: false,
			},
		},
	}

	if player.Role != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:   "Role",
			Value:  player.Role,
			Inline: true,
		})
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
			Flags:  discordgo.MessageFlagsEphemeral,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) showUpdateSteamModal(i *discordgo.InteractionCreate) {
	modal := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: "update_steam_modal",
			Title:    "Update Your SteamID64",
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.TextInput{
							CustomID:    "new_steamid64",
							Label:       "Enter new SteamID64",
							Style:       discordgo.TextInputShort,
							Placeholder: "76561198xxxxxxxxxx",
							Required:    true,
							MinLength:   17,
							MaxLength:   17,
						},
					},
				},
			},
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, modal); err != nil {
		fmt.Printf("Failed to show modal: %v\n", err)
	}
}

func (b *Bot) handleUpdateSteamModalSubmit(i *discordgo.InteractionCreate) {
	var newSteamID64 string
	for _, comp := range i.ModalSubmitData().Components {
		if row, ok := comp.(discordgo.ActionsRow); ok {
			for _, c := range row.Components {
				if input, ok := c.(discordgo.TextInput); ok {
					if input.CustomID == "new_steamid64" {
						newSteamID64 = input.Value
					}
				}
			}
		}
	}

	if newSteamID64 == "" {
		b.respondError(i, "SteamID64 is required")
		return
	}

	member := i.Member
	if member == nil {
		b.respondError(i, "This command can only be used in a server")
		return
	}

	player, err := b.db.GetPlayerByDiscordID(member.User.ID)
	if err != nil {
		b.respondError(i, "You are not registered. Use `/register` first.")
		return
	}

	existingPlayer, _ := b.db.GetPlayerBySteamID(newSteamID64)
	if existingPlayer != nil && existingPlayer.ID != player.ID {
		b.respondError(i, "This SteamID is already registered to another user")
		return
	}

	oldSteamID := player.SteamID
	if err := b.db.UpdatePlayerSteamID(player.ID, newSteamID64); err != nil {
		b.respondError(i, "Failed to update SteamID")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ SteamID updated!\nOld: `%s`\nNew: `%s`", oldSteamID, newSteamID64),
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleLinkCommand(i *discordgo.InteractionCreate) {
	options := i.ApplicationCommandData().Options
	if len(options) < 2 {
		b.respondError(i, "Please provide both user and SteamID")
		return
	}

	targetUser := options[0].UserValue(b.session)
	steamID := options[1].StringValue()
	username := targetUser.Username

	if len(options) > 2 {
		username = options[2].StringValue()
	}

	if targetUser.ID != i.Member.User.ID && !b.isAdmin(i.Member) {
		b.respondError(i, "You can only link your own account. Ask an admin to link other users.")
		return
	}

	existingBySteam, _ := b.db.GetPlayerBySteamID(steamID)
	if existingBySteam != nil {
		b.respondError(i, fmt.Sprintf("SteamID `%s` is already linked to another user", steamID))
		return
	}

	existingByDiscord, _ := b.db.GetPlayerByDiscordID(targetUser.ID)
	if existingByDiscord != nil {
		b.respondError(i, fmt.Sprintf("User %s is already registered. Use `/unlink` first if you want to change their SteamID.", targetUser.Mention()))
		return
	}

	player := &database.Player{
		SteamID:     steamID,
		DiscordID:   targetUser.ID,
		DiscordName: targetUser.Username,
		Username:    username,
		MMR:         1000,
		RatingDev:   350,
		Volatility:  0.06,
	}

	if err := b.db.CreatePlayer(player); err != nil {
		b.respondError(i, "Failed to create player mapping")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Linked %s to SteamID `%s`", targetUser.Mention(), steamID),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleUnlinkCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	options := i.ApplicationCommandData().Options
	if len(options) == 0 {
		b.respondError(i, "Please specify a user to unlink")
		return
	}

	targetUser := options[0].UserValue(b.session)

	player, err := b.db.GetPlayerByDiscordID(targetUser.ID)
	if err != nil {
		b.respondError(i, "This user is not registered")
		return
	}

	if err := b.db.DeletePlayer(player.ID); err != nil {
		b.respondError(i, "Failed to unlink player")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Unlinked %s (SteamID: `%s`)", targetUser.Mention(), player.SteamID),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleMappingsCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	players, err := b.db.GetAllPlayers()
	if err != nil {
		b.respondError(i, "Failed to fetch mappings")
		return
	}

	if len(players) == 0 {
		b.respondError(i, "No player mappings found")
		return
	}

	var content strings.Builder
	content.WriteString("📋 **Player Mappings**\n\n")
	content.WriteString("| Discord User | SteamID64 | Username | MMR |\n")
	content.WriteString("|-------------|-----------|----------|-----|\n")

	for _, player := range players {
		content.WriteString(fmt.Sprintf("| <@%s> | `%s` | %s | %d |\n",
			player.DiscordID,
			player.SteamID,
			player.Username,
			player.MMR,
		))
	}

	content.WriteString(fmt.Sprintf("\n**Total:** %d registered players", len(players)))

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content.String(),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleAddCoreCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	options := i.ApplicationCommandData().Options
	if len(options) == 0 {
		b.respondError(i, "Please specify a user to add to core")
		return
	}

	targetUser := options[0].UserValue(b.session)

	player, err := b.db.GetPlayerByDiscordID(targetUser.ID)
	if err != nil {
		b.respondError(i, "This user is not registered")
		return
	}

	if player.CoreMember {
		b.respondError(i, fmt.Sprintf("%s is already a core member", targetUser.Mention()))
		return
	}

	player.CoreMember = true
	if err := b.db.UpdatePlayer(player); err != nil {
		b.respondError(i, "Failed to add player to core")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Added %s to core members ⭐", targetUser.Mention()),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleRemoveCoreCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	options := i.ApplicationCommandData().Options
	if len(options) == 0 {
		b.respondError(i, "Please specify a user to remove from core")
		return
	}

	targetUser := options[0].UserValue(b.session)

	player, err := b.db.GetPlayerByDiscordID(targetUser.ID)
	if err != nil {
		b.respondError(i, "This user is not registered")
		return
	}

	if !player.CoreMember {
		b.respondError(i, fmt.Sprintf("%s is not a core member", targetUser.Mention()))
		return
	}

	player.CoreMember = false
	if err := b.db.UpdatePlayer(player); err != nil {
		b.respondError(i, "Failed to remove player from core")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Removed %s from core members", targetUser.Mention()),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleSetRoleCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	options := i.ApplicationCommandData().Options
	if len(options) < 2 {
		b.respondError(i, "Please specify both user and role")
		return
	}

	targetUser := options[0].UserValue(b.session)
	role := options[1].StringValue()

	player, err := b.db.GetPlayerByDiscordID(targetUser.ID)
	if err != nil {
		b.respondError(i, "This user is not registered")
		return
	}

	player.Role = role
	if err := b.db.UpdatePlayer(player); err != nil {
		b.respondError(i, "Failed to set player role")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Set %s's role to **%s** 🎯", targetUser.Mention(), role),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleRemoveRoleCommand(i *discordgo.InteractionCreate) {
	if !b.isAdmin(i.Member) {
		b.respondError(i, "You don't have permission to use this command")
		return
	}

	options := i.ApplicationCommandData().Options
	if len(options) == 0 {
		b.respondError(i, "Please specify a user to remove role from")
		return
	}

	targetUser := options[0].UserValue(b.session)

	player, err := b.db.GetPlayerByDiscordID(targetUser.ID)
	if err != nil {
		b.respondError(i, "This user is not registered")
		return
	}

	if player.Role == "" {
		b.respondError(i, fmt.Sprintf("%s doesn't have a role assigned", targetUser.Mention()))
		return
	}

	oldRole := player.Role
	player.Role = ""
	if err := b.db.UpdatePlayer(player); err != nil {
		b.respondError(i, "Failed to remove player role")
		return
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("✅ Removed **%s** role from %s", oldRole, targetUser.Mention()),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleListCoreCommand(i *discordgo.InteractionCreate) {
	players, err := b.db.GetAllPlayers()
	if err != nil {
		b.respondError(i, "Failed to fetch players")
		return
	}

	var coreMembers []database.Player
	for _, player := range players {
		if player.CoreMember {
			coreMembers = append(coreMembers, player)
		}
	}

	if len(coreMembers) == 0 {
		b.respondError(i, "No core members found")
		return
	}

	var content strings.Builder
	content.WriteString("⭐ **Core Members**\n\n")

	for _, player := range coreMembers {
		roleInfo := ""
		if player.Role != "" {
			roleInfo = fmt.Sprintf(" [%s]", player.Role)
		}
		content.WriteString(fmt.Sprintf("• <@%s> - %s (MMR: %d)%s\n",
			player.DiscordID,
			player.Username,
			player.MMR,
			roleInfo,
		))
	}

	content.WriteString(fmt.Sprintf("\n**Total:** %d core members", len(coreMembers)))

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content.String(),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleListRolesCommand(i *discordgo.InteractionCreate) {
	players, err := b.db.GetAllPlayers()
	if err != nil {
		b.respondError(i, "Failed to fetch players")
		return
	}

	options := i.ApplicationCommandData().Options
	filterRole := ""
	if len(options) > 0 {
		filterRole = options[0].StringValue()
	}

	roleGroups := make(map[string][]database.Player)
	for _, player := range players {
		if player.Role != "" {
			if filterRole == "" || player.Role == filterRole {
				roleGroups[player.Role] = append(roleGroups[player.Role], player)
			}
		}
	}

	if len(roleGroups) == 0 {
		if filterRole != "" {
			b.respondError(i, fmt.Sprintf("No players found with role '%s'", filterRole))
		} else {
			b.respondError(i, "No players with roles found")
		}
		return
	}

	var content strings.Builder
	if filterRole != "" {
		content.WriteString(fmt.Sprintf("🎯 **Players with role: %s**\n\n", filterRole))
	} else {
		content.WriteString("🎯 **Players by Role**\n\n")
	}

	for role, players := range roleGroups {
		content.WriteString(fmt.Sprintf("**%s** (%d players)\n", role, len(players)))
		for _, player := range players {
			coreIndicator := ""
			if player.CoreMember {
				coreIndicator = " ⭐"
			}
			content.WriteString(fmt.Sprintf("• <@%s> - %s (MMR: %d)%s\n",
				player.DiscordID,
				player.Username,
				player.MMR,
				coreIndicator,
			))
		}
		content.WriteString("\n")
	}

	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content.String(),
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond: %v\n", err)
	}
}

func (b *Bot) handleLeaderboardCommand(i *discordgo.InteractionCreate) {
	options := i.ApplicationCommandData().Options

	sortBy := "mmr"
	limit := 10

	for _, opt := range options {
		switch opt.Name {
		case "sort":
			sortBy = opt.StringValue()
		case "limit":
			limit = int(opt.IntValue())
			if limit < 1 {
				limit = 10
			}
			if limit > 25 {
				limit = 25
			}
		}
	}

	var players []database.Player
	var err error
	var title string

	if sortBy == "matches" {
		players, err = b.db.GetTopPlayersByMatches(limit)
		title = "🏆 Leaderboard - Most Matches Played"
	} else {
		players, err = b.db.GetTopPlayersByMMR(limit)
		title = "🏆 Leaderboard - Top MMR"
	}

	if err != nil {
		b.respondError(i, "Failed to fetch leaderboard")
		return
	}

	if len(players) == 0 {
		b.respondError(i, "No players found in the database")
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: fmt.Sprintf("Top %d players", len(players)),
		Color:       0xffd700,
		Fields:      []*discordgo.MessageEmbedField{},
	}

	medals := []string{"🥇", "🥈", "🥉", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣", "🔟"}

	var content strings.Builder
	for idx, player := range players {
		medal := ""
		if idx < len(medals) {
			medal = medals[idx]
		} else {
			medal = fmt.Sprintf("%d.", idx+1)
		}

		roleInfo := ""
		if player.Role != "" {
			roleInfo = fmt.Sprintf(" [%s]", player.Role)
		}

		coreEmoji := ""
		if player.CoreMember {
			coreEmoji = " ⭐"
		}

		if sortBy == "matches" {
			content.WriteString(fmt.Sprintf("%s **%s**%s%s - %d matches (MMR: %d)\n",
				medal, player.Username, roleInfo, coreEmoji, player.MatchesCount, player.MMR))
		} else {
			content.WriteString(fmt.Sprintf("%s **%s**%s%s - MMR: %d (%d matches)\n",
				medal, player.Username, roleInfo, coreEmoji, player.MMR, player.MatchesCount))
		}
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name:   "Rankings",
		Value:  content.String(),
		Inline: false,
	})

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

func (b *Bot) isAdmin(member *discordgo.Member) bool {
	if member == nil {
		return false
	}

	for _, roleID := range member.Roles {
		role, err := b.session.State.Role(b.cfg.Discord.GuildID, roleID)
		if err != nil {
			continue
		}
		if role.Permissions&discordgo.PermissionAdministrator != 0 {
			return true
		}
	}

	return false
}

func (b *Bot) respondError(i *discordgo.InteractionCreate, message string) {
	response := &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "❌ " + message,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}

	if err := b.session.InteractionRespond(i.Interaction, response); err != nil {
		fmt.Printf("Failed to respond with error: %v\n", err)
	}
}

func parseInt(s string) int {
	i, _ := strconv.Atoi(s)
	return i
}
