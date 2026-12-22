package usecase

import (
	"context"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// FileStore хранит файлы в Store. Реализуется adapter/client.
type FileStore interface {
	Save(ctx context.Context, data []byte) (domain.Artifact, error) // domain.ErrStoreUnavailable
	Fetch(ctx context.Context, artifactID string) ([]byte, error)   // domain.ErrArtifactNotFound, domain.ErrStoreUnavailable
	Delete(ctx context.Context, artifactID string) error            // «не найден» = успех
}

// Analyzer проверяет файлы в Analyze. Реализуется adapter/client.
type Analyzer interface {
	Analyze(ctx context.Context, submissionID string, data []byte) (domain.Report, error)  // domain.ErrAnalysisUnavailable
	Report(ctx context.Context, submissionID string) (domain.Report, error)                // domain.ErrReportNotFound, domain.ErrAnalysisUnavailable
	Reports(ctx context.Context, submissionIDs []string) (map[string]domain.Report, error) // domain.ErrAnalysisUnavailable
}

// SubmissionRepository хранит неизменяемые факты о сдачах. Реализуется adapter/sqlite.
type SubmissionRepository interface {
	Create(ctx context.Context, submission domain.Submission) error
	Get(ctx context.Context, id string) (domain.Submission, error)                          // domain.ErrSubmissionNotFound
	ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Submission, error) // новые первыми
}

// Clock выдаёт текущее время.
type Clock interface {
	Now() time.Time
}

// IDGenerator выдаёт канонические UUID в нижнем регистре.
type IDGenerator interface {
	NewID() string
}
