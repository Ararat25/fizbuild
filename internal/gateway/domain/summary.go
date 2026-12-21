package domain

import "time"

const (
	SummaryStatusAnalyzed = "analyzed"
	SummaryStatusPending  = "analysis_pending"
)

// SummaryItem — одна сдача в сводке по заданию.
type SummaryItem struct {
	SubmissionID string
	StudentID    string
	SubmittedAt  time.Time
	Status       string
	Success      *bool
	Checks       []CheckResult
}

// Summary — сводка по заданию, собранная на лету из реестра сдач и отчётов Analyze.
type Summary struct {
	AssignmentID string
	Total        int
	Passed       int
	Failed       int
	Pending      int
	Items        []SummaryItem
}
