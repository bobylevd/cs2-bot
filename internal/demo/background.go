package demo

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
)

// BackgroundProcessor watches for and processes demo files automatically
type BackgroundProcessor struct {
	cfg            *config.DemoConfig
	db             *database.DB
	logger         *log.Logger
	stopChan       chan struct{}
	wg             sync.WaitGroup
	processedDemos map[string]bool
	inProgress     map[string]bool
	mu             sync.RWMutex
	stopOnce       sync.Once
}

// PlayerMapping defines how demo players map to Discord users
type PlayerMapping struct {
	SteamID    string `json:"steam_id"`
	DiscordID  string `json:"discord_id"`
	Username   string `json:"username"`
	Nickname   string `json:"nickname,omitempty"`
	AutoCreate bool   `json:"auto_create,omitempty"`
}

// MappingManager handles player identity mapping
type MappingManager struct {
	cfg      *config.DemoConfig
	db       *database.DB
	mappings map[string]*PlayerMapping // steam_id -> mapping
	mu       sync.RWMutex
}

func NewBackgroundProcessor(cfg *config.DemoConfig, db *database.DB, logger *log.Logger) *BackgroundProcessor {
	if logger == nil {
		logger = log.Default()
	}
	return &BackgroundProcessor{
		cfg:            cfg,
		db:             db,
		logger:         logger,
		stopChan:       make(chan struct{}),
		processedDemos: make(map[string]bool),
		inProgress:     make(map[string]bool),
	}
}

func (bp *BackgroundProcessor) Start() {
	bp.logger.Printf("[INFO] Starting background demo processor")

	// Load already processed demos from database
	bp.loadProcessedDemos()

	// Start watcher
	bp.wg.Add(1)
	go bp.watchLoop()

	// Initial scan
	bp.scanDemos()
}

func (bp *BackgroundProcessor) Stop() {
	bp.stopOnce.Do(func() {
		bp.logger.Printf("[INFO] Stopping background demo processor")
		close(bp.stopChan)
	})
	bp.wg.Wait()
}

func (bp *BackgroundProcessor) loadProcessedDemos() {
	// Query database for already processed demos
	// This prevents re-processing on bot restart
	bp.mu.Lock()
	defer bp.mu.Unlock()

	// TODO: Load from database
	bp.processedDemos = make(map[string]bool)
}

func (bp *BackgroundProcessor) watchLoop() {
	defer bp.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-bp.stopChan:
			return
		case <-ticker.C:
			bp.scanDemos()
		}
	}
}

func (bp *BackgroundProcessor) scanDemos() {
	entries, err := os.ReadDir(bp.cfg.Directory)
	if err != nil {
		bp.logger.Printf("[ERROR] Failed to read demo directory: %v", err)
		return
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".dem") {
			continue
		}

		bp.mu.RLock()
		_, alreadyProcessed := bp.processedDemos[entry.Name()]
		_, processing := bp.inProgress[entry.Name()]
		bp.mu.RUnlock()

		if alreadyProcessed || processing {
			continue
		}

		// Check if already in database
		existing, _ := bp.db.GetMatchByDemoFilename(entry.Name())
		if existing != nil {
			bp.markProcessed(entry.Name())
			continue
		}

		// Process in background
		bp.mu.Lock()
		bp.inProgress[entry.Name()] = true
		bp.mu.Unlock()
		bp.wg.Add(1)
		go bp.processDemo(entry.Name())
	}
}

func (bp *BackgroundProcessor) processDemo(filename string) {
	defer bp.wg.Done()
	defer func() {
		bp.mu.Lock()
		delete(bp.inProgress, filename)
		bp.mu.Unlock()
	}()

	bp.logger.Printf("[INFO] Processing demo in background (demo: %s)", filename)

	parser := NewParser(bp.cfg, bp.db)
	match, err := parser.ParseDemo(filename)

	if err != nil {
		bp.logger.Printf("[ERROR] Failed to process demo %s: %v", filename, err)
		return
	}

	bp.markProcessed(filename)
	bp.logger.Printf("[INFO] Demo processed successfully (demo: %s, map: %s, score: %d-%d)",
		filename, match.MapName, match.Team1Score, match.Team2Score)
}

func (bp *BackgroundProcessor) markProcessed(filename string) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	bp.processedDemos[filename] = true
}

// IsProcessed checks if a demo has been processed
func (bp *BackgroundProcessor) IsProcessed(filename string) bool {
	bp.mu.RLock()
	defer bp.mu.RUnlock()
	return bp.processedDemos[filename]
}

// ForceProcess manually triggers processing of a specific demo
func (bp *BackgroundProcessor) ForceProcess(filename string) error {
	parser := NewParser(bp.cfg, bp.db)
	_, err := parser.ParseDemo(filename)
	if err == nil {
		bp.markProcessed(filename)
	}
	return err
}

// NewMappingManager creates a new mapping manager
func NewMappingManager(cfg *config.DemoConfig, db *database.DB) *MappingManager {
	return &MappingManager{
		cfg:      cfg,
		db:       db,
		mappings: make(map[string]*PlayerMapping),
	}
}

// LoadMappings loads player mappings from file and database
func (mm *MappingManager) LoadMappings() error {
	// Load from JSON mapping file
	mappingData, err := mm.loadMappingFile()
	if err != nil {
		return err
	}

	mm.mu.Lock()
	defer mm.mu.Unlock()

	// Convert file mappings
	for steamID, discordID := range mappingData.Accounts {
		mm.mappings[steamID] = &PlayerMapping{
			SteamID:   steamID,
			DiscordID: discordID,
		}
	}

	// Add role information
	for steamID, role := range mappingData.Roles {
		if mapping, exists := mm.mappings[steamID]; exists {
			mapping.Nickname = role
		}
	}

	return nil
}

// GetDiscordID looks up Discord ID by Steam ID
func (mm *MappingManager) GetDiscordID(steamID string) (string, bool) {
	mm.mu.RLock()
	defer mm.mu.RUnlock()

	mapping, exists := mm.mappings[steamID]
	if !exists {
		return "", false
	}
	return mapping.DiscordID, true
}

// AddMapping adds a new player mapping
func (mm *MappingManager) AddMapping(steamID, discordID, username string) error {
	mm.mu.Lock()
	defer mm.mu.Unlock()

	mm.mappings[steamID] = &PlayerMapping{
		SteamID:   steamID,
		DiscordID: discordID,
		Username:  username,
	}

	// Persist to file
	return mm.saveMappingFile()
}

// RemoveMapping removes a player mapping
func (mm *MappingManager) RemoveMapping(steamID string) error {
	mm.mu.Lock()
	defer mm.mu.Unlock()

	delete(mm.mappings, steamID)
	return mm.saveMappingFile()
}

// AutoCreatePlayer creates a player from demo data if enabled
func (mm *MappingManager) AutoCreatePlayer(steamID, username string) (*database.Player, error) {
	mm.mu.RLock()
	mapping, exists := mm.mappings[steamID]
	mm.mu.RUnlock()

	if !exists || !mapping.AutoCreate {
		return nil, fmt.Errorf("auto-create not enabled for %s", steamID)
	}

	// Check if player already exists
	existing, err := mm.db.GetPlayerByDiscordID(mapping.DiscordID)
	if err == nil && existing != nil {
		return existing, nil
	}

	// Create new player
	player := &database.Player{
		SteamID:     steamID,
		Username:    username,
		DiscordID:   mapping.DiscordID,
		DiscordName: username,
		MMR:         1000,
		RatingDev:   350,
		Volatility:  0.06,
	}

	if err := mm.db.CreatePlayer(player); err != nil {
		return nil, err
	}

	return player, nil
}

// SuggestMappings analyzes demos and suggests mappings for unmapped players
func (mm *MappingManager) SuggestMappings(demoPath string) ([]PlayerMapping, error) {
	// Parse demo to get player list
	// Compare with database players
	// Suggest mappings based on similar names or patterns

	suggestions := make([]PlayerMapping, 0)

	// TODO: Implement suggestion logic
	// 1. Extract all player names from demo
	// 2. Compare with Discord server members
	// 3. Use fuzzy matching on names
	// 4. Return suggestions with confidence scores

	return suggestions, nil
}

func (mm *MappingManager) loadMappingFile() (*MappingData, error) {
	data, err := os.ReadFile(mm.cfg.MappingFile)
	if err != nil {
		return nil, err
	}

	var mapping MappingData
	if err := json.Unmarshal(data, &mapping); err != nil {
		return nil, err
	}

	return &mapping, nil
}

func (mm *MappingManager) saveMappingFile() error {
	data := &MappingData{
		Accounts: make(map[string]string),
		Roles:    make(map[string]string),
		Core:     make([]string, 0),
	}

	for steamID, mapping := range mm.mappings {
		data.Accounts[steamID] = mapping.DiscordID
		if mapping.Nickname != "" {
			data.Roles[steamID] = mapping.Nickname
		}
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(mm.cfg.MappingFile, jsonData, 0644)
}

// StartDemoProcessor initializes and starts the background processor
func StartDemoProcessor(cfg *config.Config, db *database.DB, logger *log.Logger) *BackgroundProcessor {
	processor := NewBackgroundProcessor(
		&cfg.Demo,
		db,
		logger,
	)

	processor.Start()
	return processor
}
