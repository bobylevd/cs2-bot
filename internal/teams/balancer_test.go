package teams

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"cs2-bot-go/internal/config"
)

func TestNewBalancer(t *testing.T) {
	cfg := config.TeamsConfig{
		Size:       5,
		MinPlayers: 10,
	}
	balancer := NewBalancer(cfg)
	assert.NotNil(t, balancer)
}

func TestBalance(t *testing.T) {
	cfg := config.TeamsConfig{
		Size:         5,
		MinPlayers:   10,
		CorePriority: true,
	}
	balancer := NewBalancer(cfg)

	players := []BalancePlayer{
		{DiscordID: "1", Username: "Player1", MMR: 1500, CoreMember: true},
		{DiscordID: "2", Username: "Player2", MMR: 1400, CoreMember: true},
		{DiscordID: "3", Username: "Player3", MMR: 1300, CoreMember: true},
		{DiscordID: "4", Username: "Player4", MMR: 1200, CoreMember: true},
		{DiscordID: "5", Username: "Player5", MMR: 1100, CoreMember: true},
		{DiscordID: "6", Username: "Player6", MMR: 1000},
		{DiscordID: "7", Username: "Player7", MMR: 900},
		{DiscordID: "8", Username: "Player8", MMR: 800},
		{DiscordID: "9", Username: "Player9", MMR: 700},
		{DiscordID: "10", Username: "Player10", MMR: 600},
	}

	team1, team2, err := balancer.Balance(players)
	assert.NoError(t, err)
	assert.Equal(t, 5, len(team1))
	assert.Equal(t, 5, len(team2))
}

func TestBalanceNotEnoughPlayers(t *testing.T) {
	cfg := config.TeamsConfig{
		Size:       5,
		MinPlayers: 10,
	}
	balancer := NewBalancer(cfg)

	players := []BalancePlayer{
		{DiscordID: "1", Username: "Player1", MMR: 1000},
		{DiscordID: "2", Username: "Player2", MMR: 900},
	}

	_, _, err := balancer.Balance(players)
	assert.Error(t, err)
}

func TestBalanceWithRoles(t *testing.T) {
	cfg := config.TeamsConfig{
		Size:       5,
		MinPlayers: 10,
		RoleConstraints: map[string]config.RoleConstraint{
			"sniper": {
				MinPerTeam: 0,
				MaxPerTeam: 2,
				Balance:    true,
			},
		},
	}
	balancer := NewBalancer(cfg)

	players := []BalancePlayer{
		{DiscordID: "1", Username: "Player1", MMR: 1500, Role: "sniper"},
		{DiscordID: "2", Username: "Player2", MMR: 1400, Role: "sniper"},
		{DiscordID: "3", Username: "Player3", MMR: 1300},
		{DiscordID: "4", Username: "Player4", MMR: 1200},
		{DiscordID: "5", Username: "Player5", MMR: 1100},
		{DiscordID: "6", Username: "Player6", MMR: 1000},
		{DiscordID: "7", Username: "Player7", MMR: 900},
		{DiscordID: "8", Username: "Player8", MMR: 800},
		{DiscordID: "9", Username: "Player9", MMR: 700},
		{DiscordID: "10", Username: "Player10", MMR: 600},
	}

	team1, team2, err := balancer.Balance(players)
	assert.NoError(t, err)

	sniperCount1 := countRolesTest(team1, "sniper")
	sniperCount2 := countRolesTest(team2, "sniper")

	diff := sniperCount1 - sniperCount2
	if diff < 0 {
		diff = -diff
	}
	assert.LessOrEqual(t, diff, 1)
}

func countRolesTest(players []BalancePlayer, role string) int {
	count := 0
	for _, p := range players {
		if p.Role == role {
			count++
		}
	}
	return count
}

func TestSelectCorePriority(t *testing.T) {
	players := []BalancePlayer{
		{DiscordID: "1", Username: "Core1", MMR: 1500, CoreMember: true},
		{DiscordID: "2", Username: "Core2", MMR: 1400, CoreMember: true},
		{DiscordID: "3", Username: "Core3", MMR: 1300, CoreMember: true},
		{DiscordID: "4", Username: "Core4", MMR: 1200, CoreMember: true},
		{DiscordID: "5", Username: "Core5", MMR: 1100, CoreMember: true},
		{DiscordID: "6", Username: "Core6", MMR: 1000, CoreMember: true},
		{DiscordID: "7", Username: "NonCore1", MMR: 900},
		{DiscordID: "8", Username: "NonCore2", MMR: 800},
		{DiscordID: "9", Username: "NonCore3", MMR: 700},
		{DiscordID: "10", Username: "NonCore4", MMR: 600},
		{DiscordID: "11", Username: "NonCore5", MMR: 500},
		{DiscordID: "12", Username: "NonCore6", MMR: 400},
	}

	result := selectCorePriority(players, 10)
	assert.Equal(t, 10, len(result))

	coreCount := 0
	for _, p := range result {
		if p.CoreMember {
			coreCount++
		}
	}
	assert.GreaterOrEqual(t, coreCount, 5)
}
