package domain

import (
	"regexp"
	"time"
)

const (
	CheckNonEmptyFile   = "non_empty_file"
	CheckValidZip       = "valid_zip"
	CheckSafeArchive    = "safe_archive"
	CheckHasSources     = "has_sources"
	CheckHasReadme      = "has_readme"
	CheckReadmeNotEmpty = "readme_not_empty"

	MaxReportBatchSize = 100
)

// CheckResult — результат одной проверки архива.
type CheckResult struct {
	Name    string
	Passed  bool
	Details string
}

// Report — сохранённый отчёт о проверке сдачи.
type Report struct {
	SubmissionID string
	Success      bool
	Checks       []CheckResult
	AnalyzedAt   time.Time
}

var submissionIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsValidSubmissionID проверяет канонический UUID в нижнем регистре.
func IsValidSubmissionID(id string) bool {
	return submissionIDPattern.MatchString(id)
}
