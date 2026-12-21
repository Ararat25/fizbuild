package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

const (
	testID    = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	otherID   = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	emptyID   = "00000000-0000-0000-0000-000000000000"
	invalidID = "not-a-uuid"
)

func TestAnalyzeSubmission(t *testing.T) {
	fixedTime := time.Date(2026, 12, 20, 13, 15, 31, 0, time.FixedZone("MSK", 3*60*60))

	t.Run("green report is saved with UTC time", func(t *testing.T) {
		inspector := &fakeInspector{listing: domain.Listing{
			Opened: true,
			Entries: []domain.Entry{
				{Name: "main.go", Size: 10},
				{Name: "README.md", Size: 10},
			},
			ReadmeName:    "README.md",
			ReadmeContent: "1234567890",
		}}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		report, err := uc.Execute(context.Background(), testID, []byte("zip bytes"))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if !report.Success {
			t.Fatalf("report.Success = false, want true; checks = %+v", report.Checks)
		}
		if report.SubmissionID != testID {
			t.Errorf("SubmissionID = %q, want %q", report.SubmissionID, testID)
		}
		if len(report.Checks) != 6 {
			t.Fatalf("len(Checks) = %d, want 6", len(report.Checks))
		}
		if got := report.AnalyzedAt.Location(); got != time.UTC {
			t.Errorf("AnalyzedAt location = %v, want UTC", got)
		}
		if !report.AnalyzedAt.Equal(fixedTime) {
			t.Errorf("AnalyzedAt = %v, want %v", report.AnalyzedAt, fixedTime)
		}
		if reports.saveCalls != 1 {
			t.Fatalf("saveCalls = %d, want 1", reports.saveCalls)
		}
		if saved := reports.items[testID]; saved.SubmissionID != testID || !saved.Success {
			t.Fatalf("saved report = %+v", saved)
		}
	})

	t.Run("empty file produces red report", func(t *testing.T) {
		inspector := &fakeInspector{err: domain.ErrInvalidArchive}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		report, err := uc.Execute(context.Background(), testID, nil)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if report.Success {
			t.Fatal("report.Success = true, want false")
		}
		wantPassed := []bool{false, false, false, false, false, false}
		for i, check := range report.Checks {
			if check.Passed != wantPassed[i] {
				t.Errorf("checks[%d] (%s).Passed = %v, want %v", i, check.Name, check.Passed, wantPassed[i])
			}
		}
		if report.Checks[0].Details != "файл пустой" {
			t.Errorf("non_empty_file details = %q", report.Checks[0].Details)
		}
		if report.Checks[1].Details != "архив не открывается" {
			t.Errorf("valid_zip details = %q", report.Checks[1].Details)
		}
		for _, check := range report.Checks[2:] {
			if check.Details != "пропущено: архив не открыт" {
				t.Errorf("%s details = %q", check.Name, check.Details)
			}
		}
		if reports.saveCalls != 1 {
			t.Fatalf("saveCalls = %d, want 1", reports.saveCalls)
		}
	})

	t.Run("invalid non-empty archive produces red report", func(t *testing.T) {
		inspector := &fakeInspector{err: errors.Join(domain.ErrInvalidArchive, errors.New("zip: not a valid zip file"))}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		report, err := uc.Execute(context.Background(), testID, []byte("not zip"))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if report.Success {
			t.Fatal("report.Success = true, want false")
		}
		if !report.Checks[0].Passed {
			t.Error("non_empty_file should pass")
		}
		if report.Checks[1].Passed {
			t.Error("valid_zip should fail")
		}
	})

	t.Run("inspector failure is internal error", func(t *testing.T) {
		boom := errors.New("boom")
		inspector := &fakeInspector{err: boom}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		_, err := uc.Execute(context.Background(), testID, []byte("data"))
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
		if reports.saveCalls != 0 {
			t.Fatalf("saveCalls = %d, want 0", reports.saveCalls)
		}
	})

	t.Run("save failure is returned", func(t *testing.T) {
		boom := errors.New("db down")
		inspector := &fakeInspector{listing: domain.Listing{Opened: true}}
		reports := newFakeReports()
		reports.saveErr = boom
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		_, err := uc.Execute(context.Background(), testID, []byte("data"))
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
	})

	t.Run("invalid submission id", func(t *testing.T) {
		inspector := &fakeInspector{}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 100)

		_, err := uc.Execute(context.Background(), invalidID, []byte("data"))
		if !errors.Is(err, domain.ErrInvalidSubmissionID) {
			t.Fatalf("Execute() error = %v, want ErrInvalidSubmissionID", err)
		}
		if inspector.calls != 0 || reports.saveCalls != 0 {
			t.Fatalf("inspector calls = %d, save calls = %d, want 0", inspector.calls, reports.saveCalls)
		}
	})

	t.Run("file too large", func(t *testing.T) {
		inspector := &fakeInspector{}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 4)

		_, err := uc.Execute(context.Background(), testID, []byte("12345"))
		if !errors.Is(err, domain.ErrFileTooLarge) {
			t.Fatalf("Execute() error = %v, want ErrFileTooLarge", err)
		}
		if inspector.calls != 0 || reports.saveCalls != 0 {
			t.Fatalf("inspector calls = %d, save calls = %d, want 0", inspector.calls, reports.saveCalls)
		}
	})

	t.Run("exactly max size is accepted", func(t *testing.T) {
		inspector := &fakeInspector{err: domain.ErrInvalidArchive}
		reports := newFakeReports()
		uc := NewAnalyzeSubmission(inspector, reports, fakeClock{now: fixedTime}, 4)

		if _, err := uc.Execute(context.Background(), testID, []byte("1234")); err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
	})
}

func TestGetReport(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		reports := newFakeReports()
		want := domain.Report{SubmissionID: testID, Success: true}
		reports.items[testID] = want
		uc := NewGetReport(reports)

		got, err := uc.Execute(context.Background(), testID)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got.SubmissionID != testID || !got.Success {
			t.Fatalf("report = %+v, want %+v", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		uc := NewGetReport(newFakeReports())

		_, err := uc.Execute(context.Background(), emptyID)
		if !errors.Is(err, domain.ErrReportNotFound) {
			t.Fatalf("Execute() error = %v, want ErrReportNotFound", err)
		}
	})

	t.Run("invalid id is not found without repository call", func(t *testing.T) {
		reports := newFakeReports()
		uc := NewGetReport(reports)

		_, err := uc.Execute(context.Background(), invalidID)
		if !errors.Is(err, domain.ErrReportNotFound) {
			t.Fatalf("Execute() error = %v, want ErrReportNotFound", err)
		}
		if reports.getCalls != 0 {
			t.Fatalf("getCalls = %d, want 0", reports.getCalls)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		boom := errors.New("db down")
		reports := newFakeReports()
		reports.getErr = boom
		uc := NewGetReport(reports)

		_, err := uc.Execute(context.Background(), testID)
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
	})
}

func TestGetReports(t *testing.T) {
	t.Run("found subset and duplicates removed", func(t *testing.T) {
		reports := newFakeReports()
		reports.items[testID] = domain.Report{SubmissionID: testID, Success: true}
		reports.items[otherID] = domain.Report{SubmissionID: otherID, Success: false}
		uc := NewGetReports(reports)

		got, err := uc.Execute(context.Background(), []string{testID, otherID, testID})
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len(reports) = %d, want 2", len(got))
		}
		if len(reports.lastIDs) != 2 || reports.lastIDs[0] != testID || reports.lastIDs[1] != otherID {
			t.Fatalf("repository ids = %v, want [%s %s]", reports.lastIDs, testID, otherID)
		}
	})

	t.Run("none found returns empty non-nil slice", func(t *testing.T) {
		uc := NewGetReports(newFakeReports())

		got, err := uc.Execute(context.Background(), []string{testID})
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got == nil {
			t.Fatal("reports = nil, want empty slice")
		}
		if len(got) != 0 {
			t.Fatalf("len(reports) = %d, want 0", len(got))
		}
	})

	t.Run("empty list", func(t *testing.T) {
		reports := newFakeReports()
		uc := NewGetReports(reports)

		_, err := uc.Execute(context.Background(), nil)
		if !errors.Is(err, domain.ErrInvalidReportBatch) {
			t.Fatalf("Execute() error = %v, want ErrInvalidReportBatch", err)
		}
		if len(reports.lastIDs) != 0 {
			t.Fatalf("repository called with %v", reports.lastIDs)
		}
	})

	t.Run("too many ids", func(t *testing.T) {
		ids := make([]string, domain.MaxReportBatchSize+1)
		for i := range ids {
			ids[i] = testID
		}
		uc := NewGetReports(newFakeReports())

		_, err := uc.Execute(context.Background(), ids)
		if !errors.Is(err, domain.ErrInvalidReportBatch) {
			t.Fatalf("Execute() error = %v, want ErrInvalidReportBatch", err)
		}
	})

	t.Run("max batch size accepted", func(t *testing.T) {
		ids := make([]string, domain.MaxReportBatchSize)
		for i := range ids {
			ids[i] = testID
		}
		uc := NewGetReports(newFakeReports())

		if _, err := uc.Execute(context.Background(), ids); err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		reports := newFakeReports()
		uc := NewGetReports(reports)

		_, err := uc.Execute(context.Background(), []string{testID, invalidID})
		if !errors.Is(err, domain.ErrInvalidSubmissionID) {
			t.Fatalf("Execute() error = %v, want ErrInvalidSubmissionID", err)
		}
		if len(reports.lastIDs) != 0 {
			t.Fatalf("repository called with %v", reports.lastIDs)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		boom := errors.New("db down")
		reports := newFakeReports()
		reports.getManyErr = boom
		uc := NewGetReports(reports)

		_, err := uc.Execute(context.Background(), []string{testID})
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
	})
}
