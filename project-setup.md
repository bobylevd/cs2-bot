# Comprehensive Prompt: CS2 Discord Bot Recreation in Golang

## Executive Summary

Recreate a **CS2 (Counter-Strike 2) Discord bot** in **Golang** that manages player registration, MMR tracking, team balancing, and CS2 demo file parsing. The original Python implementation uses a custom HLTV 2.0-based MMR algorithm. **Your task is to modernize this with a superior rating system** while maintaining all existing functionality.

---

## 1. Core Functionality Requirements

### 1.1 Player Management

- **Registration**: Players link their SteamID64 to Discord account via modal
- **Player Data**: Store SteamID, Discord ID, username, MMR (default 1000), role (e.g., "sniper"), core_member flag
- **Profile Lookup**: Query player stats, MMR, K/D ratio, match history

### 1.2 Team Balancing System

- **Voice Channel Integration**: Read players from Discord voice channel
- **Constraint-Based Balancing**:
  - Minimum 10 players (5v5)
  - Prioritize "core" members when >10 players present
  - Distribute "sniper" role evenly between teams (1 per team minimum when 2+ snipers)
  - Minimize MMR difference between teams
- **Team Assignment Storage**: Keep assignments in memory for `/start` command
- **Voice Channel Management**: Move players to team-1/team-2 channels

### 1.3 MMR Calculation (CRITICAL - MODERNIZE THIS)

**Current Python Implementation (Reference Only)**:

```python
# HLTV 2.0 Rating Formula
KPR = kills_total / total_rounds
DPR = deaths_total / total_rounds  
APR = assists_total / total_rounds
ADR = damage_total / total_rounds
KAST = ((kills + assists + rounds_survived) / total_rounds) * 100
Impact = 2.13 * KPR + 0.42 * APR - 0.41
Rating = (0.0073 * KAST + 0.3591 * KPR - 0.5329 * DPR + 0.2372 * Impact + 0.0032 * ADR + 0.1587)
mmr_change = (Rating - 1.0) * 20  # Base change
# +/- 5 for win/loss
# Clamp between -50 and +50
```

**Required Golang Implementation - Improved Algorithm**:

Replace the simple custom formula with a **hybrid TrueSkill-inspired system** with performance adjustments:

1. **Base Rating System**: Implement TrueSkill or Glicko-2 for team games
   - Use established Go libraries like `github.com/mafredri/glicko` or custom implementation
   - Support rating deviation (uncertainty) for new players
   - Handle 5v5 team matches (not just 1v1)

2. **Performance-Based Adjustments**:
   - Weight the MMR change by individual performance relative to team
   - Use HLTV 2.0 rating as a performance multiplier (0.5x to 1.5x)
   - Track additional metrics: MVP count, clutch rounds, entry kills, utility damage

3. **Improved Formulas**:
   - Rating deviation decreases with more matches played
   - New players get higher uncertainty (faster rank finding)
   - Implement volatility tracking for consistent vs. inconsistent players

4. **Anti-Smurf Measures**:
   - Rapid MMR gain/loss detection for new accounts
   - Confidence-based adjustment caps

### 1.4 CS2 Demo Parsing

- Parse `.dem` files using `demoinfocs-golang` library
- Extract per-player stats at match end:
  - kills_total, deaths_total, assists_total
  - damage_total, headshot_kills_total
  - utility_damage_total, enemies_flashed_total
  - ace_rounds_total, 4k_rounds_total, 3k_rounds_total
  - score, mvps, alive_time_total
- Map SteamIDs to Discord users via JSON mapping file
- Prevent duplicate processing (track by filename)
- Extract date from filename pattern: `YYYY-MM-DD_HH-MM-SS`

---

## 2. Discord Bot Commands

| Command | Type | Description |
|---------|------|-------------|
| `!mmr <username>` | Prefix | Show player's MMR and role |
| `!stats [@user]` | Prefix | Show detailed stats (K/D, matches played) |
| `/register` | Slash | Modal popup for SteamID64 registration |
| `/balance` | Slash | Balance teams from voice channel |
| `/start` | Slash | Move players to team voice channels |

---

## 3. Database Schema (SQLite/PostgreSQL)

```sql
-- players
id INTEGER PRIMARY KEY
steamid VARCHAR UNIQUE
username VARCHAR
mmr INTEGER DEFAULT 1000
rating_deviation FLOAT DEFAULT 350  -- TrueSkill/Glicko uncertainty
volatility FLOAT DEFAULT 0.06       -- Glicko volatility
role VARCHAR
discord_id VARCHAR UNIQUE
discord_name VARCHAR
core_member BOOLEAN DEFAULT FALSE
created_at TIMESTAMP
updated_at TIMESTAMP

-- matches
id INTEGER PRIMARY KEY
date_time TIMESTAMP
map_name VARCHAR
team1_name VARCHAR
team2_name VARCHAR
team1_score INTEGER
team2_score INTEGER
winner VARCHAR  -- 'TERRORIST', 'COUNTER_TERRORIST', 'DRAW'
demo_filename VARCHAR UNIQUE
created_at TIMESTAMP

-- player_match_stats
id INTEGER PRIMARY KEY
match_id INTEGER FOREIGN KEY
player_id INTEGER FOREIGN KEY
team VARCHAR  -- 'TERRORIST' or 'COUNTER_TERRORIST'
kills_total INTEGER
deaths_total INTEGER
assists_total INTEGER
damage_total INTEGER
alive_time_total INTEGER
headshot_kills_total INTEGER
utility_damage_total INTEGER
enemies_flashed_total INTEGER
ace_rounds_total INTEGER
four_k_rounds_total INTEGER
three_k_rounds_total INTEGER
score INTEGER
mvps INTEGER
rounds_won INTEGER
rounds_lost INTEGER
mmr_change INTEGER  -- Actual change applied
performance_rating FLOAT  -- HLTV 2.0 rating for this match
created_at TIMESTAMP

-- mmr_history (new - for tracking progression)
id INTEGER PRIMARY KEY
player_id INTEGER FOREIGN KEY
match_id INTEGER FOREIGN KEY
old_mmr INTEGER
new_mmr INTEGER
rating_deviation_old FLOAT
rating_deviation_new FLOAT
change_reason VARCHAR
created_at TIMESTAMP
```

---

## 4. Configuration Structure

**config.yaml**:

```yaml
discord:
  token: "${DISCORD_BOT_TOKEN}"
  guild_id: "1274066274619490345"
  command_prefix: "!"

database:
  type: "sqlite"  # or "postgres"
  connection: "./players.db"

demo:
  directory: "/path/to/demos"
  mapping_file: "./mapping.json"

mmr:
  base_rating: 1000
  default_rd: 350           # Default rating deviation
  min_rd: 30                # Minimum uncertainty
  volatility: 0.06          # Glicko volatility
  performance_weight: 0.3   # How much performance affects rating (0-1)
  min_matches_for_rd_drop: 10

teams:
  size: 5
  min_players: 10
  core_priority: true
  role_constraints:
    sniper:
      min_per_team: 0
      max_per_team: 2
      balance: true  # Ensure even distribution
```

**mapping.json**:

```json
{
  "accounts": {
    "76561198024955648": "149587719725514752"
  },
  "roles": {
    "76561198004563123": "sniper"
  },
  "core": [
    "76561198024955648"
  ]
}
```

---

## 5. Project Structure (Go)

```
cs2-bot-go/
├── cmd/
│   └── bot/
│       └── main.go              # Entry point
├── internal/
│   ├── bot/
│   │   ├── bot.go               # Discord session & handlers
│   │   ├── commands.go          # Command definitions
│   │   └── modals.go            # Registration modal
│   ├── config/
│   │   └── config.go            # Viper-based config
│   ├── database/
│   │   ├── db.go                # Connection & migrations
│   │   ├── models.go            # GORM models
│   │   └── queries.go           # Repository pattern
│   ├── mmr/
│   │   ├── calculator.go        # MMR calculation interface
│   │   ├── glicko.go            # Glicko-2 implementation
│   │   └── performance.go       # HLTV 2.0 rating
│   ├── demo/
│   │   ├── parser.go            # Demo file parsing
│   │   └── mapper.go            # SteamID->Discord mapping
│   └── teams/
│       ├── balancer.go          # Team balancing algorithm
│       └── constraints.go       # Role/conflict checks
├── pkg/
│   └── utils/
│       └── helpers.go
├── migrations/
├── config.yaml
├── mapping.json
├── go.mod
└── README.md
```

---

## 6. Key Dependencies

```go
// go.mod
require (
    // Discord
    github.com/bwmarrin/discordgo v0.27.1
    
    // Database
    gorm.io/gorm v1.25.5
    gorm.io/driver/sqlite v1.5.4
    // or gorm.io/driver/postgres v1.5.4
    
    // Config
    github.com/spf13/viper v1.18.2
    
    // Demo parsing
    github.com/markus-wa/demoinfocs-golang/v4 v4.0.0
    
    // MMR (if using existing library)
    github.com/mafredri/glicko v1.0.0
    
    // Logging
    github.com/sirupsen/logrus v1.9.3
    
    // Testing
    github.com/stretchr/testify v1.8.4
)
```

---

## 7. Implementation Priorities

1. **High Priority**:
   - Database models and migrations
   - Discord bot skeleton with slash commands
   - Player registration flow
   - Basic MMR calculation (Glicko-2)

2. **Medium Priority**:
   - Team balancing algorithm
   - Demo file parsing integration
   - Performance-based MMR adjustments

3. **Low Priority**:
   - Advanced constraints (conflict resolution)
   - MMR history tracking
   - Statistics dashboard
   - Admin commands

---

## 8. Specific Algorithm Requirements

### 8.1 Glicko-2 Implementation (Team Variant)

Since Glicko-2 is designed for 1v1, adapt it for 5v5:

- Calculate team average rating and RD
- Treat match as team A vs team B
- Distribute rating changes weighted by individual performance
- Adjust RD based on matches played

### 8.2 Performance Weighting Formula

```go
// Calculate HLTV 2.0 rating (0.0 - 2.0+)
hltvRating := calculateHLTV2(stats)

// Normalize to performance factor (0.5 - 1.5)
// Rating 1.0 = neutral (factor 1.0)
// Rating 0.5 = poor (factor 0.5)  
// Rating 1.5 = excellent (factor 1.5)
performanceFactor := 0.5 + (hltvRating * 0.5)

// Apply to base MMR change
finalChange := int(float64(baseChange) * performanceFactor)
```

### 8.3 RD (Rating Deviation) Decay

```go
// Decay RD over time to handle returning players
func decayRD(lastMatchTime time.Time, currentRD float64) float64 {
    daysSince := time.Since(lastMatchTime).Hours() / 24
    if daysSince > 30 {
        // Increase uncertainty for inactive players
        newRD := currentRD + (daysSince - 30) * 0.5
        return math.Min(newRD, 350) // Cap at initial RD
    }
    return currentRD
}
```

---

## 9. Testing Requirements

- Unit tests for MMR calculation with known inputs/outputs
- Integration tests for database operations
- Mock Discord API tests for commands
- Demo parsing tests with sample .dem files

---

## 10. Deployment Notes

- Support both SQLite (development) and PostgreSQL (production)
- Environment variable configuration for secrets
- Docker support optional
- Graceful shutdown handling

---

## Summary

This prompt provides a complete specification for recreating the CS2 bot in Golang with a significantly improved, modern MMR system. The key improvement is replacing the custom HLTV-based formula with a proper Glicko-2/TrueSkill foundation while retaining performance-based adjustments for CS2-specific gameplay.
