package database

import (
	"fmt"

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
		dialector = sqlite.Open(cfg.Connection)
	default:
		return nil, fmt.Errorf("unsupported database type: %s", cfg.Type)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	return &DB{db}, nil
}

func (db *DB) Migrate() error {
	return db.AutoMigrate(
		&Player{},
		&Match{},
		&PlayerMatchStat{},
		&MMRHistory{},
	)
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
