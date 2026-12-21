package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

//go:embed schema.sql
var schema string

// Repository хранит реестр сдач в SQLite.
type Repository struct {
	db *sql.DB
}

// New создаёт репозиторий и применяет схему (CREATE TABLE IF NOT EXISTS).
func New(db *sql.DB) (*Repository, error) {
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply gateway schema: %w", err)
	}
	return &Repository{db: db}, nil
}

func (r *Repository) Create(ctx context.Context, submission domain.Submission) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO submissions (id, student_id, assignment_id, artifact_id, filename, size_bytes, submitted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		submission.ID,
		submission.StudentID,
		submission.AssignmentID,
		submission.ArtifactID,
		submission.Filename,
		submission.SizeBytes,
		formatTime(submission.SubmittedAt),
	)
	if err != nil {
		return fmt.Errorf("create submission %q: %w", submission.ID, err)
	}

	return nil
}

func (r *Repository) Get(ctx context.Context, id string) (domain.Submission, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, student_id, assignment_id, artifact_id, filename, size_bytes, submitted_at
		FROM submissions
		WHERE id = ?`, id)
	submission, err := scanSubmission(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Submission{}, fmt.Errorf("get submission %q: %w", id, domain.ErrSubmissionNotFound)
		}
		return domain.Submission{}, fmt.Errorf("get submission %q: %w", id, err)
	}

	return submission, nil
}

func (r *Repository) ListByAssignment(ctx context.Context, assignmentID string) ([]domain.Submission, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, student_id, assignment_id, artifact_id, filename, size_bytes, submitted_at
		FROM submissions
		WHERE assignment_id = ?
		ORDER BY submitted_at DESC`, assignmentID)
	if err != nil {
		return nil, fmt.Errorf("list submissions for %q: %w", assignmentID, err)
	}
	defer rows.Close()

	submissions := make([]domain.Submission, 0)
	for rows.Next() {
		submission, err := scanSubmission(rows)
		if err != nil {
			return nil, fmt.Errorf("scan submission: %w", err)
		}
		submissions = append(submissions, submission)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate submissions: %w", err)
	}

	return submissions, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSubmission(row scanner) (domain.Submission, error) {
	var (
		submission  domain.Submission
		submittedAt string
	)

	if err := row.Scan(
		&submission.ID,
		&submission.StudentID,
		&submission.AssignmentID,
		&submission.ArtifactID,
		&submission.Filename,
		&submission.SizeBytes,
		&submittedAt,
	); err != nil {
		return domain.Submission{}, err
	}

	parsed, err := time.Parse(time.RFC3339Nano, submittedAt)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("parse submitted_at for %q: %w", submission.ID, err)
	}

	submission.SubmittedAt = parsed.UTC()
	return submission, nil
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
