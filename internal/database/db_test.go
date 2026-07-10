package database

import (
	"path/filepath"
	"testing"

	"cs2-bot-go/internal/config"
	"github.com/stretchr/testify/require"
)

func TestNewRefusesImplicitDatabaseCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	_, err := New(&config.DatabaseConfig{Type: "sqlite", Connection: path, BusyTimeoutMS: 5000})
	require.ErrorContains(t, err, "allow_create is false")
}

func TestNewCreatesExplicitDatabaseWithForeignKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "created.db")
	db, err := New(&config.DatabaseConfig{
		Type: "sqlite", Connection: path, AllowCreate: true, BusyTimeoutMS: 5000,
	})
	require.NoError(t, err)
	sqlDB, err := db.DB.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	var enabled int
	require.NoError(t, sqlDB.QueryRow(`PRAGMA foreign_keys`).Scan(&enabled))
	require.Equal(t, 1, enabled)
}
