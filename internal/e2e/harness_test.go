package e2e

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	analyzehttp "github.com/Ararat25/fizbuild/internal/analyze/adapter/http"
	analyzesqlite "github.com/Ararat25/fizbuild/internal/analyze/adapter/sqlite"
	"github.com/Ararat25/fizbuild/internal/analyze/adapter/zipinspect"
	analyzeusecase "github.com/Ararat25/fizbuild/internal/analyze/usecase"
	gatewayclient "github.com/Ararat25/fizbuild/internal/gateway/adapter/client"
	gatewayhttp "github.com/Ararat25/fizbuild/internal/gateway/adapter/http"
	gatewaysqlite "github.com/Ararat25/fizbuild/internal/gateway/adapter/sqlite"
	gatewayusecase "github.com/Ararat25/fizbuild/internal/gateway/usecase"
	"github.com/Ararat25/fizbuild/internal/platform/httpx"
	"github.com/Ararat25/fizbuild/internal/platform/sqlitex"
	storefs "github.com/Ararat25/fizbuild/internal/store/adapter/fs"
	storehttp "github.com/Ararat25/fizbuild/internal/store/adapter/http"
	storeusecase "github.com/Ararat25/fizbuild/internal/store/usecase"
)

const (
	maxUploadBytes int64 = 1 << 20
	requestTimeout       = 5 * time.Second
)

var (
	uuidPattern       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	archiveCheckNames = []string{
		"non_empty_file",
		"valid_zip",
		"safe_archive",
		"has_sources",
		"has_readme",
		"readme_not_empty",
	}
)

// env — три сервиса с реальными адаптерами и временными данными.
type env struct {
	t       *testing.T
	client  *http.Client
	store   *testService
	analyze *testService
	gateway *testService
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ids := &seqIDs{}

	store := newService(t, newStoreHandler(t, filepath.Join(root, "store"), ids, logger))
	analyze := newService(t, newAnalyzeHandler(t, filepath.Join(root, "analyze.db"), logger))
	gateway := newService(t, newGatewayHandler(t, filepath.Join(root, "gateway.db"), store.url(), analyze.url(), ids, logger))

	client := &http.Client{Timeout: requestTimeout}
	t.Cleanup(client.CloseIdleConnections)
	return &env{t: t, client: client, store: store, analyze: analyze, gateway: gateway}
}

func newStoreHandler(t *testing.T, dir string, ids storeusecase.IDGenerator, logger *slog.Logger) http.Handler {
	t.Helper()
	storage, err := storefs.New(dir)
	if err != nil {
		t.Fatalf("init store storage: %v", err)
	}
	artifacts := storehttp.New(
		storeusecase.NewSaveArtifact(storage, ids, maxUploadBytes),
		storeusecase.NewOpenArtifact(storage),
		storeusecase.NewDeleteArtifact(storage),
		maxUploadBytes,
		logger,
	)
	return newHandler(artifacts.Register, logger)
}

func newAnalyzeHandler(t *testing.T, dbPath string, logger *slog.Logger) http.Handler {
	t.Helper()
	db := openDB(t, dbPath)
	reports, err := analyzesqlite.New(db)
	if err != nil {
		t.Fatalf("init analyze repository: %v", err)
	}
	analyze := analyzeusecase.NewAnalyzeSubmission(
		zipinspect.New(),
		reports,
		fixedClock{now: time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)},
		maxUploadBytes,
	)
	api := analyzehttp.New(
		analyze,
		analyzeusecase.NewGetReport(reports),
		analyzeusecase.NewGetReports(reports),
		maxUploadBytes,
		logger,
	)
	return newHandler(api.Register, logger)
}

func newGatewayHandler(t *testing.T, dbPath, storeURL, analyzeURL string, ids gatewayusecase.IDGenerator, logger *slog.Logger) http.Handler {
	t.Helper()
	db := openDB(t, dbPath)
	submissions, err := gatewaysqlite.New(db)
	if err != nil {
		t.Fatalf("init gateway repository: %v", err)
	}
	files := gatewayclient.NewStore(storeURL, requestTimeout, logger)
	analyzer := gatewayclient.NewAnalyze(analyzeURL, requestTimeout, logger)
	api := gatewayhttp.New(
		gatewayusecase.NewSubmitWork(files, submissions, analyzer, ids, newStepClock(), maxUploadBytes, logger),
		gatewayusecase.NewRetryAnalysis(submissions, files, analyzer),
		gatewayusecase.NewGetSubmission(submissions),
		gatewayusecase.NewGetReport(submissions, analyzer),
		gatewayusecase.NewAssignmentSummary(submissions, analyzer),
		maxUploadBytes,
		logger,
	)
	return newHandler(api.Register, logger)
}

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sqlitex.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close %s: %v", path, err)
		}
	})
	return db
}

func newHandler(register func(*http.ServeMux), logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Healthz(logger))
	register(mux)
	return httpx.RequestID(httpx.AccessLog(logger)(httpx.Recover(logger)(mux)))
}

// testService — HTTP-сервер сервиса, который можно остановить и снова поднять на том же адресе.
type testService struct {
	t       *testing.T
	handler http.Handler
	addr    string
	server  *httptest.Server
}

func newService(t *testing.T, handler http.Handler) *testService {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &testService{t: t, handler: handler, addr: ln.Addr().String()}
	s.spawn(ln)
	t.Cleanup(s.stop)
	return s
}

func (s *testService) spawn(ln net.Listener) {
	srv := httptest.NewUnstartedServer(s.handler)
	srv.Listener = ln
	srv.Start()
	s.server = srv
}

func (s *testService) stop() {
	if s.server == nil {
		return
	}
	s.server.Close()
	s.server = nil
}

func (s *testService) start() {
	s.t.Helper()
	if s.server != nil {
		s.t.Fatal("service is already running")
	}
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		s.t.Fatalf("relisten %s: %v", s.addr, err)
	}
	s.spawn(ln)
}

func (s *testService) url() string {
	return "http://" + s.addr
}

// stepClock выдаёт время с шагом в секунду, чтобы порядок сдач в сводке был детерминирован.
type stepClock struct {
	mu   sync.Mutex
	next time.Time
	step time.Duration
}

func newStepClock() *stepClock {
	return &stepClock{
		next: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		step: time.Second,
	}
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.next
	c.next = c.next.Add(c.step)
	return now
}

// fixedClock возвращает одно и то же время: повторная проверка даёт тот же отчёт.
type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

// seqIDs выдаёт предсказуемые канонические UUID в нижнем регистре.
type seqIDs struct {
	mu sync.Mutex
	n  int
}

func (g *seqIDs) NewID() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", g.n)
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (e *env) do(req *http.Request) response {
	e.t.Helper()
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			e.t.Errorf("close response body: %v", err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read %s %s response: %v", req.Method, req.URL, err)
	}
	return response{status: resp.StatusCode, header: resp.Header.Clone(), body: body}
}

func (e *env) request(method, target string, body io.Reader, contentType string) response {
	e.t.Helper()
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		e.t.Fatalf("build %s %s: %v", method, target, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return e.do(req)
}

func (e *env) get(path string) response {
	e.t.Helper()
	return e.request(http.MethodGet, e.gateway.url()+path, nil, "")
}

func (e *env) post(path string) response {
	e.t.Helper()
	return e.request(http.MethodPost, e.gateway.url()+path, nil, "")
}

func (e *env) submit(studentID, assignmentID, filename string, data []byte) response {
	e.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("student_id", studentID); err != nil {
		e.t.Fatalf("write student_id: %v", err)
	}
	if err := writer.WriteField("assignment_id", assignmentID); err != nil {
		e.t.Fatalf("write assignment_id: %v", err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		e.t.Fatalf("create file part: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		e.t.Fatalf("write file part: %v", err)
	}
	if err := writer.Close(); err != nil {
		e.t.Fatalf("close multipart writer: %v", err)
	}
	return e.request(http.MethodPost, e.gateway.url()+"/submissions", &body, writer.FormDataContentType())
}

type submissionDTO struct {
	ID           string `json:"id"`
	StudentID    string `json:"student_id"`
	AssignmentID string `json:"assignment_id"`
	ArtifactID   string `json:"artifact_id"`
	Filename     string `json:"filename"`
	SizeBytes    int64  `json:"size_bytes"`
	SubmittedAt  string `json:"submitted_at"`
}

type checkDTO struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Details string `json:"details"`
}

type reportDTO struct {
	SubmissionID string     `json:"submission_id"`
	Success      bool       `json:"success"`
	Checks       []checkDTO `json:"checks"`
	AnalyzedAt   string     `json:"analyzed_at"`
}

type submittedDTO struct {
	Submission submissionDTO `json:"submission"`
	Report     reportDTO     `json:"report"`
}

type summaryItemDTO struct {
	SubmissionID string     `json:"submission_id"`
	StudentID    string     `json:"student_id"`
	SubmittedAt  string     `json:"submitted_at"`
	Status       string     `json:"status"`
	Success      *bool      `json:"success"`
	Checks       []checkDTO `json:"checks"`
}

type summaryDTO struct {
	AssignmentID string           `json:"assignment_id"`
	Total        int              `json:"total"`
	Passed       int              `json:"passed"`
	Failed       int              `json:"failed"`
	Pending      int              `json:"pending"`
	Items        []summaryItemDTO `json:"items"`
}

type apiErrorDTO struct {
	Error struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Details json.RawMessage `json:"details"`
	} `json:"error"`
}

type pendingDetailsDTO struct {
	SubmissionID string `json:"submission_id"`
	Status       string `json:"status"`
}

func decodeJSON(t *testing.T, body []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("decode JSON: %v; body = %s", err, body)
	}
}

func requireStatus(t *testing.T, got response, want int) {
	t.Helper()
	if got.status != want {
		t.Fatalf("status = %d, want %d; body = %s", got.status, want, got.body)
	}
}

func requireAPIError(t *testing.T, got response, wantStatus int, wantCode string) apiErrorDTO {
	t.Helper()
	requireStatus(t, got, wantStatus)
	var parsed apiErrorDTO
	decodeJSON(t, got.body, &parsed)
	if parsed.Error.Code != wantCode {
		t.Fatalf("error code = %q, want %q; body = %s", parsed.Error.Code, wantCode, got.body)
	}
	if parsed.Error.Message == "" {
		t.Errorf("error message is empty; body = %s", got.body)
	}
	return parsed
}

func requireUUID(t *testing.T, id string) {
	t.Helper()
	if !uuidPattern.MatchString(id) {
		t.Fatalf("id = %q, want canonical lowercase UUID", id)
	}
}

func requireTimestamp(t *testing.T, value string) {
	t.Helper()
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		t.Fatalf("timestamp %q is not RFC3339: %v", value, err)
	}
	if !strings.HasSuffix(value, "Z") {
		t.Errorf("timestamp %q is not UTC", value)
	}
}

func requireSubmission(t *testing.T, got response) submissionDTO {
	t.Helper()
	requireStatus(t, got, http.StatusOK)
	var sub submissionDTO
	decodeJSON(t, got.body, &sub)
	requireUUID(t, sub.ID)
	requireUUID(t, sub.ArtifactID)
	return sub
}

func requireReport(t *testing.T, got response) reportDTO {
	t.Helper()
	requireStatus(t, got, http.StatusOK)
	var report reportDTO
	decodeJSON(t, got.body, &report)
	return report
}

func requireArtifact(t *testing.T, e *env, artifactID string, want []byte) {
	t.Helper()
	got := e.request(http.MethodGet, e.store.url()+"/artifacts/"+artifactID, nil, "")
	requireStatus(t, got, http.StatusOK)
	if !bytes.Equal(got.body, want) {
		t.Errorf("stored artifact %q = %d bytes, want uploaded %d bytes", artifactID, len(got.body), len(want))
	}
}

func requireAllChecksPassed(t *testing.T, checks []checkDTO) {
	t.Helper()
	if len(checks) != len(archiveCheckNames) {
		t.Fatalf("len(checks) = %d, want %d; checks = %+v", len(checks), len(archiveCheckNames), checks)
	}
	for i, name := range archiveCheckNames {
		if checks[i].Name != name {
			t.Errorf("checks[%d].Name = %q, want %q", i, checks[i].Name, name)
		}
		if !checks[i].Passed {
			t.Errorf("checks[%d] (%s) Passed = false, want true; details = %q", i, name, checks[i].Details)
		}
		if checks[i].Details == "" {
			t.Errorf("checks[%d] (%s) Details is empty", i, name)
		}
	}
}

func decodeSummary(t *testing.T, got response) summaryDTO {
	t.Helper()
	requireStatus(t, got, http.StatusOK)
	var summary summaryDTO
	decodeJSON(t, got.body, &summary)
	return summary
}

func requireSummaryCounters(t *testing.T, got summaryDTO, total, passed, failed, pending int) {
	t.Helper()
	if got.Total != total || got.Passed != passed || got.Failed != failed || got.Pending != pending {
		t.Fatalf("summary counters = total:%d passed:%d failed:%d pending:%d, want total:%d passed:%d failed:%d pending:%d",
			got.Total, got.Passed, got.Failed, got.Pending, total, passed, failed, pending)
	}
	if got.Total != got.Passed+got.Failed+got.Pending {
		t.Errorf("total %d != passed + failed + pending (%d)", got.Total, got.Passed+got.Failed+got.Pending)
	}
}

func requireSummaryItem(t *testing.T, got, want summaryItemDTO) {
	t.Helper()
	if got.SubmissionID != want.SubmissionID || got.StudentID != want.StudentID ||
		got.SubmittedAt != want.SubmittedAt || got.Status != want.Status {
		t.Errorf("summary item = %+v, want %+v", got, want)
	}
	if (got.Success == nil) != (want.Success == nil) || (got.Success != nil && *got.Success != *want.Success) {
		t.Errorf("summary item success = %s, want %s", boolPtrString(got.Success), boolPtrString(want.Success))
	}
	if !reflect.DeepEqual(got.Checks, want.Checks) {
		t.Errorf("summary item checks = %+v, want %+v", got.Checks, want.Checks)
	}
}

func requireJSONNullFields(t *testing.T, raw []byte, itemIndex int, fields ...string) {
	t.Helper()
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode raw items: %v; body = %s", err, raw)
	}
	if itemIndex >= len(body.Items) {
		t.Fatalf("items[%d] missing in %s", itemIndex, raw)
	}
	for _, field := range fields {
		value, ok := body.Items[itemIndex][field]
		if !ok || string(value) != "null" {
			t.Errorf("items[%d].%s = %s (present=%v), want null", itemIndex, field, value, ok)
		}
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func boolPtrString(value *bool) string {
	if value == nil {
		return "null"
	}
	return fmt.Sprintf("%t", *value)
}
