package fs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

// Storage хранит артефакты в <root>/<первые 2 символа ID>/<ID>.
type Storage struct {
	root string
}

func New(root string) (*Storage, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create storage root %q: %w", root, err)
	}
	return &Storage{root: root}, nil
}

func (s *Storage) Put(ctx context.Context, id string, r io.Reader) (size int64, sum string, err error) {
	if !domain.IsValidArtifactID(id) {
		return 0, "", fmt.Errorf("invalid artifact id %q", id)
	}
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}

	dir := filepath.Join(s.root, id[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, "", fmt.Errorf("create artifact dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, id+".tmp-*")
	if err != nil {
		return 0, "", fmt.Errorf("create temp artifact: %w", err)
	}
	tmpName := tmp.Name()
	closed := false
	renamed := false
	defer func() {
		if renamed {
			return
		}
		var closeErr error
		if !closed {
			closeErr = tmp.Close()
		}
		removeErr := os.Remove(tmpName)
		if errors.Is(removeErr, os.ErrNotExist) {
			removeErr = nil
		}
		err = errors.Join(err, closeErr, removeErr)
	}()

	hasher := sha256.New()
	size, err = io.Copy(io.MultiWriter(tmp, hasher), contextReader{ctx: ctx, r: r})
	if err != nil {
		return 0, "", fmt.Errorf("write artifact %q: %w", id, err)
	}

	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	if err := tmp.Close(); err != nil {
		return 0, "", fmt.Errorf("close temp artifact: %w", err)
	}
	closed = true

	if err := os.Rename(tmpName, s.path(id)); err != nil {
		return 0, "", fmt.Errorf("rename artifact %q: %w", id, err)
	}
	renamed = true

	return size, hex.EncodeToString(hasher.Sum(nil)), nil
}

func (s *Storage) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	if !domain.IsValidArtifactID(id) {
		return nil, fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	file, err := os.Open(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
		}
		return nil, fmt.Errorf("open artifact %q: %w", id, err)
	}

	return file, nil
}

func (s *Storage) Remove(ctx context.Context, id string) error {
	if !domain.IsValidArtifactID(id) {
		return fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.Remove(s.path(id)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("artifact %q: %w", id, domain.ErrArtifactNotFound)
		}
		return fmt.Errorf("remove artifact %q: %w", id, err)
	}

	return nil
}

// path строит путь только для ID, прошедшего IsValidArtifactID.
func (s *Storage) path(id string) string {
	return filepath.Join(s.root, id[:2], id)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (cr contextReader) Read(p []byte) (int, error) {
	if err := cr.ctx.Err(); err != nil {
		return 0, err
	}
	return cr.r.Read(p)
}
