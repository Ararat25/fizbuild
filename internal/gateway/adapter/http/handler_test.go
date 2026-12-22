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
	"strings"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
	"github.com/Ararat25/fizbuild/internal/gateway/usecase"
)

const (
	testSubmissionID = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	testArtifactID   = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"
	missingID        = "00000000-0000-0000-0000-000000000000"
	invalidID        = "not-a-uuid"
	wantSubmittedAt  = "2026-12-20T10:15:30Z"
	wantAnalyzedAt   = "2026-12-20T10:15:31Z"
)

var testTime = time.Date(2026, 12, 20, 10, 15, 30, 0, time.UTC)

func sampleSubmission() domain.Submission {
	return domain.Submission{
		ID:           testSubmissionID,
		StudentID:    "ivanov.ia",
		AssignmentID: "hw2-rest",
		ArtifactID:   testArtifactID,
		Filename:     "work.zip",
		SizeBytes:    42,
		SubmittedAt:  testTime,
	}
}

func sampleReport() domain.Report {
	return domain.Report{
		SubmissionID: testSubmissionID,
		Success:      true,
		Checks: []domain.CheckResult{
			{Name: "non_empty_file", Passed: true, Details: "размер файла: 42 байт"},
		},
		AnalyzedAt: testTime.Add(time.Second),
	}
}

func TestPostSubmissionSuccess(t *testing.T) {
	h, files, repo, analyzer, _ := newTestHandler(t, 100)
	files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 4, SHA256: "sha"}
	analyzer.analyzeReport = sampleReport()

	req := multipartRequest(t, nethttp.MethodPost, "/submissions",
		formPart{field: "file", filename: "dir/work.zip", value: "data"},
		formPart{field: "student_id", value: "  ivanov.ia  "},
		formPart{field: "assignment_id", value: "hw2-rest"},
	)
	rec := serve(h, req)
	if rec.Code != nethttp.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/submissions/"+testSubmissionID {
		t.Fatalf("Location = %q, want %q", got, "/submissions/"+testSubmissionID)
	}
	body := rec.Body.String()
	for _, key := range []string{`"submission"`, `"report"`, `"student_id"`, `"artifact_id"`, `"submitted_at"`, `"analyzed_at"`, `"size_bytes"`} {
		if !strings.Contains(body, key) {
			t.Errorf("response body has no %s: %s", key, body)
		}
	}

	var got submissionWithReportResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	wantSubmission := submissionResponse{
		ID:           testSubmissionID,
		StudentID:    "ivanov.ia",
		AssignmentID: "hw2-rest",
		ArtifactID:   testArtifactID,
		Filename:     "work.zip",
		SizeBytes:    4,
		SubmittedAt:  wantSubmittedAt,
	}
	if got.Submission != wantSubmission {
		t.Errorf("submission = %+v, want %+v", got.Submission, wantSubmission)
	}
	if got.Report.SubmissionID != testSubmissionID || !got.Report.Success || got.Report.AnalyzedAt != wantAnalyzedAt {
		t.Errorf("report = %+v", got.Report)
	}
	if len(got.Report.Checks) != 1 || got.Report.Checks[0].Name != "non_empty_file" {
		t.Errorf("checks = %+v", got.Report.Checks)
	}
	if repo.createCalls != 1 || repo.lastCreated.StudentID != "ivanov.ia" || repo.lastCreated.Filename != "work.zip" {
		t.Errorf("created submission = %+v", repo.lastCreated)
	}
	if analyzer.analyzeCalls != 1 || string(analyzer.lastData) != "data" {
		t.Errorf("analyzer calls = %d, data = %q", analyzer.analyzeCalls, analyzer.lastData)
	}
	if len(files.saved) != 1 || string(files.saved[0]) != "data" {
		t.Errorf("saved files = %q", files.saved)
	}
}

func TestPostSubmissionEmptyFileRedReportIsCreated(t *testing.T) {
	h, files, _, analyzer, _ := newTestHandler(t, 100)
	files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 0}
	analyzer.analyzeReport = domain.Report{
		SubmissionID: testSubmissionID,
		Success:      false,
		Checks:       []domain.CheckResult{{Name: "non_empty_file", Passed: false, Details: "файл пустой"}},
		AnalyzedAt:   testTime.Add(time.Second),
	}

	req := multipartRequest(t, nethttp.MethodPost, "/submissions",
		formPart{field: "student_id", value: "ivanov.ia"},
		formPart{field: "assignment_id", value: "hw2-rest"},
		formPart{field: "file", filename: "empty.zip", value: ""},
	)
	rec := serve(h, req)
	if rec.Code != nethttp.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
	}
	var got submissionWithReportResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Submission.SizeBytes != 0 || got.Report.Success || len(got.Report.Checks) != 1 {
		t.Fatalf("response = %+v", got)
	}
}

func TestPostSubmissionFilename(t *testing.T) {
	t.Run("base name", func(t *testing.T) {
		h, files, repo, analyzer, _ := newTestHandler(t, 100)
		files.saveResult = domain.Artifact{ID: testArtifactID}
		analyzer.analyzeReport = sampleReport()

		req := multipartRequest(t, nethttp.MethodPost, "/submissions",
			formPart{field: "student_id", value: "ivanov.ia"},
			formPart{field: "assignment_id", value: "hw2-rest"},
			formPart{field: "file", filename: "nested/dir/archive.zip", value: "x"},
		)
		rec := serve(h, req)
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
		}
		if repo.lastCreated.Filename != "archive.zip" {
			t.Fatalf("filename = %q, want %q", repo.lastCreated.Filename, "archive.zip")
		}
	})

	t.Run("truncated to 255 runes", func(t *testing.T) {
		h, files, repo, analyzer, _ := newTestHandler(t, 100)
		files.saveResult = domain.Artifact{ID: testArtifactID}
		analyzer.analyzeReport = sampleReport()
		longName := strings.Repeat("я", 300) + ".zip"

		req := multipartRequest(t, nethttp.MethodPost, "/submissions",
			formPart{field: "student_id", value: "ivanov.ia"},
			formPart{field: "assignment_id", value: "hw2-rest"},
			formPart{field: "file", filename: longName, value: "x"},
		)
		rec := serve(h, req)
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
		}
		runes := []rune(repo.lastCreated.Filename)
		if len(runes) != 255 {
			t.Fatalf("len(filename) = %d runes, want 255", len(runes))
		}
	})

	t.Run("empty filename gets fallback", func(t *testing.T) {
		h, files, repo, analyzer, _ := newTestHandler(t, 100)
		files.saveResult = domain.Artifact{ID: testArtifactID}
		analyzer.analyzeReport = sampleReport()

		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("student_id", "ivanov.ia")
		_ = writer.WriteField("assignment_id", "hw2-rest")
		part, err := writer.CreateFormFile("file", "")
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = part.Write([]byte("x"))
		_ = writer.Close()
		req := httptest.NewRequest(nethttp.MethodPost, "/submissions", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())

		rec := serve(h, req)
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
		}
		if repo.lastCreated.Filename == "" {
			t.Fatal("filename is empty")
		}
	})
}

func TestPostSubmissionValidation(t *testing.T) {
	tests := []struct {
		name string
		req  func(t *testing.T) *nethttp.Request
	}{
		{
			name: "no file part",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "student_id", value: "ivanov.ia"},
					formPart{field: "assignment_id", value: "hw2-rest"},
				)
			},
		},
		{
			name: "not multipart",
			req: func(t *testing.T) *nethttp.Request {
				req := httptest.NewRequest(nethttp.MethodPost, "/submissions", strings.NewReader("x"))
				req.Header.Set("Content-Type", "text/plain")
				return req
			},
		},
		{
			name: "missing student id",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "assignment_id", value: "hw2-rest"},
					formPart{field: "file", filename: "work.zip", value: "x"},
				)
			},
		},
		{
			name: "invalid student id",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "student_id", value: "   "},
					formPart{field: "assignment_id", value: "hw2-rest"},
					formPart{field: "file", filename: "work.zip", value: "x"},
				)
			},
		},
		{
			name: "student id too long",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "student_id", value: strings.Repeat("я", domain.MaxStudentIDLength+1)},
					formPart{field: "assignment_id", value: "hw2-rest"},
					formPart{field: "file", filename: "work.zip", value: "x"},
				)
			},
		},
		{
			name: "missing assignment id",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "student_id", value: "ivanov.ia"},
					formPart{field: "file", filename: "work.zip", value: "x"},
				)
			},
		},
		{
			name: "invalid assignment id",
			req: func(t *testing.T) *nethttp.Request {
				return multipartRequest(t, nethttp.MethodPost, "/submissions",
					formPart{field: "student_id", value: "ivanov.ia"},
					formPart{field: "assignment_id", value: "bad id"},
					formPart{field: "file", filename: "work.zip", value: "x"},
				)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, files, repo, analyzer, _ := newTestHandler(t, 100)

			rec := serve(h, test.req(t))
			requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
			if files.saveCalls != 0 || repo.createCalls != 0 || analyzer.analyzeCalls != 0 {
				t.Fatalf("calls: save=%d create=%d analyze=%d, want 0", files.saveCalls, repo.createCalls, analyzer.analyzeCalls)
			}
		})
	}
}

func TestPostSubmissionFileLimit(t *testing.T) {
	t.Run("too large", func(t *testing.T) {
		h, files, repo, _, _ := newTestHandler(t, 4)

		req := multipartRequest(t, nethttp.MethodPost, "/submissions",
			formPart{field: "student_id", value: "ivanov.ia"},
			formPart{field: "assignment_id", value: "hw2-rest"},
			formPart{field: "file", filename: "work.zip", value: "12345"},
		)
		rec := serve(h, req)
		requireError(t, rec, nethttp.StatusRequestEntityTooLarge, "file_too_large")
		if files.saveCalls != 0 || repo.createCalls != 0 {
			t.Fatalf("save calls = %d, create calls = %d, want 0", files.saveCalls, repo.createCalls)
		}
	})

	t.Run("exactly limit", func(t *testing.T) {
		h, files, _, analyzer, _ := newTestHandler(t, 4)
		files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 4}
		analyzer.analyzeReport = sampleReport()

		req := multipartRequest(t, nethttp.MethodPost, "/submissions",
			formPart{field: "student_id", value: "ivanov.ia"},
			formPart{field: "assignment_id", value: "hw2-rest"},
			formPart{field: "file", filename: "work.zip", value: "1234"},
		)
		rec := serve(h, req)
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
		}
	})
}

func TestPostSubmissionStoreUnavailable(t *testing.T) {
	h, files, repo, analyzer, logs := newTestHandler(t, 100)
	files.saveErr = errors.Join(domain.ErrStoreUnavailable, errors.New("connection refused"))

	rec := serve(h, validSubmitRequest(t))
	requireError(t, rec, nethttp.StatusServiceUnavailable, "store_unavailable")
	if repo.createCalls != 0 || analyzer.analyzeCalls != 0 {
		t.Fatalf("create calls = %d, analyze calls = %d, want 0", repo.createCalls, analyzer.analyzeCalls)
	}
	if !strings.Contains(logs.String(), "connection refused") {
		t.Fatalf("logs do not contain cause: %s", logs.String())
	}
}

func TestPostSubmissionRepositoryFailure(t *testing.T) {
	h, files, repo, analyzer, logs := newTestHandler(t, 100)
	files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 4}
	repo.createErr = errors.New("db is locked")

	rec := serve(h, validSubmitRequest(t))
	requireError(t, rec, nethttp.StatusInternalServerError, "internal")
	if strings.Contains(rec.Body.String(), "db is locked") {
		t.Fatalf("response leaks internal error: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "db is locked") {
		t.Fatalf("logs do not contain internal error: %s", logs.String())
	}
	if len(files.deletedIDs) != 1 || files.deletedIDs[0] != testArtifactID {
		t.Fatalf("deleted IDs = %v, want [%s]", files.deletedIDs, testArtifactID)
	}
	if analyzer.analyzeCalls != 0 {
		t.Fatalf("analyze calls = %d, want 0", analyzer.analyzeCalls)
	}
}

func TestPostSubmissionAnalysisUnavailable(t *testing.T) {
	h, files, repo, analyzer, logs := newTestHandler(t, 100)
	files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 4}
	analyzer.analyzeErr = errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))

	rec := serve(h, validSubmitRequest(t))
	if rec.Code != nethttp.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusServiceUnavailable, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details struct {
				SubmissionID string `json:"submission_id"`
				Status       string `json:"status"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error.Code != "analysis_unavailable" {
		t.Fatalf("code = %q, want analysis_unavailable", body.Error.Code)
	}
	if body.Error.Details.SubmissionID != testSubmissionID || body.Error.Details.Status != "analysis_pending" {
		t.Fatalf("details = %+v", body.Error.Details)
	}
	if body.Error.Message == "" {
		t.Fatal("message is empty")
	}
	if repo.createCalls != 1 || len(files.deletedIDs) != 0 {
		t.Fatalf("create calls = %d, deleted = %v", repo.createCalls, files.deletedIDs)
	}
	if !strings.Contains(logs.String(), "timeout") {
		t.Fatalf("logs do not contain cause: %s", logs.String())
	}
}

func TestPostSubmissionAnalyzerUnexpectedError(t *testing.T) {
	h, files, repo, analyzer, logs := newTestHandler(t, 100)
	files.saveResult = domain.Artifact{ID: testArtifactID, SizeBytes: 4}
	analyzer.analyzeErr = errors.New("bad analyze response")

	rec := serve(h, validSubmitRequest(t))
	requireError(t, rec, nethttp.StatusInternalServerError, "internal")
	if strings.Contains(rec.Body.String(), "bad analyze response") {
		t.Fatalf("response leaks internal error: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "bad analyze response") {
		t.Fatalf("logs do not contain internal error: %s", logs.String())
	}
	if repo.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", repo.createCalls)
	}
}

func TestGetSubmission(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, _, repo, _, _ := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+testSubmissionID, nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		var got submissionResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		want := newSubmissionResponse(sampleSubmission())
		if got != want {
			t.Fatalf("submission = %+v, want %+v", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		h, _, _, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+missingID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
	})

	t.Run("invalid id", func(t *testing.T) {
		h, _, repo, _, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+invalidID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
		if repo.getCalls != 0 {
			t.Fatalf("repository get calls = %d, want 0", repo.getCalls)
		}
	})
}

func TestGetSubmissionReport(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, _, repo, analyzer, _ := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer.reportResult = sampleReport()

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+testSubmissionID+"/report", nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		var got reportResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.SubmissionID != testSubmissionID || !got.Success || got.AnalyzedAt != wantAnalyzedAt {
			t.Fatalf("report = %+v", got)
		}
	})

	t.Run("submission not found", func(t *testing.T) {
		h, _, _, analyzer, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+missingID+"/report", nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
		if analyzer.reportCalls != 0 {
			t.Fatalf("analyzer report calls = %d, want 0", analyzer.reportCalls)
		}
	})

	t.Run("report not found", func(t *testing.T) {
		h, _, repo, analyzer, _ := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer.reportErr = domain.ErrReportNotFound

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+testSubmissionID+"/report", nil))
		requireError(t, rec, nethttp.StatusNotFound, "report_not_found")
	})

	t.Run("analysis unavailable", func(t *testing.T) {
		h, _, repo, analyzer, logs := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer.reportErr = errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+testSubmissionID+"/report", nil))
		requireError(t, rec, nethttp.StatusServiceUnavailable, "analysis_unavailable")
		if !strings.Contains(logs.String(), "timeout") {
			t.Fatalf("logs do not contain cause: %s", logs.String())
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		h, _, repo, analyzer, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+invalidID+"/report", nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
		if repo.getCalls != 0 || analyzer.reportCalls != 0 {
			t.Fatalf("get calls = %d, report calls = %d, want 0", repo.getCalls, analyzer.reportCalls)
		}
	})

	t.Run("unexpected error", func(t *testing.T) {
		h, _, repo, analyzer, logs := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer.reportErr = errors.New("bad analyze response")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/submissions/"+testSubmissionID+"/report", nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "bad analyze response") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func TestRetryAnalysis(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, files, repo, analyzer, _ := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		files.fetchData = []byte("stored bytes")
		analyzer.analyzeReport = sampleReport()

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+testSubmissionID+"/analysis", nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		var got reportResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.SubmissionID != testSubmissionID || !got.Success {
			t.Fatalf("report = %+v", got)
		}
		if files.lastFetchID != testArtifactID || analyzer.analyzeCalls != 1 || string(analyzer.lastData) != "stored bytes" {
			t.Fatalf("fetch id = %q, analyze calls = %d, data = %q", files.lastFetchID, analyzer.analyzeCalls, analyzer.lastData)
		}
	})

	t.Run("submission not found", func(t *testing.T) {
		h, files, _, analyzer, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+missingID+"/analysis", nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
		if files.fetchCalls != 0 || analyzer.analyzeCalls != 0 {
			t.Fatalf("fetch calls = %d, analyze calls = %d, want 0", files.fetchCalls, analyzer.analyzeCalls)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		h, files, repo, analyzer, _ := newTestHandler(t, 100)

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+invalidID+"/analysis", nil))
		requireError(t, rec, nethttp.StatusNotFound, "submission_not_found")
		if repo.getCalls != 0 || files.fetchCalls != 0 || analyzer.analyzeCalls != 0 {
			t.Fatalf("calls: get=%d fetch=%d analyze=%d, want 0", repo.getCalls, files.fetchCalls, analyzer.analyzeCalls)
		}
	})

	t.Run("store unavailable", func(t *testing.T) {
		h, files, repo, analyzer, logs := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		files.fetchErr = errors.Join(domain.ErrStoreUnavailable, errors.New("connection refused"))

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+testSubmissionID+"/analysis", nil))
		requireError(t, rec, nethttp.StatusServiceUnavailable, "store_unavailable")
		if analyzer.analyzeCalls != 0 {
			t.Fatalf("analyze calls = %d, want 0", analyzer.analyzeCalls)
		}
		if !strings.Contains(logs.String(), "connection refused") {
			t.Fatalf("logs do not contain cause: %s", logs.String())
		}
	})

	t.Run("artifact missing is internal error", func(t *testing.T) {
		h, files, repo, analyzer, logs := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		files.fetchErr = domain.ErrArtifactNotFound

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+testSubmissionID+"/analysis", nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if analyzer.analyzeCalls != 0 {
			t.Fatalf("analyze calls = %d, want 0", analyzer.analyzeCalls)
		}
		if !strings.Contains(logs.String(), "artifact not found") {
			t.Fatalf("logs do not contain cause: %s", logs.String())
		}
	})

	t.Run("analysis unavailable", func(t *testing.T) {
		h, files, repo, analyzer, logs := newTestHandler(t, 100)
		repo.items[testSubmissionID] = sampleSubmission()
		files.fetchData = []byte("bytes")
		analyzer.analyzeErr = errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))

		rec := serve(h, httptest.NewRequest(nethttp.MethodPost, "/submissions/"+testSubmissionID+"/analysis", nil))
		requireError(t, rec, nethttp.StatusServiceUnavailable, "analysis_unavailable")
		if !strings.Contains(logs.String(), "timeout") {
			t.Fatalf("logs do not contain cause: %s", logs.String())
		}
	})
}

type formPart struct {
	field    string
	filename string
	value    string
}

func multipartRequest(t *testing.T, method, path string, parts ...formPart) *nethttp.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, part := range parts {
		if part.field == "file" {
			filePart, err := writer.CreateFormFile(part.field, part.filename)
			if err != nil {
				t.Fatalf("CreateFormFile: %v", err)
			}
			if _, err := filePart.Write([]byte(part.value)); err != nil {
				t.Fatalf("write file part: %v", err)
			}
			continue
		}
		if err := writer.WriteField(part.field, part.value); err != nil {
			t.Fatalf("WriteField: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func validSubmitRequest(t *testing.T) *nethttp.Request {
	t.Helper()
	return multipartRequest(t, nethttp.MethodPost, "/submissions",
		formPart{field: "student_id", value: "ivanov.ia"},
		formPart{field: "assignment_id", value: "hw2-rest"},
		formPart{field: "file", filename: "work.zip", value: "data"},
	)
}

func newTestHandler(t *testing.T, max int64) (*Handler, *fakeFileStore, *fakeSubmissionRepository, *fakeAnalyzer, *bytes.Buffer) {
	t.Helper()
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID}}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	submit := usecase.NewSubmitWork(files, repo, analyzer, fakeIDs{id: testSubmissionID}, fakeClock{now: testTime}, max, logger)
	retry := usecase.NewRetryAnalysis(repo, files, analyzer)
	getSubmission := usecase.NewGetSubmission(repo)
	getReport := usecase.NewGetReport(repo, analyzer)
	summary := usecase.NewAssignmentSummary(repo, analyzer)
	return New(submit, retry, getSubmission, getReport, summary, max, logger), files, repo, analyzer, logs
}

func serve(h *Handler, req *nethttp.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux := nethttp.NewServeMux()
	h.Register(mux)
	mux.ServeHTTP(rec, req)
	return rec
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

type fakeFileStore struct {
	saved         [][]byte
	saveResult    domain.Artifact
	saveErr       error
	saveCalls     int
	fetchData     []byte
	fetchErr      error
	fetchCalls    int
	lastFetchID   string
	deleteErr     error
	deletedIDs    []string
	deleteCtxErrs []error
}

func (f *fakeFileStore) Save(_ context.Context, data []byte) (domain.Artifact, error) {
	f.saveCalls++
	f.saved = append(f.saved, append([]byte(nil), data...))
	if f.saveErr != nil {
		return domain.Artifact{}, f.saveErr
	}
	return f.saveResult, nil
}

func (f *fakeFileStore) Fetch(_ context.Context, artifactID string) ([]byte, error) {
	f.fetchCalls++
	f.lastFetchID = artifactID
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return f.fetchData, nil
}

func (f *fakeFileStore) Delete(ctx context.Context, artifactID string) error {
	f.deleteCtxErrs = append(f.deleteCtxErrs, ctx.Err())
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedIDs = append(f.deletedIDs, artifactID)
	return nil
}

type fakeSubmissionRepository struct {
	items                map[string]domain.Submission
	createErr            error
	getErr               error
	listErr              error
	listResult           []domain.Submission
	lastCreated          domain.Submission
	createCalls          int
	getCalls             int
	listCalls            int
	lastListAssignmentID string
}

func newFakeSubmissionRepository() *fakeSubmissionRepository {
	return &fakeSubmissionRepository{items: make(map[string]domain.Submission)}
}

func (f *fakeSubmissionRepository) Create(_ context.Context, submission domain.Submission) error {
	f.createCalls++
	f.lastCreated = submission
	if f.createErr != nil {
		return f.createErr
	}
	f.items[submission.ID] = submission
	return nil
}

func (f *fakeSubmissionRepository) Get(_ context.Context, id string) (domain.Submission, error) {
	f.getCalls++
	if f.getErr != nil {
		return domain.Submission{}, f.getErr
	}
	submission, ok := f.items[id]
	if !ok {
		return domain.Submission{}, domain.ErrSubmissionNotFound
	}
	return submission, nil
}

func (f *fakeSubmissionRepository) ListByAssignment(_ context.Context, assignmentID string) ([]domain.Submission, error) {
	f.listCalls++
	f.lastListAssignmentID = assignmentID
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResult != nil {
		return f.listResult, nil
	}
	var result []domain.Submission
	for _, submission := range f.items {
		if submission.AssignmentID == assignmentID {
			result = append(result, submission)
		}
	}
	return result, nil
}

type fakeAnalyzer struct {
	analyzeReport    domain.Report
	analyzeErr       error
	analyzeCalls     int
	lastSubmissionID string
	lastData         []byte
	reportResult     domain.Report
	reportErr        error
	reportCalls      int
	reportsResult    map[string]domain.Report
	reportsErr       error
	reportsCalls     int
	lastReportsIDs   []string
}

func (f *fakeAnalyzer) Analyze(_ context.Context, submissionID string, data []byte) (domain.Report, error) {
	f.analyzeCalls++
	f.lastSubmissionID = submissionID
	f.lastData = append([]byte(nil), data...)
	if f.analyzeErr != nil {
		return domain.Report{}, f.analyzeErr
	}
	return f.analyzeReport, nil
}

func (f *fakeAnalyzer) Report(_ context.Context, submissionID string) (domain.Report, error) {
	f.reportCalls++
	f.lastSubmissionID = submissionID
	if f.reportErr != nil {
		return domain.Report{}, f.reportErr
	}
	return f.reportResult, nil
}

func (f *fakeAnalyzer) Reports(_ context.Context, submissionIDs []string) (map[string]domain.Report, error) {
	f.reportsCalls++
	f.lastReportsIDs = append([]string(nil), submissionIDs...)
	if f.reportsErr != nil {
		return nil, f.reportsErr
	}
	return f.reportsResult, nil
}

type fakeIDs struct {
	id string
}

func (f fakeIDs) NewID() string {
	return f.id
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}
