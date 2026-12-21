package domain

import "time"

// CheckResult — результат одной проверки, полученный от Analyze.
type CheckResult struct {
	Name    string
	Passed  bool
	Details string
}

// Report — отчёт Analyze о проверке сдачи.
type Report struct {
	SubmissionID string
	Success      bool
	Checks       []CheckResult
	AnalyzedAt   time.Time
}
