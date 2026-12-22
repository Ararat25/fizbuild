package http

import (
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	nethttp "net/http"

	"github.com/Ararat25/fizbuild/internal/platform/httpx"
	"github.com/Ararat25/fizbuild/internal/store/usecase"
)

// multipartOverhead ограничивает заголовки частей и boundary; сам файл
// дополнительно ограничен MAX_UPLOAD_BYTES.
const multipartOverhead int64 = 1 << 20

// Handler обслуживает HTTP API Store.
type Handler struct {
	save   usecase.SaveArtifact
	open   usecase.OpenArtifact
	remove usecase.DeleteArtifact
	max    int64
	logger *slog.Logger
}

func New(save usecase.SaveArtifact, open usecase.OpenArtifact, remove usecase.DeleteArtifact, maxUploadBytes int64, logger *slog.Logger) *Handler {
	return &Handler{
		save:   save,
		open:   open,
		remove: remove,
		max:    maxUploadBytes,
		logger: logger,
	}
}

func (h *Handler) Register(mux *nethttp.ServeMux) {
	mux.HandleFunc("POST /artifacts", h.saveArtifact)
	mux.HandleFunc("GET /artifacts/{id}", h.getArtifact)
	mux.HandleFunc("DELETE /artifacts/{id}", h.deleteArtifact)
}

func (h *Handler) saveArtifact(w nethttp.ResponseWriter, r *nethttp.Request) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, h.max+multipartOverhead)
	reader, err := r.MultipartReader()
	if err != nil {
		h.writeValidationError(w, r, "Запрос должен быть multipart/form-data.")
		return
	}

	part, err := nextFilePart(reader)
	if err != nil {
		if isTooLarge(err) {
			h.writeTooLargeError(w, r)
			return
		}
		h.writeValidationError(w, r, "Не удалось прочитать multipart-запрос.")
		return
	}
	if part == nil {
		h.writeValidationError(w, r, "В запросе нет файла (поле file).")
		return
	}
	defer h.closePart(r, part)

	artifact, err := h.save.Execute(r.Context(), nethttp.MaxBytesReader(w, part, h.max))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.writeJSON(w, r, nethttp.StatusCreated, artifactResponse{
		ID:        artifact.ID,
		SizeBytes: artifact.SizeBytes,
		SHA256:    artifact.SHA256,
	})
}

func (h *Handler) getArtifact(w nethttp.ResponseWriter, r *nethttp.Request) {
	rc, err := h.open.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	defer func() {
		if err := rc.Close(); err != nil {
			h.logger.Warn("close artifact stream", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
		}
	}()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(nethttp.StatusOK)
	if _, err := io.Copy(w, rc); err != nil {
		h.logger.Error("stream artifact", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
	}
}

func (h *Handler) deleteArtifact(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := h.remove.Execute(r.Context(), r.PathValue("id")); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func nextFilePart(reader *multipart.Reader) (*multipart.Part, error) {
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() == "file" {
			return part, nil
		}
		if _, err := io.Copy(io.Discard, part); err != nil {
			return nil, errors.Join(err, part.Close())
		}
		if err := part.Close(); err != nil {
			return nil, err
		}
	}
}

func (h *Handler) closePart(r *nethttp.Request, part *multipart.Part) {
	if err := part.Close(); err != nil {
		h.logger.Warn("close multipart part", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
	}
}

type artifactResponse struct {
	ID        string `json:"id"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}
