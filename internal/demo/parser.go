package demo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	dem "github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"
	"gorm.io/gorm"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
)

const parserVersion = "demoinfocs-v4/stable-squads-v1"

type Parser struct {
	cfg *config.DemoConfig
	db  *database.DB
}

type MappingData struct {
	Accounts map[string]string `json:"accounts"`
	Roles    map[string]string `json:"roles"`
	Core     []string          `json:"core"`
}

func NewParser(cfg *config.DemoConfig, db *database.DB) *Parser {
	return &Parser{cfg: cfg, db: db}
}

func (p *Parser) LoadMapping() (*MappingData, error) {
	data, err := os.ReadFile(p.cfg.MappingFile)
	if err != nil {
		return nil, fmt.Errorf("read mapping file: %w", err)
	}
	var mapping MappingData
	if err := json.Unmarshal(data, &mapping); err != nil {
		return nil, fmt.Errorf("parse mapping file: %w", err)
	}
	if mapping.Accounts == nil {
		mapping.Accounts = make(map[string]string)
	}
	return &mapping, nil
}

// ParseDemo parses the entire source into memory before opening a write
// transaction. It stores raw facts only; rating replay is a separate process.
func (p *Parser) ParseDemo(filename string) (*database.Match, error) {
	if filepath.Base(filename) != filename || filepath.Ext(filename) != ".dem" {
		return nil, fmt.Errorf("demo filename must be a base .dem name: %q", filename)
	}
	mapping, err := p.LoadMapping()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(p.cfg.Directory, filename)
	beforeHash, size, err := hashDemo(path)
	if err != nil {
		return nil, err
	}
	if existing, err := p.matchBySourceHash(beforeHash); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open demo: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	parser := dem.NewParser(file)
	defer parser.Close()
	header, err := parser.ParseHeader()
	if err != nil {
		return nil, fmt.Errorf("parse demo header: %w", err)
	}

	builder := NewMatchBuilder()
	pendingRound := false
	ensureRound := func() {
		if pendingRound {
			builder.BeginRound(currentRoster(parser))
			setTeamNames(builder, parser)
			pendingRound = false
		}
	}
	parser.RegisterEventHandler(func(events.MatchStart) { builder.StartMatch() })
	parser.RegisterEventHandler(func(e events.MatchStartedChanged) {
		if e.NewIsStarted {
			builder.StartMatch()
		}
	})
	parser.RegisterEventHandler(func(e events.IsWarmupPeriodChanged) { builder.SetWarmup(e.NewIsWarmupPeriod) })
	parser.RegisterEventHandler(func(events.RoundStart) { pendingRound = true })
	parser.RegisterEventHandler(func(events.RoundFreezetimeEnd) { ensureRound() })
	parser.RegisterEventHandler(func(events.TeamSideSwitch) { builder.SideSwitch() })
	parser.RegisterEventHandler(func(e events.PlayerConnect) { builder.ObservePlayer(rosterPlayer(e.Player)) })
	parser.RegisterEventHandler(func(e events.PlayerTeamChange) { builder.ObservePlayer(rosterPlayer(e.Player)) })
	parser.RegisterEventHandler(func(e events.PlayerDisconnected) {
		if e.Player != nil {
			builder.Disconnect(e.Player.SteamID64)
		}
	})
	parser.RegisterEventHandler(func(e events.Kill) {
		ensureRound()
		builder.Kill(rosterPlayer(e.Killer), rosterPlayer(e.Victim), rosterPlayer(e.Assister), e.IsHeadshot, parser.CurrentTime())
	})
	parser.RegisterEventHandler(func(e events.PlayerHurt) {
		ensureRound()
		builder.Hurt(rosterPlayer(e.Attacker), e.HealthDamageTaken)
	})
	parser.RegisterEventHandler(func(e events.PlayerFlashed) {
		ensureRound()
		builder.Flash(rosterPlayer(e.Attacker), rosterPlayer(e.Player))
	})
	parser.RegisterEventHandler(func(e events.RoundEnd) {
		ensureRound()
		builder.EndRound(side(e.Winner), roundEndReason(e.Reason))
	})
	parser.RegisterEventHandler(func(events.AnnouncementWinPanelMatch) { builder.Complete() })

	if err := parser.ParseToEnd(); err != nil {
		return nil, fmt.Errorf("parse demo: %w", err)
	}
	afterHash, afterSize, err := hashDemo(path)
	if err != nil {
		return nil, err
	}
	if beforeHash != afterHash || size != afterSize {
		return nil, errors.New("demo changed while it was being parsed")
	}
	teams, participants, rounds, kills, completed, quality, warnings, err := builder.Build()
	if err != nil {
		return nil, err
	}
	dateTime, provenance := demoTimestamp(filename, info.ModTime())
	result := ParsedMatch{
		SourceName: filename, SourcePathLabel: filename, SourceSHA256: beforeHash, SourceSize: size,
		ParserVersion: parserVersion, MapName: header.MapName, DateTime: dateTime, TimestampProvenance: provenance,
		Teams: teams, Participants: participants, Rounds: rounds, Kills: kills,
		Completed: completed, DataQuality: quality, Warnings: warnings,
	}
	return p.persist(result, mapping)
}

func (p *Parser) persist(result ParsedMatch, mapping *MappingData) (*database.Match, error) {
	var stored database.Match
	err := p.db.Transaction(func(tx *gorm.DB) error {
		var existing database.MatchSource
		err := tx.Where("sha256 = ?", result.SourceSHA256).First(&existing).Error
		if err == nil {
			return fmt.Errorf("demo content already imported as match %d", valueOrZero(existing.MatchID))
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		winner := "draw"
		if result.Teams[0].Result == "win" {
			winner = "team_1"
		} else if result.Teams[1].Result == "win" {
			winner = "team_2"
		}
		stored = database.Match{
			DateTime: result.DateTime, MapName: result.MapName,
			Team1Name: result.Teams[0].Name, Team2Name: result.Teams[1].Name,
			Team1Score: result.Teams[0].Score, Team2Score: result.Teams[1].Score, Winner: winner,
			DemoFilename: result.SourceName, Completed: result.Completed, RatingEligible: false,
			DataQuality: result.DataQuality, VerificationMethod: "demoinfocs_raw_parse",
			TimestampProvenance: result.TimestampProvenance,
		}
		if err := tx.Create(&stored).Error; err != nil {
			return err
		}
		source := database.MatchSource{MatchID: &stored.ID, SourceName: result.SourceName,
			SourcePathLabel: result.SourcePathLabel, SHA256: result.SourceSHA256, SizeBytes: result.SourceSize,
			ParserVersion: result.ParserVersion}
		if err := tx.Create(&source).Error; err != nil {
			return err
		}
		teamIDs := make(map[int]uint, 2)
		for _, team := range result.Teams {
			score := team.Score
			row := database.MatchTeam{MatchID: stored.ID, Slot: team.Slot, Name: team.Name, Score: &score,
				Result: team.Result, StartingSide: string(team.StartingSide), FinalSide: string(team.FinalSide)}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			teamIDs[team.Slot] = row.ID
		}
		for _, participant := range result.Participants {
			var playerID *uint
			steamID := strconv.FormatUint(participant.SteamID, 10)
			if discordID := mapping.Accounts[steamID]; discordID != "" {
				var player database.Player
				if err := tx.Where("discord_id = ?", discordID).First(&player).Error; err == nil {
					id := player.ID
					playerID = &id
				} else if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
			}
			snapshot, err := json.Marshal(participant.Stats)
			if err != nil {
				return err
			}
			row := database.MatchParticipant{MatchID: stored.ID, MatchTeamID: teamIDs[participant.TeamSlot],
				PlayerID: playerID, SteamID: steamID, DisplayName: participant.Name,
				RoundsPresent: participant.RoundsPresent, ParticipationFraction: participant.ParticipationFraction,
				JoinedLate: participant.JoinedLate, LeftEarly: participant.LeftEarly,
				DataQuality: result.DataQuality, SourceReference: result.SourceSHA256, StatsSnapshot: string(snapshot)}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			if playerID != nil {
				stat := database.PlayerMatchStat{MatchID: stored.ID, PlayerID: *playerID, ParticipantID: &row.ID,
					Team: fmt.Sprintf("team_%d", participant.TeamSlot), KillsTotal: participant.Stats.Kills,
					DeathsTotal: participant.Stats.Deaths, AssistsTotal: participant.Stats.Assists,
					DamageTotal: participant.Stats.Damage, HeadshotKillsTotal: participant.Stats.HeadshotKills,
					EnemiesFlashedTotal: participant.Stats.EnemiesFlashed, RoundsWon: participant.Stats.RoundsWon,
					RoundsLost: participant.Stats.RoundsLost, RoundsSurvived: participant.Stats.RoundsSurvived,
					RoundsPlayed: participant.RoundsPresent}
				if err := tx.Create(&stat).Error; err != nil {
					return err
				}
			}
		}
		for _, round := range result.Rounds {
			row := database.MatchRound{MatchID: stored.ID, Number: round.Number, WinnerSlot: round.WinnerSlot,
				WinnerSide: string(round.WinnerSide), EndReason: round.EndReason}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, kill := range result.Kills {
			row := database.MatchKill{MatchID: stored.ID, RoundNumber: kill.RoundNumber,
				TimeMilliseconds: kill.Time.Milliseconds(), KillerSteamID: steamIDString(kill.KillerSteamID),
				VictimSteamID: steamIDString(kill.VictimSteamID), AssisterSteamID: steamIDString(kill.AssisterSteamID),
				Headshot: kill.Headshot}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("persist parsed demo transaction: %w", err)
	}
	return &stored, nil
}

func (p *Parser) matchBySourceHash(hash string) (*database.Match, error) {
	var match database.Match
	err := p.db.Table("matches").Joins("JOIN match_sources ON match_sources.match_id = matches.id").
		Where("match_sources.sha256 = ?", hash).First(&match).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &match, nil
}

func (p *Parser) ScanAndParseDemos() ([]string, error) {
	entries, err := os.ReadDir(p.cfg.Directory)
	if err != nil {
		return nil, fmt.Errorf("read demo directory: %w", err)
	}
	var parsed []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".dem" {
			continue
		}
		if existing, _ := p.db.GetMatchByDemoFilename(entry.Name()); existing != nil {
			continue
		}
		if _, err := p.ParseDemo(entry.Name()); err != nil {
			return parsed, fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		parsed = append(parsed, entry.Name())
	}
	return parsed, nil
}

func currentRoster(parser dem.Parser) []RosterPlayer {
	state := parser.GameState()
	if state == nil {
		return nil
	}
	var roster []RosterPlayer
	for _, team := range []common.Team{common.TeamTerrorists, common.TeamCounterTerrorists} {
		teamState := state.Team(team)
		if teamState == nil {
			continue
		}
		for _, player := range teamState.Members() {
			roster = append(roster, rosterPlayer(player))
		}
	}
	return roster
}

func setTeamNames(builder *MatchBuilder, parser dem.Parser) {
	state := parser.GameState()
	if state == nil {
		return
	}
	for _, value := range []struct {
		team common.Team
		side Side
	}{{common.TeamTerrorists, SideT}, {common.TeamCounterTerrorists, SideCT}} {
		if team := state.Team(value.team); team != nil {
			builder.SetTeamName(value.side, team.ClanName())
		}
	}
}

func rosterPlayer(player *common.Player) RosterPlayer {
	if player == nil {
		return RosterPlayer{}
	}
	return RosterPlayer{SteamID: player.SteamID64, Name: player.Name, Side: side(player.Team)}
}

func side(team common.Team) Side {
	switch team {
	case common.TeamTerrorists:
		return SideT
	case common.TeamCounterTerrorists:
		return SideCT
	default:
		return SideUnknown
	}
}

func roundEndReason(reason events.RoundEndReason) string { return strconv.Itoa(int(reason)) }

func hashDemo(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("open demo for hashing: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func steamIDString(id uint64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatUint(id, 10)
}

func valueOrZero(value *uint) uint {
	if value == nil {
		return 0
	}
	return *value
}

func demoTimestamp(filename string, fallback time.Time) (time.Time, string) {
	if timestamp, ok := extractDateFromFilename(filename); ok {
		return timestamp, "filename"
	}
	return fallback.UTC(), "file_modtime"
}

func extractDateFromFilename(filename string) (time.Time, bool) {
	re := regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})_(\d{2})-(\d{2})-(\d{2})`)
	matches := re.FindStringSubmatch(filename)
	if len(matches) != 7 {
		return time.Time{}, false
	}
	timestamp, err := time.Parse("2006-01-02 15:04:05",
		fmt.Sprintf("%s-%s-%s %s:%s:%s", matches[1], matches[2], matches[3], matches[4], matches[5], matches[6]))
	return timestamp, err == nil
}
