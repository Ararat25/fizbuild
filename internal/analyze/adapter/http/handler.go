package http

import (
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	nethttp "net/http"

	"github.com/Ararat25/fizbuild/internal/analyze/usecase"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

// multipartOverhead ограничивает заголовки частей и boundary;
// сам файл дополнительно ограничен MAX_UPLOAD_BYTES.
const multipartOverhead int64 = 1 << 20

// Handler обслуживает HTTP API Analyze.
type Handler struct {
	analyze usecase.AnalyzeSubmission
	get     usecase.GetReport
	list    usecase.GetReports
	max     int64
	logger  *slog.Logger
}

func New(analyze usecase.AnalyzeSubmission, get usecase.GetReport, list usecase.GetReports, maxUploadBytes int64, logger *slog.Logger) *Handler {
	return &Handler{
		analyze: analyze,
		get:     get,
		list:    list,
		max:     maxUploadBytes,
		logger:  logger,
	}
}

func (h *Handler) Register(mux *nethttp.ServeMux) {
	mux.HandleFunc("PUT /reports/{submission_id}", h.putReport)
	mux.HandleFunc("GET /reports/{submission_id}", h.getReport)
	mux.HandleFunc("GET /reports", h.listReports)
}

func (h *Handler) putReport(w nethttp.ResponseWriter, r *nethttp.Request) {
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

	data, err := io.ReadAll(nethttp.MaxBytesReader(w, part, h.max))
	if err != nil {
		if isTooLarge(err) {
			h.writeTooLargeError(w, r)
			return
		}
		h.writeValidationError(w, r, "Не удалось прочитать файл.")
		return
	}

	report, err := h.analyze.Execute(r.Context(), r.PathValue("submission_id"), data)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.writeJSON(w, r, nethttp.StatusOK, newReportResponse(report))
}

func (h *Handler) getReport(w nethttp.ResponseWriter, r *nethttp.Request) {
	report, err := h.get.Execute(r.Context(), r.PathValue("submission_id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.writeJSON(w, r, nethttp.StatusOK, newReportResponse(report))
}

func (h *Handler) listReports(w nethttp.ResponseWriter, r *nethttp.Request) {
	reports, err := h.list.Execute(r.Context(), r.URL.Query()["submission_id"])
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response := reportListResponse{Reports: make([]reportResponse, 0, len(reports))}
	for _, report := range reports {
		response.Reports = append(response.Reports, newReportResponse(report))
	}

	h.writeJSON(w, r, nethttp.StatusOK, response)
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
