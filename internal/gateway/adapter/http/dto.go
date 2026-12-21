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
	checks := make([]checkResponse, 0, len(report.Checks))
	for _, check := range report.Checks {
		checks = append(checks, checkResponse{
			Name:    check.Name,
			Passed:  check.Passed,
			Details: check.Details,
		})
	}
	return reportResponse{
		SubmissionID: report.SubmissionID,
		Success:      report.Success,
		Checks:       checks,
		AnalyzedAt:   report.AnalyzedAt.UTC().Format(time.RFC3339Nano),
	}
}
