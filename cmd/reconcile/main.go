package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"cs2-bot-go/internal/config"
	"cs2-bot-go/internal/database"
	"cs2-bot-go/internal/migrations"
	"cs2-bot-go/internal/outcomes"
)

func main() {
	if len(os.Args) < 3 || os.Args[1] != "outcomes" {
		fail(errors.New("usage: reconcile outcomes export|import|status [options]"))
	}
	switch os.Args[2] {
	case "export":
		exportOutcomes(os.Args[3:])
	case "import":
		importOutcomes(os.Args[3:])
	case "status":
		statusOutcomes(os.Args[3:])
	default:
		fail(fmt.Errorf("unknown outcomes command %q", os.Args[2]))
	}
}

func exportOutcomes(args []string) {
	set := flag.NewFlagSet("outcomes export", flag.ExitOnError)
	dbPath := set.String("db", "", "absolute database path")
	output := set.String("output", "", "new absolute JSON output path")
	_ = set.Parse(args)
	db, closeDB := openDB(*dbPath)
	defer closeDB()
	document, err := outcomes.Export(context.Background(), db)
	if err != nil {
		fail(err)
	}
	if err := writeJSONExclusive(*output, document); err != nil {
		fail(err)
	}
	fmt.Printf("exported %d matches to %s\n", len(document.Reviews), *output)
}

func importOutcomes(args []string) {
	set := flag.NewFlagSet("outcomes import", flag.ExitOnError)
	dbPath := set.String("db", "", "absolute database path")
	input := set.String("input", "", "absolute review JSON path")
	_ = set.Parse(args)
	if *input == "" || !filepath.IsAbs(*input) {
		fail(errors.New("input path must be absolute"))
	}
	data, err := os.ReadFile(*input)
	if err != nil {
		fail(err)
	}
	var document outcomes.Document
	if err := json.Unmarshal(data, &document); err != nil {
		fail(err)
	}
	db, closeDB := openDB(*dbPath)
	defer closeDB()
	result, err := outcomes.Import(context.Background(), db, document)
	if err != nil {
		fail(err)
	}
	encoded, _ := json.Marshal(result)
	fmt.Println(string(encoded))
}

func statusOutcomes(args []string) {
	set := flag.NewFlagSet("outcomes status", flag.ExitOnError)
	dbPath := set.String("db", "", "absolute database path")
	_ = set.Parse(args)
	db, closeDB := openDB(*dbPath)
	defer closeDB()
	status, err := outcomes.GetStatus(context.Background(), db)
	if err != nil {
		fail(err)
	}
	encoded, _ := json.MarshalIndent(status, "", "  ")
	fmt.Println(string(encoded))
}

func openDB(path string) (*sql.DB, func()) {
	if path == "" || !filepath.IsAbs(path) {
		fail(errors.New("db path must be absolute"))
	}
	db, err := database.New(&config.DatabaseConfig{Type: "sqlite", Connection: filepath.Clean(path), BusyTimeoutMS: 5000})
	if err != nil {
		fail(err)
	}
	sqlDatabase, err := db.DB.DB()
	if err != nil {
		fail(err)
	}
	if err := migrations.RequireCurrent(sqlDatabase); err != nil {
		_ = sqlDatabase.Close()
		fail(err)
	}
	return sqlDatabase, func() { _ = sqlDatabase.Close() }
}

func writeJSONExclusive(path string, value any) error {
	if path == "" || !filepath.IsAbs(path) {
		return errors.New("output path must be absolute")
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	ok = true
	return file.Close()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
