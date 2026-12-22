package usecase

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

type fakeFileStore struct {
	saved         [][]byte
	saveResult    domain.Artifact
	saveErr       error
	saveCalls     int
	fetchData     []byte
	fetchErr      error
	fetchCalls    int
	lastFetchID   string
	deleteErr     error
	deletedIDs    []string
	deleteCtxErrs []error
}

func (f *fakeFileStore) Save(_ context.Context, data []byte) (domain.Artifact, error) {
	f.saveCalls++
	f.saved = append(f.saved, append([]byte(nil), data...))
	if f.saveErr != nil {
		return domain.Artifact{}, f.saveErr
	}
	return f.saveResult, nil
}

func (f *fakeFileStore) Fetch(_ context.Context, artifactID string) ([]byte, error) {
	f.fetchCalls++
	f.lastFetchID = artifactID
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return f.fetchData, nil
}

func (f *fakeFileStore) Delete(ctx context.Context, artifactID string) error {
	f.deleteCtxErrs = append(f.deleteCtxErrs, ctx.Err())
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedIDs = append(f.deletedIDs, artifactID)
	return nil
}

type fakeSubmissionRepository struct {
	items                map[string]domain.Submission
	createErr            error
	getErr               error
	listErr              error
	lastCreated          domain.Submission
	createCalls          int
	getCalls             int
	listResult           []domain.Submission
	listCalls            int
	lastListAssignmentID string
}

func newFakeSubmissionRepository() *fakeSubmissionRepository {
	return &fakeSubmissionRepository{items: make(map[string]domain.Submission)}
}

func (f *fakeSubmissionRepository) Create(_ context.Context, submission domain.Submission) error {
	f.createCalls++
	f.lastCreated = submission
	if f.createErr != nil {
		return f.createErr
	}
	f.items[submission.ID] = submission
	return nil
}

func (f *fakeSubmissionRepository) Get(_ context.Context, id string) (domain.Submission, error) {
	f.getCalls++
	if f.getErr != nil {
		return domain.Submission{}, f.getErr
	}
	submission, ok := f.items[id]
	if !ok {
		return domain.Submission{}, domain.ErrSubmissionNotFound
	}
	return submission, nil
}

func (f *fakeSubmissionRepository) ListByAssignment(_ context.Context, assignmentID string) ([]domain.Submission, error) {
	f.listCalls++
	f.lastListAssignmentID = assignmentID
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResult != nil {
		return f.listResult, nil
	}
	var result []domain.Submission
	for _, submission := range f.items {
		if submission.AssignmentID == assignmentID {
			result = append(result, submission)
		}
	}
	return result, nil
}

type fakeAnalyzer struct {
	analyzeReport    domain.Report
	analyzeErr       error
	analyzeCalls     int
	lastSubmissionID string
	lastData         []byte
	reportResult     domain.Report
	reportErr        error
	reportCalls      int
	reportsResult    map[string]domain.Report
	reportsErr       error
	reportsCalls     int
	lastReportsIDs   []string
}

func (f *fakeAnalyzer) Analyze(_ context.Context, submissionID string, data []byte) (domain.Report, error) {
	f.analyzeCalls++
	f.lastSubmissionID = submissionID
	f.lastData = append([]byte(nil), data...)
	if f.analyzeErr != nil {
		return domain.Report{}, f.analyzeErr
	}
	return f.analyzeReport, nil
}

func (f *fakeAnalyzer) Report(_ context.Context, submissionID string) (domain.Report, error) {
	f.reportCalls++
	f.lastSubmissionID = submissionID
	if f.reportErr != nil {
		return domain.Report{}, f.reportErr
	}
	return f.reportResult, nil
}

func (f *fakeAnalyzer) Reports(_ context.Context, submissionIDs []string) (map[string]domain.Report, error) {
	f.reportsCalls++
	f.lastReportsIDs = append([]string(nil), submissionIDs...)
	if f.reportsErr != nil {
		return nil, f.reportsErr
	}
	return f.reportsResult, nil
}

type fakeIDs struct {
	id string
}

func (f fakeIDs) NewID() string {
	return f.id
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}
