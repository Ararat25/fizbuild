package domain

import "time"

// Submission — неизменяемые факты о сдаче. Статус проверки здесь не хранится:
// он выводится по наличию отчёта в Analyze.
type Submission struct {
	ID           string
	StudentID    string
	AssignmentID string
	ArtifactID   string
	Filename     string
	SizeBytes    int64
	SubmittedAt  time.Time
}
