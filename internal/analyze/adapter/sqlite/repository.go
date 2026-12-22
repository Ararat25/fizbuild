package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

//go:embed schema.sql
var schema string

// Repository хранит отчёты в SQLite.
type Repository struct {
	db *sql.DB
}

// New создаёт репозиторий и применяет схему (CREATE TABLE IF NOT EXISTS).
func New(db *sql.DB) (*Repository, error) {
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply analyze schema: %w", err)
	}
	return &Repository{db: db}, nil
}

func (r *Repository) Save(ctx context.Context, report domain.Report) error {
	checksJSON, err := json.Marshal(report.Checks)
	if err != nil {
		return fmt.Errorf("marshal checks for report %q: %w", report.SubmissionID, err)
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO reports (submission_id, success, checks_json, analyzed_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(submission_id) DO UPDATE SET
			success = excluded.success,
			checks_json = excluded.checks_json,
			analyzed_at = excluded.analyzed_at`,
		report.SubmissionID,
		boolToInt(report.Success),
		string(checksJSON),
		formatTime(report.AnalyzedAt),
	)
	if err != nil {
		return fmt.Errorf("save report %q: %w", report.SubmissionID, err)
	}

	return nil
}

func (r *Repository) Get(ctx context.Context, submissionID string) (domain.Report, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT submission_id, success, checks_json, analyzed_at
		FROM reports
		WHERE submission_id = ?`, submissionID)
	report, err := scanReport(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Report{}, fmt.Errorf("get report %q: %w", submissionID, domain.ErrReportNotFound)
		}
		return domain.Report{}, fmt.Errorf("get report %q: %w", submissionID, err)
	}

	return report, nil
}

func (r *Repository) GetMany(ctx context.Context, submissionIDs []string) ([]domain.Report, error) {
	if len(submissionIDs) == 0 {
		return []domain.Report{}, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(submissionIDs)), ",")
	args := make([]any, len(submissionIDs))
	for i, id := range submissionIDs {
		args[i] = id
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT submission_id, success, checks_json, analyzed_at
		FROM reports
		WHERE submission_id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("get reports: %w", err)
	}
	defer rows.Close()

	reports := make([]domain.Report, 0, len(submissionIDs))
	for rows.Next() {
		report, err := scanReport(rows)
		if err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		reports = append(reports, report)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reports: %w", err)
	}

	return reports, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanReport(row scanner) (domain.Report, error) {
	var (
		submissionID string
		success      int
		checksJSON   string
		analyzedAt   string
	)

	if err := row.Scan(&submissionID, &success, &checksJSON, &analyzedAt); err != nil {
		return domain.Report{}, err
	}

	var checks []domain.CheckResult
	if err := json.Unmarshal([]byte(checksJSON), &checks); err != nil {
		return domain.Report{}, fmt.Errorf("unmarshal checks for report %q: %w", submissionID, err)
	}

	parsedTime, err := time.Parse(time.RFC3339Nano, analyzedAt)
	if err != nil {
		return domain.Report{}, fmt.Errorf("parse analyzed_at for report %q: %w", submissionID, err)
	}

	return domain.Report{
		SubmissionID: submissionID,
		Success:      success != 0,
		Checks:       checks,
		AnalyzedAt:   parsedTime.UTC(),
	}, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
