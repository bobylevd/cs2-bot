package bot

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"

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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatTeamList(tt.players)
			assert.Equal(t, tt.expected, result)
		})
	}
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
