package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

// GetReports возвращает найденные отчёты по пачке submission_id.
type GetReports struct {
	reports ReportRepository
}

func NewGetReports(reports ReportRepository) GetReports {
	return GetReports{reports: reports}
}

func (uc GetReports) Execute(ctx context.Context, submissionIDs []string) ([]domain.Report, error) {
	if len(submissionIDs) < 1 || len(submissionIDs) > domain.MaxReportBatchSize {
		return nil, fmt.Errorf("get reports: %w", domain.ErrInvalidReportBatch)
	}

	unique := make([]string, 0, len(submissionIDs))
	seen := make(map[string]struct{}, len(submissionIDs))
	for _, id := range submissionIDs {
		if !domain.IsValidSubmissionID(id) {
			return nil, fmt.Errorf("get reports: %w", domain.ErrInvalidSubmissionID)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	reports, err := uc.reports.GetMany(ctx, unique)
	if err != nil {
		return nil, fmt.Errorf("get reports: %w", err)
	}

	if reports == nil {
		reports = []domain.Report{}
	}

	return reports, nil
}
