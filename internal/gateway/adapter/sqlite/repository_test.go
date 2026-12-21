package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
	"github.com/Ararat25/fizbuild/internal/platform/sqlitex"
)

const (
	firstID    = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	secondID   = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	thirdID    = "00000000-0000-0000-0000-000000000001"
	missingID  = "00000000-0000-0000-0000-000000000002"
	artifactID = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"
)

func openTestRepository(t *testing.T) (*Repository, *sql.DB) {
	t.Helper()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "gateway.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})
	repo, err := New(db)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return repo, db
}

func sampleSubmission(id, assignmentID string, submittedAt time.Time) domain.Submission {
	return domain.Submission{
		ID:           id,
		StudentID:    "ivanov.ia",
		AssignmentID: assignmentID,
		ArtifactID:   artifactID,
		Filename:     "work.zip",
		SizeBytes:    42,
		SubmittedAt:  submittedAt,
	}
}

func TestRepositoryCreateAndGet(t *testing.T) {
	repo, _ := openTestRepository(t)
	ctx := context.Background()
	want := sampleSubmission(firstID, "hw2-rest", time.Date(2026, 12, 20, 10, 15, 30, 123456789, time.UTC))

	if err := repo.Create(ctx, want); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	got, err := repo.Get(ctx, firstID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}
}

func TestRepositoryGetNotFound(t *testing.T) {
	repo, _ := openTestRepository(t)

	_, err := repo.Get(context.Background(), missingID)
	if !errors.Is(err, domain.ErrSubmissionNotFound) {
		t.Fatalf("Get() error = %v, want ErrSubmissionNotFound", err)
	}
}

func TestRepositoryListByAssignment(t *testing.T) {
	repo, _ := openTestRepository(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	submissions := []domain.Submission{
		sampleSubmission(firstID, "hw2-rest", base),
		sampleSubmission(secondID, "hw2-rest", base.Add(2*time.Minute)),
		sampleSubmission(thirdID, "hw2-rest", base.Add(time.Minute)),
		sampleSubmission(missingID, "hw3", base.Add(3*time.Minute)),
	}
	for _, submission := range submissions {
		if err := repo.Create(ctx, submission); err != nil {
			t.Fatalf("Create(%q) error = %v", submission.ID, err)
		}
	}

	got, err := repo.ListByAssignment(ctx, "hw2-rest")
	if err != nil {
		t.Fatalf("ListByAssignment() error = %v", err)
	}
	wantIDs := []string{secondID, thirdID, firstID}
	if len(got) != len(wantIDs) {
		t.Fatalf("len(submissions) = %d, want %d: %+v", len(got), len(wantIDs), got)
	}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Errorf("submissions[%d].ID = %q, want %q", i, got[i].ID, id)
		}
	}
}

func TestRepositoryListByAssignmentEmpty(t *testing.T) {
	repo, _ := openTestRepository(t)

	got, err := repo.ListByAssignment(context.Background(), "unknown")
	if err != nil {
		t.Fatalf("ListByAssignment() error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("ListByAssignment() = %#v, want empty non-nil slice", got)
	}
}

func TestRepositorySchemaIsIdempotent(t *testing.T) {
	repo, db := openTestRepository(t)
	if _, err := New(db); err != nil {
		t.Fatalf("second New() error = %v", err)
	}
	fixed := time.Date(2026, 12, 20, 10, 15, 30, 0, time.UTC)
	if err := repo.Create(context.Background(), sampleSubmission(firstID, "hw2-rest", fixed)); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
}

func TestRepositoryDatabaseErrors(t *testing.T) {
	repo, db := openTestRepository(t)
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	ctx := context.Background()
	fixed := time.Date(2026, 12, 20, 10, 15, 30, 0, time.UTC)

	if err := repo.Create(ctx, sampleSubmission(firstID, "hw2-rest", fixed)); err == nil {
		t.Error("Create() on closed db returned nil error")
	}
	if _, err := repo.Get(ctx, firstID); err == nil || errors.Is(err, domain.ErrSubmissionNotFound) {
		t.Errorf("Get() on closed db error = %v, want non-not-found error", err)
	}
	if _, err := repo.ListByAssignment(ctx, "hw2-rest"); err == nil {
		t.Error("ListByAssignment() on closed db returned nil error")
	}
}
