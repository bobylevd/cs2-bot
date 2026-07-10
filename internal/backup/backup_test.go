package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCreateAndVerify(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source))
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE matches(id INTEGER PRIMARY KEY, date_time TEXT); INSERT INTO matches VALUES(1, '2024-01-01')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	extra := filepath.Join(dir, "history.json")
	require.NoError(t, os.WriteFile(extra, []byte(`{"safe":"fixture"}`), 0o600))
	output := filepath.Join(dir, "private-backups")
	manifestPath, manifest, err := Create(context.Background(), Options{
		SourceDB: source, OutputDir: output, Artifacts: []string{extra}, ToolVersion: "test",
		Now: func() time.Time { return time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	require.Len(t, manifest.Artifacts, 2)
	require.Equal(t, 1, manifest.Artifacts[0].Tables["matches"])
	require.NotEmpty(t, manifest.Artifacts[0].SchemaSQL["table:matches"])
	require.NoError(t, Verify(manifestPath))
}

func TestCreateRejectsRelativePaths(t *testing.T) {
	_, _, err := Create(context.Background(), Options{SourceDB: "players.db", OutputDir: t.TempDir()})
	require.ErrorContains(t, err, "absolute")
}

func TestCreateRejectsInvalidSQLiteAndSamePath(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "not-sqlite.db")
	require.NoError(t, os.WriteFile(source, []byte("not sqlite"), 0o600))
	_, _, err := Create(context.Background(), Options{SourceDB: source, OutputDir: filepath.Join(dir, "backup")})
	require.Error(t, err)
	_, _, err = Create(context.Background(), Options{SourceDB: source, OutputDir: source})
	require.ErrorContains(t, err, "same path")
}

func TestVerifyDetectsChecksumMismatch(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source))
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE fixture(id INTEGER PRIMARY KEY)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	manifestPath, manifest, err := Create(context.Background(), Options{SourceDB: source, OutputDir: filepath.Join(dir, "backup")})
	require.NoError(t, err)
	file, err := os.OpenFile(manifest.Artifacts[0].BackupPath, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = file.Write([]byte("tamper"))
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.ErrorContains(t, Verify(manifestPath), "checksum")
}
