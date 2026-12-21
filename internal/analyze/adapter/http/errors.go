package http

import (
	"errors"
	"fmt"
	nethttp "net/http"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

func isTooLarge(err error) bool {
	var maxErr *nethttp.MaxBytesError
	return errors.Is(err, domain.ErrFileTooLarge) || errors.As(err, &maxErr)
}

func (h *Handler) writeError(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	switch {
	case isTooLarge(err):
		h.writeTooLargeError(w, r)
	case errors.Is(err, domain.ErrInvalidSubmissionID):
		h.writeValidationError(w, r, "Некорректный submission_id: нужен канонический UUID в нижнем регистре.")
	case errors.Is(err, domain.ErrInvalidReportBatch):
		h.writeValidationError(w, r, "Параметр submission_id должен быть указан от 1 до 100 раз.")
	case errors.Is(err, domain.ErrReportNotFound):
		h.writeAPIError(w, r, nethttp.StatusNotFound, "report_not_found", "Отчёт не найден.")
	default:
		h.logger.Error("analyze request failed", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
		h.writeAPIError(w, r, nethttp.StatusInternalServerError, "internal", "Внутренняя ошибка сервера. Попробуйте позже.")
	}
}

func (h *Handler) writeValidationError(w nethttp.ResponseWriter, r *nethttp.Request, message string) {
	h.writeAPIError(w, r, nethttp.StatusBadRequest, "validation_failed", message)
}

func (h *Handler) writeTooLargeError(w nethttp.ResponseWriter, r *nethttp.Request) {
	h.writeAPIError(w, r, nethttp.StatusRequestEntityTooLarge, "file_too_large", limitMessage(h.max))
}

func (h *Handler) writeAPIError(w nethttp.ResponseWriter, r *nethttp.Request, status int, code, message string) {
	if err := httpx.WriteError(w, status, code, message, nil); err != nil {
		h.logger.Error("write error response", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
	}
}

func (h *Handler) writeJSON(w nethttp.ResponseWriter, r *nethttp.Request, status int, value any) {
	if err := httpx.WriteJSON(w, status, value); err != nil {
		h.logger.Error("write response", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
	}
}

func limitMessage(limit int64) string {
	const mib = 1 << 20
	if limit%mib == 0 {
		return fmt.Sprintf("Файл слишком большой. Максимальный размер — %d MiB.", limit/mib)
	}
	return fmt.Sprintf("Файл слишком большой. Максимальный размер — %d байт.", limit)
}
