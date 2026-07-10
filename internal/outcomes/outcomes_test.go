package outcomes

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"github.com/stretchr/testify/require"

	"cs2-bot-go/internal/migrations"
)

func TestUnknownCannotRateAndVerifiedImportIsIdempotent(t *testing.T) {
	db := outcomeTestDB(t)
	status, err := GetStatus(context.Background(), db)
	require.NoError(t, err)
	require.Equal(t, map[string]int{"outcome_unknown": 1}, status.ByStatus)
	require.Zero(t, status.RatingEligible)
	_, err = db.Exec(`INSERT INTO rating_events(rating_system_id,match_id,player_id,participant_id,mean_before,mean_after,
		uncertainty_before,uncertainty_after,display_before,display_after,predicted_win,input_snapshot,created_at)
		VALUES(1,1,1,1,0,0,0,0,0,0,0.5,'{}',CURRENT_TIMESTAMP)`)
	require.ErrorContains(t, err, "eligible completed match")

	document, err := Export(context.Background(), db)
	require.NoError(t, err)
	require.Len(t, document.Reviews, 1)
	review := &document.Reviews[0]
	review.Status = "manually_verified"
	review.Completed = true
	review.Winner = "team_1"
	review.EvidenceReference = "sha256:demo-evidence"
	review.Reviewer = "reviewer"
	review.ReviewedAt = time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)

	result, err := Import(context.Background(), db, *document)
	require.NoError(t, err)
	require.Equal(t, 1, result.Imported)
	result, err = Import(context.Background(), db, *document)
	require.NoError(t, err)
	require.Equal(t, 1, result.Skipped)
	status, err = GetStatus(context.Background(), db)
	require.NoError(t, err)
	require.Equal(t, 1, status.RatingEligible)
	require.Equal(t, map[string]int{"manually_verified": 1}, status.ByStatus)
}

func TestInvalidVerifiedReviewRollsBackBatch(t *testing.T) {
	db := outcomeTestDB(t)
	document, err := Export(context.Background(), db)
	require.NoError(t, err)
	document.Reviews[0].Status = "verified"
	document.Reviews[0].Completed = true
	document.Reviews[0].Winner = "team_2"
	document.Reviews[0].EvidenceReference = "evidence"
	document.Reviews[0].Reviewer = "reviewer"
	document.Reviews[0].ReviewedAt = time.Now()
	_, err = Import(context.Background(), db, *document)
	require.ErrorContains(t, err, "inconsistent")
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM outcome_reviews`).Scan(&count))
	require.Zero(t, count)
}

func outcomeTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "outcomes.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys%281%29")
	require.NoError(t, err)
	require.NoError(t, migrations.Up(context.Background(), db))
	_, err = db.Exec(`INSERT INTO matches(id,date_time,map_name,team1_name,team2_name,team1_score,team2_score,winner,
		demo_filename,completed,rating_eligible,data_quality,verification_method,timestamp_provenance)
		VALUES(1,'2024-01-01','de_test','A','B',13,10,'team_1','one.dem',0,0,'unverified','','legacy')`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE matches SET legacy_team1_name=team1_name,legacy_team2_name=team2_name,
		legacy_team1_score=team1_score,legacy_team2_score=team2_score,legacy_winner=winner`)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
