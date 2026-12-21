package fs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ararat25/fizbuild/internal/store/domain"
)

const testID = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"

const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func newStorage(t *testing.T) (*Storage, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "store")
	storage, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return storage, root
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestNewCreatesRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested", "store")
	if _, err := New(root); err != nil {
		t.Fatalf("New: %v", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("%q is not a directory", root)
	}
}

func TestNewRootIsFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(root, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := New(root); err == nil {
		t.Fatal("New returned nil error for a file root")
	}
}

func TestPutAndOpen(t *testing.T) {
	storage, root := newStorage(t)
	data := []byte("hello, store")

	size, sum, err := storage.Put(context.Background(), testID, strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if size != int64(len(data)) {
		t.Fatalf("size = %d, want %d", size, len(data))
	}
	if sum != hashOf(data) {
		t.Fatalf("sha256 = %q, want %q", sum, hashOf(data))
	}

	shardDir := filepath.Join(root, testID[:2])
	entries, err := os.ReadDir(shardDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != testID {
		t.Fatalf("shard entries = %v, want only %q", entries, testID)
	}

	rc, err := storage.Open(context.Background(), testID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()

	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("data = %q, want %q", got, data)
	}
}

func TestPutEmptyFile(t *testing.T) {
	storage, _ := newStorage(t)

	size, sum, err := storage.Put(context.Background(), testID, strings.NewReader(""))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if size != 0 {
		t.Fatalf("size = %d, want 0", size)
	}
	if sum != emptySHA256 {
		t.Fatalf("sha256 = %q, want %q", sum, emptySHA256)
	}
}

func TestPutInvalidID(t *testing.T) {
	storage, root := newStorage(t)

	for _, id := range []string{"", "not-a-uuid", "../../etc/passwd", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
		t.Run(id, func(t *testing.T) {
			if _, _, err := storage.Put(context.Background(), id, strings.NewReader("data")); err == nil {
				t.Fatal("Put returned nil error")
			}
		})
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("root entries = %v, want none", entries)
	}
}

func TestPutReaderError(t *testing.T) {
	storage, root := newStorage(t)
	readErr := errors.New("read failed")

	reader := readerFunc(func(p []byte) (int, error) {
		if len(p) == 0 {
			return 0, nil
		}
		p[0] = 'x'
		return 1, readErr
	})

	if _, _, err := storage.Put(context.Background(), testID, reader); !errors.Is(err, readErr) {
		t.Fatalf("Put error = %v, want %v", err, readErr)
	}
	if _, err := os.Stat(filepath.Join(root, testID[:2], testID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("artifact file exists after failed Put: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, testID[:2]))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("shard entries = %v, want none", entries)
	}
}

func TestOpenNotFound(t *testing.T) {
	storage, _ := newStorage(t)

	_, err := storage.Open(context.Background(), testID)
	if !errors.Is(err, domain.ErrArtifactNotFound) {
		t.Fatalf("error = %v, want ErrArtifactNotFound", err)
	}
}

func TestOpenInvalidID(t *testing.T) {
	storage, _ := newStorage(t)

	for _, id := range []string{"", "not-a-uuid", "../../etc/passwd", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
		t.Run(id, func(t *testing.T) {
			_, err := storage.Open(context.Background(), id)
			if !errors.Is(err, domain.ErrArtifactNotFound) {
				t.Fatalf("error = %v, want ErrArtifactNotFound", err)
			}
		})
	}
}

func TestRemove(t *testing.T) {
	storage, _ := newStorage(t)
	if _, _, err := storage.Put(context.Background(), testID, strings.NewReader("data")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := storage.Remove(context.Background(), testID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := storage.Open(context.Background(), testID); !errors.Is(err, domain.ErrArtifactNotFound) {
		t.Fatalf("Open after Remove error = %v, want ErrArtifactNotFound", err)
	}
	if err := storage.Remove(context.Background(), testID); !errors.Is(err, domain.ErrArtifactNotFound) {
		t.Fatalf("second Remove error = %v, want ErrArtifactNotFound", err)
	}
}

func TestRemoveInvalidID(t *testing.T) {
	storage, _ := newStorage(t)

	for _, id := range []string{"", "not-a-uuid", "../../etc/passwd", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
		t.Run(id, func(t *testing.T) {
			if err := storage.Remove(context.Background(), id); !errors.Is(err, domain.ErrArtifactNotFound) {
				t.Fatalf("error = %v, want ErrArtifactNotFound", err)
			}
		})
	}
}

func TestContextCanceled(t *testing.T) {
	storage, _ := newStorage(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := storage.Put(ctx, testID, strings.NewReader("data")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put error = %v, want context.Canceled", err)
	}
	if _, err := storage.Open(ctx, testID); !errors.Is(err, context.Canceled) {
		t.Fatalf("Open error = %v, want context.Canceled", err)
	}
	if err := storage.Remove(ctx, testID); !errors.Is(err, context.Canceled) {
		t.Fatalf("Remove error = %v, want context.Canceled", err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) {
	return f(p)
}
