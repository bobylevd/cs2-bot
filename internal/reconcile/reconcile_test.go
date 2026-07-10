package reconcile

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDryRunDoesNotCreateTarget(t *testing.T) {
	dir := t.TempDir()
	source := legacyFixture(t, dir)
	target := filepath.Join(dir, "staging.db")
	report, err := Run(context.Background(), Options{Source: source, Target: target, Mode: ModeDryRun, ToolVersion: "test"})
	require.NoError(t, err)
	require.True(t, report.SourceUnmodified)
	require.Equal(t, 1, report.Tables["players"])
	_, err = os.Stat(target)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCommitPreservesCountsAndLegacyMMR(t *testing.T) {
	dir := t.TempDir()
	source := legacyFixture(t, dir)
	target := filepath.Join(dir, "staging.db")
	reportPath := filepath.Join(dir, "report.json")
	report, err := Run(context.Background(), Options{
		Source: source, Target: target, Report: reportPath, Mode: ModeCommit, ToolVersion: "test",
	})
	require.NoError(t, err)
	require.True(t, report.SourceUnmodified)
	require.Equal(t, 1, report.SchemaVersion)
	require.FileExists(t, reportPath)

	db, err := sql.Open("sqlite", writableDSN(target))
	require.NoError(t, err)
	defer db.Close()
	var mmr, legacyMMR int
	require.NoError(t, db.QueryRow(`SELECT mmr, legacy_mmr FROM players WHERE id=1`).Scan(&mmr, &legacyMMR))
	require.Equal(t, 1234, mmr)
	require.Equal(t, 1234, legacyMMR)
}

func TestRejectsSamePathAndExistingTarget(t *testing.T) {
	dir := t.TempDir()
	source := legacyFixture(t, dir)
	_, err := Run(context.Background(), Options{Source: source, Target: source, Mode: ModeDryRun})
	require.ErrorContains(t, err, "target")
}

func TestAnonymizedProductionShapeRehearsal(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "production-shape.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source))
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE players(id INTEGER PRIMARY KEY, steamid TEXT, username TEXT NOT NULL, mmr INTEGER, role TEXT, discord_id TEXT, discord_name TEXT, core_member BOOLEAN);
		CREATE TABLE matches(id INTEGER PRIMARY KEY, date_time DATETIME, map_name TEXT, team1_name TEXT, team2_name TEXT, team1_score INTEGER, team2_score INTEGER, winner TEXT, team_results TEXT);
		CREATE TABLE player_match_stats(id INTEGER PRIMARY KEY, match_id INTEGER, player_id INTEGER, team TEXT, kills_total INTEGER, damage_total INTEGER, deaths_total INTEGER, assists_total INTEGER);
	`)
	require.NoError(t, err)
	tx, err := db.Begin()
	require.NoError(t, err)
	for i := 1; i <= 29; i++ {
		steamID := fmt.Sprintf("fixture-steam-%02d", i)
		if i <= 5 {
			steamID = ""
		}
		_, err = tx.Exec(`INSERT INTO players VALUES(?,?,?,?,?,?,?,?)`, i, steamID, fmt.Sprintf("player-%02d", i), 1000+i, "", fmt.Sprintf("discord-%02d", i), fmt.Sprintf("discord-name-%02d", i), i%2)
		require.NoError(t, err)
	}
	for i := 1; i <= 38; i++ {
		_, err = tx.Exec(`INSERT INTO matches VALUES(?,?,?,?,?,?,?,?,?)`, i, fmt.Sprintf("2024-01-%02d", (i%28)+1), "de_fixture", "TERRORIST", "COUNTER_TERRORIST", 13, 10, "TERRORIST", fmt.Sprintf("fixture-%02d.dem", i))
		require.NoError(t, err)
		for player := 1; player <= 10; player++ {
			statID := (i-1)*10 + player
			_, err = tx.Exec(`INSERT INTO player_match_stats VALUES(?,?,?,?,?,?,?,?)`, statID, i, ((statID-1)%29)+1, "TERRORIST", player, player*100, player/2, player/3)
			require.NoError(t, err)
		}
	}
	require.NoError(t, tx.Commit())
	require.NoError(t, db.Close())

	target := filepath.Join(dir, "staging.db")
	reportPath := filepath.Join(dir, "report.json")
	report, err := Run(context.Background(), Options{Source: source, Target: target, Report: reportPath, Mode: ModeCommit, ToolVersion: "test"})
	require.NoError(t, err)
	require.Equal(t, 29, report.Tables["players"])
	require.Equal(t, 38, report.Tables["matches"])
	require.Equal(t, 380, report.Tables["player_match_stats"])
	require.True(t, report.SourceUnmodified)
}

func legacyFixture(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "legacy.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE players(id INTEGER PRIMARY KEY, steamid TEXT, username TEXT NOT NULL, mmr INTEGER, role TEXT, discord_id TEXT, discord_name TEXT, core_member BOOLEAN);
		CREATE TABLE matches(id INTEGER PRIMARY KEY, date_time DATETIME, map_name TEXT, team1_name TEXT, team2_name TEXT, team1_score INTEGER, team2_score INTEGER, winner TEXT, team_results TEXT);
		CREATE TABLE player_match_stats(id INTEGER PRIMARY KEY, match_id INTEGER, player_id INTEGER, team TEXT, kills_total INTEGER, damage_total INTEGER, deaths_total INTEGER, assists_total INTEGER);
		INSERT INTO players VALUES(1, '', 'legacy', 1234, '', 'discord-1', 'legacy', 1);
		INSERT INTO matches VALUES(1, '2024-01-01', 'de_test', 'TERRORIST', 'COUNTER_TERRORIST', 13, 10, 'TERRORIST', 'one.dem');
		INSERT INTO player_match_stats VALUES(1, 1, 1, 'TERRORIST', 20, 2000, 10, 5);
	`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return path
}
