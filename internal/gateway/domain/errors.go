package domain

import "errors"

var (
	// ErrSubmissionNotFound — сдачи нет в реестре (в том числе ID не UUID).
	ErrSubmissionNotFound = errors.New("submission not found")
	// ErrArtifactNotFound — файла сдачи нет в Store.
	ErrArtifactNotFound = errors.New("artifact not found")
	// ErrStoreUnavailable — Store недоступен.
	ErrStoreUnavailable = errors.New("store unavailable")
	// ErrAnalysisUnavailable — Analyze недоступен.
	ErrAnalysisUnavailable = errors.New("analysis unavailable")
	// ErrReportNotFound — отчёта по сдаче ещё нет.
	ErrReportNotFound = errors.New("report not found")
	// ErrFileTooLarge — файл больше MAX_UPLOAD_BYTES.
	ErrFileTooLarge = errors.New("file too large")
	// ErrInvalidStudentID — student_id пуст или длиннее 128 символов.
	ErrInvalidStudentID = errors.New("invalid student id")
	// ErrInvalidAssignmentID — assignment_id не соответствует шаблону.
	ErrInvalidAssignmentID = errors.New("invalid assignment id")
)

// AnalysisPendingError означает, что сдача сохранена, но Analyze недоступен.
type AnalysisPendingError struct {
	SubmissionID string
}

func (e *AnalysisPendingError) Error() string {
	return "analysis unavailable for submission " + e.SubmissionID
}

// Unwrap позволяет проверять ошибку через errors.Is(err, ErrAnalysisUnavailable).
func (e *AnalysisPendingError) Unwrap() error {
	return ErrAnalysisUnavailable
}
