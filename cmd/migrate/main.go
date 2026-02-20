package main

import (
	"encoding/json"
	"fmt"
	"os"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
)

// OldPlayer represents the old database schema
type OldPlayer struct {
	ID          uint   `gorm:"column:id"`
	SteamID     string `gorm:"column:steamid"`
	Username    string `gorm:"column:username"`
	MMR         int    `gorm:"column:mmr"`
	Role        string `gorm:"column:role"`
	DiscordID   string `gorm:"column:discord_id"`
	DiscordName string `gorm:"column:discord_name"`
	CoreMember  bool   `gorm:"column:core_member"`
}

func (OldPlayer) TableName() string {
	return "players"
}

// OldMatch represents the old match schema
type OldMatch struct {
	ID          uint   `gorm:"column:id"`
	DateTime    string `gorm:"column:date_time"`
	MapName     string `gorm:"column:map_name"`
	Team1Name   string `gorm:"column:team1_name"`
	Team2Name   string `gorm:"column:team2_name"`
	Team1Score  int    `gorm:"column:team1_score"`
	Team2Score  int    `gorm:"column:team2_score"`
	Winner      string `gorm:"column:winner"`
	TeamResults string `gorm:"column:team_results"`
}

func (OldMatch) TableName() string {
	return "matches"
}

// OldPlayerMatchStats represents the old stats schema
type OldPlayerMatchStats struct {
	ID                  uint   `gorm:"column:id"`
	MatchID             uint   `gorm:"column:match_id"`
	PlayerID            uint   `gorm:"column:player_id"`
	Team                string `gorm:"column:team"`
	KillsTotal          int    `gorm:"column:kills_total"`
	DeathsTotal         int    `gorm:"column:deaths_total"`
	AssistsTotal        int    `gorm:"column:assists_total"`
	DamageTotal         int    `gorm:"column:damage_total"`
	AliveTimeTotal      int    `gorm:"column:alive_time_total"`
	HeadshotKillsTotal  int    `gorm:"column:headshot_kills_total"`
	UtilityDamageTotal  int    `gorm:"column:utility_damage_total"`
	EnemiesFlashedTotal int    `gorm:"column:enemies_flashed_total"`
	AceRoundsTotal      int    `gorm:"column:ace_rounds_total"`
	FourKRoundsTotal    int    `gorm:"column:four_k_rounds_total"`
	ThreeKRoundsTotal   int    `gorm:"column:three_k_rounds_total"`
	Score               int    `gorm:"column:score"`
	MVPs                int    `gorm:"column:mvps"`
	RoundsWon           int    `gorm:"column:rounds_won"`
	RoundsLost          int    `gorm:"column:rounds_lost"`
}

func (OldPlayerMatchStats) TableName() string {
	return "player_match_stats"
}

type MigrationReport struct {
	PlayersMigrated int `json:"players_migrated"`
	MatchesMigrated int `json:"matches_migrated"`
	StatsMigrated   int `json:"stats_migrated"`
	PlayersFailed   int `json:"players_failed"`
	MatchesFailed   int `json:"matches_failed"`
	StatsFailed     int `json:"stats_failed"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run cmd/migrate/main.go <path_to_old_database.db>")
		os.Exit(1)
	}

	oldDBPath := os.Args[1]

	// Connect to old database
	oldDB, err := gorm.Open(sqlite.Open(oldDBPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		fmt.Printf("Failed to connect to old database: %v\n", err)
		os.Exit(1)
	}

	// Connect to new database
	newDB, err := database.New(&config.DatabaseConfig{
		Type:       "sqlite",
		Connection: "./players.db",
	})
	if err != nil {
		fmt.Printf("Failed to connect to new database: %v\n", err)
		os.Exit(1)
	}

	if err := newDB.Migrate(); err != nil {
		fmt.Printf("Failed to migrate new database: %v\n", err)
		os.Exit(1)
	}

	report := &MigrationReport{}

	// Migrate players
	fmt.Println("Migrating players...")
	var oldPlayers []OldPlayer
	if err := oldDB.Find(&oldPlayers).Error; err != nil {
		fmt.Printf("Failed to fetch old players: %v\n", err)
	} else {
		for _, oldPlayer := range oldPlayers {
			newPlayer := &database.Player{
				SteamID:     oldPlayer.SteamID,
				Username:    oldPlayer.Username,
				MMR:         oldPlayer.MMR,
				Role:        oldPlayer.Role,
				DiscordID:   oldPlayer.DiscordID,
				DiscordName: oldPlayer.DiscordName,
				CoreMember:  oldPlayer.CoreMember,
				RatingDev:   350, // Default for migrated players
				Volatility:  0.06,
			}

			if err := newDB.CreatePlayer(newPlayer); err != nil {
				fmt.Printf("Failed to migrate player %s: %v\n", oldPlayer.Username, err)
				report.PlayersFailed++
			} else {
				report.PlayersMigrated++
			}
		}
	}

	// Migrate matches
	fmt.Println("Migrating matches...")
	var oldMatches []OldMatch
	if err := oldDB.Find(&oldMatches).Error; err != nil {
		fmt.Printf("Failed to fetch old matches: %v\n", err)
	} else {
		for _, oldMatch := range oldMatches {
			newMatch := &database.Match{
				MapName:      oldMatch.MapName,
				Team1Name:    oldMatch.Team1Name,
				Team2Name:    oldMatch.Team2Name,
				Team1Score:   oldMatch.Team1Score,
				Team2Score:   oldMatch.Team2Score,
				Winner:       oldMatch.Winner,
				DemoFilename: oldMatch.TeamResults,
			}

			if err := newDB.CreateMatch(newMatch); err != nil {
				fmt.Printf("Failed to migrate match %d: %v\n", oldMatch.ID, err)
				report.MatchesFailed++
			} else {
				report.MatchesMigrated++
			}
		}
	}

	// Report
	fmt.Println("\n=== Migration Report ===")
	fmt.Printf("Players: %d migrated, %d failed\n", report.PlayersMigrated, report.PlayersFailed)
	fmt.Printf("Matches: %d migrated, %d failed\n", report.MatchesMigrated, report.MatchesFailed)
	fmt.Printf("Stats: %d migrated, %d failed\n", report.StatsMigrated, report.StatsFailed)

	// Save report to file
	reportJSON, _ := json.MarshalIndent(report, "", "  ")
	os.WriteFile("migration_report.json", reportJSON, 0644)
	fmt.Println("\nReport saved to migration_report.json")
}
