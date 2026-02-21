# Database Migration Plan: Old Python Bot → New Go Bot

## Overview

Migrating from the old Python/SQLAlchemy bot to the new Go/GORM bot requires careful handling of schema differences.

## Schema Comparison

### Old Schema (Python/SQLAlchemy)

**Player Table:**
- id (Integer, PK)
- steamid (String, unique)
- username (String)
- mmr (Integer, default=1000)
- role (String)
- discord_id (String, unique)
- discord_name (String)
- core_member (Boolean, default=False)

**Match Table:**
- id (Integer, PK)
- date_time (DateTime)
- map_name (String)
- team1_name (String)
- team2_name (String)
- team1_score (Integer)
- team2_score (Integer)
- winner (String)
- team_results (String, unique - contains demo filename)

**PlayerMatchStats Table:**
- id (Integer, PK)
- match_id (Integer, FK)
- player_id (Integer, FK)
- team (String)
- kills_total (Integer)
- damage_total (Integer)
- deaths_total (Integer)
- assists_total (Integer)
- alive_time_total (Integer)
- headshot_kills_total (Integer)
- utility_damage_total (Integer)
- enemies_flashed_total (Integer)
- ace_rounds_total (Integer)
- four_k_rounds_total (Integer)
- three_k_rounds_total (Integer)
- score (Integer)
- mvps (Integer)
- rounds_won (Integer)
- rounds_lost (Integer)

### New Schema (Go/GORM)

**Player Table:**
- id (uint, PK)
- steam_id (String, unique)
- username (String)
- mmr (Integer, default=1000)
- rating_dev (Float, default=350) - NEW
- volatility (Float, default=0.06) - NEW
- role (String)
- discord_id (String, unique)
- discord_name (String)
- core_member (Boolean, default=False)
- matches_count (Integer, default=0) - NEW

**Match Table:**
- id (uint, PK)
- date_time (Time)
- map_name (String)
- team1_name (String)
- team2_name (String)
- team1_score (Integer)
- team2_score (Integer)
- winner (String)
- demo_filename (String, unique) - RENAMED from team_results

**PlayerMatchStat Table:**
- All old fields PLUS:
- EntryKills, EntryDeaths - NEW
- TradeKills, TradeDeaths - NEW
- ClutchKills, ClutchWins, ClutchAttempts - NEW
- FlashAssists - NEW
- SmokesThrown, FlashbangsThrown, HEGrenadesThrown, MolotovsThrown, DecoysThrown - NEW
- BombPlants, BombDefuses, HostageRescues - NEW
- RoundsSurvived, RoundsPlayed - NEW
- MMRChange - NEW
- PerformanceRating, HLTV2Rating, ImpactScore, WinContribution - NEW

**MMRHistory Table:** - NEW
- Tracks all MMR changes over time

## Migration Steps

### Step 1: Prepare
1. Stop both bots (old and new)
2. Backup old database: `cp players.db players.db.backup`
3. Ensure new bot database doesn't exist or is empty

### Step 2: Schema Mapping

| Old Field | New Field | Notes |
|-----------|-----------|-------|
| player.id | player.id | Direct mapping |
| player.steamid | player.steam_id | Direct mapping |
| player.username | player.username | Direct mapping |
| player.mmr | player.mmr | Direct mapping |
| player.role | player.role | Direct mapping |
| player.discord_id | player.discord_id | Direct mapping |
| player.discord_name | player.discord_name | Direct mapping |
| player.core_member | player.core_member | Direct mapping |
| N/A | player.rating_dev | Set to 350 (default) |
| N/A | player.volatility | Set to 0.06 (default) |
| N/A | player.matches_count | Calculate from stats |
| match.id | match.id | Direct mapping |
| match.date_time | match.date_time | Direct mapping |
| match.map_name | match.map_name | Direct mapping |
| match.team1_name | match.team1_name | Direct mapping |
| match.team2_name | match.team2_name | Direct mapping |
| match.team1_score | match.team1_score | Direct mapping |
| match.team2_score | match.team2_score | Direct mapping |
| match.winner | match.winner | Direct mapping |
| match.team_results | match.demo_filename | Direct mapping |
| stats.* | stats.* | Direct mapping for existing fields |
| N/A | stats.new_fields | Set to 0/default |

### Step 3: Data Migration Order

1. **Players** first (no dependencies)
2. **Matches** second (no dependencies)
3. **PlayerMatchStats** third (depends on Players and Matches)
4. **MMRHistory** - Optional, can be generated from match history

### Step 4: Handle Missing Data

**New Fields with Defaults:**
- `rating_dev`: 350
- `volatility`: 0.06
- `matches_count`: Count of PlayerMatchStats per player
- All new stat fields: 0
- All calculated fields: Calculate or set 0

### Step 5: Validation

1. Count records in old DB vs new DB
2. Verify a few sample players have correct MMR
3. Check match counts are correct
4. Test bot commands work with migrated data

## Migration Tool

A Go-based migration tool is provided at `cmd/migrate/main.go` that:
1. Connects to both databases
2. Migrates data in correct order
3. Handles schema differences
4. Provides progress reporting
5. Can be run idempotently (safely re-run)

## Post-Migration

1. Update `mapping.json` with core members and roles from old system
2. Restart new bot
3. Verify `/mappings` shows all players
4. Test `/balance` with actual players
5. Run demo parser to verify MMR calculations work

## Troubleshooting

**Issue: Missing players after migration**
- Check for duplicate Discord IDs or Steam IDs
- Verify foreign key constraints

**Issue: MMR doesn't match**
- Old system may have recalculated MMR differently
- New system uses enhanced algorithm

**Issue: Can't use admin commands**
- Verify you have Administrator role in Discord
- Check bot logs for permission errors
