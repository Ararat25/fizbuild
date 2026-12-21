package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime/multipart"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
	"github.com/Ararat25/fizbuild/internal/analyze/usecase"
)

const (
	testID    = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	otherID   = "e2a6b0f4-8d17-4c35-9a72-1b4c6e8d0f93"
	missingID = "00000000-0000-0000-0000-000000000000"
	invalidID = "not-a-uuid"
	wantTime  = "2026-12-20T10:15:31Z"
)

var testTime = time.Date(2026, 12, 20, 10, 15, 31, 0, time.UTC)

func greenListing() domain.Listing {
	return domain.Listing{
		Opened: true,
		Entries: []domain.Entry{
			{Name: "main.go", Size: 10},
			{Name: "README.md", Size: 10},
		},
		ReadmeName:    "README.md",
		ReadmeContent: "1234567890",
	}
}

func TestPutReport(t *testing.T) {
	t.Run("green report", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "work.zip", []byte("zip")))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		got := decodeReport(t, rec)
		if got.SubmissionID != testID {
			t.Errorf("submission_id = %q, want %q", got.SubmissionID, testID)
		}
		if !got.Success {
			t.Error("success = false, want true")
		}
		if got.AnalyzedAt != wantTime {
			t.Errorf("analyzed_at = %q, want %q", got.AnalyzedAt, wantTime)
		}
		if len(got.Checks) != 6 {
			t.Fatalf("len(checks) = %d, want 6", len(got.Checks))
		}
		wantNames := []string{
			domain.CheckNonEmptyFile,
			domain.CheckValidZip,
			domain.CheckSafeArchive,
			domain.CheckHasSources,
			domain.CheckHasReadme,
			domain.CheckReadmeNotEmpty,
		}
		for i, name := range wantNames {
			if got.Checks[i].Name != name {
				t.Errorf("checks[%d].name = %q, want %q", i, got.Checks[i].Name, name)
			}
			if !got.Checks[i].Passed {
				t.Errorf("checks[%d] (%s).passed = false, want true", i, name)
			}
			if got.Checks[i].Details == "" {
				t.Errorf("checks[%d] (%s).details is empty", i, name)
			}
		}
		if len(repo.items) != 1 {
			t.Fatalf("saved reports = %d, want 1", len(repo.items))
		}
	})

	t.Run("empty file produces red report", func(t *testing.T) {
		h, repo, inspector, _ := newTestHandler(t, 100)
		inspector.err = domain.ErrInvalidArchive

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "empty.zip", nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		got := decodeReport(t, rec)
		if got.Success {
			t.Error("success = true, want false")
		}
		if len(got.Checks) != 6 {
			t.Fatalf("len(checks) = %d, want 6", len(got.Checks))
		}
		for i, check := range got.Checks {
			if check.Passed {
				t.Errorf("checks[%d] (%s).passed = true, want false", i, check.Name)
			}
		}
		if got.Checks[0].Details != "файл пустой" {
			t.Errorf("non_empty_file details = %q", got.Checks[0].Details)
		}
		if got.Checks[1].Details != "архив не открывается" {
			t.Errorf("valid_zip details = %q", got.Checks[1].Details)
		}
		for _, check := range got.Checks[2:] {
			if check.Details != "пропущено: архив не открыт" {
				t.Errorf("%s details = %q", check.Name, check.Details)
			}
		}
		if len(repo.items) != 1 {
			t.Fatalf("saved reports = %d, want 1", len(repo.items))
		}
	})

	t.Run("invalid archive non-empty file produces red report", func(t *testing.T) {
		h, _, inspector, _ := newTestHandler(t, 100)
		inspector.err = errors.Join(domain.ErrInvalidArchive, errors.New("zip: not a valid zip file"))

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "bad.zip", []byte("not zip")))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		got := decodeReport(t, rec)
		if got.Success {
			t.Error("success = true, want false")
		}
		if !got.Checks[0].Passed {
			t.Error("non_empty_file should pass")
		}
		if got.Checks[1].Passed {
			t.Error("valid_zip should fail")
		}
	})

	t.Run("no file part", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)

		rec := serve(h, multipartFieldRequest(t, nethttp.MethodPut, "/reports/"+testID, "other", "x"))
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
		if len(repo.items) != 0 {
			t.Fatalf("saved reports = %d, want 0", len(repo.items))
		}
	})

	t.Run("not multipart", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 100)
		req := httptest.NewRequest(nethttp.MethodPut, "/reports/"+testID, strings.NewReader("x"))
		req.Header.Set("Content-Type", "text/plain")

		rec := serve(h, req)
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
	})

	t.Run("invalid submission id", func(t *testing.T) {
		for _, id := range []string{invalidID, strings.ToUpper(testID)} {
			t.Run(id, func(t *testing.T) {
				h, repo, inspector, _ := newTestHandler(t, 100)

				rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+id, "file", "work.zip", []byte("zip")))
				requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
				if inspector.calls != 0 || len(repo.items) != 0 {
					t.Fatalf("inspector calls = %d, saved = %d, want 0", inspector.calls, len(repo.items))
				}
			})
		}
	})

	t.Run("too large", func(t *testing.T) {
		h, repo, inspector, _ := newTestHandler(t, 4)

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "work.zip", []byte("12345")))
		requireError(t, rec, nethttp.StatusRequestEntityTooLarge, "file_too_large")
		if inspector.calls != 0 || len(repo.items) != 0 {
			t.Fatalf("inspector calls = %d, saved = %d, want 0", inspector.calls, len(repo.items))
		}
	})

	t.Run("exactly limit", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 4)

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "work.zip", []byte("1234")))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
	})

	t.Run("inspector error", func(t *testing.T) {
		h, repo, inspector, logs := newTestHandler(t, 100)
		inspector.err = errors.New("boom")

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "work.zip", []byte("zip")))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if strings.Contains(rec.Body.String(), "boom") {
			t.Fatalf("response leaks internal error: %s", rec.Body.String())
		}
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
		if len(repo.items) != 0 {
			t.Fatalf("saved reports = %d, want 0", len(repo.items))
		}
	})

	t.Run("repository save error", func(t *testing.T) {
		h, repo, _, logs := newTestHandler(t, 100)
		repo.saveErr = errors.New("db down")

		rec := serve(h, multipartRequest(t, nethttp.MethodPut, "/reports/"+testID, "file", "work.zip", []byte("zip")))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "db down") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func TestGetReport(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)
		repo.items[testID] = domain.Report{
			SubmissionID: testID,
			Success:      true,
			Checks: []domain.CheckResult{
				{Name: domain.CheckNonEmptyFile, Passed: true, Details: "размер файла: 10 байт"},
			},
			AnalyzedAt: testTime,
		}

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports/"+testID, nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		got := decodeReport(t, rec)
		if got.SubmissionID != testID || !got.Success || got.AnalyzedAt != wantTime {
			t.Fatalf("report = %+v", got)
		}
		if len(got.Checks) != 1 || got.Checks[0].Name != domain.CheckNonEmptyFile {
			t.Fatalf("checks = %+v", got.Checks)
		}
	})

	t.Run("not found", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports/"+missingID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "report_not_found")
	})

	t.Run("invalid id is not found", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports/"+invalidID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "report_not_found")
		if repo.getCalls != 0 {
			t.Fatalf("repository get calls = %d, want 0", repo.getCalls)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		h, repo, _, logs := newTestHandler(t, 100)
		repo.getErr = errors.New("boom")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports/"+testID, nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func TestListReports(t *testing.T) {
	t.Run("found reports", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)
		repo.items[testID] = domain.Report{SubmissionID: testID, Success: true, AnalyzedAt: testTime}
		repo.items[otherID] = domain.Report{SubmissionID: otherID, Success: false, AnalyzedAt: testTime}

		query := url.Values{"submission_id": {testID, missingID, otherID, testID}}.Encode()
		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports?"+query, nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		var got reportListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(got.Reports) != 2 {
			t.Fatalf("len(reports) = %d, want 2", len(got.Reports))
		}
		found := map[string]reportResponse{}
		for _, report := range got.Reports {
			found[report.SubmissionID] = report
		}
		if !found[testID].Success {
			t.Errorf("report for testID = %+v, want success true", found[testID])
		}
		if found[otherID].Success {
			t.Errorf("report for otherID = %+v, want success false", found[otherID])
		}
		wantIDs := []string{testID, missingID, otherID}
		if len(repo.lastIDs) != len(wantIDs) {
			t.Fatalf("repository ids = %v, want %v", repo.lastIDs, wantIDs)
		}
		for i, id := range wantIDs {
			if repo.lastIDs[i] != id {
				t.Errorf("repository ids[%d] = %q, want %q", i, repo.lastIDs[i], id)
			}
		}
	})

	t.Run("none found returns empty array", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports?submission_id="+missingID, nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if string(raw["reports"]) != "[]" {
			t.Fatalf("reports = %s, want []", raw["reports"])
		}
	})

	t.Run("missing submission_id", func(t *testing.T) {
		h, repo, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports", nil))
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
		if len(repo.lastIDs) != 0 {
			t.Fatalf("repository called with %v", repo.lastIDs)
		}
	})

	t.Run("invalid submission_id", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports?submission_id="+invalidID, nil))
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
	})

	t.Run("too many submission_id", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t, 100)
		ids := make([]string, domain.MaxReportBatchSize+1)
		for i := range ids {
			ids[i] = testID
		}
		query := url.Values{"submission_id": ids}.Encode()

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports?"+query, nil))
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
	})

	t.Run("repository error", func(t *testing.T) {
		h, repo, _, logs := newTestHandler(t, 100)
		repo.getManyErr = errors.New("boom")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/reports?submission_id="+testID, nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func newTestHandler(t *testing.T, max int64) (*Handler, *fakeRepository, *fakeInspector, *bytes.Buffer) {
	t.Helper()
	inspector := &fakeInspector{listing: greenListing()}
	repo := &fakeRepository{items: make(map[string]domain.Report)}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	analyze := usecase.NewAnalyzeSubmission(inspector, repo, fakeClock{now: testTime}, max)
	get := usecase.NewGetReport(repo)
	list := usecase.NewGetReports(repo)
	return New(analyze, get, list, max, logger), repo, inspector, logs
}

func serve(h *Handler, req *nethttp.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux := nethttp.NewServeMux()
	h.Register(mux)
	mux.ServeHTTP(rec, req)
	return rec
}

func multipartRequest(t *testing.T, method, path, field, filename string, data []byte) *nethttp.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func multipartFieldRequest(t *testing.T, method, path, field, value string) *nethttp.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(field, value); err != nil {
		t.Fatalf("WriteField: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func decodeReport(t *testing.T, rec *httptest.ResponseRecorder) reportResponse {
	t.Helper()
	if !strings.Contains(rec.Body.String(), `"submission_id"`) || !strings.Contains(rec.Body.String(), `"analyzed_at"`) {
		t.Fatalf("response has no snake_case fields: %s", rec.Body.String())
	}
	var got reportResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return got
}

func requireError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error.Code != code {
		t.Fatalf("code = %q, want %q", body.Error.Code, code)
	}
	if body.Error.Message == "" {
		t.Fatal("error message is empty")
	}
}

type fakeInspector struct {
	listing domain.Listing
	err     error
	calls   int
}

func (f *fakeInspector) Inspect(data []byte) (domain.Listing, error) {
	f.calls++
	if f.err != nil {
		return domain.Listing{}, f.err
	}
	return f.listing, nil
}

type fakeRepository struct {
	items      map[string]domain.Report
	saveErr    error
	getErr     error
	getManyErr error
	getCalls   int
	lastIDs    []string
}

func (f *fakeRepository) Save(_ context.Context, report domain.Report) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.items[report.SubmissionID] = report
	return nil
}

func (f *fakeRepository) Get(_ context.Context, submissionID string) (domain.Report, error) {
	f.getCalls++
	if f.getErr != nil {
		return domain.Report{}, f.getErr
	}
	report, ok := f.items[submissionID]
	if !ok {
		return domain.Report{}, domain.ErrReportNotFound
	}
	return report, nil
}

func (f *fakeRepository) GetMany(_ context.Context, submissionIDs []string) ([]domain.Report, error) {
	f.lastIDs = append([]string(nil), submissionIDs...)
	if f.getManyErr != nil {
		return nil, f.getManyErr
	}
	var result []domain.Report
	for _, id := range submissionIDs {
		if report, ok := f.items[id]; ok {
			result = append(result, report)
		}
	}
	return result, nil
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}
