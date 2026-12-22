package usecase

import (
	"context"
	"fmt"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

// DeleteArtifact удаляет артефакт. Используется Gateway для компенсации.
type DeleteArtifact struct {
	blobs BlobStorage
}

func NewDeleteArtifact(blobs BlobStorage) DeleteArtifact {
	return DeleteArtifact{blobs: blobs}
}

func (uc DeleteArtifact) Execute(ctx context.Context, id string) error {
	if !domain.IsValidArtifactID(id) {
		return fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
	}

	if err := uc.blobs.Remove(ctx, id); err != nil {
		return fmt.Errorf("delete artifact %q: %w", id, err)
	}
	return nil
}
