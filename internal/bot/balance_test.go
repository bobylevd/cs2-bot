package bot

import (
	"errors"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/teams"
)

func TestFormatTeamList(t *testing.T) {
	tests := []struct {
		name     string
		players  []teams.BalancePlayer
		expected string
	}{
		{
			name:     "empty list",
			players:  []teams.BalancePlayer{},
			expected: "No players",
		},
		{
			name: "single player",
			players: []teams.BalancePlayer{
				{Username: "Player1", MMR: 1200},
			},
			expected: "• Player1 (1200)\n",
		},
		{
			name: "multiple players sorted by MMR",
			players: []teams.BalancePlayer{
				{Username: "Player2", MMR: 1000},
				{Username: "Player1", MMR: 1200},
				{Username: "Player3", MMR: 1100},
			},
			expected: "• Player1 (1200)\n• Player3 (1100)\n• Player2 (1000)\n",
		},
		{
			name: "player with role",
			players: []teams.BalancePlayer{
				{Username: "Sniper1", MMR: 1300, Role: "sniper"},
			},
			expected: "• Sniper1 (1300) [sniper]\n",
		},
		{
			name: "core member",
			players: []teams.BalancePlayer{
				{Username: "Core1", MMR: 1500, CoreMember: true},
			},
			expected: "• Core1 (1500) ⭐\n",
		},
		{
			name: "unregistered guest",
			players: []teams.BalancePlayer{
				{Username: "ReadyToPlay", MMR: 1000, Guest: true},
			},
			expected: "• ReadyToPlay (1000) [guest]\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatTeamList(tt.players)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildBalancePlayersIncludesUnregisteredMembers(t *testing.T) {
	members := []*discordgo.Member{
		{User: &discordgo.User{ID: "registered", Username: "discord-registered"}},
		{Nick: "Guest Nick", User: &discordgo.User{ID: "guest", Username: "discord-guest"}},
		{User: &discordgo.User{ID: "bot", Username: "bot", Bot: true}},
	}
	lookup := func(discordID string) (*database.Player, error) {
		if discordID == "registered" {
			return &database.Player{Username: "Registered Player", MMR: 1450, Role: "sniper", CoreMember: true}, nil
		}
		return nil, gorm.ErrRecordNotFound
	}

	players, guestCount, err := buildBalancePlayers(members, 1000, lookup)
	require.NoError(t, err)
	require.Len(t, players, 2)
	assert.Equal(t, 1, guestCount)
	assert.Equal(t, "Registered Player", players[0].Username)
	assert.Equal(t, 1450, players[0].MMR)
	assert.False(t, players[0].Guest)
	assert.Equal(t, "Guest Nick", players[1].Username)
	assert.Equal(t, 1000, players[1].MMR)
	assert.True(t, players[1].Guest)
	assert.Equal(t, "Balanced 2 players into two teams. 1 unregistered guest(s) use default MMR 1000",
		balanceDescription(len(players), guestCount, 1000))
}

func TestBuildBalancePlayersDoesNotHideDatabaseFailures(t *testing.T) {
	members := []*discordgo.Member{{User: &discordgo.User{ID: "one", Username: "one"}}}
	databaseFailure := errors.New("database unavailable")
	_, _, err := buildBalancePlayers(members, 1000, func(string) (*database.Player, error) {
		return nil, databaseFailure
	})
	require.ErrorIs(t, err, databaseFailure)
}

func TestFindUserVoiceState(t *testing.T) {
	states := []*discordgo.VoiceState{
		{UserID: "123", ChannelID: "channel1"},
		{UserID: "456", ChannelID: "channel2"},
		{UserID: "789", ChannelID: "channel1"},
	}

	tests := []struct {
		name     string
		userID   string
		expected *discordgo.VoiceState
	}{
		{
			name:     "find existing user",
			userID:   "123",
			expected: states[0],
		},
		{
			name:     "find another user",
			userID:   "456",
			expected: states[1],
		},
		{
			name:     "user not found",
			userID:   "999",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findUserVoiceState(states, tt.userID)
			assert.Equal(t, tt.expected, result)
		})
	}
}
