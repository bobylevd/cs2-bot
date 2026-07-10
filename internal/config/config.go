package config

import (
	"fmt"
	"os"
	"path/filepath"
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
	Type          string `mapstructure:"type"`
	Connection    string `mapstructure:"connection"`
	AllowCreate   bool   `mapstructure:"allow_create"`
	BusyTimeoutMS int    `mapstructure:"busy_timeout_ms"`
}

// DemoConfig holds demo file configuration
type DemoConfig struct {
	Enabled     bool   `mapstructure:"enabled"`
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
	v.SetDefault("database.type", "sqlite")
	v.SetDefault("database.allow_create", false)
	v.SetDefault("database.busy_timeout_ms", 5000)
	v.SetDefault("demo.enabled", false)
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
	_ = v.BindEnv("database.allow_create", "CS2BOT_DATABASE_ALLOW_CREATE")
	_ = v.BindEnv("database.busy_timeout_ms", "CS2BOT_DATABASE_BUSY_TIMEOUT_MS")
	_ = v.BindEnv("demo.directory", "CS2BOT_DEMO_DIRECTORY")
	_ = v.BindEnv("demo.mapping_file", "CS2BOT_DEMO_MAPPING_FILE")
	_ = v.BindEnv("demo.enabled", "CS2BOT_DEMO_ENABLED")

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

	baseDir, err := configBaseDir(v.ConfigFileUsed())
	if err != nil {
		return nil, fmt.Errorf("failed to resolve configuration directory: %w", err)
	}
	if err := cfg.resolvePaths(baseDir); err != nil {
		return nil, fmt.Errorf("failed to resolve configured paths: %w", err)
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
	if c.Database.Type != "sqlite" {
		return fmt.Errorf("database type must be 'sqlite' (PostgreSQL is not implemented)")
	}
	if c.Database.Connection == "" {
		return fmt.Errorf("database connection is required")
	}
	if !filepath.IsAbs(c.Database.Connection) {
		return fmt.Errorf("database connection must resolve to an absolute path")
	}
	if c.Database.BusyTimeoutMS < 0 {
		return fmt.Errorf("database busy_timeout_ms cannot be negative")
	}
	if c.Demo.Enabled {
		if c.Demo.Directory == "" || !filepath.IsAbs(c.Demo.Directory) {
			return fmt.Errorf("enabled demo directory must resolve to an absolute path")
		}
		if c.Demo.MappingFile == "" || !filepath.IsAbs(c.Demo.MappingFile) {
			return fmt.Errorf("enabled demo mapping_file must resolve to an absolute path")
		}
	}
	return nil
}

// GetDSN returns the database connection string
func (c *DatabaseConfig) GetDSN() string {
	path := filepath.ToSlash(c.Connection)
	return fmt.Sprintf(
		"file:%s?_pragma=foreign_keys%%281%%29&_pragma=busy_timeout%%28%d%%29",
		path,
		c.BusyTimeoutMS,
	)
}

func configBaseDir(configFile string) (string, error) {
	if configFile == "" {
		return os.Getwd()
	}
	abs, err := filepath.Abs(configFile)
	if err != nil {
		return "", err
	}
	return filepath.Dir(abs), nil
}

func (c *Config) resolvePaths(baseDir string) error {
	var err error
	if c.Database.Connection != "" {
		c.Database.Connection, err = resolvePath(baseDir, c.Database.Connection)
		if err != nil {
			return err
		}
	}
	if c.Demo.Directory != "" {
		c.Demo.Directory, err = resolvePath(baseDir, c.Demo.Directory)
		if err != nil {
			return err
		}
	}
	if c.Demo.MappingFile != "" {
		c.Demo.MappingFile, err = resolvePath(baseDir, c.Demo.MappingFile)
		if err != nil {
			return err
		}
	}
	return nil
}

func resolvePath(baseDir, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(baseDir, value)
	}
	abs, err := filepath.Abs(filepath.Clean(value))
	if err != nil {
		return "", err
	}
	return abs, nil
}
