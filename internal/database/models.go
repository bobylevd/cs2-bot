package database

import (
	"time"
)

type Player struct {
	ID           uint      `gorm:"primaryKey"`
	SteamID      string    `gorm:"column:steam_id"`
	Username     string    `gorm:"not null"`
	MMR          int       `gorm:"default:1000"`
	LegacyMMR    *int      `gorm:"column:legacy_mmr"`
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
	ID                  uint      `gorm:"primaryKey"`
	DateTime            time.Time `gorm:"not null"`
	MapName             string    `gorm:"not null"`
	Team1Name           string    `gorm:"not null"`
	Team2Name           string    `gorm:"not null"`
	Team1Score          int       `gorm:"not null"`
	Team2Score          int       `gorm:"not null"`
	Winner              string    `gorm:"not null"`
	LegacyTeam1Name     *string
	LegacyTeam2Name     *string
	LegacyTeam1Score    *int
	LegacyTeam2Score    *int
	LegacyWinner        *string
	DemoFilename        string `gorm:"uniqueIndex"`
	Completed           bool   `gorm:"default:false"`
	RatingEligible      bool   `gorm:"default:false"`
	DataQuality         string `gorm:"default:'unverified'"`
	VerificationMethod  string `gorm:"default:''"`
	TimestampProvenance string `gorm:"default:''"`
	CorrectedAt         *time.Time
	CreatedAt           time.Time `gorm:"autoCreateTime"`

	PlayerStats []PlayerMatchStat `gorm:"foreignKey:MatchID"`
	MMRHistory  []MMRHistory      `gorm:"foreignKey:MatchID"`
}

type PlayerMatchStat struct {
	ID            uint   `gorm:"primaryKey"`
	MatchID       uint   `gorm:"not null;index"`
	PlayerID      uint   `gorm:"not null;index"`
	ParticipantID *uint  `gorm:"index"`
	Team          string `gorm:"not null"`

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
	MVPs                int `gorm:"column:mvps;default:0"`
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
	HEGrenadesThrown int `gorm:"column:he_grenades_thrown;default:0"`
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

// MatchSource identifies the immutable input used to create or reconcile a
// match. SourcePathLabel is descriptive only; code must not treat it as a
// filesystem path to open later.
type MatchSource struct {
	ID              uint      `gorm:"primaryKey"`
	MatchID         *uint     `gorm:"index"`
	SourceName      string    `gorm:"not null"`
	SourcePathLabel string    `gorm:"not null"`
	SHA256          string    `gorm:"not null;uniqueIndex"`
	SizeBytes       int64     `gorm:"not null"`
	ParserVersion   string    `gorm:"not null"`
	ImportedAt      time.Time `gorm:"autoCreateTime"`
}

// MatchTeam is a stable competing squad. Side information is kept separately
// because CS teams switch between Terrorist and Counter-Terrorist sides.
type MatchTeam struct {
	ID           uint   `gorm:"primaryKey"`
	MatchID      uint   `gorm:"not null;index;uniqueIndex:idx_match_team_slot"`
	Slot         int    `gorm:"not null;uniqueIndex:idx_match_team_slot"`
	Name         string `gorm:"not null"`
	Score        *int
	Result       string `gorm:"not null;default:'unknown'"`
	StartingSide string `gorm:"not null;default:'unknown'"`
	FinalSide    string `gorm:"not null;default:'unknown'"`
}

// MatchParticipant records every player who took part, including substitutes
// and disconnected players.
type MatchParticipant struct {
	ID                    uint    `gorm:"primaryKey"`
	MatchID               uint    `gorm:"not null;index;uniqueIndex:idx_match_participant_player"`
	MatchTeamID           uint    `gorm:"not null;index"`
	PlayerID              *uint   `gorm:"index;uniqueIndex:idx_match_participant_player"`
	SteamID               string  `gorm:"not null"`
	DisplayName           string  `gorm:"not null;default:''"`
	RoundsPresent         int     `gorm:"not null;default:0"`
	ParticipationFraction float64 `gorm:"not null;default:0"`
	JoinedLate            bool    `gorm:"not null;default:false"`
	LeftEarly             bool    `gorm:"not null;default:false"`
	DataQuality           string  `gorm:"not null;default:'unverified'"`
	SourceReference       string  `gorm:"not null;default:''"`
	StatsSnapshot         string  `gorm:"not null;default:'{}'"`
}

// MatchRound stores the stable squad result of each competitive round.
type MatchRound struct {
	ID         uint `gorm:"primaryKey"`
	MatchID    uint `gorm:"not null;index;uniqueIndex:idx_match_round_number"`
	Number     int  `gorm:"not null;uniqueIndex:idx_match_round_number"`
	WinnerSlot *int
	WinnerSide string `gorm:"not null;default:'unknown'"`
	EndReason  string `gorm:"not null;default:''"`
}

// MatchKill is an immutable raw fact used for future KAST/trade calculation.
type MatchKill struct {
	ID               uint   `gorm:"primaryKey"`
	MatchID          uint   `gorm:"not null;index"`
	RoundNumber      int    `gorm:"not null;index"`
	TimeMilliseconds int64  `gorm:"not null"`
	KillerSteamID    string `gorm:"not null;default:''"`
	VictimSteamID    string `gorm:"not null;default:''"`
	AssisterSteamID  string `gorm:"not null;default:''"`
	Headshot         bool   `gorm:"not null;default:false"`
}

// OutcomeReview is an append-only correction/classification record. Matches
// contain only the latest materialized view; legacy values remain snapshotted.
type OutcomeReview struct {
	ID                uint `gorm:"primaryKey"`
	MatchID           uint `gorm:"not null;index"`
	PreviousReviewID  *uint
	InputSHA256       string    `gorm:"not null;uniqueIndex"`
	Status            string    `gorm:"not null"`
	Team1Name         string    `gorm:"not null"`
	Team2Name         string    `gorm:"not null"`
	Team1Score        int       `gorm:"not null"`
	Team2Score        int       `gorm:"not null"`
	Winner            string    `gorm:"not null"`
	Completed         bool      `gorm:"not null"`
	EvidenceReference string    `gorm:"not null"`
	Reviewer          string    `gorm:"not null"`
	ReviewedAt        time.Time `gorm:"not null"`
	CreatedAt         time.Time `gorm:"autoCreateTime"`
}

// RatingSystem makes rating parameters immutable and replayable.
type RatingSystem struct {
	ID          uint      `gorm:"primaryKey"`
	Name        string    `gorm:"not null"`
	Version     string    `gorm:"not null;uniqueIndex:idx_rating_system_version"`
	Parameters  string    `gorm:"not null"`
	BuildCommit string    `gorm:"not null"`
	CreatedAt   time.Time `gorm:"autoCreateTime"`
}

// PlayerRating is materialized state derived from RatingEvent rows.
type PlayerRating struct {
	ID             uint    `gorm:"primaryKey"`
	PlayerID       uint    `gorm:"not null;index;uniqueIndex:idx_player_rating_system"`
	RatingSystemID uint    `gorm:"not null;index;uniqueIndex:idx_player_rating_system"`
	Mean           float64 `gorm:"not null"`
	Uncertainty    float64 `gorm:"not null"`
	DisplayRating  int     `gorm:"not null"`
	GamesPlayed    int     `gorm:"not null;default:0"`
	LastEventID    *uint
	UpdatedAt      time.Time `gorm:"autoUpdateTime"`
}

// RatingEvent is append-only input/output audit for one player in one match.
type RatingEvent struct {
	ID                uint      `gorm:"primaryKey"`
	RatingSystemID    uint      `gorm:"not null;index;uniqueIndex:idx_rating_event_once"`
	MatchID           uint      `gorm:"not null;index;uniqueIndex:idx_rating_event_once"`
	PlayerID          uint      `gorm:"not null;index;uniqueIndex:idx_rating_event_once"`
	ParticipantID     uint      `gorm:"not null"`
	MeanBefore        float64   `gorm:"not null"`
	MeanAfter         float64   `gorm:"not null"`
	UncertaintyBefore float64   `gorm:"not null"`
	UncertaintyAfter  float64   `gorm:"not null"`
	DisplayBefore     int       `gorm:"not null"`
	DisplayAfter      int       `gorm:"not null"`
	PredictedWin      float64   `gorm:"not null"`
	InputSnapshot     string    `gorm:"not null"`
	CreatedAt         time.Time `gorm:"autoCreateTime"`
}
