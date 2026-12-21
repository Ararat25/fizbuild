package usecase

import (
	"context"
	"time"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

type fakeInspector struct {
	listing domain.Listing
	err     error
	calls   int
}

func (f *fakeInspector) Inspect(data []byte) (domain.Listing, error) {
	f.calls++
	if f.err != nil {
		return domain.Listing{}, f.err
	}
	return f.listing, nil
}

type fakeReports struct {
	items      map[string]domain.Report
	saveErr    error
	getErr     error
	getManyErr error
	saveCalls  int
	getCalls   int
	lastIDs    []string
}

func newFakeReports() *fakeReports {
	return &fakeReports{items: make(map[string]domain.Report)}
}

func (f *fakeReports) Save(ctx context.Context, r domain.Report) error {
	f.saveCalls++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.items[r.SubmissionID] = r
	return nil
}

func (f *fakeReports) Get(ctx context.Context, submissionID string) (domain.Report, error) {
	f.getCalls++
	if f.getErr != nil {
		return domain.Report{}, f.getErr
	}
	report, ok := f.items[submissionID]
	if !ok {
		return domain.Report{}, domain.ErrReportNotFound
	}
	return report, nil
}

func (f *fakeReports) GetMany(ctx context.Context, submissionIDs []string) ([]domain.Report, error) {
	f.lastIDs = append([]string(nil), submissionIDs...)
	if f.getManyErr != nil {
		return nil, f.getManyErr
	}
	var result []domain.Report
	for _, id := range submissionIDs {
		if report, ok := f.items[id]; ok {
			result = append(result, report)
		}
	}
	return result, nil
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}
