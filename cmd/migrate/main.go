package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"cs2-bot-go/internal/reconcile"
)

func main() {
	var opts reconcile.Options
	flag.StringVar(&opts.Source, "source", "", "absolute path to the canonical legacy SQLite database")
	flag.StringVar(&opts.Target, "target", "", "absolute path to a new staging SQLite database")
	flag.StringVar(&opts.Mode, "mode", "dry-run", "dry-run or commit")
	flag.StringVar(&opts.Report, "report", "", "absolute JSON report path (required for commit)")
	flag.StringVar(&opts.AuxiliaryJSON, "aux-json", "", "optional absolute path to legacy parser JSON")
	flag.StringVar(&opts.BackupManifest, "backup-manifest", "", "optional absolute path to a verified backup manifest")
	flag.Parse()

	report, err := reconcile.Run(context.Background(), opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "reconciliation failed:", err)
		os.Exit(1)
	}
	if opts.Mode == reconcile.ModeDryRun {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "encode report:", err)
			os.Exit(1)
		}
		fmt.Println(string(encoded))
		return
	}
	fmt.Printf("staging database created and validated: %s\nreport: %s\n", opts.Target, opts.Report)
}
