package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/glebarez/sqlite"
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
	ID          uint      `gorm:"column:id"`
	DateTime    time.Time `gorm:"column:date_time"`
	MapName     string    `gorm:"column:map_name"`
	Team1Name   string    `gorm:"column:team1_name"`
	Team2Name   string    `gorm:"column:team2_name"`
	Team1Score  int       `gorm:"column:team1_score"`
	Team2Score  int       `gorm:"column:team2_score"`
	Winner      string    `gorm:"column:winner"`
	TeamResults string    `gorm:"column:team_results"`
}

func (OldMatch) TableName() string {
	return "matches"
}

// OldPlayerMatchStats represents the old stats schema
type OldPlayerMatchStats struct {
	ID                  uint `gorm:"column:id"`
	MatchID             uint `gorm:"column:match_id"`
	PlayerID            uint `gorm:"column:player_id"`
	Team                string
	KillsTotal          int `gorm:"column:kills_total"`
	DeathsTotal         int `gorm:"column:deaths_total"`
	AssistsTotal        int `gorm:"column:assists_total"`
	DamageTotal         int `gorm:"column:damage_total"`
	AliveTimeTotal      int `gorm:"column:alive_time_total"`
	HeadshotKillsTotal  int `gorm:"column:headshot_kills_total"`
	UtilityDamageTotal  int `gorm:"column:utility_damage_total"`
	EnemiesFlashedTotal int `gorm:"column:enemies_flashed_total"`
	AceRoundsTotal      int `gorm:"column:ace_rounds_total"`
	FourKRoundsTotal    int `gorm:"column:four_k_rounds_total"`
	ThreeKRoundsTotal   int `gorm:"column:three_k_rounds_total"`
	Score               int
	MVPs                int
	RoundsWon           int `gorm:"column:rounds_won"`
	RoundsLost          int `gorm:"column:rounds_lost"`
}

func (OldPlayerMatchStats) TableName() string {
	return "player_match_stats"
}

type MigrationReport struct {
	PlayersMigrated     int `json:"players_migrated"`
	MatchesMigrated     int `json:"matches_migrated"`
	StatsMigrated       int `json:"stats_migrated"`
	PlayersFailed       int `json:"players_failed"`
	MatchesFailed       int `json:"matches_failed"`
	StatsFailed         int `json:"stats_failed"`
	CoreMembersMigrated int `json:"core_members_migrated"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Database Migration Tool")
		fmt.Println("Migrates data from old Python bot to new Go bot")
		fmt.Println()
		fmt.Println("Usage: go run cmd/migrate/main.go <path_to_old_database.db> [options]")
		fmt.Println()
		fmt.Println("Options:")
		fmt.Println("  --dry-run    Show what would be migrated without making changes")
		fmt.Println("  --force      Delete existing new database before migration")
		fmt.Println()
		fmt.Println("Example:")
		fmt.Println("  go run cmd/migrate/main.go C:/Users/Dimas/Projects/cs2-bot/players.db")
		fmt.Println("  go run cmd/migrate/main.go /home/ubuntu/old-bot/players.db --force")
		os.Exit(1)
	}

	oldDBPath := os.Args[1]
	dryRun := false
	force := false

	for _, arg := range os.Args[2:] {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--force":
			force = true
		}
	}

	if _, err := os.Stat(oldDBPath); os.IsNotExist(err) {
		fmt.Printf("Error: Old database not found at %s\n", oldDBPath)
		os.Exit(1)
	}

	newDBPath := "./players.db"

	if force {
		if _, err := os.Stat(newDBPath); err == nil {
			fmt.Println("Removing existing new database (--force)")
			os.Remove(newDBPath)
		}
	}

	fmt.Println("========================================")
	fmt.Println("CS2 Bot Database Migration")
	fmt.Println("========================================")
	fmt.Printf("Old DB: %s\n", oldDBPath)
	fmt.Printf("New DB: %s\n", newDBPath)
	if dryRun {
		fmt.Println("Mode: DRY RUN (no changes will be made)")
	}
	fmt.Println()

	fmt.Println("Connecting to old database...")
	oldDB, err := gorm.Open(sqlite.Open(oldDBPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		fmt.Printf("Failed to connect to old database: %v\n", err)
		os.Exit(1)
	}

	var tableCount int64
	oldDB.Raw("SELECT count(*) FROM sqlite_master WHERE type='table'").Scan(&tableCount)
	fmt.Printf("Found %d tables in old database\n", tableCount)

	fmt.Println("Connecting to new database...")
	newDB, err := database.New(&config.DatabaseConfig{
		Type:       "sqlite",
		Connection: newDBPath,
	})
	if err != nil {
		fmt.Printf("Failed to connect to new database: %v\n", err)
		os.Exit(1)
	}

	if !dryRun {
		if err := newDB.Migrate(); err != nil {
			fmt.Printf("Failed to migrate new database schema: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("New database schema created")
	}

	report := &MigrationReport{}
	playerIDMap := make(map[uint]uint)

	fmt.Println("\nStep 1: Migrating players...")
	var oldPlayers []OldPlayer
	if err := oldDB.Find(&oldPlayers).Error; err != nil {
		fmt.Printf("Failed to fetch old players: %v\n", err)
	} else {
		fmt.Printf("Found %d players to migrate\n", len(oldPlayers))

		for _, oldPlayer := range oldPlayers {
			if dryRun {
				fmt.Printf("  Would migrate: %s (SteamID: %s)\n", oldPlayer.Username, oldPlayer.SteamID)
				report.PlayersMigrated++
				if oldPlayer.CoreMember {
					report.CoreMembersMigrated++
				}
				continue
			}

			newPlayer := &database.Player{
				SteamID:     oldPlayer.SteamID,
				Username:    oldPlayer.Username,
				MMR:         oldPlayer.MMR,
				Role:        oldPlayer.Role,
				DiscordID:   oldPlayer.DiscordID,
				DiscordName: oldPlayer.DiscordName,
				CoreMember:  oldPlayer.CoreMember,
				RatingDev:   350,
				Volatility:  0.06,
			}

			if err := newDB.CreatePlayer(newPlayer); err != nil {
				fmt.Printf("  Failed to migrate player %s: %v\n", oldPlayer.Username, err)
				report.PlayersFailed++
			} else {
				fmt.Printf("  Migrated: %s (MMR: %d)\n", oldPlayer.Username, oldPlayer.MMR)
				report.PlayersMigrated++
				if oldPlayer.CoreMember {
					report.CoreMembersMigrated++
				}
				playerIDMap[oldPlayer.ID] = newPlayer.ID
			}
		}
	}

	fmt.Println("\nStep 2: Migrating matches...")
	var oldMatches []OldMatch
	if err := oldDB.Find(&oldMatches).Error; err != nil {
		fmt.Printf("Failed to fetch old matches: %v\n", err)
	} else {
		fmt.Printf("Found %d matches to migrate\n", len(oldMatches))

		for _, oldMatch := range oldMatches {
			if dryRun {
				report.MatchesMigrated++
				continue
			}

			newMatch := &database.Match{
				DateTime:     oldMatch.DateTime,
				MapName:      oldMatch.MapName,
				Team1Name:    oldMatch.Team1Name,
				Team2Name:    oldMatch.Team2Name,
				Team1Score:   oldMatch.Team1Score,
				Team2Score:   oldMatch.Team2Score,
				Winner:       oldMatch.Winner,
				DemoFilename: oldMatch.TeamResults,
			}

			if err := newDB.CreateMatch(newMatch); err != nil {
				fmt.Printf("  Failed to migrate match %d: %v\n", oldMatch.ID, err)
				report.MatchesFailed++
			} else {
				report.MatchesMigrated++
			}
		}
	}

	fmt.Println("\nStep 3: Migrating player match stats...")
	var oldStats []OldPlayerMatchStats
	if err := oldDB.Find(&oldStats).Error; err != nil {
		fmt.Printf("Failed to fetch old stats: %v\n", err)
	} else {
		fmt.Printf("Found %d stat records to migrate\n", len(oldStats))

		for _, oldStat := range oldStats {
			if dryRun {
				report.StatsMigrated++
				continue
			}

			newPlayerID, exists := playerIDMap[oldStat.PlayerID]
			if !exists {
				report.StatsFailed++
				continue
			}

			newStat := &database.PlayerMatchStat{
				MatchID:             oldStat.MatchID,
				PlayerID:            newPlayerID,
				Team:                oldStat.Team,
				KillsTotal:          oldStat.KillsTotal,
				DeathsTotal:         oldStat.DeathsTotal,
				AssistsTotal:        oldStat.AssistsTotal,
				DamageTotal:         oldStat.DamageTotal,
				AliveTimeTotal:      oldStat.AliveTimeTotal,
				HeadshotKillsTotal:  oldStat.HeadshotKillsTotal,
				UtilityDamageTotal:  oldStat.UtilityDamageTotal,
				EnemiesFlashedTotal: oldStat.EnemiesFlashedTotal,
				AceRoundsTotal:      oldStat.AceRoundsTotal,
				FourKRoundsTotal:    oldStat.FourKRoundsTotal,
				ThreeKRoundsTotal:   oldStat.ThreeKRoundsTotal,
				Score:               oldStat.Score,
				MVPs:                oldStat.MVPs,
				RoundsWon:           oldStat.RoundsWon,
				RoundsLost:          oldStat.RoundsLost,
			}

			if err := newDB.CreatePlayerMatchStat(newStat); err != nil {
				report.StatsFailed++
			} else {
				report.StatsMigrated++
			}
		}
	}

	if !dryRun && report.PlayersMigrated > 0 {
		fmt.Println("\nStep 4: Updating player match counts...")
		players, _ := newDB.GetAllPlayers()
		for _, player := range players {
			stats, _ := newDB.GetPlayerMatchHistory(player.ID, 1000)
			if len(stats) > 0 {
				player.MatchesCount = len(stats)
				newDB.UpdatePlayer(&player)
			}
		}
		fmt.Printf("Updated match counts for %d players\n", len(players))
	}

	fmt.Println("\n========================================")
	fmt.Println("Migration Report")
	fmt.Println("========================================")
	fmt.Printf("Players: %d migrated, %d failed\n", report.PlayersMigrated, report.PlayersFailed)
	fmt.Printf("Matches: %d migrated, %d failed\n", report.MatchesMigrated, report.MatchesFailed)
	fmt.Printf("Stats:   %d migrated, %d failed\n", report.StatsMigrated, report.StatsFailed)
	fmt.Printf("Core Members: %d\n", report.CoreMembersMigrated)

	if dryRun {
		fmt.Println("\nThis was a DRY RUN. No changes were made.")
		fmt.Println("Run without --dry-run to perform actual migration.")
	} else {
		reportJSON, _ := json.MarshalIndent(report, "", "  ")
		os.WriteFile("migration_report.json", reportJSON, 0644)
		fmt.Println("\nMigration complete!")
		fmt.Println("Report saved to migration_report.json")
	}

	fmt.Println("\nNext steps:")
	fmt.Println("1. Copy the new players.db to your VPS")
	fmt.Println("2. Restart the bot: sudo systemctl restart cs2-bot")
	fmt.Println("3. Test with: /mappings")
}
