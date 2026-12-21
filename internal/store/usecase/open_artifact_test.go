package usecase

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

func TestOpenArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		storage := &fakeStorage{openData: "data"}
		uc := NewOpenArtifact(storage)

		rc, err := uc.Execute(context.Background(), testArtifactID)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		defer rc.Close()

		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if got := string(data); got != "data" {
			t.Fatalf("data = %q, want %q", got, "data")
		}
		if storage.openID != testArtifactID {
			t.Fatalf("Open id = %q, want %q", storage.openID, testArtifactID)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		for _, id := range []string{"", "not-a-uuid", "../../etc/passwd", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
			t.Run(id, func(t *testing.T) {
				storage := &fakeStorage{}
				uc := NewOpenArtifact(storage)

				_, err := uc.Execute(context.Background(), id)
				if !errors.Is(err, domain.ErrArtifactNotFound) {
					t.Fatalf("error = %v, want ErrArtifactNotFound", err)
				}
				if storage.openCalls != 0 {
					t.Fatalf("Open calls = %d, want 0", storage.openCalls)
				}
			})
		}
	})

	t.Run("not found", func(t *testing.T) {
		storage := &fakeStorage{openErr: domain.ErrArtifactNotFound}
		uc := NewOpenArtifact(storage)

		_, err := uc.Execute(context.Background(), testArtifactID)
		if !errors.Is(err, domain.ErrArtifactNotFound) {
			t.Fatalf("error = %v, want ErrArtifactNotFound", err)
		}
	})

	t.Run("storage error", func(t *testing.T) {
		storageErr := errors.New("storage failed")
		storage := &fakeStorage{openErr: storageErr}
		uc := NewOpenArtifact(storage)

		_, err := uc.Execute(context.Background(), testArtifactID)
		if !errors.Is(err, storageErr) {
			t.Fatalf("error = %v, want %v", err, storageErr)
		}
	})
}
