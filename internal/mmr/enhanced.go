package mmr

import (
	"math"
	"time"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
)

// EnhancedStats holds all metrics for advanced MMR calculation
type EnhancedStats struct {
	// Basic HLTV stats
	Kills          int
	Deaths         int
	Assists        int
	Damage         int
	RoundsWon      int
	RoundsLost     int
	HeadshotKills  int
	UtilityDamage  int
	EnemiesFlashed int
	MVPs           int

	// Advanced stats
	EntryKills        int
	EntryDeaths       int
	TradeKills        int
	TradeDeaths       int
	ClutchKills       int
	ClutchWins        int
	ClutchAttempts    int
	FlashAssists      int
	BombPlants        int
	BombDefuses       int
	RoundsSurvived    int
	RoundsPlayed      int
	AceRoundsTotal    int
	FourKRoundsTotal  int
	ThreeKRoundsTotal int

	// Win/Loss
	Won bool
}

// EnhancedCalculator includes advanced MMR calculations
type EnhancedCalculator struct {
	cfg config.MMRConfig
}

func NewEnhancedCalculator(cfg config.MMRConfig) *EnhancedCalculator {
	return &EnhancedCalculator{cfg: cfg}
}

// CalculateEnhancedMMR uses all available stats for better rating
func (c *EnhancedCalculator) CalculateEnhancedMMR(
	playerMMR int,
	playerRD float64,
	playerVolatility float64,
	matchesPlayed int,
	stats EnhancedStats,
) (newMMR int, newRD float64, change int, detailed Breakdown) {
	// Calculate base HLTV 2.0 rating
	hltvRating := c.calculateHLTV2FromEnhanced(stats)

	// Calculate impact score with advanced metrics
	impactScore := c.calculateImpactScore(stats)

	// Calculate win contribution
	winContribution := c.calculateWinContribution(stats)

	// Calculate clutch performance (high pressure situations)
	clutchPerformance := c.calculateClutchPerformance(stats)

	// Calculate entry performance (opening duels)
	entryPerformance := c.calculateEntryPerformance(stats)

	// Calculate trade efficiency
	tradeEfficiency := c.calculateTradeEfficiency(stats)

	// Calculate utility contribution
	utilityContribution := c.calculateUtilityContribution(stats)

	// Weighted performance factor
	performanceFactor := c.calculatePerformanceFactor(
		hltvRating,
		impactScore,
		winContribution,
		clutchPerformance,
		entryPerformance,
		tradeEfficiency,
		utilityContribution,
	)

	// Base MMR change from win/loss
	baseChange := c.calculateBaseChange(stats.Won)

	// Apply performance multiplier
	finalChange := float64(baseChange) * performanceFactor

	// Apply caps
	change = int(finalChange)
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

	// Populate breakdown for transparency
	detailed = Breakdown{
		HLTV2Rating:         hltvRating,
		ImpactScore:         impactScore,
		WinContribution:     winContribution,
		ClutchPerformance:   clutchPerformance,
		EntryPerformance:    entryPerformance,
		TradeEfficiency:     tradeEfficiency,
		UtilityContribution: utilityContribution,
		PerformanceFactor:   performanceFactor,
		BaseChange:          baseChange,
		FinalChange:         change,
	}

	return newMMR, newRD, change, detailed
}

// Breakdown provides transparency in MMR calculation
type Breakdown struct {
	HLTV2Rating         float64 `json:"hltv2_rating"`
	ImpactScore         float64 `json:"impact_score"`
	WinContribution     float64 `json:"win_contribution"`
	ClutchPerformance   float64 `json:"clutch_performance"`
	EntryPerformance    float64 `json:"entry_performance"`
	TradeEfficiency     float64 `json:"trade_efficiency"`
	UtilityContribution float64 `json:"utility_contribution"`
	PerformanceFactor   float64 `json:"performance_factor"`
	BaseChange          int     `json:"base_change"`
	FinalChange         int     `json:"final_change"`
}

func (c *EnhancedCalculator) calculateHLTV2FromEnhanced(stats EnhancedStats) float64 {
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

func (c *EnhancedCalculator) calculateImpactScore(stats EnhancedStats) float64 {
	// Impact considers entry kills, multi-kills, and objective plays
	score := 0.0

	// Entry kills are high impact (10% weight)
	if stats.EntryKills+stats.EntryDeaths > 0 {
		entryRate := float64(stats.EntryKills) / float64(stats.EntryKills+stats.EntryDeaths)
		score += entryRate * 0.10
	}

	// Multi-kill bonus
	if stats.RoundsPlayed > 0 {
		multiKillRate := float64(stats.AceRoundsTotal+stats.FourKRoundsTotal+stats.ThreeKRoundsTotal) /
			float64(stats.RoundsPlayed)
		score += multiKillRate * 0.15
	}

	// Objective plays (bomb plants/defuses)
	if stats.RoundsPlayed > 0 {
		objectiveRate := float64(stats.BombPlants+stats.BombDefuses) / float64(stats.RoundsPlayed)
		score += objectiveRate * 0.10
	}

	// MVP bonus
	if stats.RoundsPlayed > 0 {
		mvpRate := float64(stats.MVPs) / float64(stats.RoundsPlayed)
		score += mvpRate * 0.15
	}

	return math.Min(score, 1.0)
}

func (c *EnhancedCalculator) calculateWinContribution(stats EnhancedStats) float64 {
	if stats.RoundsPlayed == 0 {
		return 0.5
	}

	// Calculate player's contribution to rounds won
	killContribution := float64(stats.Kills) / float64(stats.RoundsPlayed)
	damageContribution := float64(stats.Damage) / (float64(stats.RoundsPlayed) * 100)

	// Survival in won rounds
	survivalRate := 0.0
	if stats.RoundsWon > 0 {
		survivalRate = float64(stats.RoundsSurvived) / float64(stats.RoundsWon)
	}

	// Weighted contribution
	contribution := (killContribution * 0.4) + (damageContribution * 0.3) + (survivalRate * 0.3)

	return math.Min(contribution, 1.0)
}

func (c *EnhancedCalculator) calculateClutchPerformance(stats EnhancedStats) float64 {
	if stats.ClutchAttempts == 0 {
		return 0.5 // Neutral if no clutch situations
	}

	// Win rate in clutch situations
	winRate := float64(stats.ClutchWins) / float64(stats.ClutchAttempts)

	// Factor in clutch kills
	killBonus := float64(stats.ClutchKills) / float64(stats.ClutchAttempts) * 0.2

	return math.Min(winRate*0.8+killBonus, 1.0)
}

func (c *EnhancedCalculator) calculateEntryPerformance(stats EnhancedStats) float64 {
	if stats.EntryKills+stats.EntryDeaths == 0 {
		return 0.5 // Neutral if no entry duels
	}

	// Success rate in opening duels
	successRate := float64(stats.EntryKills) / float64(stats.EntryKills+stats.EntryDeaths)

	return successRate
}

func (c *EnhancedCalculator) calculateTradeEfficiency(stats EnhancedStats) float64 {
	// Trade kills vs trade deaths ratio
	if stats.TradeDeaths == 0 {
		if stats.TradeKills > 0 {
			return 1.0 // Perfect trading
		}
		return 0.5 // Neutral
	}

	ratio := float64(stats.TradeKills) / float64(stats.TradeDeaths)
	return math.Min(ratio, 1.5) / 1.5 // Normalize to 0-1
}

func (c *EnhancedCalculator) calculateUtilityContribution(stats EnhancedStats) float64 {
	if stats.RoundsPlayed == 0 {
		return 0.0
	}

	// Flash assists
	flashScore := float64(stats.FlashAssists) / float64(stats.RoundsPlayed) * 0.3

	// Utility damage
	utilityScore := float64(stats.UtilityDamage) / (float64(stats.RoundsPlayed) * 50) * 0.4

	// Enemies flashed
	flashEnemiesScore := float64(stats.EnemiesFlashed) / (float64(stats.RoundsPlayed) * 2) * 0.3

	return math.Min(flashScore+utilityScore+flashEnemiesScore, 1.0)
}

func (c *EnhancedCalculator) calculatePerformanceFactor(
	hltvRating, impact, winContrib, clutch, entry, trade, utility float64,
) float64 {
	// Weighted combination of all factors
	// HLTV 2.0 is the base (40% weight)
	// Impact and win contribution are most important (30% total)
	// Clutch, entry, trade, utility provide fine-tuning (30% total)

	baseComponent := (hltvRating - 1.0) * 0.5 // Normalize around 0

	impactComponent := (impact - 0.5) * 0.3
	winComponent := (winContrib - 0.5) * 0.3
	clutchComponent := (clutch - 0.5) * 0.15
	entryComponent := (entry - 0.5) * 0.1
	tradeComponent := (trade - 0.5) * 0.05
	utilityComponent := utility * 0.1

	factor := 1.0 + baseComponent + impactComponent + winComponent +
		clutchComponent + entryComponent + tradeComponent + utilityComponent

	// Clamp between 0.5 and 1.5
	if factor < 0.5 {
		factor = 0.5
	}
	if factor > 1.5 {
		factor = 1.5
	}

	return factor
}

func (c *EnhancedCalculator) calculateBaseChange(won bool) int {
	if won {
		return 25
	}
	return -25
}

func (c *EnhancedCalculator) calculateNewRD(currentRD float64, matchesPlayed int) float64 {
	newRD := currentRD

	if matchesPlayed >= c.cfg.MinMatchesForRDDrop {
		newRD = currentRD * 0.95
	}

	if newRD < c.cfg.MinRD {
		newRD = c.cfg.MinRD
	}

	return newRD
}

func (c *EnhancedCalculator) DecayRD(currentRD float64, lastMatchTime time.Time) float64 {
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

// FromStats converts database stats to enhanced stats
func FromStats(stat *database.PlayerMatchStat, won bool) EnhancedStats {
	return EnhancedStats{
		Kills:          stat.KillsTotal,
		Deaths:         stat.DeathsTotal,
		Assists:        stat.AssistsTotal,
		Damage:         stat.DamageTotal,
		RoundsWon:      stat.RoundsWon,
		RoundsLost:     stat.RoundsLost,
		HeadshotKills:  stat.HeadshotKillsTotal,
		UtilityDamage:  stat.UtilityDamageTotal,
		EnemiesFlashed: stat.EnemiesFlashedTotal,
		MVPs:           stat.MVPs,
		EntryKills:     stat.EntryKills,
		EntryDeaths:    stat.EntryDeaths,
		TradeKills:     stat.TradeKills,
		TradeDeaths:    stat.TradeDeaths,
		ClutchKills:    stat.ClutchKills,
		ClutchWins:     stat.ClutchWins,
		ClutchAttempts: stat.ClutchAttempts,
		FlashAssists:   stat.FlashAssists,
		BombPlants:     stat.BombPlants,
		BombDefuses:    stat.BombDefuses,
		RoundsSurvived: stat.RoundsSurvived,
		RoundsPlayed:   stat.RoundsPlayed,
		Won:            won,
	}
}
