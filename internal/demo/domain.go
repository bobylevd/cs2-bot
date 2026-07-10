package demo

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

type Side string

const (
	SideT       Side = "terrorist"
	SideCT      Side = "counter_terrorist"
	SideUnknown Side = "unknown"
)

type RosterPlayer struct {
	SteamID uint64
	Name    string
	Side    Side
}

type AggregateStats struct {
	Kills          int `json:"kills"`
	Deaths         int `json:"deaths"`
	Assists        int `json:"assists"`
	Damage         int `json:"damage"`
	HeadshotKills  int `json:"headshot_kills"`
	EnemiesFlashed int `json:"enemies_flashed"`
	RoundsWon      int `json:"rounds_won"`
	RoundsLost     int `json:"rounds_lost"`
	RoundsSurvived int `json:"rounds_survived"`
}

type ParsedParticipant struct {
	SteamID               uint64
	Name                  string
	TeamSlot              int
	RoundsPresent         int
	ParticipationFraction float64
	JoinedLate            bool
	LeftEarly             bool
	Stats                 AggregateStats
}

type ParsedTeam struct {
	Slot         int
	Name         string
	Score        int
	Result       string
	StartingSide Side
	FinalSide    Side
}

type ParsedRound struct {
	Number     int
	WinnerSlot *int
	WinnerSide Side
	EndReason  string
}

type ParsedKill struct {
	RoundNumber     int
	Time            time.Duration
	KillerSteamID   uint64
	VictimSteamID   uint64
	AssisterSteamID uint64
	Headshot        bool
}

type ParsedMatch struct {
	SourceName          string
	SourcePathLabel     string
	SourceSHA256        string
	SourceSize          int64
	ParserVersion       string
	MapName             string
	DateTime            time.Time
	TimestampProvenance string
	Teams               [2]ParsedTeam
	Participants        []ParsedParticipant
	Rounds              []ParsedRound
	Kills               []ParsedKill
	Completed           bool
	DataQuality         string
	Warnings            []string
}

// MatchBuilder is a pure state machine. It deliberately maps current T/CT
// sides to stable team slots, and swaps that mapping at halftime/overtime.
type MatchBuilder struct {
	started      bool
	warmup       bool
	completed    bool
	round        int
	roundOpen    bool
	sideToSlot   map[Side]int
	teams        [2]ParsedTeam
	participants map[uint64]*ParsedParticipant
	present      map[uint64]bool
	died         map[uint64]bool
	rounds       []ParsedRound
	kills        []ParsedKill
	warnings     []string
}

func NewMatchBuilder() *MatchBuilder {
	return &MatchBuilder{
		sideToSlot: map[Side]int{SideT: 1, SideCT: 2},
		teams: [2]ParsedTeam{
			{Slot: 1, Name: "Team 1", StartingSide: SideT, FinalSide: SideT, Result: "unknown"},
			{Slot: 2, Name: "Team 2", StartingSide: SideCT, FinalSide: SideCT, Result: "unknown"},
		},
		participants: make(map[uint64]*ParsedParticipant),
	}
}

func (b *MatchBuilder) StartMatch()          { b.started = true }
func (b *MatchBuilder) SetWarmup(value bool) { b.warmup = value }

func (b *MatchBuilder) SetTeamName(side Side, name string) {
	if slot := b.sideToSlot[side]; slot != 0 && name != "" {
		b.teams[slot-1].Name = name
	}
}

func (b *MatchBuilder) BeginRound(roster []RosterPlayer) bool {
	if !b.started || b.warmup {
		return false
	}
	if b.roundOpen {
		b.warnings = append(b.warnings, fmt.Sprintf("round %d restarted before an end event", b.round))
	}
	b.round++
	b.roundOpen = true
	b.present = make(map[uint64]bool)
	b.died = make(map[uint64]bool)
	for _, player := range roster {
		b.observe(player)
	}
	return true
}

func (b *MatchBuilder) ObservePlayer(player RosterPlayer) {
	if b.roundOpen {
		b.observe(player)
	}
}

func (b *MatchBuilder) observe(player RosterPlayer) *ParsedParticipant {
	if player.SteamID == 0 || b.sideToSlot[player.Side] == 0 {
		return nil
	}
	slot := b.sideToSlot[player.Side]
	participant := b.participants[player.SteamID]
	if participant == nil {
		participant = &ParsedParticipant{SteamID: player.SteamID, Name: player.Name, TeamSlot: slot, JoinedLate: b.round > 1}
		b.participants[player.SteamID] = participant
	} else if participant.TeamSlot != slot {
		b.warnings = append(b.warnings, fmt.Sprintf("player %d appeared for both stable squads", player.SteamID))
		return participant
	}
	if participant.Name == "" {
		participant.Name = player.Name
	}
	if !b.present[player.SteamID] {
		b.present[player.SteamID] = true
		participant.RoundsPresent++
	}
	return participant
}

func (b *MatchBuilder) Disconnect(steamID uint64) {
	if participant := b.participants[steamID]; participant != nil && b.roundOpen {
		participant.LeftEarly = true
	}
}

func (b *MatchBuilder) Kill(killer, victim, assister RosterPlayer, headshot bool, at time.Duration) {
	if !b.roundOpen {
		return
	}
	k := b.observe(killer)
	v := b.observe(victim)
	a := b.observe(assister)
	if k != nil && killer.SteamID != victim.SteamID {
		k.Stats.Kills++
		if headshot {
			k.Stats.HeadshotKills++
		}
	}
	if v != nil {
		v.Stats.Deaths++
		b.died[victim.SteamID] = true
	}
	if a != nil && assister.SteamID != killer.SteamID && assister.SteamID != victim.SteamID {
		a.Stats.Assists++
	}
	b.kills = append(b.kills, ParsedKill{RoundNumber: b.round, Time: at, KillerSteamID: killer.SteamID,
		VictimSteamID: victim.SteamID, AssisterSteamID: assister.SteamID, Headshot: headshot})
}

func (b *MatchBuilder) Hurt(attacker RosterPlayer, healthDamage int) {
	if !b.roundOpen || healthDamage <= 0 {
		return
	}
	if participant := b.observe(attacker); participant != nil {
		participant.Stats.Damage += healthDamage
	}
}

func (b *MatchBuilder) Flash(attacker, victim RosterPlayer) {
	if !b.roundOpen || attacker.SteamID == 0 || victim.SteamID == 0 {
		return
	}
	participant := b.observe(attacker)
	if participant != nil && participant.TeamSlot != b.sideToSlot[victim.Side] {
		participant.Stats.EnemiesFlashed++
	}
}

func (b *MatchBuilder) EndRound(winner Side, reason string) {
	if !b.roundOpen {
		return
	}
	slot := b.sideToSlot[winner]
	var winnerSlot *int
	if slot != 0 {
		b.teams[slot-1].Score++
		value := slot
		winnerSlot = &value
	}
	for id := range b.present {
		participant := b.participants[id]
		if slot == 0 {
			continue
		}
		if participant.TeamSlot == slot {
			participant.Stats.RoundsWon++
		} else {
			participant.Stats.RoundsLost++
		}
		if !b.died[id] {
			participant.Stats.RoundsSurvived++
		}
	}
	b.rounds = append(b.rounds, ParsedRound{Number: b.round, WinnerSlot: winnerSlot, WinnerSide: winner, EndReason: reason})
	b.roundOpen = false
}

func (b *MatchBuilder) SideSwitch() {
	b.sideToSlot[SideT], b.sideToSlot[SideCT] = b.sideToSlot[SideCT], b.sideToSlot[SideT]
	for i := range b.teams {
		if b.teams[i].FinalSide == SideT {
			b.teams[i].FinalSide = SideCT
		} else {
			b.teams[i].FinalSide = SideT
		}
	}
}

func (b *MatchBuilder) Complete() { b.completed = true }

func (b *MatchBuilder) Build() ([2]ParsedTeam, []ParsedParticipant, []ParsedRound, []ParsedKill, bool, string, []string, error) {
	if b.roundOpen {
		b.warnings = append(b.warnings, fmt.Sprintf("round %d has no end event", b.round))
	}
	if len(b.rounds) == 0 {
		return b.teams, nil, nil, nil, false, "incomplete", b.warnings, errors.New("demo contains no completed competitive rounds")
	}
	switch {
	case b.teams[0].Score > b.teams[1].Score:
		b.teams[0].Result, b.teams[1].Result = "win", "loss"
	case b.teams[1].Score > b.teams[0].Score:
		b.teams[0].Result, b.teams[1].Result = "loss", "win"
	default:
		b.teams[0].Result, b.teams[1].Result = "draw", "draw"
	}
	participants := make([]ParsedParticipant, 0, len(b.participants))
	for _, participant := range b.participants {
		participant.ParticipationFraction = float64(participant.RoundsPresent) / float64(len(b.rounds))
		if participant.ParticipationFraction > 1 {
			participant.ParticipationFraction = 1
		}
		participants = append(participants, *participant)
	}
	sort.Slice(participants, func(i, j int) bool { return participants[i].SteamID < participants[j].SteamID })
	quality := "parsed"
	if !b.completed || b.roundOpen {
		quality = "incomplete"
	}
	if len(b.warnings) > 0 && quality == "parsed" {
		quality = "parsed_with_warnings"
	}
	return b.teams, participants, append([]ParsedRound(nil), b.rounds...), append([]ParsedKill(nil), b.kills...),
		b.completed && !b.roundOpen, quality, append([]string(nil), b.warnings...), nil
}
