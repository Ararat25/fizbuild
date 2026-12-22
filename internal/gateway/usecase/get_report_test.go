package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

func sampleSubmission() domain.Submission {
	return domain.Submission{
		ID:           testSubmissionID,
		StudentID:    "ivanov.ia",
		AssignmentID: "hw2-rest",
		ArtifactID:   testArtifactID,
		Filename:     "work.zip",
		SizeBytes:    8,
		SubmittedAt:  testNow.UTC(),
	}
}

func TestRetryAnalysis(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		files := &fakeFileStore{fetchData: []byte("stored bytes")}
		want := domain.Report{SubmissionID: testSubmissionID, Success: true}
		analyzer := &fakeAnalyzer{analyzeReport: want}
		uc := NewRetryAnalysis(repo, files, analyzer)

		got, err := uc.Execute(context.Background(), testSubmissionID)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got.SubmissionID != testSubmissionID || !got.Success {
			t.Fatalf("report = %+v, want %+v", got, want)
		}
		if files.lastFetchID != testArtifactID {
			t.Errorf("fetch artifact id = %q, want %q", files.lastFetchID, testArtifactID)
		}
		if analyzer.analyzeCalls != 1 || analyzer.lastSubmissionID != testSubmissionID || string(analyzer.lastData) != "stored bytes" {
			t.Fatalf("analyzer calls = %d, id = %q, data = %q", analyzer.analyzeCalls, analyzer.lastSubmissionID, analyzer.lastData)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		files := &fakeFileStore{}
		uc := NewRetryAnalysis(repo, files, &fakeAnalyzer{})

		_, err := uc.Execute(context.Background(), invalidID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
		if repo.getCalls != 0 || files.fetchCalls != 0 {
			t.Fatalf("get calls = %d, fetch calls = %d, want 0", repo.getCalls, files.fetchCalls)
		}
	})

	t.Run("submission not found", func(t *testing.T) {
		uc := NewRetryAnalysis(newFakeSubmissionRepository(), &fakeFileStore{}, &fakeAnalyzer{})

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		boom := errors.New("db is locked")
		repo.getErr = boom
		uc := NewRetryAnalysis(repo, &fakeFileStore{}, &fakeAnalyzer{})

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
	})

	t.Run("store unavailable", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		files := &fakeFileStore{fetchErr: errors.Join(domain.ErrStoreUnavailable, errors.New("timeout"))}
		uc := NewRetryAnalysis(repo, files, &fakeAnalyzer{})

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Execute() error = %v, want ErrStoreUnavailable", err)
		}
	})

	t.Run("artifact not found", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		files := &fakeFileStore{fetchErr: domain.ErrArtifactNotFound}
		analyzer := &fakeAnalyzer{}
		uc := NewRetryAnalysis(repo, files, analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrArtifactNotFound) {
			t.Fatalf("Execute() error = %v, want ErrArtifactNotFound", err)
		}
		if analyzer.analyzeCalls != 0 {
			t.Fatalf("analyzer calls = %d, want 0", analyzer.analyzeCalls)
		}
	})

	t.Run("analysis unavailable", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		files := &fakeFileStore{fetchData: []byte("bytes")}
		analyzer := &fakeAnalyzer{analyzeErr: domain.ErrAnalysisUnavailable}
		uc := NewRetryAnalysis(repo, files, analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Execute() error = %v, want ErrAnalysisUnavailable", err)
		}
	})
}

func TestGetSubmission(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		uc := NewGetSubmission(repo)

		got, err := uc.Execute(context.Background(), testSubmissionID)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got.ID != testSubmissionID || got.Filename != "work.zip" {
			t.Fatalf("submission = %+v", got)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		uc := NewGetSubmission(repo)

		_, err := uc.Execute(context.Background(), invalidID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
		if repo.getCalls != 0 {
			t.Fatalf("get calls = %d, want 0", repo.getCalls)
		}
	})

	t.Run("not found", func(t *testing.T) {
		uc := NewGetSubmission(newFakeSubmissionRepository())

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
	})
}

func TestGetReport(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		want := domain.Report{SubmissionID: testSubmissionID, Success: true}
		analyzer := &fakeAnalyzer{reportResult: want}
		uc := NewGetReport(repo, analyzer)

		got, err := uc.Execute(context.Background(), testSubmissionID)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if got.SubmissionID != testSubmissionID || !got.Success {
			t.Fatalf("report = %+v, want %+v", got, want)
		}
		if analyzer.reportCalls != 1 {
			t.Fatalf("report calls = %d, want 1", analyzer.reportCalls)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		analyzer := &fakeAnalyzer{}
		uc := NewGetReport(repo, analyzer)

		_, err := uc.Execute(context.Background(), invalidID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
		if repo.getCalls != 0 || analyzer.reportCalls != 0 {
			t.Fatalf("get calls = %d, report calls = %d, want 0", repo.getCalls, analyzer.reportCalls)
		}
	})

	t.Run("submission not found", func(t *testing.T) {
		analyzer := &fakeAnalyzer{}
		uc := NewGetReport(newFakeSubmissionRepository(), analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrSubmissionNotFound) {
			t.Fatalf("Execute() error = %v, want ErrSubmissionNotFound", err)
		}
		if analyzer.reportCalls != 0 {
			t.Fatalf("report calls = %d, want 0", analyzer.reportCalls)
		}
	})

	t.Run("report not found", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer := &fakeAnalyzer{reportErr: domain.ErrReportNotFound}
		uc := NewGetReport(repo, analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrReportNotFound) {
			t.Fatalf("Execute() error = %v, want ErrReportNotFound", err)
		}
	})

	t.Run("analysis unavailable", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		repo.items[testSubmissionID] = sampleSubmission()
		analyzer := &fakeAnalyzer{reportErr: errors.Join(domain.ErrAnalysisUnavailable, errors.New("timeout"))}
		uc := NewGetReport(repo, analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, domain.ErrAnalysisUnavailable) {
			t.Fatalf("Execute() error = %v, want ErrAnalysisUnavailable", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		repo := newFakeSubmissionRepository()
		boom := errors.New("db is locked")
		repo.getErr = boom
		analyzer := &fakeAnalyzer{}
		uc := NewGetReport(repo, analyzer)

		_, err := uc.Execute(context.Background(), testSubmissionID)
		if !errors.Is(err, boom) {
			t.Fatalf("Execute() error = %v, want wrapped boom", err)
		}
		if analyzer.reportCalls != 0 {
			t.Fatalf("report calls = %d, want 0", analyzer.reportCalls)
		}
	})
}
