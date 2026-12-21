package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

// GetReport возвращает сохранённый отчёт по submission_id.
type GetReport struct {
	reports ReportRepository
}

func NewGetReport(reports ReportRepository) GetReport {
	return GetReport{reports: reports}
}

func (uc GetReport) Execute(ctx context.Context, submissionID string) (domain.Report, error) {
	if !domain.IsValidSubmissionID(submissionID) {
		return domain.Report{}, fmt.Errorf("get report: %w", domain.ErrReportNotFound)
	}

	report, err := uc.reports.Get(ctx, submissionID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("get report: %w", err)
	}

	return report, nil
}
