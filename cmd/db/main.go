package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/migrations"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	command := os.Args[1]
	flags := flag.NewFlagSet(command, flag.ExitOnError)
	dbPath := flags.String("db", "", "absolute path to the SQLite database")
	allowCreate := flags.Bool("allow-create", false, "allow creation of a new database (up only)")
	_ = flags.Parse(os.Args[2:])

	if *dbPath == "" || !filepath.IsAbs(*dbPath) {
		log.Fatal("--db must be an absolute path")
	}
	if command != "up" && *allowCreate {
		log.Fatal("--allow-create is valid only with up")
	}

	db, err := database.New(&config.DatabaseConfig{
		Type:          "sqlite",
		Connection:    filepath.Clean(*dbPath),
		AllowCreate:   *allowCreate,
		BusyTimeoutMS: 5000,
	})
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.DB.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()

	ctx := context.Background()
	switch command {
	case "status":
		status, err := migrations.GetStatus(ctx, sqlDB)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("database=%s current=%d target=%d\n", filepath.Clean(*dbPath), status.Current, status.Target)
	case "validate":
		if err := migrations.RequireCurrent(sqlDB); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("database=%s schema=%d valid=true\n", filepath.Clean(*dbPath), migrations.CurrentVersion)
	case "up":
		if err := migrations.Up(ctx, sqlDB); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("database=%s migrated_to=%d\n", filepath.Clean(*dbPath), migrations.CurrentVersion)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: db <status|validate|up> --db ABSOLUTE_PATH [--allow-create]")
}
