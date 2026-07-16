package teams

import (
	"errors"
	"math"
	"sort"

	"cs2-bot-go/internal/config"
)

type BalancePlayer struct {
	DiscordID  string
	Username   string
	MMR        int
	Role       string
	CoreMember bool
	Guest      bool
}

type Team struct {
	Players []BalancePlayer
	MMR     int
}

type Balancer struct {
	config config.TeamsConfig
}

func NewBalancer(cfg config.TeamsConfig) *Balancer {
	return &Balancer{config: cfg}
}

func (b *Balancer) Balance(players []BalancePlayer) ([]BalancePlayer, []BalancePlayer, error) {
	if len(players) < b.config.MinPlayers {
		return nil, nil, errors.New("not enough players")
	}

	sort.Slice(players, func(i, j int) bool {
		if players[i].CoreMember != players[j].CoreMember {
			return players[i].CoreMember
		}
		return players[i].MMR > players[j].MMR
	})

	if len(players) > b.config.MinPlayers && b.config.CorePriority {
		players = selectCorePriority(players, b.config.MinPlayers)
	}

	sort.Slice(players, func(i, j int) bool {
		return players[i].MMR > players[j].MMR
	})

	team1 := make([]BalancePlayer, 0, b.config.Size)
	team2 := make([]BalancePlayer, 0, b.config.Size)

	team1MMR := 0
	team2MMR := 0

	for i, player := range players {
		if i%2 == 0 {
			team1 = append(team1, player)
			team1MMR += player.MMR
		} else {
			team2 = append(team2, player)
			team2MMR += player.MMR
		}
	}

	if b.config.RoleConstraints != nil {
		team1, team2 = balanceRoles(team1, team2, b.config.RoleConstraints)
	}

	return team1, team2, nil
}

func selectCorePriority(players []BalancePlayer, targetCount int) []BalancePlayer {
	core := make([]BalancePlayer, 0)
	nonCore := make([]BalancePlayer, 0)

	for _, p := range players {
		if p.CoreMember {
			core = append(core, p)
		} else {
			nonCore = append(nonCore, p)
		}
	}

	result := make([]BalancePlayer, 0, targetCount)
	result = append(result, core...)

	if len(result) < targetCount {
		needed := targetCount - len(result)
		if needed > len(nonCore) {
			needed = len(nonCore)
		}
		result = append(result, nonCore[:needed]...)
	} else if len(result) > targetCount {
		result = result[:targetCount]
	}

	return result
}

func balanceRoles(team1, team2 []BalancePlayer, constraints map[string]config.RoleConstraint) ([]BalancePlayer, []BalancePlayer) {
	for role, constraint := range constraints {
		if !constraint.Balance {
			continue
		}

		team1Roles := countRoles(team1, role)
		team2Roles := countRoles(team2, role)

		for math.Abs(float64(team1Roles-team2Roles)) > 1 {
			if team1Roles > team2Roles {
				if idx := findRoleIndex(team1, role); idx != -1 {
					player := team1[idx]
					team1 = removeAt(team1, idx)
					team2 = append(team2, player)
					team1Roles--
					team2Roles++
				}
			} else {
				if idx := findRoleIndex(team2, role); idx != -1 {
					player := team2[idx]
					team2 = removeAt(team2, idx)
					team1 = append(team1, player)
					team2Roles--
					team1Roles++
				}
			}
		}
	}

	return team1, team2
}

func countRoles(players []BalancePlayer, role string) int {
	count := 0
	for _, p := range players {
		if p.Role == role {
			count++
		}
	}
	return count
}

func findRoleIndex(players []BalancePlayer, role string) int {
	for i, p := range players {
		if p.Role == role {
			return i
		}
	}
	return -1
}

func removeAt(players []BalancePlayer, index int) []BalancePlayer {
	if index < 0 || index >= len(players) {
		return players
	}
	return append(players[:index], players[index+1:]...)
}
