package e2e

import (
	"archive/zip"
	"bytes"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type zipEntry struct {
	name    string
	content string
}

func buildZip(t *testing.T, entries []zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		file, err := writer.Create(entry.name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", entry.name, err)
		}
		if _, err := file.Write([]byte(entry.content)); err != nil {
			t.Fatalf("write zip entry %q: %v", entry.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

// greenArchive проходит все проверки Analyze: zip с исходником и непустым README.
func greenArchive(t *testing.T) []byte {
	t.Helper()
	return buildZip(t, []zipEntry{
		{name: "README.md", content: "Учебный проект для сдачи домашнего задания."},
		{name: "src/main.go", content: "package main\n\nfunc main() {}\n"},
	})
}

func TestGreenSubmission(t *testing.T) {
	e := newEnv(t)
	archive := greenArchive(t)

	got := e.submit("  ivanov.ia  ", "hw-green", "dir/work.zip", archive)
	requireStatus(t, got, http.StatusCreated)

	var created submittedDTO
	decodeJSON(t, got.body, &created)
	sub := created.Submission
	if location := got.header.Get("Location"); location != "/submissions/"+sub.ID {
		t.Errorf("Location = %q, want %q", location, "/submissions/"+sub.ID)
	}
	requireUUID(t, sub.ID)
	requireUUID(t, sub.ArtifactID)
	if sub.StudentID != "ivanov.ia" || sub.AssignmentID != "hw-green" || sub.Filename != "work.zip" {
		t.Errorf("submission = %+v", sub)
	}
	if sub.SizeBytes != int64(len(archive)) {
		t.Errorf("size_bytes = %d, want %d", sub.SizeBytes, len(archive))
	}
	requireTimestamp(t, sub.SubmittedAt)

	report := created.Report
	if report.SubmissionID != sub.ID || !report.Success {
		t.Errorf("report = %+v, want success for submission %q", report, sub.ID)
	}
	requireAllChecksPassed(t, report.Checks)
	requireTimestamp(t, report.AnalyzedAt)

	fetchedSub := requireSubmission(t, e.get("/submissions/"+sub.ID))
	if !reflect.DeepEqual(fetchedSub, sub) {
		t.Errorf("GET submission = %+v, want %+v", fetchedSub, sub)
	}
	fetchedReport := requireReport(t, e.get("/submissions/"+sub.ID+"/report"))
	if !reflect.DeepEqual(fetchedReport, report) {
		t.Errorf("GET report = %+v, want %+v", fetchedReport, report)
	}
	requireArtifact(t, e, sub.ArtifactID, archive)
}

func TestRedSubmissionEmptyFile(t *testing.T) {
	e := newEnv(t)

	got := e.submit("petrova.ma", "hw-red", "empty.zip", nil)
	requireStatus(t, got, http.StatusCreated)

	var created submittedDTO
	decodeJSON(t, got.body, &created)
	sub := created.Submission
	if sub.SizeBytes != 0 {
		t.Errorf("size_bytes = %d, want 0", sub.SizeBytes)
	}
	report := created.Report
	if report.SubmissionID != sub.ID || report.Success {
		t.Errorf("report = %+v, want failed report for submission %q", report, sub.ID)
	}
	if len(report.Checks) != len(archiveCheckNames) {
		t.Fatalf("len(checks) = %d, want %d", len(report.Checks), len(archiveCheckNames))
	}
	for i, name := range archiveCheckNames {
		check := report.Checks[i]
		if check.Name != name || check.Passed || check.Details == "" {
			t.Errorf("checks[%d] = %+v, want failed %q with details", i, check, name)
		}
	}
	for i := 2; i < len(report.Checks); i++ {
		if report.Checks[i].Details != "пропущено: архив не открыт" {
			t.Errorf("checks[%d] (%s) details = %q, want skipped", i, report.Checks[i].Name, report.Checks[i].Details)
		}
	}

	fetchedReport := requireReport(t, e.get("/submissions/"+sub.ID+"/report"))
	if !reflect.DeepEqual(fetchedReport, report) {
		t.Errorf("GET report = %+v, want %+v", fetchedReport, report)
	}
}

func TestAnalyzeUnavailableThenRetry(t *testing.T) {
	e := newEnv(t)
	e.analyze.stop()
	archive := greenArchive(t)

	failed := e.submit("sidorov.pa", "hw-retry", "work.zip", archive)
	apiErr := requireAPIError(t, failed, http.StatusServiceUnavailable, "analysis_unavailable")
	var details pendingDetailsDTO
	decodeJSON(t, apiErr.Error.Details, &details)
	if details.Status != "analysis_pending" {
		t.Fatalf("details.status = %q, want analysis_pending", details.Status)
	}
	requireUUID(t, details.SubmissionID)
	submissionID := details.SubmissionID

	sub := requireSubmission(t, e.get("/submissions/"+submissionID))
	if sub.StudentID != "sidorov.pa" || sub.AssignmentID != "hw-retry" || sub.SizeBytes != int64(len(archive)) {
		t.Errorf("submission = %+v", sub)
	}
	requireArtifact(t, e, sub.ArtifactID, archive)

	requireAPIError(t, e.get("/submissions/"+submissionID+"/report"), http.StatusServiceUnavailable, "analysis_unavailable")
	downSummary := e.get("/assignments/hw-retry/reports")
	requireAPIError(t, downSummary, http.StatusServiceUnavailable, "analysis_unavailable")
	if strings.Contains(string(downSummary.body), `"items"`) {
		t.Errorf("unavailable summary contains items: %s", downSummary.body)
	}

	e.analyze.start()
	requireAPIError(t, e.get("/submissions/"+submissionID+"/report"), http.StatusNotFound, "report_not_found")

	pendingResp := e.get("/assignments/hw-retry/reports")
	pending := decodeSummary(t, pendingResp)
	requireSummaryCounters(t, pending, 1, 0, 0, 1)
	if len(pending.Items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(pending.Items))
	}
	requireSummaryItem(t, pending.Items[0], summaryItemDTO{
		SubmissionID: submissionID,
		StudentID:    "sidorov.pa",
		SubmittedAt:  sub.SubmittedAt,
		Status:       "analysis_pending",
	})
	requireJSONNullFields(t, pendingResp.body, 0, "success", "checks")

	report := requireReport(t, e.post("/submissions/"+submissionID+"/analysis"))
	if report.SubmissionID != submissionID || !report.Success {
		t.Errorf("retry report = %+v, want success", report)
	}
	requireAllChecksPassed(t, report.Checks)
	requireTimestamp(t, report.AnalyzedAt)

	again := requireReport(t, e.post("/submissions/"+submissionID+"/analysis"))
	if !reflect.DeepEqual(again, report) {
		t.Errorf("repeated analysis report = %+v, want %+v", again, report)
	}
	fetched := requireReport(t, e.get("/submissions/"+submissionID+"/report"))
	if !reflect.DeepEqual(fetched, report) {
		t.Errorf("GET report = %+v, want %+v", fetched, report)
	}

	analyzed := decodeSummary(t, e.get("/assignments/hw-retry/reports"))
	requireSummaryCounters(t, analyzed, 1, 1, 0, 0)
	if len(analyzed.Items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(analyzed.Items))
	}
	requireSummaryItem(t, analyzed.Items[0], summaryItemDTO{
		SubmissionID: submissionID,
		StudentID:    "sidorov.pa",
		SubmittedAt:  sub.SubmittedAt,
		Status:       "analyzed",
		Success:      boolPtr(true),
		Checks:       report.Checks,
	})
}

func TestStoreUnavailable(t *testing.T) {
	e := newEnv(t)
	e.store.stop()
	archive := greenArchive(t)

	failed := e.submit("kuznetsov.da", "hw-store-down", "work.zip", archive)
	requireAPIError(t, failed, http.StatusServiceUnavailable, "store_unavailable")

	emptyResp := e.get("/assignments/hw-store-down/reports")
	if !strings.Contains(string(emptyResp.body), `"items":[]`) {
		t.Errorf("empty summary items must serialize as []: %s", emptyResp.body)
	}
	empty := decodeSummary(t, emptyResp)
	wantEmpty := summaryDTO{AssignmentID: "hw-store-down", Items: []summaryItemDTO{}}
	if !reflect.DeepEqual(empty, wantEmpty) {
		t.Fatalf("summary after failed store save = %+v, want %+v", empty, wantEmpty)
	}

	e.store.start()
	createdResp := e.submit("kuznetsov.da", "hw-store-down", "work.zip", archive)
	requireStatus(t, createdResp, http.StatusCreated)
	var created submittedDTO
	decodeJSON(t, createdResp.body, &created)
	if !created.Report.Success {
		t.Errorf("report after store recovery = %+v, want success", created.Report)
	}
	requireAllChecksPassed(t, created.Report.Checks)

	summary := decodeSummary(t, e.get("/assignments/hw-store-down/reports"))
	requireSummaryCounters(t, summary, 1, 1, 0, 0)
	if len(summary.Items) != 1 || summary.Items[0].SubmissionID != created.Submission.ID {
		t.Errorf("summary after recovery = %+v", summary)
	}
}

func TestAssignmentSummary(t *testing.T) {
	e := newEnv(t)
	green, red, pending := newSummaryFixture(t, e)

	fullResp := e.get("/assignments/hw-summary/reports?latest_only=false")
	full := decodeSummary(t, fullResp)
	if full.AssignmentID != "hw-summary" {
		t.Errorf("assignment_id = %q, want hw-summary", full.AssignmentID)
	}
	requireSummaryCounters(t, full, 3, 1, 1, 1)
	if len(full.Items) != 3 {
		t.Fatalf("len(items) = %d, want 3; body = %s", len(full.Items), fullResp.body)
	}
	requireSummaryItem(t, full.Items[0], summaryItemDTO{
		SubmissionID: pending.ID,
		StudentID:    "petrova.ma",
		SubmittedAt:  pending.SubmittedAt,
		Status:       "analysis_pending",
	})
	requireSummaryItem(t, full.Items[1], summaryItemDTO{
		SubmissionID: red.Submission.ID,
		StudentID:    "petrova.ma",
		SubmittedAt:  red.Submission.SubmittedAt,
		Status:       "analyzed",
		Success:      boolPtr(false),
		Checks:       red.Report.Checks,
	})
	requireSummaryItem(t, full.Items[2], summaryItemDTO{
		SubmissionID: green.Submission.ID,
		StudentID:    "ivanov.ia",
		SubmittedAt:  green.Submission.SubmittedAt,
		Status:       "analyzed",
		Success:      boolPtr(true),
		Checks:       green.Report.Checks,
	})
	requireJSONNullFields(t, fullResp.body, 0, "success", "checks")

	latestResp := e.get("/assignments/hw-summary/reports?latest_only=true")
	latest := decodeSummary(t, latestResp)
	requireSummaryCounters(t, latest, 2, 1, 0, 1)
	if len(latest.Items) != 2 {
		t.Fatalf("len(latest items) = %d, want 2; body = %s", len(latest.Items), latestResp.body)
	}
	requireSummaryItem(t, latest.Items[0], summaryItemDTO{
		SubmissionID: pending.ID,
		StudentID:    "petrova.ma",
		SubmittedAt:  pending.SubmittedAt,
		Status:       "analysis_pending",
	})
	requireSummaryItem(t, latest.Items[1], summaryItemDTO{
		SubmissionID: green.Submission.ID,
		StudentID:    "ivanov.ia",
		SubmittedAt:  green.Submission.SubmittedAt,
		Status:       "analyzed",
		Success:      boolPtr(true),
		Checks:       green.Report.Checks,
	})
}

func TestAssignmentSummaryEmpty(t *testing.T) {
	e := newEnv(t)
	got := e.get("/assignments/no-submissions/reports")
	if !strings.Contains(string(got.body), `"items":[]`) {
		t.Errorf("empty summary items must serialize as []: %s", got.body)
	}
	summary := decodeSummary(t, got)
	want := summaryDTO{AssignmentID: "no-submissions", Items: []summaryItemDTO{}}
	if !reflect.DeepEqual(summary, want) {
		t.Errorf("summary = %+v, want %+v", summary, want)
	}
}

// newSummaryFixture создаёт зелёную, красную и ожидающую проверки сдачи в одном задании.
func newSummaryFixture(t *testing.T, e *env) (green submittedDTO, red submittedDTO, pending submissionDTO) {
	t.Helper()
	archive := greenArchive(t)

	greenResp := e.submit("ivanov.ia", "hw-summary", "work.zip", archive)
	requireStatus(t, greenResp, http.StatusCreated)
	decodeJSON(t, greenResp.body, &green)

	redResp := e.submit("petrova.ma", "hw-summary", "empty.zip", nil)
	requireStatus(t, redResp, http.StatusCreated)
	decodeJSON(t, redResp.body, &red)
	if red.Report.Success {
		t.Fatalf("red submission report = %+v, want failure", red.Report)
	}

	e.analyze.stop()
	pendingResp := e.submit("petrova.ma", "hw-summary", "work.zip", archive)
	apiErr := requireAPIError(t, pendingResp, http.StatusServiceUnavailable, "analysis_unavailable")
	var details pendingDetailsDTO
	decodeJSON(t, apiErr.Error.Details, &details)
	if details.Status != "analysis_pending" {
		t.Fatalf("pending details = %+v", details)
	}
	requireUUID(t, details.SubmissionID)
	e.analyze.start()

	pending = requireSubmission(t, e.get("/submissions/"+details.SubmissionID))
	return green, red, pending
}
