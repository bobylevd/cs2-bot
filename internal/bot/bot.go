package bot

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
)

type Bot struct {
	session *discordgo.Session
	cfg     *config.Config
	db      *database.DB
}

func New(cfg *config.Config, db *database.DB) (*Bot, error) {
	session, err := discordgo.New("Bot " + cfg.Discord.Token)
	if err != nil {
		return nil, fmt.Errorf("failed to create Discord session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds |
		discordgo.IntentsGuildMessages |
		discordgo.IntentsGuildVoiceStates |
		discordgo.IntentsGuildMembers

	return &Bot{
		session: session,
		cfg:     cfg,
		db:      db,
	}, nil
}

func (b *Bot) Start() error {
	b.registerHandlers()

	if err := b.session.Open(); err != nil {
		return fmt.Errorf("failed to open Discord session: %w", err)
	}

	if err := b.registerCommands(); err != nil {
		return fmt.Errorf("failed to register commands: %w", err)
	}

	return nil
}

func (b *Bot) Stop() error {
	if b.session != nil {
		return b.session.Close()
	}
	return nil
}

func (b *Bot) registerHandlers() {
	b.session.AddHandler(b.onReady)
	b.session.AddHandler(b.onInteractionCreate)
	b.session.AddHandler(b.onMessageCreate)
	b.session.AddHandler(b.onGuildMemberAdd)
}

func (b *Bot) onReady(s *discordgo.Session, event *discordgo.Ready) {
	fmt.Printf("Bot is ready! Logged in as %s#%s\n", event.User.Username, event.User.Discriminator)
}

func (b *Bot) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.ID == s.State.User.ID {
		return
	}

	if len(m.Content) > 0 && m.Content[0:1] == b.cfg.Discord.CommandPrefix {
		b.handlePrefixCommand(m)
	}
}

func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.handleSlashCommand(i)
	case discordgo.InteractionMessageComponent:
		b.handleMessageComponent(i)
	case discordgo.InteractionModalSubmit:
		b.handleModalSubmit(i)
	}
}

func (b *Bot) handleMessageComponent(i *discordgo.InteractionCreate) {
	data := i.MessageComponentData()
	switch data.CustomID {
	case "player_select_menu":
		b.handlePlayerSelect(i)
	}
}

func (b *Bot) onGuildMemberAdd(s *discordgo.Session, m *discordgo.GuildMemberAdd) {
	if m.User.Bot {
		return
	}

	_, err := b.db.GetPlayerByDiscordID(m.User.ID)
	if err == nil {
		return
	}
	embed := &discordgo.MessageEmbed{
		Title:       "👋 Welcome to the CS2 Server!",
		Description: "To participate in ranked matches and track your stats, please link your Steam account.",
		Color:       0x00ff00,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "How to Register",
				Value:  "Use the `/register` command in the server and enter your SteamID64.",
				Inline: false,
			},
			{
				Name:   "Find Your SteamID64",
				Value:  "1. Go to your Steam profile\n2. Copy the URL\n3. Paste it at steamid.io\n4. Copy the SteamID64",
				Inline: false,
			},
			{
				Name:   "What You'll Get",
				Value:  "✅ MMR tracking\n✅ Match statistics\n✅ Team balancing\n✅ Demo analysis",
				Inline: false,
			},
		},
	}

	dmChannel, err := s.UserChannelCreate(m.User.ID)
	if err != nil {
		fmt.Printf("Failed to create DM channel for user %s: %v\n", m.User.ID, err)
		return
	}

	_, err = s.ChannelMessageSendEmbed(dmChannel.ID, embed)
	if err != nil {
		fmt.Printf("Failed to send welcome DM to user %s: %v\n", m.User.ID, err)
		return
	}

	fmt.Printf("Sent welcome DM to new user: %s#%s\n", m.User.Username, m.User.Discriminator)
}
