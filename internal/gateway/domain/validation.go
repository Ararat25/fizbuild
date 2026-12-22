package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxStudentIDLength = 128

var (
	submissionIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	assignmentIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// IsValidSubmissionID проверяет канонический UUID в нижнем регистре.
func IsValidSubmissionID(id string) bool {
	return submissionIDPattern.MatchString(id)
}

// IsValidAssignmentID проверяет шаблон идентификатора задания.
func IsValidAssignmentID(id string) bool {
	return assignmentIDPattern.MatchString(id)
}

// NormalizeStudentID обрезает пробелы по краям и проверяет длину в рунах.
func NormalizeStudentID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	length := utf8.RuneCountInString(id)
	if length < 1 || length > MaxStudentIDLength {
		return "", ErrInvalidStudentID
	}
	return id, nil
}
