package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// RetryAnalysis повторно отправляет сохранённый файл в Analyze.
type RetryAnalysis struct {
	submissions SubmissionRepository
	files       FileStore
	analyzer    Analyzer
}

func NewRetryAnalysis(submissions SubmissionRepository, files FileStore, analyzer Analyzer) RetryAnalysis {
	return RetryAnalysis{submissions: submissions, files: files, analyzer: analyzer}
}

func (uc RetryAnalysis) Execute(ctx context.Context, submissionID string) (domain.Report, error) {
	if !domain.IsValidSubmissionID(submissionID) {
		return domain.Report{}, fmt.Errorf("retry analysis: %w", domain.ErrSubmissionNotFound)
	}

	submission, err := uc.submissions.Get(ctx, submissionID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("get submission: %w", err)
	}

	data, err := uc.files.Fetch(ctx, submission.ArtifactID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("fetch artifact %q: %w", submission.ArtifactID, err)
	}

	report, err := uc.analyzer.Analyze(ctx, submissionID, data)
	if err != nil {
		return domain.Report{}, fmt.Errorf("analyze submission: %w", err)
	}

	return report, nil
}
