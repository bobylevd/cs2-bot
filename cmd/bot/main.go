package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"cs2-bot-go/internal/bot"
	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/demo"
	"cs2-bot-go/internal/migrations"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	db, err := database.New(&cfg.Database)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	sqlDB, err := db.DB.DB()
	if err != nil {
		log.Fatalf("Failed to access SQL database: %v", err)
	}
	if err := migrations.RequireCurrent(sqlDB); err != nil {
		log.Fatalf("Database migration required: %v", err)
	}
	log.Printf("Database ready: path=%s schema=%d mode=read-write", cfg.Database.Connection, migrations.CurrentVersion)

	discordBot, err := bot.New(cfg, db)
	if err != nil {
		log.Fatalf("Failed to create bot: %v", err)
	}

	if err := discordBot.Start(); err != nil {
		log.Fatalf("Failed to start bot: %v", err)
	}
	var demoProcessor *demo.BackgroundProcessor
	if cfg.Demo.Enabled {
		log.Printf("Demo ingestion enabled: directory=%s mapping=%s", cfg.Demo.Directory, cfg.Demo.MappingFile)
		demoProcessor = demo.StartDemoProcessor(cfg, db, log.Default())
	}

	log.Println("Bot is running. Press CTRL+C to exit.")

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	log.Println("Shutting down...")
	if demoProcessor != nil {
		demoProcessor.Stop()
	}
	if err := discordBot.Stop(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}
}
