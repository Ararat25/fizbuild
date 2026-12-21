package usecase

import (
	"context"
	"io"
)

// BlobStorage хранит байты по ID. Реализуется adapter/fs.
type BlobStorage interface {
	Put(ctx context.Context, id string, r io.Reader) (size int64, sha256hex string, err error)
	Open(ctx context.Context, id string) (io.ReadCloser, error) // domain.ErrArtifactNotFound
	Remove(ctx context.Context, id string) error                // domain.ErrArtifactNotFound
}

// IDGenerator выдаёт канонические UUID в нижнем регистре.
type IDGenerator interface {
	NewID() string
}
