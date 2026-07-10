package backup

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
	"sort"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

const ManifestVersion = 1

type Options struct {
	SourceDB    string
	OutputDir   string
	Artifacts   []string
	ToolVersion string
	Now         func() time.Time
}

type Manifest struct {
	Version     int        `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	ToolVersion string     `json:"tool_version"`
	Artifacts   []Artifact `json:"artifacts"`
}

type Artifact struct {
	Role                 string            `json:"role"`
	SourcePath           string            `json:"source_path"`
	BackupPath           string            `json:"backup_path"`
	SourceModifiedAt     time.Time         `json:"source_modified_at"`
	BackupModifiedAt     time.Time         `json:"backup_modified_at"`
	SizeBytes            int64             `json:"size_bytes"`
	SHA256               string            `json:"sha256"`
	Integrity            string            `json:"integrity,omitempty"`
	ForeignKeyViolations int               `json:"foreign_key_violations,omitempty"`
	Tables               map[string]int    `json:"tables,omitempty"`
	SchemaSQL            map[string]string `json:"schema_sql,omitempty"`
	MinMatchDate         string            `json:"min_match_date,omitempty"`
	MaxMatchDate         string            `json:"max_match_date,omitempty"`
}

func Create(ctx context.Context, opts Options) (string, *Manifest, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	source, err := requireAbsoluteFile(opts.SourceDB)
	if err != nil {
		return "", nil, fmt.Errorf("source database: %w", err)
	}
	outputDir, err := requireAbsoluteDir(opts.OutputDir)
	if err != nil {
		return "", nil, fmt.Errorf("output directory: %w", err)
	}
	if samePath(source, outputDir) {
		return "", nil, errors.New("source database and output directory resolve to the same path")
	}
	if err := os.MkdirAll(outputDir, 0o700); err != nil {
		return "", nil, fmt.Errorf("create output directory: %w", err)
	}

	stamp := opts.Now().UTC().Format("20060102T150405Z")
	manifest := &Manifest{Version: ManifestVersion, CreatedAt: opts.Now().UTC(), ToolVersion: opts.ToolVersion}

	dbName := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	destination := filepath.Join(outputDir, dbName+"-"+stamp+".db")
	artifact, err := onlineSQLiteBackup(ctx, source, destination)
	if err != nil {
		return "", nil, err
	}
	manifest.Artifacts = append(manifest.Artifacts, artifact)

	for i, input := range opts.Artifacts {
		path, err := requireAbsoluteFile(input)
		if err != nil {
			return "", nil, fmt.Errorf("artifact %d: %w", i+1, err)
		}
		name := fmt.Sprintf("artifact-%02d-%s", i+1, filepath.Base(path))
		copied, err := byteCopyArtifact(path, filepath.Join(outputDir, name))
		if err != nil {
			return "", nil, err
		}
		manifest.Artifacts = append(manifest.Artifacts, copied)
	}

	manifestPath := filepath.Join(outputDir, "manifest-"+stamp+".json")
	if err := writeJSONAtomic(manifestPath, manifest); err != nil {
		return "", nil, err
	}
	if err := Verify(manifestPath); err != nil {
		return "", nil, fmt.Errorf("verify created manifest: %w", err)
	}
	return manifestPath, manifest, nil
}

func Verify(manifestPath string) error {
	path, err := requireAbsoluteFile(manifestPath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if manifest.Version != ManifestVersion {
		return fmt.Errorf("unsupported manifest version %d", manifest.Version)
	}
	if len(manifest.Artifacts) == 0 {
		return errors.New("manifest has no artifacts")
	}
	for _, artifact := range manifest.Artifacts {
		hash, size, err := hashFile(artifact.BackupPath)
		if err != nil {
			return fmt.Errorf("verify %s: %w", artifact.BackupPath, err)
		}
		if hash != artifact.SHA256 || size != artifact.SizeBytes {
			return fmt.Errorf("checksum/size mismatch for %s", artifact.BackupPath)
		}
		if artifact.Role == "sqlite-online-backup" {
			inspection, err := inspectSQLite(context.Background(), artifact.BackupPath)
			if err != nil {
				return fmt.Errorf("inspect backup %s: %w", artifact.BackupPath, err)
			}
			if !strings.EqualFold(inspection.Integrity, "ok") {
				return fmt.Errorf("backup integrity failed for %s: %s", artifact.BackupPath, inspection.Integrity)
			}
		}
	}
	return nil
}

func onlineSQLiteBackup(ctx context.Context, source, destination string) (Artifact, error) {
	if samePath(source, destination) {
		return Artifact{}, errors.New("source and backup paths are identical")
	}
	if _, err := os.Stat(destination); err == nil {
		return Artifact{}, fmt.Errorf("backup destination already exists: %s", destination)
	} else if !os.IsNotExist(err) {
		return Artifact{}, err
	}

	sourceHashBefore, _, err := hashFile(source)
	if err != nil {
		return Artifact{}, fmt.Errorf("hash source before backup: %w", err)
	}

	partial := destination + ".partial"
	_ = os.Remove(partial)
	defer os.Remove(partial)

	db, err := sql.Open("sqlite", readOnlyDSN(source))
	if err != nil {
		return Artifact{}, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return Artifact{}, fmt.Errorf("open source read-only: %w", err)
	}
	inspection, err := inspectSQLiteDB(ctx, db)
	if err != nil {
		return Artifact{}, err
	}
	if !strings.EqualFold(inspection.Integrity, "ok") {
		return Artifact{}, fmt.Errorf("source integrity failed: %s", inspection.Integrity)
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, partial); err != nil {
		return Artifact{}, fmt.Errorf("SQLite online backup: %w", err)
	}
	if err := db.Close(); err != nil {
		return Artifact{}, err
	}

	sourceHashAfter, _, err := hashFile(source)
	if err != nil {
		return Artifact{}, fmt.Errorf("hash source after backup: %w", err)
	}
	if sourceHashBefore != sourceHashAfter {
		return Artifact{}, errors.New("source database changed during backup; stop writers and retry")
	}
	if err := os.Rename(partial, destination); err != nil {
		return Artifact{}, fmt.Errorf("promote backup: %w", err)
	}
	hash, size, err := hashFile(destination)
	if err != nil {
		return Artifact{}, err
	}
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return Artifact{}, err
	}
	backupInfo, err := os.Stat(destination)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{
		Role:                 "sqlite-online-backup",
		SourcePath:           source,
		BackupPath:           destination,
		SizeBytes:            size,
		SourceModifiedAt:     sourceInfo.ModTime().UTC(),
		BackupModifiedAt:     backupInfo.ModTime().UTC(),
		SHA256:               hash,
		Integrity:            inspection.Integrity,
		ForeignKeyViolations: inspection.ForeignKeyViolations,
		Tables:               inspection.Tables,
		SchemaSQL:            inspection.SchemaSQL,
		MinMatchDate:         inspection.MinMatchDate,
		MaxMatchDate:         inspection.MaxMatchDate,
	}, nil
}

func byteCopyArtifact(source, destination string) (Artifact, error) {
	if samePath(source, destination) {
		return Artifact{}, errors.New("artifact source and destination are identical")
	}
	if _, err := os.Stat(destination); err == nil {
		return Artifact{}, fmt.Errorf("artifact destination already exists: %s", destination)
	} else if !os.IsNotExist(err) {
		return Artifact{}, err
	}

	before, size, err := hashFile(source)
	if err != nil {
		return Artifact{}, err
	}
	in, err := os.Open(source)
	if err != nil {
		return Artifact{}, err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Artifact{}, err
	}
	ok := false
	defer func() {
		_ = out.Close()
		if !ok {
			_ = os.Remove(destination)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return Artifact{}, err
	}
	if err := out.Sync(); err != nil {
		return Artifact{}, err
	}
	if err := out.Close(); err != nil {
		return Artifact{}, err
	}
	afterSource, _, err := hashFile(source)
	if err != nil {
		return Artifact{}, err
	}
	afterDestination, destinationSize, err := hashFile(destination)
	if err != nil {
		return Artifact{}, err
	}
	if before != afterSource || before != afterDestination || size != destinationSize {
		return Artifact{}, errors.New("artifact changed or copy checksum did not match")
	}
	ok = true
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return Artifact{}, err
	}
	backupInfo, err := os.Stat(destination)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{Role: "byte-copy", SourcePath: source, BackupPath: destination,
		SourceModifiedAt: sourceInfo.ModTime().UTC(), BackupModifiedAt: backupInfo.ModTime().UTC(),
		SizeBytes: size, SHA256: before}, nil
}

type sqliteInspection struct {
	Integrity            string
	ForeignKeyViolations int
	Tables               map[string]int
	SchemaSQL            map[string]string
	MinMatchDate         string
	MaxMatchDate         string
}

func inspectSQLite(ctx context.Context, path string) (sqliteInspection, error) {
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return sqliteInspection{}, err
	}
	defer db.Close()
	return inspectSQLiteDB(ctx, db)
}

func inspectSQLiteDB(ctx context.Context, db *sql.DB) (sqliteInspection, error) {
	result := sqliteInspection{Tables: map[string]int{}, SchemaSQL: map[string]string{}}
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result.Integrity); err != nil {
		return result, err
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		result.ForeignKeyViolations++
	}
	if err := rows.Close(); err != nil {
		return result, err
	}

	tableRows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return result, err
	}
	var tables []string
	for tableRows.Next() {
		var name string
		if err := tableRows.Scan(&name); err != nil {
			return result, err
		}
		tables = append(tables, name)
	}
	if err := tableRows.Close(); err != nil {
		return result, err
	}
	sort.Strings(tables)
	for _, name := range tables {
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+quoted).Scan(&count); err != nil {
			return result, err
		}
		result.Tables[name] = count
	}
	schemaRows, err := db.QueryContext(ctx, `SELECT type || ':' || name, sql FROM sqlite_master WHERE sql IS NOT NULL ORDER BY type, name`)
	if err != nil {
		return result, err
	}
	for schemaRows.Next() {
		var name, statement string
		if err := schemaRows.Scan(&name, &statement); err != nil {
			_ = schemaRows.Close()
			return result, err
		}
		result.SchemaSQL[name] = statement
	}
	if err := schemaRows.Close(); err != nil {
		return result, err
	}
	if _, ok := result.Tables["matches"]; ok {
		var minDate, maxDate sql.NullString
		if err := db.QueryRowContext(ctx, `SELECT MIN(date_time), MAX(date_time) FROM matches`).Scan(&minDate, &maxDate); err != nil {
			return result, err
		}
		result.MinMatchDate = minDate.String
		result.MaxMatchDate = maxDate.String
	}
	return result, nil
}

func readOnlyDSN(path string) string {
	return fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout%%285000%%29", filepath.ToSlash(path))
}

func requireAbsoluteFile(path string) (string, error) {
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
	return path, nil
}

func requireAbsoluteDir(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("path must be absolute")
	}
	return filepath.Clean(path), nil
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	partial := path + ".partial"
	if err := os.WriteFile(partial, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(partial, path); err != nil {
		_ = os.Remove(partial)
		return err
	}
	return nil
}
