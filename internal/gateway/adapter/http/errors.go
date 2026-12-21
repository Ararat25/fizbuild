package http

import (
	"errors"
	"fmt"
	nethttp "net/http"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

func isTooLarge(err error) bool {
	var maxErr *nethttp.MaxBytesError
	return errors.Is(err, domain.ErrFileTooLarge) || errors.As(err, &maxErr)
}

func (h *Handler) writeError(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	var pending *domain.AnalysisPendingError
	requestID := httpx.RequestIDFromContext(r.Context())

	switch {
	case isTooLarge(err):
		h.writeTooLargeError(w, r)
	case errors.Is(err, domain.ErrInvalidStudentID):
		h.writeValidationError(w, r, "Поле student_id должно содержать от 1 до 128 символов.")
	case errors.Is(err, domain.ErrInvalidAssignmentID):
		h.writeValidationError(w, r, "Поле assignment_id должно соответствовать шаблону: 1–64 символа из A-Z, a-z, 0-9, точки, дефиса или подчёркивания.")
	case errors.Is(err, domain.ErrSubmissionNotFound):
		h.writeAPIError(w, r, nethttp.StatusNotFound, "submission_not_found", "Сдача не найдена.", nil)
	case errors.Is(err, domain.ErrReportNotFound):
		h.writeAPIError(w, r, nethttp.StatusNotFound, "report_not_found", "Проверка этой сдачи ещё не выполнена. Запустите её: POST /submissions/{id}/analysis.", nil)
	case errors.Is(err, domain.ErrStoreUnavailable):
		h.logger.Warn("store unavailable", "request_id", requestID, "err", err)
		h.writeAPIError(w, r, nethttp.StatusServiceUnavailable, "store_unavailable",
			"Сервис хранения файлов временно недоступен. Повторите попытку позже.", nil)
	case errors.As(err, &pending):
		h.logger.Warn("analysis unavailable after submission saved",
			"request_id", requestID,
			"submission_id", pending.SubmissionID,
			"err", err,
		)
		h.writeAPIError(w, r, nethttp.StatusServiceUnavailable, "analysis_unavailable",
			"Сдача сохранена, но сервис проверки временно недоступен. Повторите проверку позже: POST /submissions/{id}/analysis.",
			analysisPendingDetails{SubmissionID: pending.SubmissionID, Status: "analysis_pending"},
		)
	case errors.Is(err, domain.ErrAnalysisUnavailable):
		h.logger.Warn("analysis unavailable", "request_id", requestID, "err", err)
		h.writeAPIError(w, r, nethttp.StatusServiceUnavailable, "analysis_unavailable",
			"Сервис проверки временно недоступен. Повторите попытку позже.", nil)
	default:
		h.logger.Error("gateway request failed", "request_id", requestID, "err", err)
		h.writeAPIError(w, r, nethttp.StatusInternalServerError, "internal", "Внутренняя ошибка сервера. Попробуйте позже.", nil)
	}
}

func (h *Handler) writeValidationError(w nethttp.ResponseWriter, r *nethttp.Request, message string) {
	h.writeAPIError(w, r, nethttp.StatusBadRequest, "validation_failed", message, nil)
}

func (h *Handler) writeTooLargeError(w nethttp.ResponseWriter, r *nethttp.Request) {
	h.writeAPIError(w, r, nethttp.StatusRequestEntityTooLarge, "file_too_large", limitMessage(h.max), nil)
}

func (h *Handler) writeAPIError(w nethttp.ResponseWriter, r *nethttp.Request, status int, code, message string, details any) {
	if err := httpx.WriteError(w, status, code, message, details); err != nil {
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
