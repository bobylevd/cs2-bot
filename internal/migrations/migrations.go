package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const CurrentVersion = 1

type Status struct {
	Current int
	Target  int
}

// Current returns zero for an unmigrated database.
func Current(ctx context.Context, db *sql.DB) (int, error) {
	var exists int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'table' AND name = 'schema_migrations'
	`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("inspect migration table: %w", err)
	}
	if exists == 0 {
		return 0, nil
	}

	var version sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read migration version: %w", err)
	}
	if !version.Valid {
		return 0, nil
	}
	return int(version.Int64), nil
}

func GetStatus(ctx context.Context, db *sql.DB) (Status, error) {
	current, err := Current(ctx, db)
	if err != nil {
		return Status{}, err
	}
	return Status{Current: current, Target: CurrentVersion}, nil
}

// RequireCurrent is intentionally read-only. Applications must never migrate
// automatically during startup.
func RequireCurrent(db *sql.DB) error {
	status, err := GetStatus(context.Background(), db)
	if err != nil {
		return err
	}
	if status.Current != status.Target {
		return fmt.Errorf("schema version is %d, required %d; run cmd/db up explicitly", status.Current, status.Target)
	}
	return Validate(context.Background(), db)
}

// Up applies each pending migration in its own transaction and records the
// version only after every statement and invariant succeeds.
func Up(ctx context.Context, db *sql.DB) error {
	current, err := Current(ctx, db)
	if err != nil {
		return err
	}
	if current > CurrentVersion {
		return fmt.Errorf("database schema version %d is newer than this binary (%d)", current, CurrentVersion)
	}
	if current == CurrentVersion {
		return Validate(ctx, db)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at DATETIME NOT NULL
		)
	`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}

	if current < 1 {
		if err := applyNormalizedFoundation(ctx, tx); err != nil {
			return fmt.Errorf("migration 1 normalized foundation: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
			1, "normalized_foundation", time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("record migration 1: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return Validate(ctx, db)
}

func Validate(ctx context.Context, db *sql.DB) error {
	requiredTables := []string{
		"schema_migrations", "players", "matches", "player_match_stats", "mmr_histories",
		"match_sources", "match_teams", "match_participants", "match_rounds", "match_kills", "outcome_reviews",
		"rating_systems", "player_ratings", "rating_events",
	}
	for _, table := range requiredTables {
		var exists int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			return fmt.Errorf("inspect required table %s: %w", table, err)
		}
		if exists != 1 {
			return fmt.Errorf("required schema table %q is missing", table)
		}
	}
	for _, trigger := range []string{"matches_require_verified_outcome", "rating_events_require_eligible_match"} {
		var exists int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name=?`, trigger).Scan(&exists); err != nil {
			return fmt.Errorf("inspect required trigger %s: %w", trigger, err)
		}
		if exists != 1 {
			return fmt.Errorf("required schema trigger %q is missing", trigger)
		}
	}
	for table, columns := range map[string][]string{
		"players":            {"legacy_mmr", "steam_id"},
		"matches":            {"legacy_winner", "rating_eligible", "timestamp_provenance"},
		"match_participants": {"steam_id", "stats_snapshot"},
	} {
		for _, column := range columns {
			var exists int
			if err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name=?`, table), column).Scan(&exists); err != nil {
				return fmt.Errorf("inspect required column %s.%s: %w", table, column, err)
			}
			if exists != 1 {
				return fmt.Errorf("required schema column %q.%q is missing", table, column)
			}
		}
	}
	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&integrity); err != nil {
		return fmt.Errorf("quick_check: %w", err)
	}
	if !strings.EqualFold(integrity, "ok") {
		return fmt.Errorf("quick_check failed: %s", integrity)
	}

	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("foreign_key_check reported at least one violation")
	}
	return rows.Err()
}

func applyNormalizedFoundation(ctx context.Context, tx *sql.Tx) error {
	baseTables := []string{
		`CREATE TABLE IF NOT EXISTS players (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			steam_id TEXT,
			username TEXT NOT NULL,
			mmr INTEGER NOT NULL DEFAULT 1000,
			legacy_mmr INTEGER,
			rating_dev REAL NOT NULL DEFAULT 350,
			volatility REAL NOT NULL DEFAULT 0.06,
			role TEXT NOT NULL DEFAULT '',
			discord_id TEXT,
			discord_name TEXT,
			core_member BOOLEAN NOT NULL DEFAULT FALSE,
			matches_count INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS matches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			date_time DATETIME NOT NULL,
			map_name TEXT NOT NULL,
			team1_name TEXT NOT NULL,
			team2_name TEXT NOT NULL,
			team1_score INTEGER NOT NULL,
			team2_score INTEGER NOT NULL,
			winner TEXT NOT NULL,
			demo_filename TEXT,
			completed BOOLEAN NOT NULL DEFAULT FALSE,
			rating_eligible BOOLEAN NOT NULL DEFAULT FALSE,
			data_quality TEXT NOT NULL DEFAULT 'unverified',
			verification_method TEXT NOT NULL DEFAULT '',
			corrected_at DATETIME,
			created_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS player_match_stats (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			match_id INTEGER NOT NULL REFERENCES matches(id),
			player_id INTEGER NOT NULL REFERENCES players(id),
			participant_id INTEGER,
			team TEXT NOT NULL,
			kills_total INTEGER NOT NULL DEFAULT 0,
			damage_total INTEGER NOT NULL DEFAULT 0,
			deaths_total INTEGER NOT NULL DEFAULT 0,
			assists_total INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS mmr_histories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			player_id INTEGER NOT NULL REFERENCES players(id),
			match_id INTEGER REFERENCES matches(id),
			old_mmr INTEGER NOT NULL,
			new_mmr INTEGER NOT NULL,
			rating_dev_old REAL,
			rating_dev_new REAL,
			change_reason TEXT NOT NULL,
			created_at DATETIME
		)`,
	}
	for _, statement := range baseTables {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}

	columns := map[string][]columnSpec{
		"players": {
			{"steam_id", "TEXT"}, {"legacy_mmr", "INTEGER"},
			{"rating_dev", "REAL NOT NULL DEFAULT 350"}, {"volatility", "REAL NOT NULL DEFAULT 0.06"},
			{"matches_count", "INTEGER NOT NULL DEFAULT 0"}, {"created_at", "DATETIME"}, {"updated_at", "DATETIME"},
		},
		"matches": {
			{"demo_filename", "TEXT"}, {"completed", "BOOLEAN NOT NULL DEFAULT FALSE"},
			{"legacy_team1_name", "TEXT"}, {"legacy_team2_name", "TEXT"},
			{"legacy_team1_score", "INTEGER"}, {"legacy_team2_score", "INTEGER"}, {"legacy_winner", "TEXT"},
			{"rating_eligible", "BOOLEAN NOT NULL DEFAULT FALSE"}, {"data_quality", "TEXT NOT NULL DEFAULT 'unverified'"},
			{"verification_method", "TEXT NOT NULL DEFAULT ''"}, {"timestamp_provenance", "TEXT NOT NULL DEFAULT ''"},
			{"corrected_at", "DATETIME"}, {"created_at", "DATETIME"},
		},
		"player_match_stats": {
			{"participant_id", "INTEGER"}, {"alive_time_total", "INTEGER NOT NULL DEFAULT 0"},
			{"headshot_kills_total", "INTEGER NOT NULL DEFAULT 0"}, {"utility_damage_total", "INTEGER NOT NULL DEFAULT 0"},
			{"enemies_flashed_total", "INTEGER NOT NULL DEFAULT 0"}, {"ace_rounds_total", "INTEGER NOT NULL DEFAULT 0"},
			{"four_k_rounds_total", "INTEGER NOT NULL DEFAULT 0"}, {"three_k_rounds_total", "INTEGER NOT NULL DEFAULT 0"},
			{"score", "INTEGER NOT NULL DEFAULT 0"}, {"mvps", "INTEGER NOT NULL DEFAULT 0"},
			{"rounds_won", "INTEGER NOT NULL DEFAULT 0"}, {"rounds_lost", "INTEGER NOT NULL DEFAULT 0"},
			{"entry_kills", "INTEGER NOT NULL DEFAULT 0"}, {"entry_deaths", "INTEGER NOT NULL DEFAULT 0"},
			{"trade_kills", "INTEGER NOT NULL DEFAULT 0"}, {"trade_deaths", "INTEGER NOT NULL DEFAULT 0"},
			{"clutch_kills", "INTEGER NOT NULL DEFAULT 0"}, {"clutch_wins", "INTEGER NOT NULL DEFAULT 0"},
			{"clutch_attempts", "INTEGER NOT NULL DEFAULT 0"}, {"flash_assists", "INTEGER NOT NULL DEFAULT 0"},
			{"smokes_thrown", "INTEGER NOT NULL DEFAULT 0"}, {"flashbangs_thrown", "INTEGER NOT NULL DEFAULT 0"},
			{"he_grenades_thrown", "INTEGER NOT NULL DEFAULT 0"}, {"molotovs_thrown", "INTEGER NOT NULL DEFAULT 0"},
			{"decoys_thrown", "INTEGER NOT NULL DEFAULT 0"}, {"bomb_plants", "INTEGER NOT NULL DEFAULT 0"},
			{"bomb_defuses", "INTEGER NOT NULL DEFAULT 0"}, {"hostage_rescues", "INTEGER NOT NULL DEFAULT 0"},
			{"rounds_survived", "INTEGER NOT NULL DEFAULT 0"}, {"rounds_played", "INTEGER NOT NULL DEFAULT 0"},
			{"mmr_change", "INTEGER NOT NULL DEFAULT 0"}, {"performance_rating", "REAL NOT NULL DEFAULT 0"},
			{"hltv2_rating", "REAL NOT NULL DEFAULT 0"}, {"impact_score", "REAL NOT NULL DEFAULT 0"},
			{"win_contribution", "REAL NOT NULL DEFAULT 0"}, {"created_at", "DATETIME"},
		},
	}
	for table, specs := range columns {
		for _, spec := range specs {
			if err := addColumnIfMissing(ctx, tx, table, spec); err != nil {
				return err
			}
		}
	}

	if has, err := hasColumn(ctx, tx, "players", "steamid"); err != nil {
		return err
	} else if has {
		if _, err := tx.ExecContext(ctx, `UPDATE players SET steam_id = NULLIF(steamid, '') WHERE steam_id IS NULL OR steam_id = ''`); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET legacy_mmr = mmr WHERE legacy_mmr IS NULL`); err != nil {
		return err
	}
	if has, err := hasColumn(ctx, tx, "matches", "team_results"); err != nil {
		return err
	} else if has {
		if _, err := tx.ExecContext(ctx, `UPDATE matches SET demo_filename = team_results WHERE demo_filename IS NULL OR demo_filename = ''`); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE matches SET
		legacy_team1_name = COALESCE(legacy_team1_name, team1_name),
		legacy_team2_name = COALESCE(legacy_team2_name, team2_name),
		legacy_team1_score = COALESCE(legacy_team1_score, team1_score),
		legacy_team2_score = COALESCE(legacy_team2_score, team2_score),
		legacy_winner = COALESCE(legacy_winner, winner)`); err != nil {
		return err
	}

	normalizedTables := []string{
		`CREATE TABLE IF NOT EXISTS match_sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER REFERENCES matches(id),
			source_name TEXT NOT NULL, source_path_label TEXT NOT NULL, sha256 TEXT NOT NULL UNIQUE,
			size_bytes INTEGER NOT NULL CHECK(size_bytes >= 0), parser_version TEXT NOT NULL, imported_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS match_teams (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER NOT NULL REFERENCES matches(id),
			slot INTEGER NOT NULL CHECK(slot IN (1,2)), name TEXT NOT NULL, score INTEGER,
			result TEXT NOT NULL DEFAULT 'unknown', starting_side TEXT NOT NULL DEFAULT 'unknown', final_side TEXT NOT NULL DEFAULT 'unknown',
			UNIQUE(match_id, slot)
		)`,
		`CREATE TABLE IF NOT EXISTS match_participants (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER NOT NULL REFERENCES matches(id),
			match_team_id INTEGER NOT NULL REFERENCES match_teams(id), player_id INTEGER REFERENCES players(id),
			steam_id TEXT NOT NULL, display_name TEXT NOT NULL DEFAULT '',
			rounds_present INTEGER NOT NULL DEFAULT 0 CHECK(rounds_present >= 0),
			participation_fraction REAL NOT NULL DEFAULT 0 CHECK(participation_fraction >= 0 AND participation_fraction <= 1),
			joined_late BOOLEAN NOT NULL DEFAULT FALSE, left_early BOOLEAN NOT NULL DEFAULT FALSE,
			data_quality TEXT NOT NULL DEFAULT 'unverified', source_reference TEXT NOT NULL DEFAULT '', stats_snapshot TEXT NOT NULL DEFAULT '{}',
			UNIQUE(match_id, player_id)
		)`,
		`CREATE TABLE IF NOT EXISTS match_rounds (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER NOT NULL REFERENCES matches(id),
			number INTEGER NOT NULL CHECK(number > 0), winner_slot INTEGER CHECK(winner_slot IN (1,2)),
			winner_side TEXT NOT NULL DEFAULT 'unknown', end_reason TEXT NOT NULL DEFAULT '', UNIQUE(match_id, number)
		)`,
		`CREATE TABLE IF NOT EXISTS match_kills (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER NOT NULL REFERENCES matches(id),
			round_number INTEGER NOT NULL CHECK(round_number > 0), time_milliseconds INTEGER NOT NULL CHECK(time_milliseconds >= 0),
			killer_steam_id TEXT NOT NULL DEFAULT '', victim_steam_id TEXT NOT NULL DEFAULT '',
			assister_steam_id TEXT NOT NULL DEFAULT '', headshot BOOLEAN NOT NULL DEFAULT FALSE
		)`,
		`CREATE TABLE IF NOT EXISTS outcome_reviews (
			id INTEGER PRIMARY KEY AUTOINCREMENT, match_id INTEGER NOT NULL REFERENCES matches(id),
			previous_review_id INTEGER REFERENCES outcome_reviews(id), input_sha256 TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL, team1_name TEXT NOT NULL, team2_name TEXT NOT NULL,
			team1_score INTEGER NOT NULL CHECK(team1_score >= 0), team2_score INTEGER NOT NULL CHECK(team2_score >= 0),
			winner TEXT NOT NULL, completed BOOLEAN NOT NULL, evidence_reference TEXT NOT NULL,
			reviewer TEXT NOT NULL, reviewed_at DATETIME NOT NULL, created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS rating_systems (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, version TEXT NOT NULL,
			parameters TEXT NOT NULL, build_commit TEXT NOT NULL, created_at DATETIME NOT NULL,
			UNIQUE(name, version)
		)`,
		`CREATE TABLE IF NOT EXISTS player_ratings (
			id INTEGER PRIMARY KEY AUTOINCREMENT, player_id INTEGER NOT NULL REFERENCES players(id),
			rating_system_id INTEGER NOT NULL REFERENCES rating_systems(id), mean REAL NOT NULL,
			uncertainty REAL NOT NULL CHECK(uncertainty >= 0), display_rating INTEGER NOT NULL,
			games_played INTEGER NOT NULL DEFAULT 0 CHECK(games_played >= 0), last_event_id INTEGER, updated_at DATETIME NOT NULL,
			UNIQUE(player_id, rating_system_id)
		)`,
		`CREATE TABLE IF NOT EXISTS rating_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT, rating_system_id INTEGER NOT NULL REFERENCES rating_systems(id),
			match_id INTEGER NOT NULL REFERENCES matches(id), player_id INTEGER NOT NULL REFERENCES players(id),
			participant_id INTEGER NOT NULL REFERENCES match_participants(id), mean_before REAL NOT NULL, mean_after REAL NOT NULL,
			uncertainty_before REAL NOT NULL, uncertainty_after REAL NOT NULL, display_before INTEGER NOT NULL, display_after INTEGER NOT NULL,
			predicted_win REAL NOT NULL CHECK(predicted_win >= 0 AND predicted_win <= 1), input_snapshot TEXT NOT NULL, created_at DATETIME NOT NULL,
			UNIQUE(rating_system_id, match_id, player_id)
		)`,
	}
	for _, statement := range normalizedTables {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}

	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_players_steam_id_nonempty ON players(steam_id) WHERE steam_id IS NOT NULL AND steam_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_stats_match_id ON player_match_stats(match_id)`,
		`CREATE INDEX IF NOT EXISTS idx_stats_player_id ON player_match_stats(player_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_matches_demo_filename_nonempty ON matches(demo_filename) WHERE demo_filename IS NOT NULL AND demo_filename <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_match_sources_match_id ON match_sources(match_id)`,
		`CREATE INDEX IF NOT EXISTS idx_participants_team_id ON match_participants(match_team_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_participants_match_steam ON match_participants(match_id, steam_id) WHERE steam_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_match_kills_match_round ON match_kills(match_id, round_number)`,
		`CREATE INDEX IF NOT EXISTS idx_outcome_reviews_match_id ON outcome_reviews(match_id, id)`,
		`CREATE INDEX IF NOT EXISTS idx_rating_events_match_id ON rating_events(match_id)`,
	}
	for _, statement := range indexes {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	triggers := []string{
		`CREATE TRIGGER IF NOT EXISTS matches_require_verified_outcome
		BEFORE UPDATE OF rating_eligible ON matches
		WHEN NEW.rating_eligible = 1 AND NOT EXISTS (
			SELECT 1 FROM outcome_reviews r WHERE r.match_id = NEW.id
			AND r.id = (SELECT MAX(r2.id) FROM outcome_reviews r2 WHERE r2.match_id = NEW.id)
			AND r.status IN ('verified', 'manually_verified') AND r.completed = 1
		)
		BEGIN SELECT RAISE(ABORT, 'rating eligibility requires a verified latest outcome review'); END`,
		`CREATE TRIGGER IF NOT EXISTS rating_events_require_eligible_match
		BEFORE INSERT ON rating_events
		WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND m.completed = 1 AND m.rating_eligible = 1)
		BEGIN SELECT RAISE(ABORT, 'rating event requires an eligible completed match'); END`,
	}
	for _, statement := range triggers {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

type columnSpec struct {
	name       string
	definition string
}

func addColumnIfMissing(ctx context.Context, tx *sql.Tx, table string, spec columnSpec) error {
	has, err := hasColumn(ctx, tx, table, spec.name)
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE "%s" ADD COLUMN "%s" %s`, table, spec.name, spec.definition))
	if err != nil {
		return fmt.Errorf("add %s.%s: %w", table, spec.name, err)
	}
	return nil
}

func hasColumn(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info("%s")`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, dataType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}
