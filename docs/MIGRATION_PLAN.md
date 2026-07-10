# Legacy data migration rehearsal

Run this procedure against private backups, never the live database. Stop the legacy writer before taking the final cutover backup.

## 1. Back up every source

Use absolute paths. The canonical database receives an online SQLite snapshot; forensic DB/JSON inputs are copied byte-for-byte.

```text
go run ./cmd/backup create --source C:\data\players.db --output-dir D:\private\cs2-backup --artifact C:\data\utils\players.db --artifact C:\data\utils\demo.json
go run ./cmd/backup verify --manifest D:\private\cs2-backup\manifest-TIMESTAMP.json
```

Store at least one verified copy outside temporary storage and outside this public repository. Record its retention owner privately.

## 2. Produce a dry-run plan

Choose target/report paths that do not exist. Dry-run reads only the source and prints JSON; it must not create the target.

```text
go run ./cmd/migrate --source D:\private\cs2-backup\players-TIMESTAMP.db --target D:\staging\players.db --mode dry-run --aux-json D:\private\cs2-backup\artifact-02-demo.json
```

Confirm source SHA-256, `source_unmodified: true`, expected table counts, and the auxiliary/quarantine classifications.

## 3. Create the staging database

```text
go run ./cmd/migrate --source D:\private\cs2-backup\players-TIMESTAMP.db --target D:\staging\players.db --mode commit --report D:\staging\reconciliation.json --aux-json D:\private\cs2-backup\artifact-02-demo.json
go run ./cmd/db status --db D:\staging\players.db
go run ./cmd/db validate --db D:\staging\players.db
```

The commit command copies the canonical DB, applies the explicit migration transaction, checks integrity/FKs/counts, and hashes the unchanged source again. Any failure removes the incomplete target. Re-run with another new target path; no `--force` exists.

## 4. Classify outcomes

```text
go run ./cmd/reconcile outcomes export --db D:\staging\players.db --output D:\review\outcomes.json
go run ./cmd/reconcile outcomes status --db D:\staging\players.db
```

Match recovered demos/logs to the private source inventory. Fill evidence, reviewer, timestamp, stable teams/scores/winner, completion, and one allowed status. Do not promote legacy T/CT aggregates to verified outcomes. Import the reviewed file and re-run status:

```text
go run ./cmd/reconcile outcomes import --db D:\staging\players.db --input D:\review\outcomes.json
go run ./cmd/reconcile outcomes status --db D:\staging\players.db
```

`outcome_unknown`, `incomplete`, and `conflict` matches remain unrated. Importing the identical review again is a no-op. A later correction creates a linked append-only review.

## 5. Pre-cutover checks

- `cmd/db validate` reports success.
- Canonical player/match/stat counts equal the backup manifest.
- `legacy_mmr` equals the pre-migration MMR snapshot.
- No unknown/incomplete/conflict match has `rating_eligible=1`.
- Source and backup hashes still match their manifests.
- Bot config points to the absolute staging/cutover DB and has `allow_create: false`.
- Versioned rating replay remains disabled until issues #10/#11 are implemented and approved.

## Rollback

Stop the Go bot and point configuration back to the previously verified database copy. Do not run reverse SQL against valuable history. If the staging database is suspect, discard it and repeat from a verified immutable backup.
