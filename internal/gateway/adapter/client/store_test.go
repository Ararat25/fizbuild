package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

const (
	testSubmissionID = "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63"
	testArtifactID   = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestStoreSaveSuccess(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotData   []byte
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		gotData, err = io.ReadAll(file)
		if err != nil {
			t.Errorf("read file: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":         testArtifactID,
			"size_bytes": len(gotData),
			"sha256":     "abc123",
		})
	}))
	defer server.Close()

	store := NewStore(server.URL+"/", time.Second, testLogger())
	artifact, err := store.Save(context.Background(), []byte("file bytes"))
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/artifacts" {
		t.Errorf("request = %s %s, want POST /artifacts", gotMethod, gotPath)
	}
	if string(gotData) != "file bytes" {
		t.Errorf("uploaded data = %q, want %q", gotData, "file bytes")
	}
	want := domain.Artifact{ID: testArtifactID, SizeBytes: 10, SHA256: "abc123"}
	if artifact != want {
		t.Fatalf("artifact = %+v, want %+v", artifact, want)
	}
}

func TestStoreSaveErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantErr   error
		wantOther bool
	}{
		{name: "too large", status: http.StatusRequestEntityTooLarge, wantErr: domain.ErrFileTooLarge},
		{name: "internal", status: http.StatusInternalServerError, wantErr: domain.ErrStoreUnavailable},
		{name: "bad gateway", status: http.StatusBadGateway, wantErr: domain.ErrStoreUnavailable},
		{name: "unreadable success", status: http.StatusCreated, body: "not json", wantErr: domain.ErrStoreUnavailable},
		{name: "unexpected status", status: http.StatusBadRequest, wantOther: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			_, err := NewStore(server.URL, time.Second, testLogger()).Save(context.Background(), []byte("data"))
			if err == nil {
				t.Fatal("Save() error = nil")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("Save() error = %v, want %v", err, test.wantErr)
			}
			if test.wantOther && (errors.Is(err, domain.ErrStoreUnavailable) || errors.Is(err, domain.ErrFileTooLarge)) {
				t.Fatalf("Save() error = %v, want non-unavailable error", err)
			}
		})
	}
}

func TestStoreUnavailableOnTimeoutAndClosedServer(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		block := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-block
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(block) })
		store := NewStore(server.URL, 50*time.Millisecond, testLogger())

		_, err := store.Save(context.Background(), []byte("data"))
		if !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Save() error = %v, want ErrStoreUnavailable", err)
		}
		_, err = store.Fetch(context.Background(), testArtifactID)
		if !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Fetch() error = %v, want ErrStoreUnavailable", err)
		}
		if err := store.Delete(context.Background(), testArtifactID); !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Delete() error = %v, want ErrStoreUnavailable", err)
		}
	})

	t.Run("closed server", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		target := server.URL
		server.Close()
		store := NewStore(target, time.Second, testLogger())

		if _, err := store.Save(context.Background(), []byte("data")); !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Save() error = %v, want ErrStoreUnavailable", err)
		}
		if _, err := store.Fetch(context.Background(), testArtifactID); !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Fetch() error = %v, want ErrStoreUnavailable", err)
		}
		if err := store.Delete(context.Background(), testArtifactID); !errors.Is(err, domain.ErrStoreUnavailable) {
			t.Fatalf("Delete() error = %v, want ErrStoreUnavailable", err)
		}
	})
}

func TestStoreFetch(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var gotMethod, gotPath string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			_, _ = w.Write([]byte("stored bytes"))
		}))
		defer server.Close()

		data, err := NewStore(server.URL, time.Second, testLogger()).Fetch(context.Background(), testArtifactID)
		if err != nil {
			t.Fatalf("Fetch() error = %v", err)
		}
		if string(data) != "stored bytes" {
			t.Fatalf("data = %q, want %q", data, "stored bytes")
		}
		if gotMethod != http.MethodGet || gotPath != "/artifacts/"+testArtifactID {
			t.Errorf("request = %s %s", gotMethod, gotPath)
		}
	})

	tests := []struct {
		name      string
		status    int
		wantErr   error
		wantOther bool
	}{
		{name: "not found", status: http.StatusNotFound, wantErr: domain.ErrArtifactNotFound},
		{name: "internal", status: http.StatusInternalServerError, wantErr: domain.ErrStoreUnavailable},
		{name: "unexpected status", status: http.StatusBadRequest, wantOther: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
			}))
			defer server.Close()

			_, err := NewStore(server.URL, time.Second, testLogger()).Fetch(context.Background(), testArtifactID)
			if err == nil {
				t.Fatal("Fetch() error = nil")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("Fetch() error = %v, want %v", err, test.wantErr)
			}
			if test.wantOther && errors.Is(err, domain.ErrStoreUnavailable) {
				t.Fatalf("Fetch() error = %v, want non-unavailable error", err)
			}
		})
	}
}

func TestStoreDelete(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		wantErr   error
		wantOther bool
	}{
		{name: "no content", status: http.StatusNoContent},
		{name: "not found is success", status: http.StatusNotFound},
		{name: "internal", status: http.StatusInternalServerError, wantErr: domain.ErrStoreUnavailable},
		{name: "unexpected status", status: http.StatusBadRequest, wantOther: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var gotMethod, gotPath string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				w.WriteHeader(test.status)
			}))
			defer server.Close()

			err := NewStore(server.URL, time.Second, testLogger()).Delete(context.Background(), testArtifactID)
			if test.wantErr != nil || test.wantOther {
				if err == nil {
					t.Fatal("Delete() error = nil")
				}
				if test.wantErr != nil && !errors.Is(err, test.wantErr) {
					t.Fatalf("Delete() error = %v, want %v", err, test.wantErr)
				}
				if test.wantOther && errors.Is(err, domain.ErrStoreUnavailable) {
					t.Fatalf("Delete() error = %v, want non-unavailable error", err)
				}
			} else if err != nil {
				t.Fatalf("Delete() error = %v", err)
			}
			if gotMethod != http.MethodDelete || gotPath != "/artifacts/"+testArtifactID {
				t.Errorf("request = %s %s", gotMethod, gotPath)
			}
		})
	}
}

func TestStorePropagatesRequestID(t *testing.T) {
	var gotRequestID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRequestID = r.Header.Get("X-Request-ID")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": testArtifactID, "size_bytes": 1, "sha256": "x"})
	}))
	defer server.Close()

	ctx := contextWithRequestID(t, "req-123")
	if _, err := NewStore(server.URL, time.Second, testLogger()).Save(ctx, []byte("x")); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if gotRequestID != "req-123" {
		t.Fatalf("X-Request-ID = %q, want %q", gotRequestID, "req-123")
	}
}

func multipartFileFromRequest(t *testing.T, r *http.Request) []byte {
	t.Helper()
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		t.Fatalf("FormFile: %v", err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	return data
}
