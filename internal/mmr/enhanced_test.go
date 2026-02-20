package mmr

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"cs2-bot-go/internal/config"
)

func TestNewEnhancedCalculator(t *testing.T) {
	cfg := config.MMRConfig{
		BaseRating: 1000,
		DefaultRD:  350,
		MinRD:      30,
	}
	calc := NewEnhancedCalculator(cfg)
	assert.NotNil(t, calc)
}

func TestCalculateEnhancedMMR(t *testing.T) {
	cfg := config.MMRConfig{
		BaseRating:          1000,
		DefaultRD:           350,
		MinRD:               30,
		MinMatchesForRDDrop: 10,
	}
	calc := NewEnhancedCalculator(cfg)

	tests := []struct {
		name          string
		playerMMR     int
		stats         EnhancedStats
		expectedMMRUp bool
	}{
		{
			name:      "win with good performance",
			playerMMR: 1000,
			stats: EnhancedStats{
				Kills:      25,
				Deaths:     15,
				Assists:    5,
				Damage:     2500,
				RoundsWon:  16,
				RoundsLost: 10,
				EntryKills: 3,
				ClutchWins: 1,
				Won:        true,
			},
			expectedMMRUp: true,
		},
		{
			name:      "loss with poor performance",
			playerMMR: 1000,
			stats: EnhancedStats{
				Kills:       10,
				Deaths:      20,
				Assists:     2,
				Damage:      1500,
				RoundsWon:   8,
				RoundsLost:  16,
				EntryDeaths: 5,
				Won:         false,
			},
			expectedMMRUp: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newMMR, _, change, breakdown := calc.CalculateEnhancedMMR(
				tt.playerMMR,
				100,
				0.06,
				5,
				tt.stats,
			)

			assert.NotEqual(t, 0, change)
			assert.NotNil(t, breakdown)
			assert.Greater(t, breakdown.HLTV2Rating, 0.0)

			if tt.expectedMMRUp {
				assert.Greater(t, newMMR, tt.playerMMR)
			} else {
				assert.Less(t, newMMR, tt.playerMMR)
			}
		})
	}
}

func TestCalculateImpactScore(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewEnhancedCalculator(cfg)

	tests := []struct {
		name     string
		stats    EnhancedStats
		expected float64
	}{
		{
			name: "high impact player",
			stats: EnhancedStats{
				EntryKills:       5,
				EntryDeaths:      2,
				AceRoundsTotal:   1,
				FourKRoundsTotal: 2,
				RoundsPlayed:     26,
				BombPlants:       3,
				MVPs:             5,
			},
			expected: 0.5,
		},
		{
			name: "low impact player",
			stats: EnhancedStats{
				EntryKills:       0,
				EntryDeaths:      5,
				AceRoundsTotal:   0,
				FourKRoundsTotal: 0,
				RoundsPlayed:     26,
				BombPlants:       0,
				MVPs:             0,
			},
			expected: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := calc.calculateImpactScore(tt.stats)
			assert.GreaterOrEqual(t, score, 0.0)
			assert.LessOrEqual(t, score, 1.0)
			if tt.name == "high impact player" {
				assert.Greater(t, score, 0.1)
			}
		})
	}
}

func TestCalculateClutchPerformance(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewEnhancedCalculator(cfg)

	tests := []struct {
		name     string
		stats    EnhancedStats
		expected float64
	}{
		{
			name: "perfect clutch",
			stats: EnhancedStats{
				ClutchWins:     3,
				ClutchAttempts: 3,
				ClutchKills:    8,
			},
			expected: 1.0,
		},
		{
			name: "no clutch attempts",
			stats: EnhancedStats{
				ClutchWins:     0,
				ClutchAttempts: 0,
			},
			expected: 0.5,
		},
		{
			name: "50% clutch rate",
			stats: EnhancedStats{
				ClutchWins:     2,
				ClutchAttempts: 4,
				ClutchKills:    5,
			},
			expected: 0.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			performance := calc.calculateClutchPerformance(tt.stats)
			assert.InDelta(t, tt.expected, performance, 0.2)
		})
	}
}

func TestCalculateEntryPerformance(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewEnhancedCalculator(cfg)

	tests := []struct {
		name     string
		stats    EnhancedStats
		expected float64
	}{
		{
			name: "perfect entry",
			stats: EnhancedStats{
				EntryKills:  5,
				EntryDeaths: 0,
			},
			expected: 1.0,
		},
		{
			name: "no entry duels",
			stats: EnhancedStats{
				EntryKills:  0,
				EntryDeaths: 0,
			},
			expected: 0.5,
		},
		{
			name: "50% entry rate",
			stats: EnhancedStats{
				EntryKills:  3,
				EntryDeaths: 3,
			},
			expected: 0.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			performance := calc.calculateEntryPerformance(tt.stats)
			assert.InDelta(t, tt.expected, performance, 0.1)
		})
	}
}

func TestCalculateTradeEfficiency(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewEnhancedCalculator(cfg)

	tests := []struct {
		name     string
		stats    EnhancedStats
		expected float64
	}{
		{
			name: "perfect trading",
			stats: EnhancedStats{
				TradeKills:  5,
				TradeDeaths: 0,
			},
			expected: 1.0,
		},
		{
			name: "no trades",
			stats: EnhancedStats{
				TradeKills:  0,
				TradeDeaths: 0,
			},
			expected: 0.5,
		},
		{
			name: "equal trades",
			stats: EnhancedStats{
				TradeKills:  3,
				TradeDeaths: 3,
			},
			expected: 0.67,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			efficiency := calc.calculateTradeEfficiency(tt.stats)
			assert.GreaterOrEqual(t, efficiency, 0.0)
			assert.LessOrEqual(t, efficiency, 1.0)
		})
	}
}

func TestCalculatePerformanceFactor(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewEnhancedCalculator(cfg)

	factor := calc.calculatePerformanceFactor(
		1.2, // hltvRating
		0.8, // impact
		0.7, // winContrib
		0.6, // clutch
		0.5, // entry
		0.4, // trade
		0.3, // utility
	)

	assert.GreaterOrEqual(t, factor, 0.5)
	assert.LessOrEqual(t, factor, 1.5)
}
