package usecase

import (
	"context"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

// ArchiveInspector разбирает zip в памяти. Реализуется adapter/zipinspect.
type ArchiveInspector interface {
	Inspect(data []byte) (domain.Listing, error) // domain.ErrInvalidArchive: не zip или битый
}

// ReportRepository хранит отчёты по submission_id. Реализуется adapter/sqlite.
type ReportRepository interface {
	Save(ctx context.Context, r domain.Report) error                              // upsert по SubmissionID
	Get(ctx context.Context, submissionID string) (domain.Report, error)          // domain.ErrReportNotFound
	GetMany(ctx context.Context, submissionIDs []string) ([]domain.Report, error) // только найденные, порядок не важен
}

// Clock выдаёт текущее время.
type Clock interface {
	Now() time.Time
}
