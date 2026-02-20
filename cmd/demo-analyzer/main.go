package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	dem "github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v4/pkg/demoinfocs/events"
)

// DemoAnalyzer analyzes what data is available from demo files
type DemoAnalyzer struct {
	parser      dem.Parser
	eventsFound map[string]bool
	gameRules   map[string]interface{}
}

// AvailableData represents all data we can extract from demos
type AvailableData struct {
	PlayerStats    []string `json:"player_stats"`
	GameEvents     []string `json:"game_events"`
	RoundData      []string `json:"round_data"`
	WeaponStats    []string `json:"weapon_stats"`
	UtilityStats   []string `json:"utility_stats"`
	EconomyStats   []string `json:"economy_stats"`
	ClutchData     []string `json:"clutch_data"`
	EntryData      []string `json:"entry_data"`
	TradeData      []string `json:"trade_data"`
	RecommendedNew []string `json:"recommended_new_fields"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run cmd/demo-analyzer/main.go <path_to_demo.dem>")
		fmt.Println("Analyzes a CS2 demo file to show all available data points")
		os.Exit(1)
	}

	demoPath := os.Args[1]

	f, err := os.Open(demoPath)
	if err != nil {
		fmt.Printf("Failed to open demo: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	p := dem.NewParser(f)
	defer p.Close()

	analyzer := &DemoAnalyzer{
		parser:      p,
		eventsFound: make(map[string]bool),
		gameRules:   make(map[string]interface{}),
	}

	fmt.Println("🔍 Analyzing demo file for available data...")
	fmt.Println(strings.Repeat("=", 60))

	// Register all event handlers to discover what's available
	analyzer.registerAllHandlers()

	// Parse the demo
	if err := p.ParseToEnd(); err != nil {
		fmt.Printf("Warning: Parse ended with error: %v\n", err)
	}

	// Generate report
	report := analyzer.generateReport()

	// Print formatted report
	printReport(report)

	// Save to JSON
	jsonData, _ := json.MarshalIndent(report, "", "  ")
	os.WriteFile("demo_analysis.json", jsonData, 0644)
	fmt.Println("\n💾 Full analysis saved to demo_analysis.json")
}

func (a *DemoAnalyzer) registerAllHandlers() {
	// Combat events
	a.parser.RegisterEventHandler(func(e events.Kill) {
		a.eventsFound["Kill"] = true
	})

	a.parser.RegisterEventHandler(func(e events.PlayerHurt) {
		a.eventsFound["PlayerHurt"] = true
	})

	a.parser.RegisterEventHandler(func(e events.WeaponFire) {
		a.eventsFound["WeaponFire"] = true
	})

	a.parser.RegisterEventHandler(func(e events.PlayerFlashed) {
		a.eventsFound["PlayerFlashed"] = true
	})

	a.parser.RegisterEventHandler(func(e events.GrenadeEvent) {
		a.eventsFound["GrenadeEvent"] = true
	})

	// Round events
	a.parser.RegisterEventHandler(func(e events.RoundStart) {
		a.eventsFound["RoundStart"] = true
	})

	a.parser.RegisterEventHandler(func(e events.RoundEnd) {
		a.eventsFound["RoundEnd"] = true
	})

	a.parser.RegisterEventHandler(func(e events.RoundEndOfficial) {
		a.eventsFound["RoundEndOfficial"] = true
	})

	a.parser.RegisterEventHandler(func(e events.RoundMVPAnnouncement) {
		a.eventsFound["RoundMVPAnnouncement"] = true
	})

	a.parser.RegisterEventHandler(func(e events.ScoreUpdated) {
		a.eventsFound["ScoreUpdated"] = true
	})

	// Game events
	a.parser.RegisterEventHandler(func(e events.MatchStart) {
		a.eventsFound["MatchStart"] = true
	})

	a.parser.RegisterEventHandler(func(e events.PlayerConnect) {
		a.eventsFound["PlayerConnect"] = true
	})

	a.parser.RegisterEventHandler(func(e events.PlayerDisconnected) {
		a.eventsFound["PlayerDisconnected"] = true
	})

	a.parser.RegisterEventHandler(func(e events.TeamSideSwitch) {
		a.eventsFound["TeamSideSwitch"] = true
	})

	// Economy events
	a.parser.RegisterEventHandler(func(e events.ItemEquip) {
		a.eventsFound["ItemEquip"] = true
	})

	// Bomb events
	a.parser.RegisterEventHandler(func(e events.BombPlanted) {
		a.eventsFound["BombPlanted"] = true
	})

	a.parser.RegisterEventHandler(func(e events.BombDefused) {
		a.eventsFound["BombDefused"] = true
	})

	a.parser.RegisterEventHandler(func(e events.BombDropped) {
		a.eventsFound["BombDropped"] = true
	})

	a.parser.RegisterEventHandler(func(e events.BombPickup) {
		a.eventsFound["BombPickup"] = true
	})

	// Hostage events
	a.parser.RegisterEventHandler(func(e events.HostageRescued) {
		a.eventsFound["HostageRescued"] = true
	})

	// Chat events
	a.parser.RegisterEventHandler(func(e events.ChatMessage) {
		a.eventsFound["ChatMessage"] = true
	})

	a.parser.RegisterEventHandler(func(e events.SayText) {
		a.eventsFound["SayText"] = true
	})

	// Other events
	a.parser.RegisterEventHandler(func(e events.PlayerJump) {
		a.eventsFound["PlayerJump"] = true
	})

	a.parser.RegisterEventHandler(func(e events.Footstep) {
		a.eventsFound["Footstep"] = true
	})

	a.parser.RegisterEventHandler(func(e events.PlayerSound) {
		a.eventsFound["PlayerSound"] = true
	})

	a.parser.RegisterEventHandler(func(e events.AnnouncementLastRoundHalf) {
		a.eventsFound["AnnouncementLastRoundHalf"] = true
	})

	a.parser.RegisterEventHandler(func(e events.RoundFreezetimeEnd) {
		a.eventsFound["RoundFreezetimeEnd"] = true
	})
}

func (a *DemoAnalyzer) generateReport() *AvailableData {
	report := &AvailableData{
		// Basic stats we already track
		PlayerStats: []string{
			"kills_total",
			"deaths_total",
			"assists_total",
			"damage_total",
			"headshot_kills_total",
			"utility_damage_total",
			"enemies_flashed_total",
			"ace_rounds_total",
			"4k_rounds_total",
			"3k_rounds_total",
			"score",
			"mvps",
			"alive_time_total",
			"rounds_won",
			"rounds_lost",
		},

		// Events we can track
		GameEvents: getSortedKeys(a.eventsFound),

		// Round-specific data
		RoundData: []string{
			"round_start_time",
			"round_end_time",
			"round_winner", "round_win_reason",
			"round_mvp",
			"round_score_t",
			"round_score_ct",
			"round_duration",
		},

		// Weapon-specific stats we can add
		WeaponStats: []string{
			"weapon_kills_ak47",
			"weapon_kills_m4a4",
			"weapon_kills_m4a1_silencer",
			"weapon_kills_awp",
			"weapon_kills_deagle",
			"weapon_kills_usp_silencer",
			"weapon_kills_glock",
			"weapon_accuracy",
			"weapon_headshot_percentage",
			"shots_fired",
			"shots_hit"},

		// Utility stats we can expand
		UtilityStats: []string{
			"smoke_thrown",
			"flash_thrown",
			"he_thrown",
			"molotov_thrown",
			"decoy_thrown",
			"flash_assists",
			"smoke_enemies_blocked",
			"molotov_damage",
			"he_damage",
		},

		// Economy stats we can add
		EconomyStats: []string{
			"money_spent",
			"equipment_value",
			"damage_per_dollar",
			"kills_per_dollar",
		},

		// Clutch situation data
		ClutchData: []string{
			"1v1_wins",
			"1v2_wins",
			"1v3_wins",
			"1v4_wins",
			"1v5_wins",
			"clutch_attempts",
			"clutch_success_rate",
		},

		// Entry fragging data
		EntryData: []string{
			"entry_kills",
			"entry_deaths",
			"entry_attempts",
			"entry_success_rate",
			"first_kill_in_round",
			"first_death_in_round",
		},

		// Trading data
		TradeData: []string{
			"trade_kills",
			"trade_deaths",
			"time_to_trade",
			"trade_efficiency",
		},

		// Recommended new fields for MMR calculation
		RecommendedNew: []string{
			"clutch_rounds_won",        // High impact situations
			"entry_kills",              // Opening round impact
			"trade_kills",              // Team play effectiveness
			"flash_assists",            // Utility support
			"first_kill_in_round_rate", // Consistency in openings
			"clutch_success_rate",      // High pressure performance
			"damage_per_round",         // Consistent damage output
			"survival_rate",            // Staying alive value
		},
	}

	return report
}

func getSortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func printReport(r *AvailableData) {
	fmt.Println("\n📊 AVAILABLE DATA FROM CS2 DEMOS")
	fmt.Println(strings.Repeat("=", 60))

	fmt.Println("\n✅ PLAYER STATS (Currently Tracking):")
	for _, stat := range r.PlayerStats {
		fmt.Printf("  • %s\n", stat)
	}

	fmt.Println("\n🎮 GAME EVENTS DETECTED:")
	for _, event := range r.GameEvents {
		fmt.Printf("  • %s\n", event)
	}

	fmt.Println("\n🎯 ROUND DATA:")
	for _, data := range r.RoundData {
		fmt.Printf("  • %s\n", data)
	}

	fmt.Println("\n🔫 WEAPON STATS (Expandable):")
	for _, stat := range r.WeaponStats {
		fmt.Printf("  • %s\n", stat)
	}

	fmt.Println("\n💨 UTILITY STATS (Expandable):")
	for _, stat := range r.UtilityStats {
		fmt.Printf("  • %s\n", stat)
	}

	fmt.Println("\n💰 ECONOMY STATS (Expandable):")
	for _, stat := range r.EconomyStats {
		fmt.Printf("  • %s\n", stat)
	}

	fmt.Println("\n🎪 CLUTCH DATA:")
	for _, data := range r.ClutchData {
		fmt.Printf("  • %s\n", data)
	}

	fmt.Println("\n⚡ ENTRY DATA:")
	for _, data := range r.EntryData {
		fmt.Printf("  • %s\n", data)
	}

	fmt.Println("\n🔄 TRADE DATA:")
	for _, data := range r.TradeData {
		fmt.Printf("  • %s\n", data)
	}

	fmt.Println("\n⭐ RECOMMENDED NEW FIELDS FOR MMR:")
	fmt.Println("   These metrics would significantly improve MMR accuracy:")
	for _, field := range r.RecommendedNew {
		fmt.Printf("  ✓ %s\n", field)
	}

	fmt.Println("\n💡 MMR CALCULATION IMPROVEMENTS:")
	fmt.Println("  1. Weight clutch rounds higher (1vX situations)")
	fmt.Println("  2. Reward entry kills (opening duels)")
	fmt.Println("  3. Track trade efficiency (team play)")
	fmt.Println("  4. Include flash assists (utility support)")
	fmt.Println("  5. Factor in round win contribution")
	fmt.Println("  6. Track consistency metrics")
	fmt.Println("  7. Add performance in high-pressure rounds")
}
