package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

const (
	testSubmissionID = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	testArtifactID   = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"
	invalidID        = "not-a-uuid"
)

var testNow = time.Date(2026, 12, 20, 13, 15, 30, 0, time.FixedZone("MSK", 3*60*60))

func validInput() SubmitInput {
	return SubmitInput{
		StudentID:    "  ivanov.ia  ",
		AssignmentID: "hw2-rest",
		Filename:     "work.zip",
		Data:         []byte("zip data"),
	}
}

func newSubmitWork(files *fakeFileStore, repo *fakeSubmissionRepository, analyzer *fakeAnalyzer, max int64, logger *slog.Logger) SubmitWork {
	if logger == nil {
		logger = discardLogger()
	}
	return NewSubmitWork(files, repo, analyzer, fakeIDs{id: testSubmissionID}, fakeClock{now: testNow}, max, logger)
}

func TestSubmitWorkSuccess(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8}}
	repo := newFakeSubmissionRepository()
	wantReport := domain.Report{SubmissionID: testSubmissionID, Success: true}
	analyzer := &fakeAnalyzer{analyzeReport: wantReport}
	uc := newSubmitWork(files, repo, analyzer, 100, nil)

	submission, report, err := uc.Execute(context.Background(), validInput())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if submission.ID != testSubmissionID {
		t.Errorf("ID = %q, want %q", submission.ID, testSubmissionID)
	}
	if submission.StudentID != "ivanov.ia" {
		t.Errorf("StudentID = %q, want trimmed %q", submission.StudentID, "ivanov.ia")
	}
	if submission.AssignmentID != "hw2-rest" {
		t.Errorf("AssignmentID = %q", submission.AssignmentID)
	}
	if submission.ArtifactID != testArtifactID {
		t.Errorf("ArtifactID = %q, want %q", submission.ArtifactID, testArtifactID)
	}
	if submission.Filename != "work.zip" {
		t.Errorf("Filename = %q", submission.Filename)
	}
	if submission.SizeBytes != 8 {
		t.Errorf("SizeBytes = %d, want 8", submission.SizeBytes)
	}
	if submission.SubmittedAt.Location() != time.UTC {
		t.Errorf("SubmittedAt location = %v, want UTC", submission.SubmittedAt.Location())
	}
	if !submission.SubmittedAt.Equal(testNow) {
		t.Errorf("SubmittedAt = %v, want %v", submission.SubmittedAt, testNow)
	}
	if repo.createCalls != 1 || repo.lastCreated.ID != testSubmissionID {
		t.Fatalf("repository create calls = %d, last = %+v", repo.createCalls, repo.lastCreated)
	}
	if analyzer.analyzeCalls != 1 || analyzer.lastSubmissionID != testSubmissionID || string(analyzer.lastData) != "zip data" {
		t.Fatalf("analyzer calls = %d, id = %q, data = %q", analyzer.analyzeCalls, analyzer.lastSubmissionID, analyzer.lastData)
	}
	if report.SubmissionID != testSubmissionID || !report.Success {
		t.Errorf("report = %+v", report)
	}
	if files.saveCalls != 1 || len(files.deletedIDs) != 0 {
		t.Errorf("save calls = %d, deletes = %v", files.saveCalls, files.deletedIDs)
	}
}

func TestSubmitWorkEmptyFileAccepted(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 0}}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{analyzeReport: domain.Report{SubmissionID: testSubmissionID, Success: false}}
	uc := newSubmitWork(files, repo, analyzer, 100, nil)

	input := validInput()
	input.Data = nil
	submission, report, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if submission.SizeBytes != 0 || report.Success {
		t.Fatalf("submission size = %d, report success = %v", submission.SizeBytes, report.Success)
	}
	if files.saveCalls != 1 || analyzer.analyzeCalls != 1 {
		t.Fatalf("save calls = %d, analyze calls = %d", files.saveCalls, analyzer.analyzeCalls)
	}
}

func TestSubmitWorkValidation(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*SubmitInput)
		wantErr error
	}{
		{
			name:    "empty student id",
			change:  func(in *SubmitInput) { in.StudentID = "   " },
			wantErr: domain.ErrInvalidStudentID,
		},
		{
			name:    "student id too long",
			change:  func(in *SubmitInput) { in.StudentID = strings.Repeat("я", domain.MaxStudentIDLength+1) },
			wantErr: domain.ErrInvalidStudentID,
		},
		{
			name:    "invalid assignment id",
			change:  func(in *SubmitInput) { in.AssignmentID = "bad assignment" },
			wantErr: domain.ErrInvalidAssignmentID,
		},
		{
			name:    "empty assignment id",
			change:  func(in *SubmitInput) { in.AssignmentID = "" },
			wantErr: domain.ErrInvalidAssignmentID,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files := &fakeFileStore{}
			repo := newFakeSubmissionRepository()
			analyzer := &fakeAnalyzer{}
			uc := newSubmitWork(files, repo, analyzer, 100, nil)
			input := validInput()
			test.change(&input)

			_, _, err := uc.Execute(context.Background(), input)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Execute() error = %v, want %v", err, test.wantErr)
			}
			if files.saveCalls != 0 || repo.createCalls != 0 || analyzer.analyzeCalls != 0 {
				t.Fatalf("calls: save=%d create=%d analyze=%d, want 0", files.saveCalls, repo.createCalls, analyzer.analyzeCalls)
			}
		})
	}
}

func TestSubmitWorkFileTooLarge(t *testing.T) {
	files := &fakeFileStore{}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{}
	uc := newSubmitWork(files, repo, analyzer, 4, nil)
	input := validInput()
	input.Data = []byte("12345")

	_, _, err := uc.Execute(context.Background(), input)
	if !errors.Is(err, domain.ErrFileTooLarge) {
		t.Fatalf("Execute() error = %v, want ErrFileTooLarge", err)
	}
	if files.saveCalls != 0 || repo.createCalls != 0 {
		t.Fatalf("save calls = %d, create calls = %d, want 0", files.saveCalls, repo.createCalls)
	}
}

func TestSubmitWorkExactlyMaxFileAccepted(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 4}}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{}
	uc := newSubmitWork(files, repo, analyzer, 4, nil)
	input := validInput()
	input.Data = []byte("1234")

	if _, _, err := uc.Execute(context.Background(), input); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
}

func TestSubmitWorkStoreUnavailable(t *testing.T) {
	boom := errors.Join(domain.ErrStoreUnavailable, errors.New("connection refused"))
	files := &fakeFileStore{saveErr: boom}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{}
	uc := newSubmitWork(files, repo, analyzer, 100, nil)

	_, _, err := uc.Execute(context.Background(), validInput())
	if !errors.Is(err, domain.ErrStoreUnavailable) {
		t.Fatalf("Execute() error = %v, want ErrStoreUnavailable", err)
	}
	if repo.createCalls != 0 || analyzer.analyzeCalls != 0 {
		t.Fatalf("create calls = %d, analyze calls = %d, want 0", repo.createCalls, analyzer.analyzeCalls)
	}
}

func TestSubmitWorkRepositoryFailureDeletesArtifact(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8}}
	repo := newFakeSubmissionRepository()
	repo.createErr = errors.New("db is locked")
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	uc := newSubmitWork(files, repo, &fakeAnalyzer{}, 100, logger)

	_, _, err := uc.Execute(context.Background(), validInput())
	if err == nil || !strings.Contains(err.Error(), "db is locked") {
		t.Fatalf("Execute() error = %v, want db error", err)
	}
	if len(files.deletedIDs) != 1 || files.deletedIDs[0] != testArtifactID {
		t.Fatalf("deleted IDs = %v, want [%s]", files.deletedIDs, testArtifactID)
	}
	if len(files.deleteCtxErrs) != 1 || files.deleteCtxErrs[0] != nil {
		t.Fatalf("delete ctx errors = %v, want nil", files.deleteCtxErrs)
	}
}

func TestSubmitWorkRepositoryFailureLogsDeleteFailure(t *testing.T) {
	files := &fakeFileStore{
		saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8},
		deleteErr:  errors.New("store delete failed"),
	}
	repo := newFakeSubmissionRepository()
	repo.createErr = errors.New("db is locked")
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	uc := newSubmitWork(files, repo, &fakeAnalyzer{}, 100, logger)

	_, _, err := uc.Execute(context.Background(), validInput())
	if err == nil {
		t.Fatal("Execute() error = nil, want repository error")
	}
	if !strings.Contains(logs.String(), "store delete failed") {
		t.Fatalf("logs do not contain delete error: %s", logs.String())
	}
}

func TestSubmitWorkCompensationIgnoresCanceledRequestContext(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8}}
	repo := newFakeSubmissionRepository()
	repo.createErr = errors.New("db is locked")
	uc := newSubmitWork(files, repo, &fakeAnalyzer{}, 100, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := uc.Execute(ctx, validInput())
	if err == nil {
		t.Fatal("Execute() error = nil, want repository error")
	}
	if len(files.deleteCtxErrs) != 1 || files.deleteCtxErrs[0] != nil {
		t.Fatalf("delete ctx errors = %v, want nil (WithoutCancel)", files.deleteCtxErrs)
	}
}

func TestSubmitWorkAnalysisUnavailable(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8}}
	repo := newFakeSubmissionRepository()
	analyzer := &fakeAnalyzer{analyzeErr: errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))}
	uc := newSubmitWork(files, repo, analyzer, 100, nil)

	submission, report, err := uc.Execute(context.Background(), validInput())
	var pending *domain.AnalysisPendingError
	if !errors.As(err, &pending) {
		t.Fatalf("Execute() error = %v, want *AnalysisPendingError", err)
	}
	if pending.SubmissionID != testSubmissionID {
		t.Errorf("pending.SubmissionID = %q, want %q", pending.SubmissionID, testSubmissionID)
	}
	if !errors.Is(err, domain.ErrAnalysisUnavailable) {
		t.Error("error does not unwrap to ErrAnalysisUnavailable")
	}
	if submission.ID != testSubmissionID {
		t.Errorf("submission.ID = %q, want %q", submission.ID, testSubmissionID)
	}
	if report.SubmissionID != "" || report.Success || len(report.Checks) != 0 || !report.AnalyzedAt.IsZero() {
		t.Errorf("report = %+v, want zero", report)
	}
	if repo.createCalls != 1 || len(files.deletedIDs) != 0 {
		t.Fatalf("create calls = %d, deleted = %v", repo.createCalls, files.deletedIDs)
	}
}

func TestSubmitWorkAnalyzerUnexpectedError(t *testing.T) {
	files := &fakeFileStore{saveResult: domain.Artifact{ID: testArtifactID, SizeBytes: 8}}
	repo := newFakeSubmissionRepository()
	boom := errors.New("bad response")
	analyzer := &fakeAnalyzer{analyzeErr: boom}
	uc := newSubmitWork(files, repo, analyzer, 100, nil)

	submission, _, err := uc.Execute(context.Background(), validInput())
	if !errors.Is(err, boom) {
		t.Fatalf("Execute() error = %v, want wrapped boom", err)
	}
	var pending *domain.AnalysisPendingError
	if errors.As(err, &pending) {
		t.Fatal("unexpected error mapped to AnalysisPendingError")
	}
	if submission.ID != testSubmissionID {
		t.Errorf("submission.ID = %q, want %q", submission.ID, testSubmissionID)
	}
	if repo.createCalls != 1 || len(files.deletedIDs) != 0 {
		t.Fatalf("create calls = %d, deleted = %v", repo.createCalls, files.deletedIDs)
	}
}
