# CS2 Discord Bot

A Discord bot for managing CS2 (Counter-Strike 2) player registration, MMR tracking, team balancing, and demo file parsing. Built with Go, featuring a modern TrueSkill-inspired rating system.

## Features

- **Player Registration**: Link SteamID64 to Discord account via modal
- **MMR Tracking**: Glicko-2 based rating system with performance adjustments
- **Team Balancing**: Constraint-based 5v5 team balancing with role distribution
- **Demo Parsing**: Parse CS2 demo files and calculate player statistics
- **Discord Commands**: Slash and prefix commands for all features

## Commands

| Command | Type | Description |
|---------|------|-------------|
| `!mmr <username>` | Prefix | Show player's MMR and role |
| `!stats [@user]` | Prefix | Show detailed stats (K/D, matches played) |
| `/register` | Slash | Modal popup for SteamID64 registration |
| `/balance` | Slash | Balance teams from voice channel |
| `/start` | Slash | Move players to team voice channels |

## Project Structure

```
cs2-bot-go/
├── cmd/bot/           # Entry point
├── internal/
│   ├── bot/          # Discord bot handlers
│   ├── config/       # Configuration management
│   ├── database/     # Database models and queries
│   ├── demo/         # Demo file parsing
│   ├── mmr/          # MMR calculation (Glicko-2)
│   └── teams/        # Team balancing algorithm
├── migrations/       # Database migrations
├── config.yaml      # Configuration file
├── mapping.json     # SteamID to Discord mapping
└── go.mod           # Go module definition
```

## Setup

1. **Clone and install dependencies:**
   ```bash
   git clone <repo>
   cd cs2-bot-go
   go mod tidy
   ```

2. **Configure the bot:**
   Edit `config.yaml` with your Discord bot token and guild ID.

3. **Set environment variables:**
   ```bash
   export DISCORD_BOT_TOKEN="your-bot-token"
   ```

4. **Run the bot:**
   ```bash
   go run cmd/bot/main.go
   ```

## Configuration

### config.yaml

```yaml
discord:
  token: "${DISCORD_BOT_TOKEN}"
  guild_id: "your-guild-id"
  command_prefix: "!"

database:
  type: "sqlite"
  connection: "./players.db"

demo:
  directory: "./demos"
  mapping_file: "./mapping.json"

mmr:
  base_rating: 1000
  default_rd: 350
  min_rd: 30
  volatility: 0.06

teams:
  size: 5
  min_players: 10
  core_priority: true
```

### mapping.json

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

## MMR System

The bot uses a hybrid rating system:

1. **Glicko-2 Base**: TrueSkill-inspired rating with uncertainty (RD)
2. **Performance Multiplier**: HLTV 2.0 rating adjusts MMR change (0.5x - 1.5x)
3. **Anti-Smurf**: Higher RD for new players, rapid change detection
4. **RD Decay**: Inactivity increases uncertainty over time

## Testing

Run tests:
```bash
go test ./...
```

## Development

For technical implementation details, architecture decisions, and contribution guidelines, see [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## License

MIT
