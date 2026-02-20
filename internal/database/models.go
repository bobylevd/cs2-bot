package database

import (
	"time"
)

type Player struct {
	ID           uint      `gorm:"primaryKey"`
	SteamID      string    `gorm:"uniqueIndex;not null"`
	Username     string    `gorm:"not null"`
	MMR          int       `gorm:"default:1000"`
	RatingDev    float64   `gorm:"column:rating_dev;default:350"`
	Volatility   float64   `gorm:"default:0.06"`
	Role         string    `gorm:"default:''"`
	DiscordID    string    `gorm:"uniqueIndex;not null"`
	DiscordName  string    `gorm:"not null"`
	CoreMember   bool      `gorm:"default:false"`
	MatchesCount int       `gorm:"default:0"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime"`

	MatchStats []PlayerMatchStat `gorm:"foreignKey:PlayerID"`
	MMRHistory []MMRHistory      `gorm:"foreignKey:PlayerID"`
}

type Match struct {
	ID           uint      `gorm:"primaryKey"`
	DateTime     time.Time `gorm:"not null"`
	MapName      string    `gorm:"not null"`
	Team1Name    string    `gorm:"not null"`
	Team2Name    string    `gorm:"not null"`
	Team1Score   int       `gorm:"not null"`
	Team2Score   int       `gorm:"not null"`
	Winner       string    `gorm:"not null"`
	DemoFilename string    `gorm:"uniqueIndex"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`

	PlayerStats []PlayerMatchStat `gorm:"foreignKey:MatchID"`
	MMRHistory  []MMRHistory      `gorm:"foreignKey:MatchID"`
}

type PlayerMatchStat struct {
	ID       uint   `gorm:"primaryKey"`
	MatchID  uint   `gorm:"not null;index"`
	PlayerID uint   `gorm:"not null;index"`
	Team     string `gorm:"not null"`

	// Basic stats
	KillsTotal          int `gorm:"default:0"`
	DeathsTotal         int `gorm:"default:0"`
	AssistsTotal        int `gorm:"default:0"`
	DamageTotal         int `gorm:"default:0"`
	AliveTimeTotal      int `gorm:"default:0"`
	HeadshotKillsTotal  int `gorm:"default:0"`
	UtilityDamageTotal  int `gorm:"default:0"`
	EnemiesFlashedTotal int `gorm:"default:0"`
	AceRoundsTotal      int `gorm:"default:0"`
	FourKRoundsTotal    int `gorm:"default:0"`
	ThreeKRoundsTotal   int `gorm:"default:0"`
	Score               int `gorm:"default:0"`
	MVPs                int `gorm:"default:0"`
	RoundsWon           int `gorm:"default:0"`
	RoundsLost          int `gorm:"default:0"`

	// Advanced stats for enhanced MMR
	EntryKills       int `gorm:"default:0"`
	EntryDeaths      int `gorm:"default:0"`
	TradeKills       int `gorm:"default:0"`
	TradeDeaths      int `gorm:"default:0"`
	ClutchKills      int `gorm:"default:0"`
	ClutchWins       int `gorm:"default:0"`
	ClutchAttempts   int `gorm:"default:0"`
	FlashAssists     int `gorm:"default:0"`
	SmokesThrown     int `gorm:"default:0"`
	FlashbangsThrown int `gorm:"default:0"`
	HEGrenadesThrown int `gorm:"default:0"`
	MolotovsThrown   int `gorm:"default:0"`
	DecoysThrown     int `gorm:"default:0"`
	BombPlants       int `gorm:"default:0"`
	BombDefuses      int `gorm:"default:0"`
	HostageRescues   int `gorm:"default:0"`
	RoundsSurvived   int `gorm:"default:0"`
	RoundsPlayed     int `gorm:"default:0"`

	// Calculated fields
	MMRChange         int     `gorm:"column:mmr_change;default:0"`
	PerformanceRating float64 `gorm:"column:performance_rating;default:0"`
	HLTV2Rating       float64 `gorm:"column:hltv2_rating;default:0"`
	ImpactScore       float64 `gorm:"column:impact_score;default:0"`
	WinContribution   float64 `gorm:"column:win_contribution;default:0"`

	CreatedAt time.Time `gorm:"autoCreateTime"`

	Match  Match  `gorm:"foreignKey:MatchID"`
	Player Player `gorm:"foreignKey:PlayerID"`
}

type MMRHistory struct {
	ID           uint      `gorm:"primaryKey"`
	PlayerID     uint      `gorm:"not null;index"`
	MatchID      *uint     `gorm:"index"`
	OldMMR       int       `gorm:"not null"`
	NewMMR       int       `gorm:"not null"`
	OldRD        float64   `gorm:"column:rating_dev_old"`
	NewRD        float64   `gorm:"column:rating_dev_new"`
	ChangeReason string    `gorm:"not null"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`

	Player Player `gorm:"foreignKey:PlayerID"`
	Match  *Match `gorm:"foreignKey:MatchID"`
}
