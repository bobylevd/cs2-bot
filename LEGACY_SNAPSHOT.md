# Legacy Python snapshot

This branch preserves the complete local Python implementation that predates
the Go rewrite on `main`.

## Snapshot basis

- Base commit: `836e76e75cad7b56ca1189ece13425ee47f758bd`
- Original branch: local `main`
- Preservation branch: `legacy-python`
- Includes all tracked files inherited from the base commit plus the local
  source and configuration files that had not yet been committed.

## Included local additions

- `.mise.toml`
- `database/zalupa.js`
- `services/schemas.py`
- `utils/import_data.py`
- The current local modification to `bot/commands.py`

## Deliberately excluded from the public repository

The following local artifacts are not source code and are not committed to
this public branch:

- `players.db` — live SQLite database containing historical player data
- `utils/players.db` — older SQLite file with recoverable deleted pages
- `utils/demo.json` — historical match/player export
- `.venv/` and `.venv /` — generated virtual environments
- `.idea/` — local IDE state
- `__pycache__/` and modified `.pyc` files — generated Python bytecode

The historical databases and JSON export must be backed up separately in
private storage before any migration or cleanup work.
