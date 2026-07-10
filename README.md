# CS2 Discord Bot (Go)

The Go rewrite is the maintained implementation. The former Python bot is preserved on the `legacy-python` branch only as historical reference.

The repository currently provides Discord registration/balancing, safe SQLite backup and migration tools, transactional demo ingestion, and historical-outcome review. The existing `players.mmr` values are treated as legacy state. Demo parsing does **not** change ratings; versioned team MMR and replay are tracked separately in GitHub issues #10 and #11.

## Safety model

- Database, demo, mapping, backup, and migration paths resolve to absolute paths. Relative config values are resolved from the config file location, not the process working directory.
- Bot startup validates the schema and never runs `AutoMigrate`.
- Legacy migration reads the source through SQLite read-only mode, hashes it before and after, writes only to a new staging path, and removes an incomplete staging output on failure.
- Historical T/CT values are preserved but remain `outcome_unknown` and ineligible for rating until reviewed against evidence.
- Demo ingestion separates stable team identity from current T/CT side, stores raw rounds/kills, and commits the match in one transaction without updating MMR.

## Requirements

- Go 1.24.2 (the version declared in `go.mod`)
- SQLite database storage
- A Discord bot token and guild ID to run `cmd/bot`

Do not inherit `GOOS`/`GOARCH` cross-compilation values when running local tests. Check with `go env GOOS GOARCH`; on Windows, for example, use `$env:GOOS='windows'` and `$env:GOARCH='amd64'` for the current shell.

## Setup

```text
copy config.yaml.example config.yaml
go mod download
go run ./cmd/db up --db /absolute/path/to/players.db --allow-create
go run ./cmd/bot
```

Set `CS2BOT_DISCORD_TOKEN` and `CS2BOT_DISCORD_GUILD_ID`, or put their values in the private `config.yaml`. Keep `database.allow_create: false` for normal operation. Enable the demo worker only after its directory and mapping file are configured.

## Data commands

All paths shown below must be absolute.

```text
# Create and verify a private backup.
go run ./cmd/backup create --source /data/players.db --output-dir /private/backups --artifact /data/forensic.db --artifact /data/demo.json
go run ./cmd/backup verify --manifest /private/backups/manifest-TIMESTAMP.json

# Inspect and explicitly upgrade a restored/staging database.
go run ./cmd/db status --db /staging/players.db
go run ./cmd/db up --db /staging/players.db
go run ./cmd/db validate --db /staging/players.db

# Reconcile a canonical legacy DB. Dry-run creates no target/report file.
go run ./cmd/migrate --source /backup/legacy.db --target /staging/new.db --mode dry-run --aux-json /backup/demo.json
go run ./cmd/migrate --source /backup/legacy.db --target /staging/new.db --mode commit --report /staging/reconciliation.json --aux-json /backup/demo.json

# Export, review, import, and audit historical outcome classifications.
go run ./cmd/reconcile outcomes export --db /staging/new.db --output /review/outcomes.json
go run ./cmd/reconcile outcomes import --db /staging/new.db --input /review/outcomes.json
go run ./cmd/reconcile outcomes status --db /staging/new.db
```

Never infer a stable-team winner from legacy aggregate T/CT fields. A `verified` or `manually_verified` review requires consistent scores, completion, an evidence reference, reviewer, and timestamp. Corrections are append-only and idempotent.

## Architecture

```text
demo/legacy sources -> source hash + raw match facts -> outcome review
                    -> stable teams + participants -> rating eligibility gate
                    -> (future versioned rating replay) -> player rating -> balance
```

`legacy_mmr` and snapshotted legacy outcomes remain audit data. `rating_systems`, `rating_events`, and `player_ratings` are reserved for immutable, replayable rating versions; they are not populated by the parser.

## Validation

```text
gofmt -w cmd internal
go vet ./...
go test ./...
go test -race ./...
```

CI runs formatting, vet, race-enabled tests, and builds every command. Production databases, demos, mapping identities, tokens, and reconciliation outputs must never be committed.

See [docs/MIGRATION_PLAN.md](docs/MIGRATION_PLAN.md) for the operator rehearsal and [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) for development notes.
