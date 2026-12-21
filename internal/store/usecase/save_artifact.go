package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

// SaveArtifact сохраняет поток в хранилище под новым ID.
type SaveArtifact struct {
	blobs BlobStorage
	ids   IDGenerator
	max   int64
}

func NewSaveArtifact(blobs BlobStorage, ids IDGenerator, maxUploadBytes int64) SaveArtifact {
	return SaveArtifact{blobs: blobs, ids: ids, max: maxUploadBytes}
}

func (uc SaveArtifact) Execute(ctx context.Context, r io.Reader) (domain.Artifact, error) {
	id := uc.ids.NewID()
	// Читаем на байт больше лимита, чтобы отличить ровно допустимый размер от превышения.
	size, sum, err := uc.blobs.Put(ctx, id, io.LimitReader(r, uc.max+1))
	if err != nil {
		return domain.Artifact{}, fmt.Errorf("save artifact: %w", err)
	}
	if size > uc.max {
		if removeErr := uc.blobs.Remove(ctx, id); removeErr != nil {
			return domain.Artifact{}, fmt.Errorf("artifact too large: %w", errors.Join(domain.ErrFileTooLarge, removeErr))
		}
		return domain.Artifact{}, fmt.Errorf("artifact too large: %w", domain.ErrFileTooLarge)
	}
	return domain.Artifact{ID: id, SizeBytes: size, SHA256: sum}, nil
}
