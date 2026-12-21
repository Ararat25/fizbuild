package http

import (
	"encoding/json"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

const (
	summarySecondSubmissionID = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	summaryThirdSubmissionID  = "0d5e7c9a-1f2b-4a83-b6c4-9e3d8a7f5b10"
)

func summaryTestSubmission(id, studentID string, submittedAt time.Time) domain.Submission {
	return domain.Submission{
		ID:           id,
		StudentID:    studentID,
		AssignmentID: "hw2-rest",
		ArtifactID:   testArtifactID,
		Filename:     "work.zip",
		SizeBytes:    10,
		SubmittedAt:  submittedAt.UTC(),
	}
}

func summaryBoolPtr(value bool) *bool {
	return &value
}

func TestGetAssignmentSummarySuccess(t *testing.T) {
	h, _, repo, analyzer, _ := newTestHandler(t, 100)
	base := testTime
	newest := summaryTestSubmission(testSubmissionID, "ivanov.ia", base.Add(2*time.Minute))
	middle := summaryTestSubmission(summarySecondSubmissionID, "petrova.ma", base.Add(time.Minute))
	oldest := summaryTestSubmission(summaryThirdSubmissionID, "sidorov.pa", base)
	repo.listResult = []domain.Submission{newest, middle, oldest}

	greenChecks := []domain.CheckResult{{Name: "non_empty_file", Passed: true, Details: "файл есть"}}
	redChecks := []domain.CheckResult{{Name: "non_empty_file", Passed: false, Details: "файл пустой"}}
	analyzer.reportsResult = map[string]domain.Report{
		newest.ID: {SubmissionID: newest.ID, Success: true, Checks: greenChecks, AnalyzedAt: base.Add(3 * time.Minute)},
		oldest.ID: {SubmissionID: oldest.ID, Success: false, Checks: redChecks, AnalyzedAt: base.Add(3 * time.Minute)},
	}

	rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw2-rest/reports", nil))
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
	}

	var got summaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := summaryResponse{
		AssignmentID: "hw2-rest",
		Total:        3,
		Passed:       1,
		Failed:       1,
		Pending:      1,
		Items: []summaryItemResponse{
			{
				SubmissionID: newest.ID,
				StudentID:    "ivanov.ia",
				SubmittedAt:  "2026-12-20T10:17:30Z",
				Status:       domain.SummaryStatusAnalyzed,
				Success:      summaryBoolPtr(true),
				Checks:       []checkResponse{{Name: "non_empty_file", Passed: true, Details: "файл есть"}},
			},
			{
				SubmissionID: middle.ID,
				StudentID:    "petrova.ma",
				SubmittedAt:  "2026-12-20T10:16:30Z",
				Status:       domain.SummaryStatusPending,
			},
			{
				SubmissionID: oldest.ID,
				StudentID:    "sidorov.pa",
				SubmittedAt:  "2026-12-20T10:15:30Z",
				Status:       domain.SummaryStatusAnalyzed,
				Success:      summaryBoolPtr(false),
				Checks:       []checkResponse{{Name: "non_empty_file", Passed: false, Details: "файл пустой"}},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}

	var raw struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if len(raw.Items) != 3 {
		t.Fatalf("raw items = %d, want 3", len(raw.Items))
	}
	for _, field := range []string{"success", "checks"} {
		value, ok := raw.Items[1][field]
		if !ok || string(value) != "null" {
			t.Errorf("pending item %s = %s (present=%v), want null", field, value, ok)
		}
	}

	if repo.lastListAssignmentID != "hw2-rest" {
		t.Fatalf("list assignment = %q, want hw2-rest", repo.lastListAssignmentID)
	}
	wantIDs := []string{newest.ID, middle.ID, oldest.ID}
	if !reflect.DeepEqual(analyzer.lastReportsIDs, wantIDs) {
		t.Fatalf("reports IDs = %v, want %v", analyzer.lastReportsIDs, wantIDs)
	}
}

func TestGetAssignmentSummaryLatestOnly(t *testing.T) {
	h, _, repo, analyzer, _ := newTestHandler(t, 100)
	base := testTime
	newestIvanov := summaryTestSubmission(testSubmissionID, "ivanov.ia", base.Add(3*time.Minute))
	newestPetrova := summaryTestSubmission(summarySecondSubmissionID, "petrova.ma", base.Add(2*time.Minute))
	olderIvanov := summaryTestSubmission(summaryThirdSubmissionID, "ivanov.ia", base.Add(time.Minute))
	repo.listResult = []domain.Submission{newestIvanov, newestPetrova, olderIvanov}
	analyzer.reportsResult = map[string]domain.Report{
		newestIvanov.ID: {SubmissionID: newestIvanov.ID, Success: true},
		olderIvanov.ID:  {SubmissionID: olderIvanov.ID, Success: false},
	}

	rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw2-rest/reports?latest_only=true", nil))
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
	}
	var got summaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Total != 2 || got.Passed != 1 || got.Failed != 0 || got.Pending != 1 {
		t.Fatalf("counters = total=%d passed=%d failed=%d pending=%d", got.Total, got.Passed, got.Failed, got.Pending)
	}
	if len(got.Items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(got.Items))
	}
	if got.Items[0].SubmissionID != newestIvanov.ID || got.Items[1].SubmissionID != newestPetrova.ID {
		t.Fatalf("items = %+v", got.Items)
	}
	if got.Items[0].Status != domain.SummaryStatusAnalyzed || got.Items[0].Success == nil || !*got.Items[0].Success {
		t.Errorf("first item = %+v, want analyzed success", got.Items[0])
	}
	if got.Items[1].Status != domain.SummaryStatusPending || got.Items[1].Success != nil || got.Items[1].Checks != nil {
		t.Errorf("second item = %+v, want pending with nulls", got.Items[1])
	}
	wantIDs := []string{newestIvanov.ID, newestPetrova.ID}
	if !reflect.DeepEqual(analyzer.lastReportsIDs, wantIDs) {
		t.Fatalf("reports IDs = %v, want %v", analyzer.lastReportsIDs, wantIDs)
	}
}

func TestGetAssignmentSummaryEmpty(t *testing.T) {
	h, _, repo, analyzer, _ := newTestHandler(t, 100)
	repo.listResult = []domain.Submission{}
	analyzer.reportsResult = map[string]domain.Report{
		testSubmissionID: {SubmissionID: testSubmissionID, Success: true},
	}

	rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw3/reports", nil))
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("body does not contain empty items array: %s", rec.Body.String())
	}
	var got summaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := summaryResponse{
		AssignmentID: "hw3",
		Items:        []summaryItemResponse{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	if analyzer.reportsCalls != 0 {
		t.Fatalf("reports calls = %d, want 0", analyzer.reportsCalls)
	}
}

func TestGetAssignmentSummaryValidation(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{
			name: "invalid assignment id",
			path: "/assignments/" + strings.Repeat("a", 65) + "/reports",
		},
		{
			name: "invalid latest_only",
			path: "/assignments/hw2-rest/reports?latest_only=yes",
		},
		{
			name: "duplicate latest_only",
			path: "/assignments/hw2-rest/reports?latest_only=true&latest_only=false",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, _, repo, analyzer, _ := newTestHandler(t, 100)

			rec := serve(h, httptest.NewRequest(nethttp.MethodGet, test.path, nil))
			requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
			if repo.listCalls != 0 || analyzer.reportsCalls != 0 {
				t.Fatalf("calls: list=%d reports=%d, want 0", repo.listCalls, analyzer.reportsCalls)
			}
		})
	}
}

func TestParseLatestOnly(t *testing.T) {
	tests := []struct {
		name     string
		rawQuery string
		want     bool
		wantErr  bool
	}{
		{name: "absent", rawQuery: "", want: false},
		{name: "true", rawQuery: "latest_only=true", want: true},
		{name: "false", rawQuery: "latest_only=false", want: false},
		{name: "other parameter", rawQuery: "foo=bar", want: false},
		{name: "numeric", rawQuery: "latest_only=1", wantErr: true},
		{name: "uppercase", rawQuery: "latest_only=TRUE", wantErr: true},
		{name: "empty value", rawQuery: "latest_only=", wantErr: true},
		{name: "duplicate", rawQuery: "latest_only=true&latest_only=false", wantErr: true},
		{name: "malformed query", rawQuery: "%zz", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseLatestOnly(test.rawQuery)
			if test.wantErr {
				if err == nil {
					t.Fatalf("parseLatestOnly(%q) error = nil", test.rawQuery)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseLatestOnly(%q) error = %v", test.rawQuery, err)
			}
			if got != test.want {
				t.Fatalf("parseLatestOnly(%q) = %v, want %v", test.rawQuery, got, test.want)
			}
		})
	}
}

func TestGetAssignmentSummaryErrors(t *testing.T) {
	t.Run("repository error", func(t *testing.T) {
		h, _, repo, analyzer, logs := newTestHandler(t, 100)
		repo.listErr = errors.New("db is locked")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw2-rest/reports", nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if strings.Contains(rec.Body.String(), "db is locked") {
			t.Fatalf("response leaks internal error: %s", rec.Body.String())
		}
		if !strings.Contains(logs.String(), "db is locked") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
		if analyzer.reportsCalls != 0 {
			t.Fatalf("reports calls = %d, want 0", analyzer.reportsCalls)
		}
	})

	t.Run("analysis unavailable", func(t *testing.T) {
		h, _, repo, analyzer, logs := newTestHandler(t, 100)
		repo.listResult = []domain.Submission{
			summaryTestSubmission(testSubmissionID, "ivanov.ia", testTime),
		}
		analyzer.reportsErr = errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw2-rest/reports", nil))
		requireError(t, rec, nethttp.StatusServiceUnavailable, "analysis_unavailable")
		if strings.Contains(rec.Body.String(), `"items"`) {
			t.Fatalf("response contains partial summary: %s", rec.Body.String())
		}
		if !strings.Contains(logs.String(), "timeout") {
			t.Fatalf("logs do not contain cause: %s", logs.String())
		}
	})

	t.Run("unexpected analyzer error", func(t *testing.T) {
		h, _, repo, analyzer, logs := newTestHandler(t, 100)
		repo.listResult = []domain.Submission{
			summaryTestSubmission(testSubmissionID, "ivanov.ia", testTime),
		}
		analyzer.reportsErr = errors.New("bad reports response")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/assignments/hw2-rest/reports", nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if strings.Contains(rec.Body.String(), "bad reports response") {
			t.Fatalf("response leaks internal error: %s", rec.Body.String())
		}
		if !strings.Contains(logs.String(), "bad reports response") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}
