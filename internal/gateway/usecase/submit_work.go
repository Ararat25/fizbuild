package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// compensationTimeout ограничивает best-effort удаление файла после сбоя записи в реестр.
const compensationTimeout = 5 * time.Second

// SubmitInput — проверенные HTTP-слоем поля формы сдачи.
type SubmitInput struct {
	StudentID    string
	AssignmentID string
	Filename     string
	Data         []byte
}

// SubmitWork сохраняет файл, фиксирует сдачу и сразу запускает проверку.
type SubmitWork struct {
	files       FileStore
	submissions SubmissionRepository
	analyzer    Analyzer
	ids         IDGenerator
	clock       Clock
	max         int64
	logger      *slog.Logger
}

func NewSubmitWork(files FileStore, submissions SubmissionRepository, analyzer Analyzer, ids IDGenerator, clock Clock, maxUploadBytes int64, logger *slog.Logger) SubmitWork {
	return SubmitWork{
		files:       files,
		submissions: submissions,
		analyzer:    analyzer,
		ids:         ids,
		clock:       clock,
		max:         maxUploadBytes,
		logger:      logger,
	}
}

func (uc SubmitWork) Execute(ctx context.Context, input SubmitInput) (domain.Submission, domain.Report, error) {
	studentID, err := domain.NormalizeStudentID(input.StudentID)
	if err != nil {
		return domain.Submission{}, domain.Report{}, fmt.Errorf("validate student id: %w", err)
	}
	if !domain.IsValidAssignmentID(input.AssignmentID) {
		return domain.Submission{}, domain.Report{}, fmt.Errorf("validate assignment id: %w", domain.ErrInvalidAssignmentID)
	}
	if int64(len(input.Data)) > uc.max {
		return domain.Submission{}, domain.Report{}, fmt.Errorf("submit work: %w", domain.ErrFileTooLarge)
	}

	artifact, err := uc.files.Save(ctx, input.Data)
	if err != nil {
		return domain.Submission{}, domain.Report{}, fmt.Errorf("save artifact: %w", err)
	}

	submission := domain.Submission{
		ID:           uc.ids.NewID(),
		StudentID:    studentID,
		AssignmentID: input.AssignmentID,
		ArtifactID:   artifact.ID,
		Filename:     input.Filename,
		SizeBytes:    artifact.SizeBytes,
		SubmittedAt:  uc.clock.Now().UTC(),
	}

	if err := uc.submissions.Create(ctx, submission); err != nil {
		uc.cleanupArtifact(ctx, submission)
		return domain.Submission{}, domain.Report{}, fmt.Errorf("create submission: %w", err)
	}

	report, err := uc.analyzer.Analyze(ctx, submission.ID, input.Data)
	if err != nil {
		if errors.Is(err, domain.ErrAnalysisUnavailable) {
			uc.logger.Warn("analysis unavailable after submission saved", "submission_id", submission.ID, "err", err)
			return submission, domain.Report{}, &domain.AnalysisPendingError{SubmissionID: submission.ID}
		}
		return submission, domain.Report{}, fmt.Errorf("analyze submission: %w", err)
	}

	return submission, report, nil
}

// cleanupArtifact удаляет файл, даже если клиент уже оборвал исходный запрос.
func (uc SubmitWork) cleanupArtifact(ctx context.Context, submission domain.Submission) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), compensationTimeout)
	defer cancel()

	if err := uc.files.Delete(cleanupCtx, submission.ArtifactID); err != nil {
		uc.logger.Error("delete artifact after submission create failure",
			"submission_id", submission.ID,
			"artifact_id", submission.ArtifactID,
			"err", err,
		)
	}
}
