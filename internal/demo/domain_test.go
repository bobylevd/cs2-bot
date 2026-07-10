package demo

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStableSquadsSurviveSideSwitch(t *testing.T) {
	b := NewMatchBuilder()
	b.StartMatch()
	b.BeginRound([]RosterPlayer{{SteamID: 1, Name: "one", Side: SideT}, {SteamID: 2, Name: "two", Side: SideCT}})
	b.Kill(RosterPlayer{SteamID: 1, Side: SideT}, RosterPlayer{SteamID: 2, Side: SideCT}, RosterPlayer{}, true, time.Second)
	b.EndRound(SideT, "elimination")
	b.SideSwitch()
	b.BeginRound([]RosterPlayer{{SteamID: 1, Name: "one", Side: SideCT}, {SteamID: 2, Name: "two", Side: SideT}})
	b.EndRound(SideCT, "defuse")
	b.Complete()

	teams, participants, rounds, _, complete, quality, warnings, err := b.Build()
	require.NoError(t, err)
	require.True(t, complete)
	require.Equal(t, "parsed", quality)
	require.Empty(t, warnings)
	require.Equal(t, 2, teams[0].Score)
	require.Equal(t, "win", teams[0].Result)
	require.Equal(t, 1, participants[0].TeamSlot)
	require.Equal(t, 2, participants[0].RoundsPresent)
	require.Equal(t, 1, *rounds[0].WinnerSlot)
	require.Equal(t, 1, *rounds[1].WinnerSlot)
}

func TestSubstituteIsRetainedAndWeighted(t *testing.T) {
	b := NewMatchBuilder()
	b.StartMatch()
	b.BeginRound([]RosterPlayer{{SteamID: 1, Side: SideT}, {SteamID: 2, Side: SideCT}})
	b.EndRound(SideT, "")
	b.BeginRound([]RosterPlayer{{SteamID: 3, Side: SideT}, {SteamID: 2, Side: SideCT}})
	b.EndRound(SideCT, "")
	b.Complete()
	_, participants, _, _, _, _, _, err := b.Build()
	require.NoError(t, err)
	require.Len(t, participants, 3)
	require.Equal(t, 0.5, participants[0].ParticipationFraction)
	require.True(t, participants[2].JoinedLate)
}

func TestWarmupAndIncompleteRoundAreNotRateableQuality(t *testing.T) {
	b := NewMatchBuilder()
	b.StartMatch()
	b.SetWarmup(true)
	require.False(t, b.BeginRound([]RosterPlayer{{SteamID: 1, Side: SideT}}))
	b.SetWarmup(false)
	b.BeginRound([]RosterPlayer{{SteamID: 1, Side: SideT}, {SteamID: 2, Side: SideCT}})
	b.EndRound(SideT, "")
	b.BeginRound(nil)
	_, _, _, _, complete, quality, _, err := b.Build()
	require.NoError(t, err)
	require.False(t, complete)
	require.Equal(t, "incomplete", quality)
}
