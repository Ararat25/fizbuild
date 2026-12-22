package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// GetSubmission возвращает факты о сдаче из реестра, не обращаясь к Analyze.
type GetSubmission struct {
	submissions SubmissionRepository
}

func NewGetSubmission(submissions SubmissionRepository) GetSubmission {
	return GetSubmission{submissions: submissions}
}

func (uc GetSubmission) Execute(ctx context.Context, submissionID string) (domain.Submission, error) {
	if !domain.IsValidSubmissionID(submissionID) {
		return domain.Submission{}, fmt.Errorf("get submission: %w", domain.ErrSubmissionNotFound)
	}

	submission, err := uc.submissions.Get(ctx, submissionID)
	if err != nil {
		return domain.Submission{}, fmt.Errorf("get submission: %w", err)
	}

	return submission, nil
}
