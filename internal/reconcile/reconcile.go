package reconcile

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"

	"cs2-bot-go/internal/backup"
	"cs2-bot-go/internal/migrations"
)

const (
	ModeDryRun = "dry-run"
	ModeCommit = "commit"
)

type Options struct {
	Source         string
	Target         string
	Mode           string
	Report         string
	AuxiliaryJSON  string
	BackupManifest string
	ToolVersion    string
	Now            func() time.Time
}

type Report struct {
	Version          int                 `json:"version"`
	Mode             string              `json:"mode"`
	CreatedAt        time.Time           `json:"created_at"`
	ToolVersion      string              `json:"tool_version"`
	Source           FileEvidence        `json:"source"`
	Target           *FileEvidence       `json:"target,omitempty"`
	Tables           map[string]int      `json:"tables"`
	Auxiliary        []AuxiliaryEvidence `json:"auxiliary,omitempty"`
	Classifications  map[string]int      `json:"classifications"`
	Warnings         []string            `json:"warnings"`
	SchemaVersion    int                 `json:"schema_version,omitempty"`
	SourceUnmodified bool                `json:"source_unmodified"`
	PlanSHA256       string              `json:"plan_sha256"`
}

type FileEvidence struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

type AuxiliaryEvidence struct {
	Kind        string `json:"kind"`
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	EntryCount  int    `json:"entry_count,omitempty"`
	Disposition string `json:"disposition"`
}

func Run(ctx context.Context, opts Options) (_ *Report, resultErr error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	paths, err := validateOptions(opts)
	if err != nil {
		return nil, err
	}

	sourceBefore, err := evidence(paths.source)
	if err != nil {
		return nil, fmt.Errorf("inspect source: %w", err)
	}
	sourceDB, err := sql.Open("sqlite", readOnlyDSN(paths.source))
	if err != nil {
		return nil, err
	}
	defer sourceDB.Close()
	if err := sourceDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("open source read-only: %w", err)
	}
	if err := requireIntegrity(ctx, sourceDB); err != nil {
		return nil, fmt.Errorf("source validation: %w", err)
	}
	tables, err := tableCounts(ctx, sourceDB)
	if err != nil {
		return nil, err
	}

	report := &Report{
		Version: 1, Mode: opts.Mode, CreatedAt: opts.Now().UTC(), ToolVersion: opts.ToolVersion,
		Source: sourceBefore, Tables: tables,
		Classifications: map[string]int{
			"canonical_players": tables["players"], "canonical_matches": tables["matches"],
			"canonical_stats": tables["player_match_stats"],
		},
		Warnings: []string{
			"Legacy T/CT team and winner fields are preserved but unverified.",
			"No historical match is rating-eligible until outcome reconciliation records evidence.",
		},
	}
	if paths.auxJSON != "" {
		aux, err := inspectJSON(paths.auxJSON)
		if err != nil {
			return nil, fmt.Errorf("inspect auxiliary JSON: %w", err)
		}
		report.Auxiliary = append(report.Auxiliary, aux)
		report.Classifications["auxiliary_needs_review"] = aux.EntryCount
		if aux.EntryCount >= 25 {
			report.Classifications["quarantined_json_entry_25"] = 1
		}
	}
	if paths.manifest != "" {
		if err := backup.Verify(paths.manifest); err != nil {
			return nil, fmt.Errorf("backup manifest verification: %w", err)
		}
		manifestEvidence, err := evidence(paths.manifest)
		if err != nil {
			return nil, err
		}
		report.Auxiliary = append(report.Auxiliary, AuxiliaryEvidence{
			Kind: "backup-manifest", Path: manifestEvidence.Path, SHA256: manifestEvidence.SHA256,
			SizeBytes: manifestEvidence.SizeBytes, Disposition: "verified_input_evidence",
		})
	}

	if opts.Mode == ModeCommit {
		created := false
		defer func() {
			if resultErr != nil && created {
				_ = os.Remove(paths.target)
			}
		}()
		if _, err := sourceDB.ExecContext(ctx, `VACUUM INTO ?`, paths.target); err != nil {
			return nil, fmt.Errorf("create staging database: %w", err)
		}
		created = true
		targetDB, err := sql.Open("sqlite", writableDSN(paths.target))
		if err != nil {
			return nil, err
		}
		if err := migrations.Up(ctx, targetDB); err != nil {
			_ = targetDB.Close()
			return nil, fmt.Errorf("migrate staging database: %w", err)
		}
		if err := requireIntegrity(ctx, targetDB); err != nil {
			_ = targetDB.Close()
			return nil, fmt.Errorf("validate staging database: %w", err)
		}
		if err := compareCanonicalCounts(ctx, targetDB, tables); err != nil {
			_ = targetDB.Close()
			return nil, err
		}
		if err := targetDB.Close(); err != nil {
			return nil, err
		}
		targetEvidence, err := evidence(paths.target)
		if err != nil {
			return nil, err
		}
		report.Target = &targetEvidence
		report.SchemaVersion = migrations.CurrentVersion
	}

	sourceAfter, err := evidence(paths.source)
	if err != nil {
		return nil, err
	}
	report.SourceUnmodified = sourceBefore.SHA256 == sourceAfter.SHA256 && sourceBefore.SizeBytes == sourceAfter.SizeBytes
	if !report.SourceUnmodified {
		return nil, errors.New("source changed during reconciliation; discard output and retry with writers stopped")
	}
	report.PlanSHA256, err = planHash(report)
	if err != nil {
		return nil, err
	}
	if opts.Mode == ModeCommit {
		if err := writeJSONExclusive(paths.report, report); err != nil {
			return nil, err
		}
	}
	return report, nil
}

type validatedPaths struct{ source, target, report, auxJSON, manifest string }

func validateOptions(opts Options) (validatedPaths, error) {
	if opts.Mode != ModeDryRun && opts.Mode != ModeCommit {
		return validatedPaths{}, fmt.Errorf("mode must be %q or %q", ModeDryRun, ModeCommit)
	}
	source, err := existingAbsoluteFile(opts.Source)
	if err != nil {
		return validatedPaths{}, fmt.Errorf("source: %w", err)
	}
	if opts.Target != "" && filepath.IsAbs(opts.Target) && sameResolvedPath(source, filepath.Clean(opts.Target)) {
		return validatedPaths{}, errors.New("source and target resolve to the same path")
	}
	target, err := newAbsoluteFile(opts.Target)
	if err != nil {
		return validatedPaths{}, fmt.Errorf("target: %w", err)
	}
	if sameResolvedPath(source, target) {
		return validatedPaths{}, errors.New("source and target resolve to the same path")
	}
	result := validatedPaths{source: source, target: target}
	if opts.Mode == ModeCommit {
		report, err := newAbsoluteFile(opts.Report)
		if err != nil {
			return validatedPaths{}, fmt.Errorf("report: %w", err)
		}
		if sameResolvedPath(source, report) || sameResolvedPath(target, report) {
			return validatedPaths{}, errors.New("report path aliases a database path")
		}
		result.report = report
	}
	if opts.AuxiliaryJSON != "" {
		result.auxJSON, err = existingAbsoluteFile(opts.AuxiliaryJSON)
		if err != nil {
			return validatedPaths{}, fmt.Errorf("aux-json: %w", err)
		}
	}
	if opts.BackupManifest != "" {
		result.manifest, err = existingAbsoluteFile(opts.BackupManifest)
		if err != nil {
			return validatedPaths{}, fmt.Errorf("backup-manifest: %w", err)
		}
	}
	return result, nil
}

func existingAbsoluteFile(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("path must be absolute")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("path is a directory")
	}
	return resolvePath(path)
}

func newAbsoluteFile(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("path must be absolute")
	}
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); err == nil {
		return "", errors.New("path already exists; choose a new staging path")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent, err := resolvePath(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("resolve parent directory: %w", err)
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func resolvePath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Clean(resolved), nil
	}
	// Some restricted Windows environments deny reparse-point inspection even
	// for ordinary files. Clean absolute paths still catch direct aliases there.
	if errors.Is(err, os.ErrPermission) {
		return filepath.Clean(path), nil
	}
	return "", err
}

func sameResolvedPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func evidence(path string) (FileEvidence, error) {
	f, err := os.Open(path)
	if err != nil {
		return FileEvidence{}, err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return FileEvidence{}, err
	}
	return FileEvidence{Path: path, SHA256: hex.EncodeToString(h.Sum(nil)), SizeBytes: size}, nil
}

func inspectJSON(path string) (AuxiliaryEvidence, error) {
	fileEvidence, err := evidence(path)
	if err != nil {
		return AuxiliaryEvidence{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return AuxiliaryEvidence{}, err
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return AuxiliaryEvidence{}, errors.New("legacy parser JSON must be a top-level array")
	}
	return AuxiliaryEvidence{Kind: "legacy-parser-json", Path: path, SHA256: fileEvidence.SHA256,
		SizeBytes: fileEvidence.SizeBytes, EntryCount: len(entries), Disposition: "needs_review_not_imported"}, nil
}

func requireIntegrity(ctx context.Context, db *sql.DB) error {
	var value string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&value); err != nil {
		return err
	}
	if !strings.EqualFold(value, "ok") {
		return fmt.Errorf("quick_check failed: %s", value)
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("foreign_key_check found a violation")
	}
	return rows.Err()
}

func tableCounts(ctx context.Context, db *sql.DB) (map[string]int, error) {
	result := make(map[string]int)
	for _, table := range []string{"players", "matches", "player_match_stats"} {
		var exists int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			return nil, err
		}
		if exists == 0 {
			return nil, fmt.Errorf("required legacy table %q is missing", table)
		}
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil {
			return nil, err
		}
		result[table] = count
	}
	return result, nil
}

func compareCanonicalCounts(ctx context.Context, db *sql.DB, expected map[string]int) error {
	actual, err := tableCounts(ctx, db)
	if err != nil {
		return err
	}
	for table, count := range expected {
		if actual[table] != count {
			return fmt.Errorf("canonical count changed for %s: source=%d target=%d", table, count, actual[table])
		}
	}
	return nil
}

func planHash(report *Report) (string, error) {
	clone := *report
	clone.PlanSHA256 = ""
	data, err := json.Marshal(clone)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func writeJSONExclusive(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = f.Close()
		if !ok {
			_ = os.Remove(path)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	ok = true
	return f.Close()
}

func readOnlyDSN(path string) string {
	return fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout%%285000%%29", filepath.ToSlash(path))
}

func writableDSN(path string) string {
	return fmt.Sprintf("file:%s?mode=rw&_pragma=foreign_keys%%281%%29&_pragma=busy_timeout%%285000%%29", filepath.ToSlash(path))
}
