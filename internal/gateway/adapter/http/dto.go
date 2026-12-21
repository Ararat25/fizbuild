package http

import (
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

type checkResponse struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Details string `json:"details"`
}

type reportResponse struct {
	SubmissionID string          `json:"submission_id"`
	Success      bool            `json:"success"`
	Checks       []checkResponse `json:"checks"`
	AnalyzedAt   string          `json:"analyzed_at"`
}

type submissionResponse struct {
	ID           string `json:"id"`
	StudentID    string `json:"student_id"`
	AssignmentID string `json:"assignment_id"`
	ArtifactID   string `json:"artifact_id"`
	Filename     string `json:"filename"`
	SizeBytes    int64  `json:"size_bytes"`
	SubmittedAt  string `json:"submitted_at"`
}

type submissionWithReportResponse struct {
	Submission submissionResponse `json:"submission"`
	Report     reportResponse     `json:"report"`
}

type summaryItemResponse struct {
	SubmissionID string          `json:"submission_id"`
	StudentID    string          `json:"student_id"`
	SubmittedAt  string          `json:"submitted_at"`
	Status       string          `json:"status"`
	Success      *bool           `json:"success"`
	Checks       []checkResponse `json:"checks"`
}

type summaryResponse struct {
	AssignmentID string                `json:"assignment_id"`
	Total        int                   `json:"total"`
	Passed       int                   `json:"passed"`
	Failed       int                   `json:"failed"`
	Pending      int                   `json:"pending"`
	Items        []summaryItemResponse `json:"items"`
}

type analysisPendingDetails struct {
	SubmissionID string `json:"submission_id"`
	Status       string `json:"status"`
}

func newSubmissionResponse(submission domain.Submission) submissionResponse {
	return submissionResponse{
		ID:           submission.ID,
		StudentID:    submission.StudentID,
		AssignmentID: submission.AssignmentID,
		ArtifactID:   submission.ArtifactID,
		Filename:     submission.Filename,
		SizeBytes:    submission.SizeBytes,
		SubmittedAt:  submission.SubmittedAt.UTC().Format(time.RFC3339Nano),
	}
}

func newReportResponse(report domain.Report) reportResponse {
	return reportResponse{
		SubmissionID: report.SubmissionID,
		Success:      report.Success,
		Checks:       newChecksResponse(report.Checks),
		AnalyzedAt:   report.AnalyzedAt.UTC().Format(time.RFC3339Nano),
	}
}

func newSummaryResponse(summary domain.Summary) summaryResponse {
	items := make([]summaryItemResponse, 0, len(summary.Items))

	for _, item := range summary.Items {
		response := summaryItemResponse{
			SubmissionID: item.SubmissionID,
			StudentID:    item.StudentID,
			SubmittedAt:  item.SubmittedAt.UTC().Format(time.RFC3339Nano),
			Status:       item.Status,
		}
		if item.Success != nil {
			success := *item.Success
			response.Success = &success
		}
		if item.Status == domain.SummaryStatusAnalyzed {
			response.Checks = newChecksResponse(item.Checks)
		}
		items = append(items, response)
	}

	return summaryResponse{
		AssignmentID: summary.AssignmentID,
		Total:        summary.Total,
		Passed:       summary.Passed,
		Failed:       summary.Failed,
		Pending:      summary.Pending,
		Items:        items,
	}
}

func newChecksResponse(checks []domain.CheckResult) []checkResponse {
	result := make([]checkResponse, 0, len(checks))
	for _, check := range checks {
		result = append(result, checkResponse{
			Name:    check.Name,
			Passed:  check.Passed,
			Details: check.Details,
		})
	}

	return result
}
