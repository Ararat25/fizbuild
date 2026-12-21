package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

// AnalyzeSubmission проверяет архив и сохраняет отчёт под submission_id.
type AnalyzeSubmission struct {
	inspector ArchiveInspector
	reports   ReportRepository
	clock     Clock
	max       int64
}

func NewAnalyzeSubmission(inspector ArchiveInspector, reports ReportRepository, clock Clock, maxUploadBytes int64) AnalyzeSubmission {
	return AnalyzeSubmission{
		inspector: inspector,
		reports:   reports,
		clock:     clock,
		max:       maxUploadBytes,
	}
}

func (uc AnalyzeSubmission) Execute(ctx context.Context, submissionID string, data []byte) (domain.Report, error) {
	if !domain.IsValidSubmissionID(submissionID) {
		return domain.Report{}, fmt.Errorf("analyze submission: %w", domain.ErrInvalidSubmissionID)
	}
	if int64(len(data)) > uc.max {
		return domain.Report{}, fmt.Errorf("analyze submission: %w", domain.ErrFileTooLarge)
	}

	listing, err := uc.inspector.Inspect(data)
	if err != nil {
		if !errors.Is(err, domain.ErrInvalidArchive) {
			return domain.Report{}, fmt.Errorf("inspect archive: %w", err)
		}
		listing = domain.Listing{Opened: false}
	}

	checks, success := domain.Evaluate(int64(len(data)), listing)
	report := domain.Report{
		SubmissionID: submissionID,
		Success:      success,
		Checks:       checks,
		AnalyzedAt:   uc.clock.Now().UTC(),
	}

	if err := uc.reports.Save(ctx, report); err != nil {
		return domain.Report{}, fmt.Errorf("save report: %w", err)
	}

	return report, nil
}
