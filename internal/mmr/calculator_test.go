package mmr

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"cs2-bot-go/internal/config"
)

func TestNewCalculator(t *testing.T) {
	cfg := config.MMRConfig{
		BaseRating: 1000,
		DefaultRD:  350,
		MinRD:      30,
	}
	calc := NewCalculator(cfg)
	assert.NotNil(t, calc)
}

func TestCalculateMMRChange(t *testing.T) {
	cfg := config.MMRConfig{
		BaseRating:          1000,
		DefaultRD:           350,
		MinRD:               30,
		MinMatchesForRDDrop: 10,
	}
	calc := NewCalculator(cfg)

	tests := []struct {
		name           string
		playerMMR      int
		playerRD       float64
		playerVol      float64
		matchesPlayed  int
		won            bool
		performance    float64
		expectedChange int
		expectedMMRUp  bool
	}{
		{
			name:           "win with good performance",
			playerMMR:      1000,
			playerRD:       100,
			won:            true,
			performance:    1.5,
			expectedChange: 18,
			expectedMMRUp:  true,
		},
		{
			name:           "loss with poor performance",
			playerMMR:      1000,
			playerRD:       100,
			won:            false,
			performance:    0.5,
			expectedChange: -11,
			expectedMMRUp:  false,
		},
		{
			name:           "draw with average performance",
			playerMMR:      1000,
			playerRD:       100,
			won:            false,
			performance:    1.0,
			expectedChange: -5,
			expectedMMRUp:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newMMR, _, change := calc.CalculateMMRChange(
				tt.playerMMR,
				tt.playerRD,
				tt.playerVol,
				tt.matchesPlayed,
				tt.won,
				tt.performance,
			)

			assert.Equal(t, tt.expectedChange, change)
			if tt.expectedMMRUp {
				assert.Greater(t, newMMR, tt.playerMMR)
			} else {
				assert.Less(t, newMMR, tt.playerMMR)
			}
		})
	}
}

func TestCalculateHLTV2(t *testing.T) {
	tests := []struct {
		name     string
		stats    HLTVStats
		expected float64
	}{
		{
			name: "average player",
			stats: HLTVStats{
				Kills:      20,
				Deaths:     20,
				Assists:    5,
				Damage:     2000,
				RoundsWon:  16,
				RoundsLost: 14,
			},
			expected: 1.0,
		},
		{
			name: "good player",
			stats: HLTVStats{
				Kills:      30,
				Deaths:     15,
				Assists:    8,
				Damage:     3000,
				RoundsWon:  16,
				RoundsLost: 10,
			},
			expected: 1.5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rating := CalculateHLTV2(tt.stats)
			assert.Greater(t, rating, 0.0)
		})
	}
}

func TestDecayRD(t *testing.T) {
	cfg := config.MMRConfig{
		DefaultRD: 350,
	}
	calc := NewCalculator(cfg)

	tests := []struct {
		name       string
		currentRD  float64
		daysSince  int
		expectedRD float64
	}{
		{
			name:       "no decay within 30 days",
			currentRD:  100,
			daysSince:  20,
			expectedRD: 100,
		},
		{
			name:       "decay after 60 days",
			currentRD:  100,
			daysSince:  60,
			expectedRD: 115,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lastMatch := time.Now().AddDate(0, 0, -tt.daysSince)
			newRD := calc.DecayRD(tt.currentRD, lastMatch)
			assert.InDelta(t, tt.expectedRD, newRD, 1.0)
		})
	}
}

func TestCalculateTeamAverageMMR(t *testing.T) {
	cfg := config.MMRConfig{
		BaseRating: 1000,
	}
	calc := NewCalculator(cfg)

	mmrs := []int{1000, 1200, 800, 1100, 900}
	avg := calc.CalculateTeamAverageMMR(mmrs)
	assert.Equal(t, 1000.0, avg)

	avg = calc.CalculateTeamAverageMMR([]int{})
	assert.Equal(t, 1000.0, avg)
}

func TestCalculateMMRDifference(t *testing.T) {
	cfg := config.MMRConfig{}
	calc := NewCalculator(cfg)

	diff := calc.CalculateMMRDifference(1200, 1000)
	assert.Equal(t, 200.0, diff)

	diff = calc.CalculateMMRDifference(1000, 1200)
	assert.Equal(t, 200.0, diff)
}
