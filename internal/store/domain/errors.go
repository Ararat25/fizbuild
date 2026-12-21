package domain

import "errors"

var (
	// ErrArtifactNotFound — файла нет, в том числе если ID не в формате UUID.
	ErrArtifactNotFound = errors.New("artifact not found")
	// ErrFileTooLarge — файл больше MAX_UPLOAD_BYTES.
	ErrFileTooLarge = errors.New("file too large")
)
