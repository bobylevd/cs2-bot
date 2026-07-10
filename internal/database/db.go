package database

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cs2-bot-go/internal/config"
)

type DB struct {
	*gorm.DB
}

func New(cfg *config.DatabaseConfig) (*DB, error) {
	var dialector gorm.Dialector

	switch cfg.Type {
	case "sqlite":
		if !filepath.IsAbs(cfg.Connection) {
			return nil, fmt.Errorf("database path must be absolute: %q", cfg.Connection)
		}
		info, err := os.Stat(cfg.Connection)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("failed to inspect database path: %w", err)
			}
			if !cfg.AllowCreate {
				return nil, fmt.Errorf("database does not exist and allow_create is false: %s", cfg.Connection)
			}
			if err := os.MkdirAll(filepath.Dir(cfg.Connection), 0o755); err != nil {
				return nil, fmt.Errorf("failed to create database directory: %w", err)
			}
		} else if info.IsDir() {
			return nil, fmt.Errorf("database path is a directory: %s", cfg.Connection)
		}
		dialector = sqlite.Open(cfg.GetDSN())
	default:
		return nil, fmt.Errorf("unsupported database type: %s", cfg.Type)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to access SQL database: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}
	var foreignKeys int
	if err := sqlDB.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		return nil, fmt.Errorf("failed to verify foreign key enforcement: %w", err)
	}
	if foreignKeys != 1 {
		return nil, fmt.Errorf("SQLite foreign key enforcement is disabled")
	}

	return &DB{db}, nil
}

func (db *DB) GetPlayerByDiscordID(discordID string) (*Player, error) {
	var player Player
	if err := db.Where("discord_id = ?", discordID).First(&player).Error; err != nil {
		return nil, err
	}
	return &player, nil
}

func (db *DB) GetPlayerBySteamID(steamID string) (*Player, error) {
	var player Player
	if err := db.Where("steam_id = ?", steamID).First(&player).Error; err != nil {
		return nil, err
	}
	return &player, nil
}

func (db *DB) CreatePlayer(player *Player) error {
	return db.Create(player).Error
}

func (db *DB) UpdatePlayerMMR(playerID uint, newMMR int, newRD float64) error {
	return db.Model(&Player{}).Where("id = ?", playerID).Updates(map[string]interface{}{
		"mmr":        newMMR,
		"rating_dev": newRD,
	}).Error
}

func (db *DB) IncrementPlayerMatches(playerID uint) error {
	return db.Model(&Player{}).Where("id = ?", playerID).UpdateColumn("matches_count", gorm.Expr("matches_count + 1")).Error
}

func (db *DB) CreateMatch(match *Match) error {
	return db.Create(match).Error
}

func (db *DB) GetMatchByDemoFilename(filename string) (*Match, error) {
	var match Match
	if err := db.Where("demo_filename = ?", filename).First(&match).Error; err != nil {
		return nil, err
	}
	return &match, nil
}

func (db *DB) CreatePlayerMatchStat(stat *PlayerMatchStat) error {
	return db.Create(stat).Error
}

func (db *DB) CreateMMRHistory(history *MMRHistory) error {
	return db.Create(history).Error
}

func (db *DB) GetAllPlayers() ([]Player, error) {
	var players []Player
	if err := db.Find(&players).Error; err != nil {
		return nil, err
	}
	return players, nil
}

func (db *DB) GetPlayerMatchHistory(playerID uint, limit int) ([]PlayerMatchStat, error) {
	var stats []PlayerMatchStat
	if err := db.Where("player_id = ?", playerID).
		Order("created_at DESC").
		Limit(limit).
		Find(&stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (db *DB) UpdatePlayerSteamID(playerID uint, newSteamID string) error {
	return db.Model(&Player{}).Where("id = ?", playerID).Update("steam_id", newSteamID).Error
}

func (db *DB) UpdatePlayer(player *Player) error {
	return db.Save(player).Error
}

func (db *DB) DeletePlayer(playerID uint) error {
	return db.Delete(&Player{}, playerID).Error
}

func (db *DB) GetTopPlayersByMMR(limit int) ([]Player, error) {
	var players []Player
	if err := db.Order("mmr DESC").Limit(limit).Find(&players).Error; err != nil {
		return nil, err
	}
	return players, nil
}

func (db *DB) GetTopPlayersByMatches(limit int) ([]Player, error) {
	var players []Player
	if err := db.Order("matches_count DESC").Limit(limit).Find(&players).Error; err != nil {
		return nil, err
	}
	return players, nil
}
