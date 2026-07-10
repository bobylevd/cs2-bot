package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"cs2-bot-go/internal/backup"
)

var buildVersion = "dev"

type stringList []string

func (s *stringList) String() string { return fmt.Sprint([]string(*s)) }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "create":
		create(os.Args[2:])
	case "verify":
		verify(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func create(args []string) {
	flags := flag.NewFlagSet("create", flag.ExitOnError)
	source := flags.String("source", "", "absolute path to the live SQLite database")
	output := flags.String("output-dir", "", "absolute private backup directory")
	var artifacts stringList
	flags.Var(&artifacts, "artifact", "absolute path to a forensic/JSON artifact; repeatable")
	_ = flags.Parse(args)
	if !filepath.IsAbs(*source) || !filepath.IsAbs(*output) {
		log.Fatal("--source and --output-dir must be absolute paths")
	}
	for _, artifact := range artifacts {
		if !filepath.IsAbs(artifact) {
			log.Fatalf("--artifact must be absolute: %s", artifact)
		}
	}
	manifestPath, manifest, err := backup.Create(context.Background(), backup.Options{
		SourceDB: *source, OutputDir: *output, Artifacts: artifacts, ToolVersion: buildVersion,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("manifest=%s artifacts=%d verified=true\n", manifestPath, len(manifest.Artifacts))
}

func verify(args []string) {
	flags := flag.NewFlagSet("verify", flag.ExitOnError)
	manifest := flags.String("manifest", "", "absolute manifest path")
	_ = flags.Parse(args)
	if !filepath.IsAbs(*manifest) {
		log.Fatal("--manifest must be absolute")
	}
	if err := backup.Verify(*manifest); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("manifest=%s verified=true\n", filepath.Clean(*manifest))
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: backup create --source ABS_DB --output-dir ABS_DIR [--artifact ABS_FILE ...]")
	fmt.Fprintln(os.Stderr, "       backup verify --manifest ABS_MANIFEST")
}
