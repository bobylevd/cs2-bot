package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	dem "github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/mmr"
)

type Parser struct {
	cfg       *config.DemoConfig
	db        *database.DB
	mmrCalc   *mmr.Calculator
	processed map[string]bool
}

type MappingData struct {
	Accounts map[string]string `json:"accounts"`
	Roles    map[string]string `json:"roles"`
	Core     []string          `json:"core"`
}

func NewParser(cfg *config.DemoConfig, db *database.DB, mmrCfg config.MMRConfig) *Parser {
	return &Parser{
		cfg:       cfg,
		db:        db,
		mmrCalc:   mmr.NewCalculator(mmrCfg),
		processed: make(map[string]bool),
	}
}

func (p *Parser) LoadMapping() (*MappingData, error) {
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

func (p *Parser) ParseDemo(filename string) (*database.Match, error) {
	if p.processed[filename] {
		return nil, fmt.Errorf("demo already processed: %s", filename)
	}

	mapping, err := p.LoadMapping()
	if err != nil {
		return nil, err
	}

	filepath := filepath.Join(p.cfg.Directory, filename)
	f, err := os.Open(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to open demo file: %w", err)
	}
	defer f.Close()

	pck := dem.NewParser(f)
	defer pck.Close()

	match := &database.Match{
		DemoFilename: filename,
		DateTime:     extractDateFromFilename(filename),
	}

	playerStats := make(map[uint64]*database.PlayerMatchStat)
	var totalRounds int

	pck.RegisterEventHandler(func(e events.RoundEnd) {
		totalRounds++
	})

	pck.RegisterEventHandler(func(e events.MatchStart) {
		gameState := pck.GameState()
		if gameState != nil {
			match.MapName = "unknown"
		}
	})

	pck.RegisterEventHandler(func(e events.PlayerConnect) {
		if e.Player == nil {
			return
		}
		steamID := e.Player.SteamID64

		if _, exists := playerStats[steamID]; !exists {
			teamName := "Spectator"
			if e.Player.Team != 0 {
				teamName = "Team"
			}
			playerStats[steamID] = &database.PlayerMatchStat{
				Team: teamName,
			}
		}
	})

	pck.RegisterEventHandler(func(e events.Kill) {
		if e.Killer != nil {
			if stats, ok := playerStats[e.Killer.SteamID64]; ok {
				stats.KillsTotal++
				if e.IsHeadshot {
					stats.HeadshotKillsTotal++
				}
			}
		}
		if e.Victim != nil {
			if stats, ok := playerStats[e.Victim.SteamID64]; ok {
				stats.DeathsTotal++
			}
		}
		if e.Assister != nil {
			if stats, ok := playerStats[e.Assister.SteamID64]; ok {
				stats.AssistsTotal++
			}
		}
	})

	pck.RegisterEventHandler(func(e events.PlayerHurt) {
		if e.Attacker != nil {
			if stats, ok := playerStats[e.Attacker.SteamID64]; ok {
				stats.DamageTotal += e.HealthDamage
			}
		}
	})

	pck.RegisterEventHandler(func(e events.PlayerFlashed) {
		if e.Attacker != nil {
			if stats, ok := playerStats[e.Attacker.SteamID64]; ok {
				stats.EnemiesFlashedTotal++
			}
		}
	})

	if err := pck.ParseToEnd(); err != nil {
		return nil, fmt.Errorf("failed to parse demo: %w", err)
	}

	gameState := pck.GameState()
	match.Team1Name = "Team 1"
	match.Team2Name = "Team 2"

	teamT := gameState.Team(2)
	teamCT := gameState.Team(3)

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

	if err := p.db.CreateMatch(match); err != nil {
		return nil, fmt.Errorf("failed to save match: %w", err)
	}

	for steamID64, stats := range playerStats {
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

		hltvStats := mmr.HLTVStats{
			Kills:      stats.KillsTotal,
			Deaths:     stats.DeathsTotal,
			Assists:    stats.AssistsTotal,
			Damage:     stats.DamageTotal,
			RoundsWon:  match.Team1Score,
			RoundsLost: match.Team2Score,
		}

		if stats.Team == "Terrorists" {
			hltvStats.RoundsWon = match.Team1Score
			hltvStats.RoundsLost = match.Team2Score
		} else {
			hltvStats.RoundsWon = match.Team2Score
			hltvStats.RoundsLost = match.Team1Score
		}

		stats.PerformanceRating = mmr.CalculateHLTV2(hltvStats)

		won := (stats.Team == "Terrorists" && match.Winner == "TERRORIST") ||
			(stats.Team == "CounterTerrorists" && match.Winner == "COUNTER_TERRORIST")

		newMMR, newRD, change := p.mmrCalc.CalculateMMRChange(
			player.MMR,
			player.RatingDev,
			player.Volatility,
			player.MatchesCount,
			won,
			stats.PerformanceRating,
		)

		stats.MMRChange = change

		if err := p.db.CreatePlayerMatchStat(stats); err != nil {
			continue
		}

		if err := p.db.UpdatePlayerMMR(player.ID, newMMR, newRD); err != nil {
			continue
		}

		if err := p.db.IncrementPlayerMatches(player.ID); err != nil {
			continue
		}

		history := &database.MMRHistory{
			PlayerID:     player.ID,
			MatchID:      &match.ID,
			OldMMR:       player.MMR,
			NewMMR:       newMMR,
			OldRD:        player.RatingDev,
			NewRD:        newRD,
			ChangeReason: "match_result",
		}

		p.db.CreateMMRHistory(history)
	}

	p.processed[filename] = true
	return match, nil
}

func (p *Parser) ScanAndParseDemos() ([]string, error) {
	entries, err := os.ReadDir(p.cfg.Directory)
	if err != nil {
		return nil, fmt.Errorf("failed to read demo directory: %w", err)
	}

	var parsed []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".dem" {
			continue
		}

		existing, _ := p.db.GetMatchByDemoFilename(entry.Name())
		if existing != nil {
			continue
		}

		_, err := p.ParseDemo(entry.Name())
		if err == nil {
			parsed = append(parsed, entry.Name())
		}
	}

	return parsed, nil
}

func extractDateFromFilename(filename string) time.Time {
	re := regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})_(\d{2})-(\d{2})-(\d{2})`)
	matches := re.FindStringSubmatch(filename)

	if len(matches) == 7 {
		dateStr := fmt.Sprintf("%s-%s-%s %s:%s:%s",
			matches[1], matches[2], matches[3],
			matches[4], matches[5], matches[6])
		if t, err := time.Parse("2006-01-02 15:04:05", dateStr); err == nil {
			return t
		}
	}

	return time.Now()
}
