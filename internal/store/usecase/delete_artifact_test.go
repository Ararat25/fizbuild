package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

func TestDeleteArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		storage := &fakeStorage{}
		uc := NewDeleteArtifact(storage)

		if err := uc.Execute(context.Background(), testArtifactID); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if storage.removeID != testArtifactID {
			t.Fatalf("Remove id = %q, want %q", storage.removeID, testArtifactID)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		for _, id := range []string{"", "not-a-uuid", "../../etc/passwd", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
			t.Run(id, func(t *testing.T) {
				storage := &fakeStorage{}
				uc := NewDeleteArtifact(storage)

				err := uc.Execute(context.Background(), id)
				if !errors.Is(err, domain.ErrArtifactNotFound) {
					t.Fatalf("error = %v, want ErrArtifactNotFound", err)
				}
				if storage.removeCalls != 0 {
					t.Fatalf("Remove calls = %d, want 0", storage.removeCalls)
				}
			})
		}
	})

	t.Run("not found", func(t *testing.T) {
		storage := &fakeStorage{removeErr: domain.ErrArtifactNotFound}
		uc := NewDeleteArtifact(storage)

		err := uc.Execute(context.Background(), testArtifactID)
		if !errors.Is(err, domain.ErrArtifactNotFound) {
			t.Fatalf("error = %v, want ErrArtifactNotFound", err)
		}
	})

	t.Run("storage error", func(t *testing.T) {
		storageErr := errors.New("storage failed")
		storage := &fakeStorage{removeErr: storageErr}
		uc := NewDeleteArtifact(storage)

		err := uc.Execute(context.Background(), testArtifactID)
		if !errors.Is(err, storageErr) {
			t.Fatalf("error = %v, want %v", err, storageErr)
		}
	})
}
