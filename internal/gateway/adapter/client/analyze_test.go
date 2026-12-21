package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

func contextWithRequestID(t *testing.T, requestID string) context.Context {
	t.Helper()
	var ctx context.Context
	handler := httpx.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ctx = r.Context()
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", requestID)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if ctx == nil {
		t.Fatal("failed to capture request context")
	}
	return ctx
}

func reportJSON(submissionID string) map[string]any {
	return map[string]any{
		"submission_id": submissionID,
		"success":       true,
		"checks": []map[string]any{
			{"name": "non_empty_file", "passed": true, "details": "размер файла: 10 байт"},
		},
		"analyzed_at": "2026-12-20T10:15:31.123456789Z",
	}
}

func TestAnalyzeSuccess(t *testing.T) {
	var gotMethod, gotPath string
	var gotData []byte
	var gotRequestID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotRequestID = r.Header.Get("X-Request-ID")
		gotData = multipartFileFromRequest(t, r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reportJSON(testSubmissionID))
	}))
	defer server.Close()

	ctx := contextWithRequestID(t, "req-analyze")
	report, err := NewAnalyze(server.URL+"/", time.Second, testLogger()).Analyze(ctx, testSubmissionID, []byte("zip bytes"))
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/reports/"+testSubmissionID {
		t.Errorf("request = %s %s", gotMethod, gotPath)
	}
	if string(gotData) != "zip bytes" {
		t.Errorf("uploaded data = %q, want %q", gotData, "zip bytes")
	}
	if gotRequestID != "req-analyze" {
		t.Errorf("X-Request-ID = %q, want req-analyze", gotRequestID)
	}
	if report.SubmissionID != testSubmissionID || !report.Success {
		t.Errorf("report = %+v", report)
	}
	if len(report.Checks) != 1 || report.Checks[0].Name != "non_empty_file" {
		t.Errorf("checks = %+v", report.Checks)
	}
	wantTime := time.Date(2026, 12, 20, 10, 15, 31, 123456789, time.UTC)
	if !report.AnalyzedAt.Equal(wantTime) || report.AnalyzedAt.Location() != time.UTC {
		t.Errorf("AnalyzedAt = %v, want %v UTC", report.AnalyzedAt, wantTime)
	}
}

func TestAnalyzeErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantErr   error
		wantOther bool
	}{
		{name: "internal", status: http.StatusInternalServerError, wantErr: domain.ErrAnalysisUnavailable},
		{name: "too large", status: http.StatusRequestEntityTooLarge, wantErr: domain.ErrFileTooLarge},
		{name: "unreadable success", status: http.StatusOK, body: "not json", wantErr: domain.ErrAnalysisUnavailable},
		{name: "unexpected status", status: http.StatusBadRequest, wantOther: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			_, err := NewAnalyze(server.URL, time.Second, testLogger()).Analyze(context.Background(), testSubmissionID, []byte("data"))
			if err == nil {
				t.Fatal("Analyze() error = nil")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("Analyze() error = %v, want %v", err, test.wantErr)
			}
			if test.wantOther && errors.Is(err, domain.ErrAnalysisUnavailable) {
				t.Fatalf("Analyze() error = %v, want non-unavailable error", err)
			}
		})
	}
}

func TestAnalyzeUnavailableOnTimeoutAndClosedServer(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		block := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-block
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(block) })
		client := NewAnalyze(server.URL, 50*time.Millisecond, testLogger())

		if _, err := client.Analyze(context.Background(), testSubmissionID, []byte("data")); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Analyze() error = %v, want ErrAnalysisUnavailable", err)
		}
		if _, err := client.Report(context.Background(), testSubmissionID); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Report() error = %v, want ErrAnalysisUnavailable", err)
		}
		if _, err := client.Reports(context.Background(), []string{testSubmissionID}); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Reports() error = %v, want ErrAnalysisUnavailable", err)
		}
	})

	t.Run("closed server", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		target := server.URL
		server.Close()
		client := NewAnalyze(target, time.Second, testLogger())

		if _, err := client.Analyze(context.Background(), testSubmissionID, []byte("data")); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Analyze() error = %v, want ErrAnalysisUnavailable", err)
		}
		if _, err := client.Report(context.Background(), testSubmissionID); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Report() error = %v, want ErrAnalysisUnavailable", err)
		}
		if _, err := client.Reports(context.Background(), []string{testSubmissionID}); !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Reports() error = %v, want ErrAnalysisUnavailable", err)
		}
	})
}

func TestAnalyzeReport(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var gotMethod, gotPath string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			_ = json.NewEncoder(w).Encode(reportJSON(testSubmissionID))
		}))
		defer server.Close()

		report, err := NewAnalyze(server.URL, time.Second, testLogger()).Report(context.Background(), testSubmissionID)
		if err != nil {
			t.Fatalf("Report() error = %v", err)
		}
		if report.SubmissionID != testSubmissionID || !report.Success {
			t.Fatalf("report = %+v", report)
		}
		if gotMethod != http.MethodGet || gotPath != "/reports/"+testSubmissionID {
			t.Errorf("request = %s %s", gotMethod, gotPath)
		}
	})

	tests := []struct {
		name      string
		status    int
		body      string
		wantErr   error
		wantOther bool
	}{
		{name: "not found", status: http.StatusNotFound, wantErr: domain.ErrReportNotFound},
		{name: "internal", status: http.StatusInternalServerError, wantErr: domain.ErrAnalysisUnavailable},
		{name: "unreadable success", status: http.StatusOK, body: "not json", wantErr: domain.ErrAnalysisUnavailable},
		{name: "unexpected status", status: http.StatusBadRequest, wantOther: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			_, err := NewAnalyze(server.URL, time.Second, testLogger()).Report(context.Background(), testSubmissionID)
			if err == nil {
				t.Fatal("Report() error = nil")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("Report() error = %v, want %v", err, test.wantErr)
			}
			if test.wantOther && errors.Is(err, domain.ErrAnalysisUnavailable) {
				t.Fatalf("Report() error = %v, want non-unavailable error", err)
			}
		})
	}
}

func TestAnalyzeReportsBatching(t *testing.T) {
	ids := make([]string, 150)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%03d", i)
	}
	var batches [][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch := r.URL.Query()["submission_id"]
		batches = append(batches, batch)
		reports := make([]map[string]any, 0, len(batch))
		for _, id := range batch {
			reports = append(reports, reportJSON(id))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"reports": reports})
	}))
	defer server.Close()

	got, err := NewAnalyze(server.URL, time.Second, testLogger()).Reports(context.Background(), ids)
	if err != nil {
		t.Fatalf("Reports() error = %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("requests = %d, want 2", len(batches))
	}
	if len(batches[0]) != 100 || len(batches[1]) != 50 {
		t.Fatalf("batch sizes = %d, %d; want 100, 50", len(batches[0]), len(batches[1]))
	}
	if len(got) != len(ids) {
		t.Fatalf("len(reports) = %d, want %d", len(got), len(ids))
	}
	for _, id := range ids {
		report, ok := got[id]
		if !ok || report.SubmissionID != id {
			t.Fatalf("missing report for %q", id)
		}
	}
}

func TestAnalyzeReportsEmpty(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
	}))
	defer server.Close()

	got, err := NewAnalyze(server.URL, time.Second, testLogger()).Reports(context.Background(), nil)
	if err != nil {
		t.Fatalf("Reports() error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("Reports() = %#v, want empty non-nil map", got)
	}
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
}

func TestAnalyzeReportsErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "internal", status: http.StatusInternalServerError},
		{name: "unreadable success", status: http.StatusOK, body: "not json"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			_, err := NewAnalyze(server.URL, time.Second, testLogger()).Reports(context.Background(), []string{testSubmissionID})
			if !errors.Is(err, domain.ErrAnalysisUnavailable) {
				t.Fatalf("Reports() error = %v, want ErrAnalysisUnavailable", err)
			}
		})
	}
}
