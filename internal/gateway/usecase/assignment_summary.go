package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// AssignmentSummary собирает сводку по заданию из реестра сдач и отчётов Analyze.
type AssignmentSummary struct {
	submissions SubmissionRepository
	analyzer    Analyzer
}

func NewAssignmentSummary(submissions SubmissionRepository, analyzer Analyzer) AssignmentSummary {
	return AssignmentSummary{submissions: submissions, analyzer: analyzer}
}

func (uc AssignmentSummary) Execute(ctx context.Context, assignmentID string, latestOnly bool) (domain.Summary, error) {
	if !domain.IsValidAssignmentID(assignmentID) {
		return domain.Summary{}, fmt.Errorf("assignment summary: %w", domain.ErrInvalidAssignmentID)
	}

	submissions, err := uc.submissions.ListByAssignment(ctx, assignmentID)
	if err != nil {
		return domain.Summary{}, fmt.Errorf("list submissions for %q: %w", assignmentID, err)
	}
	if latestOnly {
		submissions = latestPerStudent(submissions)
	}
	if len(submissions) == 0 {
		return domain.Summary{AssignmentID: assignmentID, Items: []domain.SummaryItem{}}, nil
	}

	ids := make([]string, len(submissions))
	for i, submission := range submissions {
		ids[i] = submission.ID
	}

	reports, err := uc.analyzer.Reports(ctx, ids)
	if err != nil {
		return domain.Summary{}, fmt.Errorf("get reports for %q: %w", assignmentID, err)
	}

	return buildSummary(assignmentID, submissions, reports), nil
}

// latestPerStudent оставляет первую сдачу каждого студента: репозиторий отдаёт новые первыми.
func latestPerStudent(submissions []domain.Submission) []domain.Submission {
	seen := make(map[string]struct{}, len(submissions))
	latest := make([]domain.Submission, 0, len(submissions))

	for _, submission := range submissions {
		if _, ok := seen[submission.StudentID]; ok {
			continue
		}
		seen[submission.StudentID] = struct{}{}
		latest = append(latest, submission)
	}

	return latest
}

func buildSummary(assignmentID string, submissions []domain.Submission, reports map[string]domain.Report) domain.Summary {
	summary := domain.Summary{
		AssignmentID: assignmentID,
		Items:        make([]domain.SummaryItem, 0, len(submissions)),
	}

	for _, submission := range submissions {
		item := domain.SummaryItem{
			SubmissionID: submission.ID,
			StudentID:    submission.StudentID,
			SubmittedAt:  submission.SubmittedAt,
		}
		summary.Total++

		report, analyzed := reports[submission.ID]
		if !analyzed {
			item.Status = domain.SummaryStatusPending
			summary.Pending++
			summary.Items = append(summary.Items, item)
			continue
		}

		success := report.Success
		item.Status = domain.SummaryStatusAnalyzed
		item.Success = &success
		item.Checks = report.Checks
		if report.Success {
			summary.Passed++
		} else {
			summary.Failed++
		}
		summary.Items = append(summary.Items, item)
	}

	return summary
}
