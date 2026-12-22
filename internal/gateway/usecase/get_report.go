package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// GetReport проверяет наличие сдачи и запрашивает её отчёт у Analyze.
type GetReport struct {
	submissions SubmissionRepository
	analyzer    Analyzer
}

func NewGetReport(submissions SubmissionRepository, analyzer Analyzer) GetReport {
	return GetReport{submissions: submissions, analyzer: analyzer}
}

func (uc GetReport) Execute(ctx context.Context, submissionID string) (domain.Report, error) {
	if !domain.IsValidSubmissionID(submissionID) {
		return domain.Report{}, fmt.Errorf("get report: %w", domain.ErrSubmissionNotFound)
	}

	if _, err := uc.submissions.Get(ctx, submissionID); err != nil {
		return domain.Report{}, fmt.Errorf("get submission: %w", err)
	}

	report, err := uc.analyzer.Report(ctx, submissionID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("get report: %w", err)
	}

	return report, nil
}
