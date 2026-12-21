package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

const (
	secondSubmissionID = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	thirdSubmissionID  = "0d5e7c9a-1f2b-4a83-b6c4-9e3d8a7f5b10"
	fourthSubmissionID = "00000000-0000-0000-0000-000000000001"
	fifthSubmissionID  = "00000000-0000-0000-0000-000000000002"
)

func summarySubmission(id, studentID string, submittedAt time.Time) domain.Submission {
	return domain.Submission{
		ID:           id,
		StudentID:    studentID,
		AssignmentID: "hw2-rest",
		ArtifactID:   testArtifactID,
		Filename:     "work.zip",
		SizeBytes:    8,
		SubmittedAt:  submittedAt.UTC(),
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func TestAssignmentSummary(t *testing.T) {
	t.Run("joins reports and counts statuses", func(t *testing.T) {
		base := testNow.UTC()
		newest := summarySubmission(testSubmissionID, "ivanov.ia", base.Add(2*time.Minute))
		middle := summarySubmission(secondSubmissionID, "petrova.ma", base.Add(time.Minute))
		oldest := summarySubmission(thirdSubmissionID, "sidorov.pa", base)
		greenChecks := []domain.CheckResult{{Name: "non_empty_file", Passed: true, Details: "файл есть"}}
		redChecks := []domain.CheckResult{{Name: "non_empty_file", Passed: false, Details: "файл пустой"}}

		repo := newFakeSubmissionRepository()
		repo.listResult = []domain.Submission{newest, middle, oldest}
		analyzer := &fakeAnalyzer{reportsResult: map[string]domain.Report{
			newest.ID: {SubmissionID: newest.ID, Success: true, Checks: greenChecks, AnalyzedAt: base.Add(3 * time.Minute)},
			oldest.ID: {SubmissionID: oldest.ID, Success: false, Checks: redChecks, AnalyzedAt: base.Add(3 * time.Minute)},
		}}
		uc := NewAssignmentSummary(repo, analyzer)

		got, err := uc.Execute(context.Background(), "hw2-rest", false)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		want := domain.Summary{
			AssignmentID: "hw2-rest",
			Total:        3,
			Passed:       1,
			Failed:       1,
			Pending:      1,
			Items: []domain.SummaryItem{
				{
					SubmissionID: newest.ID,
					StudentID:    newest.StudentID,
					SubmittedAt:  newest.SubmittedAt,
					Status:       domain.SummaryStatusAnalyzed,
					Success:      boolPtr(true),
					Checks:       greenChecks,
				},
				{
					SubmissionID: middle.ID,
					StudentID:    middle.StudentID,
					SubmittedAt:  middle.SubmittedAt,
					Status:       domain.SummaryStatusPending,
				},
				{
					SubmissionID: oldest.ID,
					StudentID:    oldest.StudentID,
					SubmittedAt:  oldest.SubmittedAt,
					Status:       domain.SummaryStatusAnalyzed,
					Success:      boolPtr(false),
					Checks:       redChecks,
				},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("summary = %+v, want %+v", got, want)
		}
		if repo.listCalls != 1 || repo.lastListAssignmentID != "hw2-rest" {
			t.Fatalf("list calls = %d, assignment = %q", repo.listCalls, repo.lastListAssignmentID)
		}
		if analyzer.reportsCalls != 1 {
			t.Fatalf("reports calls = %d, want 1", analyzer.reportsCalls)
		}
		wantIDs := []string{newest.ID, middle.ID, oldest.ID}
		if !reflect.DeepEqual(analyzer.lastReportsIDs, wantIDs) {
			t.Fatalf("reports IDs = %v, want %v", analyzer.lastReportsIDs, wantIDs)
		}
	})

	t.Run("latest only keeps newest submission per exact student id", func(t *testing.T) {
		base := testNow.UTC()
		first := summarySubmission(testSubmissionID, "ivanov.ia", base.Add(4*time.Minute))
		second := summarySubmission(secondSubmissionID, "petrova.ma", base.Add(3*time.Minute))
		third := summarySubmission(thirdSubmissionID, "ivanov.ia", base.Add(2*time.Minute))
		fourth := summarySubmission(fourthSubmissionID, "Ivanov.ia", base.Add(time.Minute))
		fifth := summarySubmission(fifthSubmissionID, "petrova.ma", base)

		repo := newFakeSubmissionRepository()
		repo.listResult = []domain.Submission{first, second, third, fourth, fifth}
		analyzer := &fakeAnalyzer{reportsResult: map[string]domain.Report{
			first.ID:  {SubmissionID: first.ID, Success: true},
			fourth.ID: {SubmissionID: fourth.ID, Success: false},
		}}
		uc := NewAssignmentSummary(repo, analyzer)

		got, err := uc.Execute(context.Background(), "hw2-rest", true)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got.Total != 3 || got.Passed != 1 || got.Failed != 1 || got.Pending != 1 {
			t.Fatalf("counters = total=%d passed=%d failed=%d pending=%d", got.Total, got.Passed, got.Failed, got.Pending)
		}
		if len(got.Items) != 3 {
			t.Fatalf("len(items) = %d, want 3", len(got.Items))
		}
		wantIDs := []string{first.ID, second.ID, fourth.ID}
		for i, id := range wantIDs {
			if got.Items[i].SubmissionID != id {
				t.Errorf("items[%d].SubmissionID = %q, want %q", i, got.Items[i].SubmissionID, id)
			}
		}
		if got.Items[0].Status != domain.SummaryStatusAnalyzed || got.Items[0].Success == nil || !*got.Items[0].Success {
			t.Errorf("first item = %+v, want analyzed success", got.Items[0])
		}
		if got.Items[1].Status != domain.SummaryStatusPending || got.Items[1].Success != nil {
			t.Errorf("second item = %+v, want pending", got.Items[1])
		}
		if got.Items[2].Status != domain.SummaryStatusAnalyzed || got.Items[2].Success == nil || *got.Items[2].Success {
			t.Errorf("third item = %+v, want analyzed failure", got.Items[2])
		}
		if !reflect.DeepEqual(analyzer.lastReportsIDs, wantIDs) {
			t.Fatalf("reports IDs = %v, want %v", analyzer.lastReportsIDs, wantIDs)
		}
	})

	t.Run("no submissions returns empty summary without analyzer call", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.listResult = []domain.Submission{}
		analyzer := &fakeAnalyzer{reportsResult: map[string]domain.Report{
			testSubmissionID: {SubmissionID: testSubmissionID, Success: true},
		}}
		uc := NewAssignmentSummary(repo, analyzer)

		got, err := uc.Execute(context.Background(), "hw3", false)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		want := domain.Summary{AssignmentID: "hw3", Items: []domain.SummaryItem{}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("summary = %#v, want %#v", got, want)
		}
		if analyzer.reportsCalls != 0 {
			t.Fatalf("reports calls = %d, want 0", analyzer.reportsCalls)
		}
	})

	t.Run("invalid assignment id", func(t *testing.T) {
		for _, assignmentID := range []string{"", "bad assignment", strings.Repeat("a", 65)} {
			repo := newFakeSubmissionRepository()
			analyzer := &fakeAnalyzer{}
			uc := NewAssignmentSummary(repo, analyzer)

			got, err := uc.Execute(context.Background(), assignmentID, false)
			if !errors.Is(err, domain.ErrInvalidAssignmentID) {
				t.Fatalf("Execute(%q) error = %v, want ErrInvalidAssignmentID", assignmentID, err)
			}
			if !reflect.DeepEqual(got, domain.Summary{}) {
				t.Errorf("summary = %+v, want zero", got)
			}
			if repo.listCalls != 0 || analyzer.reportsCalls != 0 {
				t.Fatalf("calls: list=%d reports=%d, want 0", repo.listCalls, analyzer.reportsCalls)
			}
		}
	})

	t.Run("repository error", func(t *testing.T) {
		boom := errors.New("db is locked")
		repo := newFakeSubmissionRepository()
		repo.listErr = boom
		analyzer := &fakeAnalyzer{}
		uc := NewAssignmentSummary(repo, analyzer)

		got, err := uc.Execute(context.Background(), "hw2-rest", false)
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
		if !reflect.DeepEqual(got, domain.Summary{}) {
			t.Errorf("summary = %+v, want zero", got)
		}
		if analyzer.reportsCalls != 0 {
			t.Fatalf("reports calls = %d, want 0", analyzer.reportsCalls)
		}
	})

	t.Run("analyze unavailable returns no partial summary", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.listResult = []domain.Submission{summarySubmission(testSubmissionID, "ivanov.ia", testNow.UTC())}
		analyzer := &fakeAnalyzer{reportsErr: errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))}
		uc := NewAssignmentSummary(repo, analyzer)

		got, err := uc.Execute(context.Background(), "hw2-rest", false)
		if !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Execute() error = %v, want ErrAnalysisUnavailable", err)
		}
		if !reflect.DeepEqual(got, domain.Summary{}) {
			t.Errorf("summary = %+v, want zero", got)
		}
	})
}
