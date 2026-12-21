package domain

import "errors"

var (
	// ErrInvalidArchive — файл не zip или zip битый.
	ErrInvalidArchive = errors.New("invalid archive")
	// ErrReportNotFound — отчёта по submission_id нет.
	ErrReportNotFound = errors.New("report not found")
	// ErrInvalidSubmissionID — submission_id не канонический UUID.
	ErrInvalidSubmissionID = errors.New("invalid submission id")
	// ErrInvalidReportBatch — в запросе пачки не от 1 до 100 submission_id.
	ErrInvalidReportBatch = errors.New("invalid report batch")
	// ErrFileTooLarge — файл больше MAX_UPLOAD_BYTES.
	ErrFileTooLarge = errors.New("file too large")
)
