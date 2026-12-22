package usecase

import (
	"context"
	"fmt"
	"io"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

// OpenArtifact отдаёт поток с содержимым артефакта.
type OpenArtifact struct {
	blobs BlobStorage
}

func NewOpenArtifact(blobs BlobStorage) OpenArtifact {
	return OpenArtifact{blobs: blobs}
}

func (uc OpenArtifact) Execute(ctx context.Context, id string) (io.ReadCloser, error) {
	if !domain.IsValidArtifactID(id) {
		return nil, fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
	}

	rc, err := uc.blobs.Open(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("open artifact %q: %w", id, err)
	}

	return rc, nil
}
