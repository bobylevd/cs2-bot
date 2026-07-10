package outcomes

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const DocumentVersion = 1

type Document struct {
	Version int      `json:"version"`
	Reviews []Review `json:"reviews"`
}

type Review struct {
	MatchID           uint      `json:"match_id"`
	Status            string    `json:"status"`
	Team1Name         string    `json:"team_1_name"`
	Team2Name         string    `json:"team_2_name"`
	Team1Score        int       `json:"team_1_score"`
	Team2Score        int       `json:"team_2_score"`
	Winner            string    `json:"winner"`
	Completed         bool      `json:"completed"`
	EvidenceReference string    `json:"evidence_reference"`
	Reviewer          string    `json:"reviewer"`
	ReviewedAt        time.Time `json:"reviewed_at"`
	LegacyTeam1Name   string    `json:"legacy_team_1_name"`
	LegacyTeam2Name   string    `json:"legacy_team_2_name"`
	LegacyTeam1Score  int       `json:"legacy_team_1_score"`
	LegacyTeam2Score  int       `json:"legacy_team_2_score"`
	LegacyWinner      string    `json:"legacy_winner"`
}

type ImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped_exact_duplicates"`
}

type Status struct {
	TotalMatches   int            `json:"total_matches"`
	RatingEligible int            `json:"rating_eligible"`
	ByStatus       map[string]int `json:"by_status"`
}

var allowedStatuses = map[string]bool{
	"verified": true, "manually_verified": true, "incomplete": true,
	"conflict": true, "outcome_unknown": true,
}

func Export(ctx context.Context, db *sql.DB) (*Document, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, team1_name, team2_name, team1_score, team2_score, winner, completed,
		COALESCE(legacy_team1_name, team1_name), COALESCE(legacy_team2_name, team2_name),
		COALESCE(legacy_team1_score, team1_score), COALESCE(legacy_team2_score, team2_score), COALESCE(legacy_winner, winner)
		FROM matches ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	document := &Document{Version: DocumentVersion}
	for rows.Next() {
		var review Review
		if err := rows.Scan(&review.MatchID, &review.Team1Name, &review.Team2Name, &review.Team1Score, &review.Team2Score,
			&review.Winner, &review.Completed, &review.LegacyTeam1Name, &review.LegacyTeam2Name,
			&review.LegacyTeam1Score, &review.LegacyTeam2Score, &review.LegacyWinner); err != nil {
			return nil, err
		}
		review.Status = "outcome_unknown"
		var reviewedAt sql.NullTime
		err := db.QueryRowContext(ctx, `SELECT status, team1_name, team2_name, team1_score, team2_score, winner,
			completed, evidence_reference, reviewer, reviewed_at FROM outcome_reviews WHERE match_id=? ORDER BY id DESC LIMIT 1`, review.MatchID).
			Scan(&review.Status, &review.Team1Name, &review.Team2Name, &review.Team1Score, &review.Team2Score,
				&review.Winner, &review.Completed, &review.EvidenceReference, &review.Reviewer, &reviewedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if reviewedAt.Valid {
			review.ReviewedAt = reviewedAt.Time
		}
		document.Reviews = append(document.Reviews, review)
	}
	return document, rows.Err()
}

func Import(ctx context.Context, db *sql.DB, document Document) (result ImportResult, resultErr error) {
	if document.Version != DocumentVersion {
		return result, fmt.Errorf("unsupported review document version %d", document.Version)
	}
	if len(document.Reviews) == 0 {
		return result, errors.New("review document is empty")
	}
	seenMatches := make(map[uint]bool)
	for _, review := range document.Reviews {
		if seenMatches[review.MatchID] {
			return result, fmt.Errorf("match %d occurs more than once in the review document", review.MatchID)
		}
		seenMatches[review.MatchID] = true
		if err := validateReview(review); err != nil {
			return result, fmt.Errorf("match %d: %w", review.MatchID, err)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, review := range document.Reviews {
		var matchExists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM matches WHERE id=?`, review.MatchID).Scan(&matchExists); err != nil {
			return result, err
		}
		if matchExists != 1 {
			return result, fmt.Errorf("match %d does not exist", review.MatchID)
		}
		hash, err := reviewHash(review)
		if err != nil {
			return result, err
		}
		var duplicate int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM outcome_reviews WHERE input_sha256=?`, hash).Scan(&duplicate); err != nil {
			return result, err
		}
		if duplicate != 0 {
			result.Skipped++
			continue
		}
		var previous sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(id) FROM outcome_reviews WHERE match_id=?`, review.MatchID).Scan(&previous); err != nil {
			return result, err
		}
		var previousValue any
		if previous.Valid {
			previousValue = previous.Int64
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO outcome_reviews(
			match_id, previous_review_id, input_sha256, status, team1_name, team2_name, team1_score, team2_score,
			winner, completed, evidence_reference, reviewer, reviewed_at, created_at
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, review.MatchID, previousValue, hash, review.Status,
			review.Team1Name, review.Team2Name, review.Team1Score, review.Team2Score, review.Winner, review.Completed,
			review.EvidenceReference, review.Reviewer, review.ReviewedAt.UTC(), time.Now().UTC()); err != nil {
			return result, err
		}
		eligible := (review.Status == "verified" || review.Status == "manually_verified") && review.Completed
		if _, err := tx.ExecContext(ctx, `UPDATE matches SET team1_name=?, team2_name=?, team1_score=?, team2_score=?,
			winner=?, completed=?, rating_eligible=?, data_quality=?, verification_method=?, corrected_at=? WHERE id=?`,
			review.Team1Name, review.Team2Name, review.Team1Score, review.Team2Score, review.Winner,
			review.Completed, eligible, review.Status, "outcome_review", time.Now().UTC(), review.MatchID); err != nil {
			return result, err
		}
		result.Imported++
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	if _, err := GetStatus(ctx, db); err != nil {
		return result, err
	}
	return result, nil
}

func GetStatus(ctx context.Context, db *sql.DB) (Status, error) {
	status := Status{ByStatus: make(map[string]int)}
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(r.status, 'outcome_unknown'), COUNT(*),
		SUM(CASE WHEN m.rating_eligible THEN 1 ELSE 0 END)
		FROM matches m LEFT JOIN outcome_reviews r ON r.id=(SELECT MAX(r2.id) FROM outcome_reviews r2 WHERE r2.match_id=m.id)
		GROUP BY COALESCE(r.status, 'outcome_unknown')`)
	if err != nil {
		return status, err
	}
	for rows.Next() {
		var name string
		var count, eligible int
		if err := rows.Scan(&name, &count, &eligible); err != nil {
			_ = rows.Close()
			return status, err
		}
		status.ByStatus[name] = count
		status.TotalMatches += count
		status.RatingEligible += eligible
	}
	if err := rows.Close(); err != nil {
		return status, err
	}
	var violations int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM matches m WHERE m.rating_eligible=1 AND NOT EXISTS (
		SELECT 1 FROM outcome_reviews r WHERE r.id=(SELECT MAX(r2.id) FROM outcome_reviews r2 WHERE r2.match_id=m.id)
		AND r.status IN ('verified','manually_verified') AND r.completed=1)`).Scan(&violations); err != nil {
		return status, err
	}
	if violations != 0 {
		return status, fmt.Errorf("%d rating-eligible matches lack a verified latest review", violations)
	}
	return status, nil
}

func validateReview(review Review) error {
	if review.MatchID == 0 {
		return errors.New("match_id must be positive")
	}
	if !allowedStatuses[review.Status] {
		allowed := make([]string, 0, len(allowedStatuses))
		for status := range allowedStatuses {
			allowed = append(allowed, status)
		}
		sort.Strings(allowed)
		return fmt.Errorf("invalid status %q (allowed: %s)", review.Status, strings.Join(allowed, ", "))
	}
	if review.Team1Name == "" || review.Team2Name == "" || review.Team1Score < 0 || review.Team2Score < 0 {
		return errors.New("team names and non-negative scores are required")
	}
	if review.Winner != "team_1" && review.Winner != "team_2" && review.Winner != "draw" && review.Winner != "unknown" {
		return fmt.Errorf("invalid winner %q", review.Winner)
	}
	verified := review.Status == "verified" || review.Status == "manually_verified"
	if verified {
		if !review.Completed || review.EvidenceReference == "" || review.Reviewer == "" || review.ReviewedAt.IsZero() {
			return errors.New("verified reviews require completed=true, evidence_reference, reviewer, and reviewed_at")
		}
		if review.Winner == "unknown" {
			return errors.New("verified review cannot have an unknown winner")
		}
		if (review.Winner == "team_1" && review.Team1Score <= review.Team2Score) ||
			(review.Winner == "team_2" && review.Team2Score <= review.Team1Score) ||
			(review.Winner == "draw" && review.Team1Score != review.Team2Score) {
			return errors.New("winner is inconsistent with the reviewed scores")
		}
	}
	return nil
}

func reviewHash(review Review) (string, error) {
	data, err := json.Marshal(review)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
