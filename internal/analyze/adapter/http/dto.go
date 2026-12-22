package http

import (
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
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

type reportListResponse struct {
	Reports []reportResponse `json:"reports"`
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
