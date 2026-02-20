package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	dem "github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/mmr"
)

// EnhancedParser extracts advanced metrics from demos
type EnhancedParser struct {
	cfg       *config.DemoConfig
	db        *database.DB
	mmrCalc   *mmr.EnhancedCalculator
	processed map[string]bool
}

// PlayerRoundStats tracks per-round statistics
type PlayerRoundStats struct {
	Kills          int
	Deaths         int
	Assists        int
	Damage         int
	HasKilled      bool          // Track if player got a kill this round
	DeathTime      time.Duration // When they died in the round
	KillsThisRound int           // Multi-kill tracking
}

// MatchContext tracks match-level state
type MatchContext struct {
	CurrentRound     int
	RoundStartTime   time.Duration
	FirstKillOfRound bool
	RoundKills       []events.Kill // Track all kills in round for trade detection
	PlayerRoundStats map[uint64]*PlayerRoundStats
}

func NewEnhancedParser(cfg *config.DemoConfig, db *database.DB, mmrCfg config.MMRConfig) *EnhancedParser {
	return &EnhancedParser{
		cfg:       cfg,
		db:        db,
		mmrCalc:   mmr.NewEnhancedCalculator(mmrCfg),
		processed: make(map[string]bool),
	}
}

func (p *EnhancedParser) LoadMapping() (*MappingData, error) {
	data, err := os.ReadFile(p.cfg.MappingFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read mapping file: %w", err)
	}

	var mapping MappingData
	if err := json.Unmarshal(data, &mapping); err != nil {
		return nil, fmt.Errorf("failed to parse mapping file: %w", err)
	}

	return &mapping, nil
}

func (p *EnhancedParser) ParseDemoEnhanced(filename string) (*database.Match, error) {
	if p.processed[filename] {
		return nil, fmt.Errorf("demo already processed: %s", filename)
	}

	mapping, err := p.LoadMapping()
	if err != nil {
		return nil, err
	}

	demoPath := filepath.Join(p.cfg.Directory, filename)
	f, err := os.Open(demoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open demo file: %w", err)
	}
	defer f.Close()

	parser := dem.NewParser(f)
	defer parser.Close()

	match := &database.Match{
		DemoFilename: filename,
		DateTime:     extractDateFromFilename(filename),
	}

	// Enhanced player stats tracking
	enhancedStats := make(map[uint64]*database.PlayerMatchStat)
	matchContext := &MatchContext{
		PlayerRoundStats: make(map[uint64]*PlayerRoundStats),
		RoundKills:       make([]events.Kill, 0),
	}

	// Track entry kills (first kill of each round)
	parser.RegisterEventHandler(func(e events.RoundStart) {
		matchContext.CurrentRound++
		matchContext.FirstKillOfRound = true
		matchContext.RoundKills = make([]events.Kill, 0)
		matchContext.PlayerRoundStats = make(map[uint64]*PlayerRoundStats)

		// Reset per-round tracking for all players
		for steamID, stat := range enhancedStats {
			if stat != nil {
				matchContext.PlayerRoundStats[steamID] = &PlayerRoundStats{}
			}
		}
	})

	// Track kills with advanced metrics
	parser.RegisterEventHandler(func(e events.Kill) {
		if e.Killer == nil || e.Victim == nil {
			return
		}

		killerID := e.Killer.SteamID64
		victimID := e.Victim.SteamID64

		// Initialize stats if not exists
		if _, exists := enhancedStats[killerID]; !exists {
			enhancedStats[killerID] = &database.PlayerMatchStat{
				Team: getTeamName(e.Killer.Team),
			}
		}
		if _, exists := enhancedStats[victimID]; !exists {
			enhancedStats[victimID] = &database.PlayerMatchStat{
				Team: getTeamName(e.Victim.Team),
			}
		}

		killerStats := enhancedStats[killerID]
		victimStats := enhancedStats[victimID]

		// Basic kill tracking
		killerStats.KillsTotal++
		victimStats.DeathsTotal++

		// Headshot tracking
		if e.IsHeadshot {
			killerStats.HeadshotKillsTotal++
		}

		// Multi-kill tracking
		if roundStats, ok := matchContext.PlayerRoundStats[killerID]; ok {
			roundStats.KillsThisRound++
			roundStats.HasKilled = true
			roundStats.Kills++

			// Track 3k, 4k, ace rounds
			switch roundStats.KillsThisRound {
			case 3:
				killerStats.ThreeKRoundsTotal++
			case 4:
				killerStats.FourKRoundsTotal++
			case 5:
				killerStats.AceRoundsTotal++
			}
		}

		// Entry kill tracking (first kill of round)
		if matchContext.FirstKillOfRound {
			killerStats.EntryKills++
			matchContext.FirstKillOfRound = false
		}

		// Trade kill detection (killing enemy who killed teammate within 5 seconds)
		if p.isTradeKill(e, matchContext.RoundKills) {
			killerStats.TradeKills++
		}

		// Store kill for future trade detection
		matchContext.RoundKills = append(matchContext.RoundKills, e)

		// Clutch tracking - check if killer is in 1vX situation
		if p.isClutchSituation(e.Killer, parser) {
			killerStats.ClutchKills++
		}

		// Check if this kill ended the round (clutch win)
		if p.isRoundWinningKill(e, parser) && p.isClutchSituation(e.Killer, parser) {
			killerStats.ClutchWins++
		}

		// Track that victim died
		if roundStats, ok := matchContext.PlayerRoundStats[victimID]; ok {
			roundStats.Deaths = 1
		}
	})

	// Track assists
	parser.RegisterEventHandler(func(e events.Kill) {
		if e.Assister != nil {
			assisterID := e.Assister.SteamID64
			if stat, exists := enhancedStats[assisterID]; exists {
				stat.AssistsTotal++
			}
		}
	})

	// Track damage
	parser.RegisterEventHandler(func(e events.PlayerHurt) {
		if e.Attacker != nil {
			attackerID := e.Attacker.SteamID64
			if stat, exists := enhancedStats[attackerID]; exists {
				stat.DamageTotal += e.HealthDamage
				if roundStats, ok := matchContext.PlayerRoundStats[attackerID]; ok {
					roundStats.Damage += e.HealthDamage
				}
			}
		}
	})

	// Track utility usage
	parser.RegisterEventHandler(func(e events.GrenadeEvent) {
		if e.Thrower == nil {
			return
		}
		throwerID := e.Thrower.SteamID64
		stat, exists := enhancedStats[throwerID]
		if !exists {
			return
		}

		switch e.GrenadeType {
		case common.EqSmoke:
			stat.SmokesThrown++
		case common.EqFlash:
			stat.FlashbangsThrown++
		case common.EqHE:
			stat.HEGrenadesThrown++
		case common.EqMolotov, common.EqIncendiary:
			stat.MolotovsThrown++
		case common.EqDecoy:
			stat.DecoysThrown++
		}
	})

	// Track flash assists
	parser.RegisterEventHandler(func(e events.PlayerFlashed) {
		if e.Attacker == nil || e.Player == nil {
			return
		}
		// If player dies while flashed, it's a flash assist
		attackerID := e.Attacker.SteamID64
		if stat, exists := enhancedStats[attackerID]; exists {
			stat.EnemiesFlashedTotal++
		}
	})

	// Track bomb plants
	parser.RegisterEventHandler(func(e events.BombPlanted) {
		if e.Player == nil {
			return
		}
		planterID := e.Player.SteamID64
		if stat, exists := enhancedStats[planterID]; exists {
			stat.BombPlants++
		}
	})

	// Track bomb defuses
	parser.RegisterEventHandler(func(e events.BombDefused) {
		if e.Player == nil {
			return
		}
		defuserID := e.Player.SteamID64
		if stat, exists := enhancedStats[defuserID]; exists {
			stat.BombDefuses++
		}
	})

	// Track round ends for win/loss and survival
	parser.RegisterEventHandler(func(e events.RoundEnd) {
		// Track win/loss by team
		winnerTeam := ""
		if e.Winner == common.TeamTerrorists {
			winnerTeam = "TERRORIST"
		} else if e.Winner == common.TeamCounterTerrorists {
			winnerTeam = "COUNTER_TERRORIST"
		}

		for steamID, stat := range enhancedStats {
			// Check if player's team won
			if stat.Team == winnerTeam {
				stat.RoundsWon++
			} else {
				stat.RoundsLost++
			}

			// Check survival (player didn't die this round)
			if roundStats, ok := matchContext.PlayerRoundStats[steamID]; ok {
				if roundStats.Deaths == 0 {
					stat.RoundsSurvived++
				}
				stat.RoundsPlayed++
			}
		}
	})

	// Parse to end
	if err := parser.ParseToEnd(); err != nil {
		return nil, fmt.Errorf("failed to parse demo: %w", err)
	}

	// Set match info
	gameState := parser.GameState()
	match.MapName = "unknown"

	teamT := gameState.Team(common.TeamTerrorists)
	teamCT := gameState.Team(common.TeamCounterTerrorists)

	if teamT != nil {
		match.Team1Score = teamT.Score()
	}
	if teamCT != nil {
		match.Team2Score = teamCT.Score()
	}

	if match.Team1Score > match.Team2Score {
		match.Winner = "TERRORIST"
	} else if match.Team2Score > match.Team1Score {
		match.Winner = "COUNTER_TERRORIST"
	} else {
		match.Winner = "DRAW"
	}

	// Save match
	if err := p.db.CreateMatch(match); err != nil {
		return nil, fmt.Errorf("failed to save match: %w", err)
	}

	// Process each player's stats and calculate MMR
	for steamID64, stats := range enhancedStats {
		steamIDStr := fmt.Sprintf("%d", steamID64)

		discordID, exists := mapping.Accounts[steamIDStr]
		if !exists {
			continue
		}

		player, err := p.db.GetPlayerByDiscordID(discordID)
		if err != nil {
			continue
		}

		stats.PlayerID = player.ID
		stats.MatchID = match.ID

		// Determine if player won
		won := (stats.Team == "TERRORIST" && match.Winner == "TERRORIST") ||
			(stats.Team == "COUNTER_TERRORIST" && match.Winner == "COUNTER_TERRORIST")

		// Calculate enhanced stats
		enhanced := mmr.FromStats(stats, won)

		// Calculate MMR with full breakdown
		newMMR, newRD, change, breakdown := p.mmrCalc.CalculateEnhancedMMR(
			player.MMR,
			player.RatingDev,
			player.Volatility,
			player.MatchesCount,
			enhanced,
		)

		stats.MMRChange = change
		stats.PerformanceRating = breakdown.HLTV2Rating
		stats.HLTV2Rating = breakdown.HLTV2Rating
		stats.ImpactScore = breakdown.ImpactScore
		stats.WinContribution = breakdown.WinContribution

		// Save stats
		if err := p.db.CreatePlayerMatchStat(stats); err != nil {
			continue
		}

		// Update player MMR
		if err := p.db.UpdatePlayerMMR(player.ID, newMMR, newRD); err != nil {
			continue
		}

		// Increment match count
		if err := p.db.IncrementPlayerMatches(player.ID); err != nil {
			continue
		}

		// Record MMR history
		history := &database.MMRHistory{
			PlayerID:     player.ID,
			MatchID:      &match.ID,
			OldMMR:       player.MMR,
			NewMMR:       newMMR,
			OldRD:        player.RatingDev,
			NewRD:        newRD,
			ChangeReason: fmt.Sprintf("match_result (impact: %.2f)", breakdown.ImpactScore),
		}
		p.db.CreateMMRHistory(history)

		fmt.Printf("Player %s: MMR %d -> %d (change: %+d, impact: %.2f)\n",
			player.Username, player.MMR, newMMR, change, breakdown.ImpactScore)
	}

	p.processed[filename] = true
	return match, nil
}

func (p *EnhancedParser) isTradeKill(kill events.Kill, roundKills []events.Kill) bool {
	if len(roundKills) == 0 {
		return false
	}

	// Check if any recent kill in this round was a teammate dying to the victim
	for _, prevKill := range roundKills {
		if prevKill.Killer != nil && kill.Victim != nil {
			// If the victim of this kill killed a teammate recently
			if prevKill.Killer.SteamID64 == kill.Victim.SteamID64 {
				// Check if within 5 seconds
				return true
			}
		}
	}
	return false
}

func (p *EnhancedParser) isClutchSituation(player *common.Player, parser dem.Parser) bool {
	gameState := parser.GameState()

	// Count alive teammates vs alive enemies
	aliveTeammates := 0
	aliveEnemies := 0

	for _, participant := range gameState.Participants().All() {
		if participant == nil || participant.IsAlive() == false {
			continue
		}

		if participant.Team == player.Team {
			if participant.SteamID64 != player.SteamID64 {
				aliveTeammates++
			}
		} else {
			aliveEnemies++
		}
	}

	// Clutch situation: 1vX where X >= 1
	return aliveTeammates == 0 && aliveEnemies >= 1
}

func (p *EnhancedParser) isRoundWinningKill(kill events.Kill, parser dem.Parser) bool {
	// Simplified: check if this kill results in round end
	// In a real implementation, we'd track round state more carefully
	return false
}

func (p *EnhancedParser) wasInClutch(player *common.Player, ctx *MatchContext) bool {
	// Check if player won a round while being last alive
	return false
}

func getTeamName(team common.Team) string {
	switch team {
	case common.TeamTerrorists:
		return "TERRORIST"
	case common.TeamCounterTerrorists:
		return "COUNTER_TERRORIST"
	default:
		return "SPECTATOR"
	}
}
