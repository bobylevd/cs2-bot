package mmr

import (
	"math"
	"time"

	"cs2-bot-go/internal/config"
)

type Calculator struct {
	cfg config.MMRConfig
}

func NewCalculator(cfg config.MMRConfig) *Calculator {
	return &Calculator{cfg: cfg}
}

func (c *Calculator) CalculateMMRChange(
	playerMMR int,
	playerRD float64,
	playerVolatility float64,
	matchesPlayed int,
	won bool,
	performanceRating float64,
) (newMMR int, newRD float64, change int) {
	baseChange := c.calculateBaseChange(won, performanceRating)

	performanceFactor := 0.5 + (performanceRating * 0.5)
	if performanceFactor < 0.5 {
		performanceFactor = 0.5
	}
	if performanceFactor > 1.5 {
		performanceFactor = 1.5
	}

	adjustedChange := float64(baseChange) * performanceFactor
	change = int(adjustedChange)

	if change > 50 {
		change = 50
	}
	if change < -50 {
		change = -50
	}

	newMMR = playerMMR + change
	if newMMR < 0 {
		newMMR = 0
	}

	newRD = c.calculateNewRD(playerRD, matchesPlayed)

	return newMMR, newRD, change
}

func (c *Calculator) calculateBaseChange(won bool, performanceRating float64) int {
	baseChange := int((performanceRating - 1.0) * 20)

	if won {
		baseChange += 5
	} else {
		baseChange -= 5
	}

	return baseChange
}

func (c *Calculator) calculateNewRD(currentRD float64, matchesPlayed int) float64 {
	newRD := currentRD

	if matchesPlayed >= c.cfg.MinMatchesForRDDrop {
		newRD = currentRD * 0.95
	}

	if newRD < c.cfg.MinRD {
		newRD = c.cfg.MinRD
	}

	return newRD
}

func (c *Calculator) DecayRD(currentRD float64, lastMatchTime time.Time) float64 {
	daysSince := time.Since(lastMatchTime).Hours() / 24
	if daysSince > 30 {
		newRD := currentRD + (daysSince-30)*0.5
		if newRD > c.cfg.DefaultRD {
			return c.cfg.DefaultRD
		}
		return newRD
	}
	return currentRD
}

func CalculateHLTV2(stats HLTVStats) float64 {
	totalRounds := stats.RoundsWon + stats.RoundsLost
	if totalRounds == 0 {
		return 1.0
	}

	kpr := float64(stats.Kills) / float64(totalRounds)
	dpr := float64(stats.Deaths) / float64(totalRounds)
	apr := float64(stats.Assists) / float64(totalRounds)
	adr := float64(stats.Damage) / float64(totalRounds)

	roundsSurvived := totalRounds - stats.Deaths
	if roundsSurvived < 0 {
		roundsSurvived = 0
	}
	kast := (float64(stats.Kills+stats.Assists+roundsSurvived) / float64(totalRounds)) * 100

	impact := 2.13*kpr + 0.42*apr - 0.41

	rating := 0.0073*kast + 0.3591*kpr - 0.5329*dpr + 0.2372*impact + 0.0032*adr + 0.1587

	if rating < 0 {
		rating = 0
	}

	return rating
}

type HLTVStats struct {
	Kills      int
	Deaths     int
	Assists    int
	Damage     int
	RoundsWon  int
	RoundsLost int
}

func (c *Calculator) CalculateGlicko2(
	playerRating float64,
	playerRD float64,
	playerVolatility float64,
	opponentRatings []float64,
	opponentRDs []float64,
	scores []float64,
) (newRating, newRD, newVolatility float64) {
	player := NewGlicko2Player(playerRating, playerRD, playerVolatility)

	opponents := make([]*Glicko2Opponent, len(opponentRatings))
	for i := range opponentRatings {
		opponents[i] = &Glicko2Opponent{
			Mu:    (opponentRatings[i] - 1500) / scaleFactor,
			Phi:   opponentRDs[i] / scaleFactor,
			Score: scores[i],
		}
	}

	player.Update(opponents)

	newRating, newRD = player.ToRating()
	newVolatility = player.Volatility

	return newRating, newRD, newVolatility
}

func (c *Calculator) CalculateTeamAverageMMR(playerMMRs []int) float64 {
	if len(playerMMRs) == 0 {
		return float64(c.cfg.BaseRating)
	}

	total := 0
	for _, mmr := range playerMMRs {
		total += mmr
	}

	return float64(total) / float64(len(playerMMRs))
}

func (c *Calculator) CalculateMMRDifference(team1MMR, team2MMR float64) float64 {
	return math.Abs(team1MMR - team2MMR)
}
