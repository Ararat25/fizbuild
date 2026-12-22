package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// reportsBatchSize — максимальное число submission_id в одном запросе пачки.
const reportsBatchSize = 100

// Analyze — HTTP-клиент сервиса Analyze.
type Analyze struct {
	baseURL string
	client  *http.Client
	logger  *slog.Logger
}

func NewAnalyze(baseURL string, timeout time.Duration, logger *slog.Logger) *Analyze {
	return &Analyze{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: timeout},
		logger:  logger,
	}
}

func (a *Analyze) Analyze(ctx context.Context, submissionID string, data []byte) (domain.Report, error) {
	target := a.baseURL + "/reports/" + url.PathEscape(submissionID)
	req, err := newFileRequest(ctx, http.MethodPut, target, data)
	if err != nil {
		return domain.Report{}, fmt.Errorf("build analyze request: %w", err)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return domain.Report{}, fmt.Errorf("analyze submission %q: %w", submissionID, errors.Join(domain.ErrAnalysisUnavailable, err))
	}
	defer closeBody(a.logger, resp)

	switch {
	case resp.StatusCode == http.StatusOK:
		return decodeReport(resp)
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		return domain.Report{}, fmt.Errorf("analyze submission %q: %w", submissionID, domain.ErrFileTooLarge)
	case resp.StatusCode >= http.StatusInternalServerError:
		return domain.Report{}, fmt.Errorf("analyze submission %q: status %d: %w", submissionID, resp.StatusCode, domain.ErrAnalysisUnavailable)
	default:
		return domain.Report{}, fmt.Errorf("analyze submission %q: unexpected status %d", submissionID, resp.StatusCode)
	}
}

func (a *Analyze) Report(ctx context.Context, submissionID string) (domain.Report, error) {
	target := a.baseURL + "/reports/" + url.PathEscape(submissionID)
	req, err := newRequest(ctx, http.MethodGet, target)
	if err != nil {
		return domain.Report{}, fmt.Errorf("build report request: %w", err)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return domain.Report{}, fmt.Errorf("get report %q: %w", submissionID, errors.Join(domain.ErrAnalysisUnavailable, err))
	}
	defer closeBody(a.logger, resp)

	switch {
	case resp.StatusCode == http.StatusOK:
		return decodeReport(resp)
	case resp.StatusCode == http.StatusNotFound:
		return domain.Report{}, fmt.Errorf("get report %q: %w", submissionID, domain.ErrReportNotFound)
	case resp.StatusCode >= http.StatusInternalServerError:
		return domain.Report{}, fmt.Errorf("get report %q: status %d: %w", submissionID, resp.StatusCode, domain.ErrAnalysisUnavailable)
	default:
		return domain.Report{}, fmt.Errorf("get report %q: unexpected status %d", submissionID, resp.StatusCode)
	}
}

func (a *Analyze) Reports(ctx context.Context, submissionIDs []string) (map[string]domain.Report, error) {
	result := make(map[string]domain.Report, len(submissionIDs))

	for start := 0; start < len(submissionIDs); start += reportsBatchSize {
		end := min(start+reportsBatchSize, len(submissionIDs))
		batch, err := a.reportsBatch(ctx, submissionIDs[start:end])
		if err != nil {
			return nil, err
		}
		for _, report := range batch {
			result[report.SubmissionID] = report
		}
	}

	return result, nil
}

func (a *Analyze) reportsBatch(ctx context.Context, submissionIDs []string) ([]domain.Report, error) {
	values := url.Values{}
	for _, id := range submissionIDs {
		values.Add("submission_id", id)
	}

	target := a.baseURL + "/reports?" + values.Encode()
	req, err := newRequest(ctx, http.MethodGet, target)
	if err != nil {
		return nil, fmt.Errorf("build reports request: %w", err)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get reports batch: %w", errors.Join(domain.ErrAnalysisUnavailable, err))
	}
	defer closeBody(a.logger, resp)

	switch {
	case resp.StatusCode == http.StatusOK:
		var body reportListResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, fmt.Errorf("decode reports response: %w", errors.Join(domain.ErrAnalysisUnavailable, err))
		}

		reports := make([]domain.Report, 0, len(body.Reports))
		for _, item := range body.Reports {
			reports = append(reports, item.toDomain())
		}
		return reports, nil
	case resp.StatusCode >= http.StatusInternalServerError:
		return nil, fmt.Errorf("get reports batch: status %d: %w", resp.StatusCode, domain.ErrAnalysisUnavailable)
	default:
		return nil, fmt.Errorf("get reports batch: unexpected status %d", resp.StatusCode)
	}
}

func decodeReport(resp *http.Response) (domain.Report, error) {
	var body reportResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return domain.Report{}, fmt.Errorf("decode report: %w", errors.Join(domain.ErrAnalysisUnavailable, err))
	}
	return body.toDomain(), nil
}

type checkResponse struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Details string `json:"details"`
}

type reportResponse struct {
	SubmissionID string          `json:"submission_id"`
	Success      bool            `json:"success"`
	Checks       []checkResponse `json:"checks"`
	AnalyzedAt   time.Time       `json:"analyzed_at"`
}

type reportListResponse struct {
	Reports []reportResponse `json:"reports"`
}

func (r reportResponse) toDomain() domain.Report {
	checks := make([]domain.CheckResult, 0, len(r.Checks))
	for _, check := range r.Checks {
		checks = append(checks, domain.CheckResult{
			Name:    check.Name,
			Passed:  check.Passed,
			Details: check.Details,
		})
	}

	return domain.Report{
		SubmissionID: r.SubmissionID,
		Success:      r.Success,
		Checks:       checks,
		AnalyzedAt:   r.AnalyzedAt.UTC(),
	}
}
