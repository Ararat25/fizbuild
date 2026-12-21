package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
	"github.com/Ararat25/fizbuild/internal/platform/sqlitex"
)

const (
	firstID  = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	secondID = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	thirdID  = "00000000-0000-0000-0000-000000000001"
)

func openTestRepository(t *testing.T) (*Repository, *sql.DB) {
	t.Helper()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "analyze.db"))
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

func sampleReport(id string, success bool) domain.Report {
	return domain.Report{
		SubmissionID: id,
		Success:      success,
		Checks: []domain.CheckResult{
			{Name: domain.CheckNonEmptyFile, Passed: true, Details: "размер файла: 10 байт"},
			{Name: domain.CheckValidZip, Passed: success, Details: "архив открыт"},
		},
		AnalyzedAt: time.Date(2026, 12, 20, 10, 15, 31, 123456789, time.UTC),
	}
}

func TestRepositorySaveAndGet(t *testing.T) {
	repo, _ := openTestRepository(t)
	ctx := context.Background()
	want := sampleReport(firstID, true)

	if err := repo.Save(ctx, want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := repo.Get(ctx, firstID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}
}

func TestRepositoryUpsert(t *testing.T) {
	repo, db := openTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, sampleReport(firstID, true)); err != nil {
		t.Fatalf("first Save() error = %v", err)
	}
	updated := domain.Report{
		SubmissionID: firstID,
		Success:      false,
		Checks: []domain.CheckResult{
			{Name: domain.CheckNonEmptyFile, Passed: false, Details: "файл пустой"},
		},
		AnalyzedAt: time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC),
	}
	if err := repo.Save(ctx, updated); err != nil {
		t.Fatalf("second Save() error = %v", err)
	}

	got, err := repo.Get(ctx, firstID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !reflect.DeepEqual(got, updated) {
		t.Fatalf("Get() = %+v, want %+v", got, updated)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports`).Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("rows count = %d, want 1", count)
	}
}

func TestRepositoryGetNotFound(t *testing.T) {
	repo, _ := openTestRepository(t)

	_, err := repo.Get(context.Background(), firstID)
	if !errors.Is(err, domain.ErrReportNotFound) {
		t.Fatalf("Get() error = %v, want ErrReportNotFound", err)
	}
}

func TestRepositoryGetMany(t *testing.T) {
	repo, _ := openTestRepository(t)
	ctx := context.Background()
	for _, id := range []string{firstID, secondID} {
		if err := repo.Save(ctx, sampleReport(id, id == firstID)); err != nil {
			t.Fatalf("Save(%q) error = %v", id, err)
		}
	}

	got, err := repo.GetMany(ctx, []string{firstID, thirdID, secondID})
	if err != nil {
		t.Fatalf("GetMany() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(reports) = %d, want 2", len(got))
	}
	found := map[string]domain.Report{}
	for _, report := range got {
		found[report.SubmissionID] = report
	}
	if !found[firstID].Success {
		t.Errorf("first report success = false, want true")
	}
	if found[secondID].Success {
		t.Errorf("second report success = true, want false")
	}
	if _, ok := found[thirdID]; ok {
		t.Errorf("unexpected report for missing id %q", thirdID)
	}
}

func TestRepositoryGetManyEmpty(t *testing.T) {
	repo, _ := openTestRepository(t)

	got, err := repo.GetMany(context.Background(), nil)
	if err != nil {
		t.Fatalf("GetMany() error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("GetMany() = %#v, want empty non-nil slice", got)
	}
}

func TestRepositorySchemaIsIdempotent(t *testing.T) {
	repo, db := openTestRepository(t)
	if _, err := New(db); err != nil {
		t.Fatalf("second New() error = %v", err)
	}
	if err := repo.Save(context.Background(), sampleReport(firstID, true)); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
}

func TestRepositoryDatabaseErrors(t *testing.T) {
	repo, db := openTestRepository(t)
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	ctx := context.Background()

	if err := repo.Save(ctx, sampleReport(firstID, true)); err == nil {
		t.Error("Save() on closed db returned nil error")
	}
	if _, err := repo.Get(ctx, firstID); err == nil || errors.Is(err, domain.ErrReportNotFound) {
		t.Errorf("Get() on closed db error = %v, want non-not-found error", err)
	}
	if _, err := repo.GetMany(ctx, []string{firstID}); err == nil {
		t.Error("GetMany() on closed db returned nil error")
	}
}
