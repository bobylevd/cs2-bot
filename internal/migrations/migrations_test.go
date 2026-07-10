package migrations

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"github.com/stretchr/testify/require"
)

func TestUpCreatesAndReplaysIdempotently(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	require.NoError(t, Up(ctx, db))
	require.NoError(t, Up(ctx, db))
	require.NoError(t, RequireCurrent(db))

	status, err := GetStatus(ctx, db)
	require.NoError(t, err)
	require.Equal(t, CurrentVersion, status.Current)
	for _, table := range []string{"match_sources", "match_teams", "match_participants", "match_rounds", "match_kills", "outcome_reviews", "rating_systems", "player_ratings", "rating_events"} {
		var count int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count))
		require.Equal(t, 1, count, table)
	}
}

func TestUpPreservesLegacyRowsAndSnapshotsMMR(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	legacy := []string{
		`CREATE TABLE players (id INTEGER PRIMARY KEY, steamid TEXT, username TEXT, mmr INTEGER, role TEXT, discord_id TEXT, discord_name TEXT, core_member BOOLEAN)`,
		`CREATE TABLE matches (id INTEGER PRIMARY KEY, date_time DATETIME, map_name TEXT, team1_name TEXT, team2_name TEXT, team1_score INTEGER, team2_score INTEGER, winner TEXT, team_results TEXT)`,
		`CREATE TABLE player_match_stats (id INTEGER PRIMARY KEY, match_id INTEGER, player_id INTEGER, team TEXT, kills_total INTEGER, damage_total INTEGER, deaths_total INTEGER, assists_total INTEGER)`,
		`INSERT INTO players VALUES (7, '76561198000000000', 'legacy', 1234, NULL, '42', 'legacy-discord', 1)`,
		`INSERT INTO matches VALUES (9, '2024-01-01 00:00:00', 'de_test', 'TERRORIST', 'COUNTER_TERRORIST', 10, 8, 'TERRORIST', 'match.dem')`,
		`INSERT INTO player_match_stats VALUES (11, 9, 7, 'TERRORIST', 20, 2000, 10, 4)`,
	}
	for _, statement := range legacy {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}

	require.NoError(t, Up(ctx, db))
	var players, matches, stats int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&players))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM matches`).Scan(&matches))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM player_match_stats`).Scan(&stats))
	require.Equal(t, 1, players)
	require.Equal(t, 1, matches)
	require.Equal(t, 1, stats)

	var steamID string
	var legacyMMR int
	require.NoError(t, db.QueryRow(`SELECT steam_id, legacy_mmr FROM players WHERE id=7`).Scan(&steamID, &legacyMMR))
	require.Equal(t, "76561198000000000", steamID)
	require.Equal(t, 1234, legacyMMR)

	var demoFilename, quality string
	require.NoError(t, db.QueryRow(`SELECT demo_filename, data_quality FROM matches WHERE id=9`).Scan(&demoFilename, &quality))
	require.Equal(t, "match.dem", demoFilename)
	require.Equal(t, "unverified", quality)
	var legacyTeam1, legacyWinner string
	require.NoError(t, db.QueryRow(`SELECT legacy_team1_name, legacy_winner FROM matches WHERE id=9`).Scan(&legacyTeam1, &legacyWinner))
	require.Equal(t, "TERRORIST", legacyTeam1)
	require.Equal(t, "TERRORIST", legacyWinner)
}

func TestUpRollsBackOnFailure(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	_, err := db.Exec(`CREATE TABLE players (id INTEGER PRIMARY KEY, username TEXT, mmr INTEGER); CREATE TABLE match_sources (id INTEGER)`)
	require.NoError(t, err)
	err = Up(ctx, db)
	require.Error(t, err)
	var migrationTable int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'`).Scan(&migrationTable))
	require.Zero(t, migrationTable)
	var legacyMMRColumn int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('players') WHERE name='legacy_mmr'`).Scan(&legacyMMRColumn))
	require.Zero(t, legacyMMRColumn)
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	gormDB, err := database.New(&config.DatabaseConfig{
		Type: "sqlite", Connection: path, AllowCreate: true, BusyTimeoutMS: 5000,
	})
	require.NoError(t, err)
	db, err := gormDB.DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
