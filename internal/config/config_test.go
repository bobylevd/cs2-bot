package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadResolvesPathsRelativeToConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`
discord:
  token: test-token
  guild_id: test-guild
database:
  type: sqlite
  connection: data/players.db
demo:
  directory: demos
  mapping_file: mapping.json
`), 0o600))

	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "data", "players.db"), cfg.Database.Connection)
	require.Equal(t, filepath.Join(dir, "demos"), cfg.Demo.Directory)
	require.Equal(t, filepath.Join(dir, "mapping.json"), cfg.Demo.MappingFile)
}

func TestValidateRejectsUnimplementedDatabase(t *testing.T) {
	cfg := Config{
		Discord: DiscordConfig{Token: "token", GuildID: "guild"},
		Database: DatabaseConfig{
			Type:       "postgres",
			Connection: filepath.Join(t.TempDir(), "players.db"),
		},
	}
	require.ErrorContains(t, cfg.Validate(), "not implemented")
}

func TestDatabaseDSNEnablesSafetyPragmas(t *testing.T) {
	cfg := DatabaseConfig{Connection: filepath.Join(t.TempDir(), "players.db"), BusyTimeoutMS: 7000}
	dsn := cfg.GetDSN()
	require.Contains(t, dsn, "foreign_keys%281%29")
	require.Contains(t, dsn, "busy_timeout%287000%29")
}
