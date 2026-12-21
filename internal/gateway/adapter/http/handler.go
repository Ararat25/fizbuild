package http

import (
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	nethttp "net/http"
	"net/url"
	"path/filepath"

	"github.com/Ararat25/fizbuild/internal/gateway/usecase"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

// multipartOverhead ограничивает заголовки частей, boundary и текстовые поля;
// сам файл дополнительно ограничен MAX_UPLOAD_BYTES.
const multipartOverhead int64 = 1 << 20

// Handler обслуживает публичный HTTP API Gateway.
type Handler struct {
	submit        usecase.SubmitWork
	retry         usecase.RetryAnalysis
	getSubmission usecase.GetSubmission
	getReport     usecase.GetReport
	summary       usecase.AssignmentSummary
	max           int64
	logger        *slog.Logger
}

func New(submit usecase.SubmitWork, retry usecase.RetryAnalysis, getSubmission usecase.GetSubmission, getReport usecase.GetReport, summary usecase.AssignmentSummary, maxUploadBytes int64, logger *slog.Logger) *Handler {
	return &Handler{
		submit:        submit,
		retry:         retry,
		getSubmission: getSubmission,
		getReport:     getReport,
		summary:       summary,
		max:           maxUploadBytes,
		logger:        logger,
	}
}

func (h *Handler) Register(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /{$}", h.serveUI)
	mux.HandleFunc("POST /submissions", h.postSubmission)
	mux.HandleFunc("GET /submissions/{id}", h.getSubmissionByID)
	mux.HandleFunc("GET /submissions/{id}/report", h.getSubmissionReport)
	mux.HandleFunc("POST /submissions/{id}/analysis", h.retryAnalysis)
	mux.HandleFunc("GET /assignments/{assignment_id}/reports", h.getAssignmentSummary)
}

func (h *Handler) postSubmission(w nethttp.ResponseWriter, r *nethttp.Request) {
	form, err := h.parseSubmitForm(w, r)
	if err != nil {
		if isTooLarge(err) {
			h.writeTooLargeError(w, r)
			return
		}
		var validation *formValidationError
		if errors.As(err, &validation) {
			h.writeValidationError(w, r, validation.message)
			return
		}
		h.logger.Warn("parse submit form", "request_id", httpx.RequestIDFromContext(r.Context()), "err", err)
		h.writeValidationError(w, r, "Не удалось прочитать multipart-запрос.")
		return
	}

	submission, report, err := h.submit.Execute(r.Context(), usecase.SubmitInput{
		StudentID:    form.studentID,
		AssignmentID: form.assignmentID,
		Filename:     form.filename,
		Data:         form.data,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	w.Header().Set("Location", "/submissions/"+submission.ID)
	h.writeJSON(w, r, nethttp.StatusCreated, submissionWithReportResponse{
		Submission: newSubmissionResponse(submission),
		Report:     newReportResponse(report),
	})
}

func (h *Handler) getSubmissionByID(w nethttp.ResponseWriter, r *nethttp.Request) {
	submission, err := h.getSubmission.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, nethttp.StatusOK, newSubmissionResponse(submission))
}

func (h *Handler) getSubmissionReport(w nethttp.ResponseWriter, r *nethttp.Request) {
	report, err := h.getReport.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, nethttp.StatusOK, newReportResponse(report))
}

func (h *Handler) retryAnalysis(w nethttp.ResponseWriter, r *nethttp.Request) {
	report, err := h.retry.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, nethttp.StatusOK, newReportResponse(report))
}

func (h *Handler) getAssignmentSummary(w nethttp.ResponseWriter, r *nethttp.Request) {
	latestOnly, err := parseLatestOnly(r.URL.RawQuery)
	if err != nil {
		h.writeValidationError(w, r, "Параметр latest_only должен быть true или false.")
		return
	}

	summary, err := h.summary.Execute(r.Context(), r.PathValue("assignment_id"), latestOnly)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	h.writeJSON(w, r, nethttp.StatusOK, newSummaryResponse(summary))
}

func parseLatestOnly(rawQuery string) (bool, error) {
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return false, err
	}

	params := values["latest_only"]
	if len(params) == 0 {
		return false, nil
	}
	if len(params) > 1 {
		return false, errors.New("latest_only must be specified once")
	}

	switch params[0] {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New("latest_only must be true or false")
	}
}

type submitForm struct {
	studentID    string
	assignmentID string
	filename     string
	data         []byte
	fileSeen     bool
}

type formValidationError struct {
	message string
}

func (e *formValidationError) Error() string {
	return e.message
}

func validationError(message string) error {
	return &formValidationError{message: message}
}

func (h *Handler) parseSubmitForm(w nethttp.ResponseWriter, r *nethttp.Request) (submitForm, error) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, h.max+multipartOverhead)
	reader, err := r.MultipartReader()
	if err != nil {
		return submitForm{}, validationError("Запрос должен быть multipart/form-data.")
	}

	var form submitForm
	studentSeen := false
	assignmentSeen := false

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return submitForm{}, formReadError(err)
		}
		err = h.readSubmitPart(w, part, &form, &studentSeen, &assignmentSeen)
		closeErr := part.Close()
		if err != nil {
			return submitForm{}, formReadError(err)
		}
		if closeErr != nil {
			h.logger.Warn("close multipart part", "request_id", httpx.RequestIDFromContext(r.Context()), "err", closeErr)
		}
	}

	if !form.fileSeen {
		return submitForm{}, validationError("В запросе нет файла (поле file).")
	}
	return form, nil
}

func (h *Handler) readSubmitPart(w nethttp.ResponseWriter, part *multipart.Part, form *submitForm, studentSeen, assignmentSeen *bool) error {
	switch part.FormName() {
	case "student_id":
		if *studentSeen {
			_, err := io.Copy(io.Discard, part)
			return err
		}

		*studentSeen = true
		value, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		form.studentID = string(value)
	case "assignment_id":
		if *assignmentSeen {
			_, err := io.Copy(io.Discard, part)
			return err
		}

		*assignmentSeen = true
		value, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		form.assignmentID = string(value)
	case "file":
		if form.fileSeen {
			_, err := io.Copy(io.Discard, part)
			return err
		}

		form.fileSeen = true
		form.filename = sanitizeFilename(part.FileName())
		data, err := io.ReadAll(nethttp.MaxBytesReader(w, part, h.max))
		if err != nil {
			return err
		}
		form.data = data
	default:
		_, err := io.Copy(io.Discard, part)
		return err
	}
	return nil
}

func formReadError(err error) error {
	var maxErr *nethttp.MaxBytesError
	if errors.As(err, &maxErr) {
		return err
	}
	var validation *formValidationError
	if errors.As(err, &validation) {
		return err
	}
	return validationError("Не удалось прочитать multipart-запрос.")
}

func sanitizeFilename(name string) string {
	base := filepath.Base(name)
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "file"
	}

	runes := []rune(base)
	const maxRunes = 255
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}

	return base
}
