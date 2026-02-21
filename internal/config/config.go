package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config holds all configuration for the application
type Config struct {
	Discord  DiscordConfig  `mapstructure:"discord"`
	Database DatabaseConfig `mapstructure:"database"`
	Demo     DemoConfig     `mapstructure:"demo"`
	MMR      MMRConfig      `mapstructure:"mmr"`
	Teams    TeamsConfig    `mapstructure:"teams"`
}

// DiscordConfig holds Discord bot configuration
type DiscordConfig struct {
	Token         string `mapstructure:"token"`
	GuildID       string `mapstructure:"guild_id"`
	CommandPrefix string `mapstructure:"command_prefix"`
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Type       string `mapstructure:"type"`
	Connection string `mapstructure:"connection"`
}

// DemoConfig holds demo file configuration
type DemoConfig struct {
	Directory   string `mapstructure:"directory"`
	MappingFile string `mapstructure:"mapping_file"`
}

// MMRConfig holds MMR calculation configuration
type MMRConfig struct {
	BaseRating          int     `mapstructure:"base_rating"`
	DefaultRD           float64 `mapstructure:"default_rd"`
	MinRD               float64 `mapstructure:"min_rd"`
	Volatility          float64 `mapstructure:"volatility"`
	PerformanceWeight   float64 `mapstructure:"performance_weight"`
	MinMatchesForRDDrop int     `mapstructure:"min_matches_for_rd_drop"`
}

// TeamsConfig holds team balancing configuration
type TeamsConfig struct {
	Size            int                       `mapstructure:"size"`
	MinPlayers      int                       `mapstructure:"min_players"`
	CorePriority    bool                      `mapstructure:"core_priority"`
	RoleConstraints map[string]RoleConstraint `mapstructure:"role_constraints"`
}

// RoleConstraint holds constraints for a specific role
type RoleConstraint struct {
	MinPerTeam int  `mapstructure:"min_per_team"`
	MaxPerTeam int  `mapstructure:"max_per_team"`
	Balance    bool `mapstructure:"balance"`
}

// Load reads configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	v := viper.New()

	// Set defaults
	v.SetDefault("discord.command_prefix", "!")
	v.SetDefault("mmr.base_rating", 1000)
	v.SetDefault("mmr.default_rd", 350)
	v.SetDefault("mmr.min_rd", 30)
	v.SetDefault("mmr.volatility", 0.06)
	v.SetDefault("mmr.performance_weight", 0.3)
	v.SetDefault("mmr.min_matches_for_rd_drop", 10)
	v.SetDefault("teams.size", 5)
	v.SetDefault("teams.min_players", 10)
	v.SetDefault("teams.core_priority", true)

	// Configure viper
	v.SetConfigType("yaml")

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath(".")
	}

	// Enable environment variable substitution
	v.SetEnvPrefix("CS2BOT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Explicitly bind required environment variables
	_ = v.BindEnv("discord.token", "CS2BOT_DISCORD_TOKEN")
	_ = v.BindEnv("discord.guild_id", "CS2BOT_DISCORD_GUILD_ID")
	_ = v.BindEnv("discord.command_prefix", "CS2BOT_DISCORD_COMMAND_PREFIX")
	_ = v.BindEnv("database.type", "CS2BOT_DATABASE_TYPE")
	_ = v.BindEnv("database.connection", "CS2BOT_DATABASE_CONNECTION")
	_ = v.BindEnv("demo.directory", "CS2BOT_DEMO_DIRECTORY")
	_ = v.BindEnv("demo.mapping_file", "CS2BOT_DEMO_MAPPING_FILE")

	// Read config file
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
		// Config file not found; use defaults and env vars only
	}

	// Replace environment variables in string values
	replaceEnvVars(v)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate required fields
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// replaceEnvVars replaces ${VAR} or $VAR patterns with environment variable values
func replaceEnvVars(v *viper.Viper) {
	for _, key := range v.AllKeys() {
		val := v.GetString(key)
		if strings.Contains(val, "${") || strings.Contains(val, "$") {
			expanded := os.ExpandEnv(val)
			v.Set(key, expanded)
		}
	}
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	if c.Discord.Token == "" {
		return fmt.Errorf("discord token is required")
	}
	if c.Discord.GuildID == "" {
		return fmt.Errorf("discord guild_id is required")
	}
	if c.Database.Type != "sqlite" && c.Database.Type != "postgres" {
		return fmt.Errorf("database type must be 'sqlite' or 'postgres'")
	}
	return nil
}

// GetDSN returns the database connection string
func (c *DatabaseConfig) GetDSN() string {
	if c.Type == "sqlite" {
		return c.Connection
	}
	return c.Connection // PostgreSQL connection string format
}
