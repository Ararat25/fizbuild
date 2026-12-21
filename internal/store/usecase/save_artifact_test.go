package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

func TestSaveArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		storage := &fakeStorage{putHash: "hash"}
		ids := &fakeIDs{id: testArtifactID}
		uc := NewSaveArtifact(storage, ids, 10)

		artifact, err := uc.Execute(context.Background(), strings.NewReader("data"))
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		want := domain.Artifact{ID: testArtifactID, SizeBytes: 4, SHA256: "hash"}
		if artifact != want {
			t.Fatalf("artifact = %#v, want %#v", artifact, want)
		}
		if storage.putID != testArtifactID {
			t.Fatalf("Put id = %q, want %q", storage.putID, testArtifactID)
		}
		if got := string(storage.putData); got != "data" {
			t.Fatalf("Put data = %q, want %q", got, "data")
		}
		if ids.calls != 1 {
			t.Fatalf("NewID calls = %d, want 1", ids.calls)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		storage := &fakeStorage{}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 10)

		artifact, err := uc.Execute(context.Background(), strings.NewReader(""))
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if artifact.SizeBytes != 0 {
			t.Fatalf("size = %d, want 0", artifact.SizeBytes)
		}
	})

	t.Run("exactly limit", func(t *testing.T) {
		storage := &fakeStorage{}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 4)

		if _, err := uc.Execute(context.Background(), strings.NewReader("data")); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if storage.removeCalls != 0 {
			t.Fatalf("Remove calls = %d, want 0", storage.removeCalls)
		}
	})

	t.Run("too large", func(t *testing.T) {
		storage := &fakeStorage{}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 3)

		_, err := uc.Execute(context.Background(), strings.NewReader("data"))
		if !errors.Is(err, domain.ErrFileTooLarge) {
			t.Fatalf("error = %v, want ErrFileTooLarge", err)
		}
		if storage.removeID != testArtifactID {
			t.Fatalf("Remove id = %q, want %q", storage.removeID, testArtifactID)
		}
	})

	t.Run("too large and cleanup failed", func(t *testing.T) {
		removeErr := errors.New("remove failed")
		storage := &fakeStorage{removeErr: removeErr}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 3)

		_, err := uc.Execute(context.Background(), strings.NewReader("data"))
		if !errors.Is(err, domain.ErrFileTooLarge) {
			t.Fatalf("error = %v, want ErrFileTooLarge", err)
		}
		if !errors.Is(err, removeErr) {
			t.Fatalf("error = %v, want wrapped remove error", err)
		}
	})

	t.Run("storage error", func(t *testing.T) {
		storageErr := errors.New("storage failed")
		storage := &fakeStorage{putErr: storageErr}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 10)

		_, err := uc.Execute(context.Background(), strings.NewReader("data"))
		if !errors.Is(err, storageErr) {
			t.Fatalf("error = %v, want %v", err, storageErr)
		}
		if storage.removeCalls != 0 {
			t.Fatalf("Remove calls = %d, want 0", storage.removeCalls)
		}
	})

	t.Run("reader error", func(t *testing.T) {
		readErr := errors.New("read failed")
		storage := &fakeStorage{}
		uc := NewSaveArtifact(storage, &fakeIDs{id: testArtifactID}, 10)

		_, err := uc.Execute(context.Background(), failingReader{err: readErr})
		if !errors.Is(err, readErr) {
			t.Fatalf("error = %v, want %v", err, readErr)
		}
	})
}
