package demo

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/migrations"
)

func TestPersistIsAtomicIdempotentAndDoesNotRate(t *testing.T) {
	db, sqlDB := parserTestDB(t)
	player := database.Player{Username: "one", DiscordID: "discord-1", DiscordName: "one", MMR: 1234}
	require.NoError(t, db.Create(&player).Error)
	parser := &Parser{db: db}
	result := parsedFixture()
	mapping := &MappingData{Accounts: map[string]string{"1": "discord-1"}}

	match, err := parser.persist(result, mapping)
	require.NoError(t, err)
	require.False(t, match.RatingEligible)
	assertCount(t, sqlDB, "matches", 1)
	assertCount(t, sqlDB, "match_sources", 1)
	assertCount(t, sqlDB, "match_teams", 2)
	assertCount(t, sqlDB, "match_participants", 2)
	assertCount(t, sqlDB, "player_match_stats", 1)
	assertCount(t, sqlDB, "rating_events", 0)
	var mmr int
	require.NoError(t, sqlDB.QueryRow(`SELECT mmr FROM players WHERE id=?`, player.ID).Scan(&mmr))
	require.Equal(t, 1234, mmr)

	_, err = parser.persist(result, mapping)
	require.ErrorContains(t, err, "already imported")
	assertCount(t, sqlDB, "matches", 1)
}

func TestPersistRollsBackEveryRowOnFailure(t *testing.T) {
	db, sqlDB := parserTestDB(t)
	_, err := sqlDB.Exec(`CREATE TRIGGER inject_team_failure BEFORE INSERT ON match_teams BEGIN SELECT RAISE(ABORT, 'injected failure'); END`)
	require.NoError(t, err)
	parser := &Parser{db: db}
	_, err = parser.persist(parsedFixture(), &MappingData{Accounts: map[string]string{}})
	require.ErrorContains(t, err, "injected failure")
	assertCount(t, sqlDB, "matches", 0)
	assertCount(t, sqlDB, "match_sources", 0)
	assertCount(t, sqlDB, "match_teams", 0)
}

func parserTestDB(t *testing.T) (*database.DB, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parser.db")
	sqlDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys%281%29")
	require.NoError(t, err)
	require.NoError(t, migrations.Up(context.Background(), sqlDB))
	require.NoError(t, sqlDB.Close())
	db, err := database.New(&config.DatabaseConfig{Type: "sqlite", Connection: path, BusyTimeoutMS: 5000})
	require.NoError(t, err)
	sqlDB, err = db.DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, sqlDB
}

func parsedFixture() ParsedMatch {
	winner := 1
	return ParsedMatch{
		SourceName: "fixture.dem", SourcePathLabel: "fixture.dem",
		SourceSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SourceSize: 100,
		ParserVersion: parserVersion, MapName: "de_test", DateTime: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		TimestampProvenance: "fixture", Completed: true, DataQuality: "parsed",
		Teams: [2]ParsedTeam{
			{Slot: 1, Name: "A", Score: 1, Result: "win", StartingSide: SideT, FinalSide: SideT},
			{Slot: 2, Name: "B", Score: 0, Result: "loss", StartingSide: SideCT, FinalSide: SideCT},
		},
		Participants: []ParsedParticipant{
			{SteamID: 1, Name: "one", TeamSlot: 1, RoundsPresent: 1, ParticipationFraction: 1, Stats: AggregateStats{Kills: 1, RoundsWon: 1}},
			{SteamID: 2, Name: "unmapped", TeamSlot: 2, RoundsPresent: 1, ParticipationFraction: 1, Stats: AggregateStats{Deaths: 1, RoundsLost: 1}},
		},
		Rounds: []ParsedRound{{Number: 1, WinnerSlot: &winner, WinnerSide: SideT, EndReason: "test"}},
		Kills:  []ParsedKill{{RoundNumber: 1, KillerSteamID: 1, VictimSteamID: 2, Time: time.Second}},
	}
}

func assertCount(t *testing.T, db *sql.DB, table string, expected int) {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+table).Scan(&count))
	require.Equal(t, expected, count, table)
}
