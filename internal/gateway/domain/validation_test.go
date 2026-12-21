package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeStudentID(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "plain", raw: "ivanov.ia", want: "ivanov.ia"},
		{name: "trimmed", raw: "  ivanov.ia  ", want: "ivanov.ia"},
		{name: "cyrillic", raw: "Иванов И.А.", want: "Иванов И.А."},
		{name: "128 runes", raw: strings.Repeat("я", MaxStudentIDLength), want: strings.Repeat("я", MaxStudentIDLength)},
		{name: "129 runes", raw: strings.Repeat("я", MaxStudentIDLength+1), wantErr: true},
		{name: "empty", raw: "", wantErr: true},
		{name: "only spaces", raw: "   ", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizeStudentID(test.raw)
			if test.wantErr {
				if !errors.Is(err, ErrInvalidStudentID) {
					t.Fatalf("NormalizeStudentID() error = %v, want ErrInvalidStudentID", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeStudentID() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("NormalizeStudentID() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestIsValidAssignmentID(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want bool
	}{
		{name: "plain", id: "hw2-rest", want: true},
		{name: "dots underscores", id: "HW_2.test-1", want: true},
		{name: "64 chars", id: strings.Repeat("a", 64), want: true},
		{name: "65 chars", id: strings.Repeat("a", 65), want: false},
		{name: "empty", id: "", want: false},
		{name: "space", id: "hw 2", want: false},
		{name: "slash", id: "hw/2", want: false},
		{name: "cyrillic", id: "домашка", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidAssignmentID(test.id); got != test.want {
				t.Fatalf("IsValidAssignmentID(%q) = %v, want %v", test.id, got, test.want)
			}
		})
	}
}

func TestIsValidSubmissionID(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want bool
	}{
		{name: "canonical", id: "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63", want: true},
		{name: "uppercase", id: "7B9E2A54-3C1D-4F6A-9D0E-5A8C1B2F4E63", want: false},
		{name: "empty", id: "", want: false},
		{name: "without hyphens", id: "7b9e2a543c1d4f6a9d0e5a8c1b2f4e63", want: false},
		{name: "trailing newline", id: "7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63\n", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidSubmissionID(test.id); got != test.want {
				t.Fatalf("IsValidSubmissionID(%q) = %v, want %v", test.id, got, test.want)
			}
		})
	}
}

func TestAnalysisPendingError(t *testing.T) {
	err := &AnalysisPendingError{SubmissionID: "id"}
	if err.Error() == "" {
		t.Fatal("Error() is empty")
	}
	if !errors.Is(err, ErrAnalysisUnavailable) {
		t.Fatal("AnalysisPendingError does not unwrap to ErrAnalysisUnavailable")
	}
}
