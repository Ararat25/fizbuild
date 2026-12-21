package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ararat25/fizbuild/internal/store/domain"
	"github.com/Ararat25/fizbuild/internal/store/usecase"
)

const (
	testID    = "c4f1a8d2-6b3e-4d79-8a15-2e9f0b7c3d41"
	missingID = "00000000-0000-0000-0000-000000000000"
)

const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func TestSaveArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, storage, _ := newTestHandler(t, 10)
		data := []byte("data")

		rec := serve(h, multipartFileRequest(t, "file", "work.zip", data))
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
		}
		got := decodeArtifact(t, rec)
		if got.ID != testID {
			t.Fatalf("id = %q, want %q", got.ID, testID)
		}
		if got.SizeBytes != int64(len(data)) {
			t.Fatalf("size = %d, want %d", got.SizeBytes, len(data))
		}
		if got.SHA256 != hashOf(data) {
			t.Fatalf("sha256 = %q, want %q", got.SHA256, hashOf(data))
		}
		if string(storage.data[testID]) != string(data) {
			t.Fatalf("stored data = %q, want %q", storage.data[testID], data)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 10)

		rec := serve(h, multipartFileRequest(t, "file", "empty.zip", nil))
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
		}
		got := decodeArtifact(t, rec)
		if got.SizeBytes != 0 {
			t.Fatalf("size = %d, want 0", got.SizeBytes)
		}
		if got.SHA256 != emptySHA256 {
			t.Fatalf("sha256 = %q, want %q", got.SHA256, emptySHA256)
		}
	})

	t.Run("no file part", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 10)

		rec := serve(h, multipartFieldRequest(t, "other", "x"))
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
	})

	t.Run("not multipart", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 10)
		req := httptest.NewRequest(nethttp.MethodPost, "/artifacts", strings.NewReader("x"))
		req.Header.Set("Content-Type", "text/plain")

		rec := serve(h, req)
		requireError(t, rec, nethttp.StatusBadRequest, "validation_failed")
	})

	t.Run("too large", func(t *testing.T) {
		h, storage, _ := newTestHandler(t, 4)

		rec := serve(h, multipartFileRequest(t, "file", "work.zip", []byte("12345")))
		requireError(t, rec, nethttp.StatusRequestEntityTooLarge, "file_too_large")
		if len(storage.data) != 0 {
			t.Fatalf("stored %d artifacts, want none", len(storage.data))
		}
	})

	t.Run("exactly limit", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 4)

		rec := serve(h, multipartFileRequest(t, "file", "work.zip", []byte("1234")))
		if rec.Code != nethttp.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusCreated, rec.Body.String())
		}
	})

	t.Run("storage error", func(t *testing.T) {
		h, storage, logs := newTestHandler(t, 10)
		storage.putErr = errors.New("boom")

		rec := serve(h, multipartFileRequest(t, "file", "work.zip", []byte("data")))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if strings.Contains(rec.Body.String(), "boom") {
			t.Fatalf("response leaks internal error: %s", rec.Body.String())
		}
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func TestGetArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, storage, _ := newTestHandler(t, 10)
		storage.data[testID] = []byte("data")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/artifacts/"+testID, nil))
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusOK, rec.Body.String())
		}
		if got := rec.Body.String(); got != "data" {
			t.Fatalf("body = %q, want %q", got, "data")
		}
		if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Fatalf("Content-Type = %q, want application/octet-stream", got)
		}
	})

	t.Run("not found", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 10)

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/artifacts/"+missingID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "artifact_not_found")
	})

	t.Run("invalid id", func(t *testing.T) {
		for _, id := range []string{"not-a-uuid", "C4F1A8D2-6B3E-4D79-8A15-2E9F0B7C3D41"} {
			t.Run(id, func(t *testing.T) {
				h, storage, _ := newTestHandler(t, 10)

				rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/artifacts/"+id, nil))
				requireError(t, rec, nethttp.StatusNotFound, "artifact_not_found")
				if storage.openCalls != 0 {
					t.Fatalf("Open calls = %d, want 0", storage.openCalls)
				}
			})
		}
	})

	t.Run("storage error", func(t *testing.T) {
		h, storage, logs := newTestHandler(t, 10)
		storage.openErr = errors.New("boom")

		rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/artifacts/"+testID, nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func TestDeleteArtifact(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h, storage, _ := newTestHandler(t, 10)
		storage.data[testID] = []byte("data")

		rec := serve(h, httptest.NewRequest(nethttp.MethodDelete, "/artifacts/"+testID, nil))
		if rec.Code != nethttp.StatusNoContent {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, nethttp.StatusNoContent, rec.Body.String())
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("body = %q, want empty", rec.Body.String())
		}
		if _, ok := storage.data[testID]; ok {
			t.Fatal("artifact is still stored")
		}
	})

	t.Run("not found", func(t *testing.T) {
		h, _, _ := newTestHandler(t, 10)

		rec := serve(h, httptest.NewRequest(nethttp.MethodDelete, "/artifacts/"+missingID, nil))
		requireError(t, rec, nethttp.StatusNotFound, "artifact_not_found")
	})

	t.Run("invalid id", func(t *testing.T) {
		h, storage, _ := newTestHandler(t, 10)
		storage.data[testID] = []byte("data")

		rec := serve(h, httptest.NewRequest(nethttp.MethodDelete, "/artifacts/not-a-uuid", nil))
		requireError(t, rec, nethttp.StatusNotFound, "artifact_not_found")
		if _, ok := storage.data[testID]; !ok {
			t.Fatal("artifact was removed for an invalid id")
		}
	})

	t.Run("storage error", func(t *testing.T) {
		h, storage, logs := newTestHandler(t, 10)
		storage.removeErr = errors.New("boom")

		rec := serve(h, httptest.NewRequest(nethttp.MethodDelete, "/artifacts/"+testID, nil))
		requireError(t, rec, nethttp.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "boom") {
			t.Fatalf("logs do not contain internal error: %s", logs.String())
		}
	})
}

func newTestHandler(t *testing.T, max int64) (*Handler, *fakeStorage, *bytes.Buffer) {
	t.Helper()
	storage := newFakeStorage()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	save := usecase.NewSaveArtifact(storage, fakeIDs{id: testID}, max)
	open := usecase.NewOpenArtifact(storage)
	remove := usecase.NewDeleteArtifact(storage)
	return New(save, open, remove, max, logger), storage, logs
}

func serve(h *Handler, req *nethttp.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux := nethttp.NewServeMux()
	h.Register(mux)
	mux.ServeHTTP(rec, req)
	return rec
}

func multipartFileRequest(t *testing.T, field, filename string, data []byte) *nethttp.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(nethttp.MethodPost, "/artifacts", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func multipartFieldRequest(t *testing.T, field, value string) *nethttp.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(field, value); err != nil {
		t.Fatalf("WriteField: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(nethttp.MethodPost, "/artifacts", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func decodeArtifact(t *testing.T, rec *httptest.ResponseRecorder) artifactResponse {
	t.Helper()
	var got artifactResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return got
}

func requireError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error.Code != code {
		t.Fatalf("code = %q, want %q", body.Error.Code, code)
	}
	if body.Error.Message == "" {
		t.Fatal("error message is empty")
	}
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type fakeStorage struct {
	data      map[string][]byte
	putErr    error
	openErr   error
	removeErr error
	openCalls int
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{data: make(map[string][]byte)}
}

func (f *fakeStorage) Put(_ context.Context, id string, r io.Reader) (int64, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, "", err
	}
	if f.putErr != nil {
		return 0, "", f.putErr
	}
	f.data[id] = data
	sum := sha256.Sum256(data)
	return int64(len(data)), hex.EncodeToString(sum[:]), nil
}

func (f *fakeStorage) Open(_ context.Context, id string) (io.ReadCloser, error) {
	f.openCalls++
	if f.openErr != nil {
		return nil, f.openErr
	}
	data, ok := f.data[id]
	if !ok {
		return nil, domain.ErrArtifactNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *fakeStorage) Remove(_ context.Context, id string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	if _, ok := f.data[id]; !ok {
		return domain.ErrArtifactNotFound
	}
	delete(f.data, id)
	return nil
}

type fakeIDs struct {
	id string
}

func (f fakeIDs) NewID() string {
	return f.id
}
