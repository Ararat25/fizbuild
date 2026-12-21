package zipinspect

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

// Inspector строит Listing по zip-архиву в памяти, не распаковывая его на диск.
type Inspector struct{}

func New() Inspector {
	return Inspector{}
}

func (Inspector) Inspect(data []byte) (domain.Listing, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return domain.Listing{}, fmt.Errorf("%w: %w", domain.ErrInvalidArchive, err)
	}

	listing := domain.Listing{
		Opened:  true,
		Entries: make([]domain.Entry, 0, len(reader.File)),
	}

	for _, file := range reader.File {
		normalized := strings.ReplaceAll(file.Name, "\\", "/")
		if file.FileInfo().IsDir() || strings.HasSuffix(normalized, "/") {
			continue
		}
		if isIgnored(normalized) {
			continue
		}
		listing.Entries = append(listing.Entries, domain.Entry{
			Name: file.Name,
			Size: int64(file.UncompressedSize64),
		})

		if listing.ReadmeName == "" && domain.IsReadmePath(file.Name) {
			content, err := readReadme(file)
			if err != nil {
				return domain.Listing{}, fmt.Errorf("%w: read readme %q: %w", domain.ErrInvalidArchive, file.Name, err)
			}
			listing.ReadmeName = file.Name
			listing.ReadmeContent = content
		}
	}

	return listing, nil
}

// isIgnored отбрасывает служебные файлы macOS и файлы, имя которых начинается с точки.
func isIgnored(normalized string) bool {
	if normalized == "__MACOSX" || strings.HasPrefix(normalized, "__MACOSX/") {
		return true
	}
	return strings.HasPrefix(path.Base(normalized), ".")
}

func readReadme(file *zip.File) (string, error) {
	rc, err := file.Open()
	if err != nil {
		return "", err
	}

	data, readErr := io.ReadAll(io.LimitReader(rc, domain.ReadmeLimitBytes))
	closeErr := rc.Close()
	if readErr != nil {
		return "", readErr
	}
	if closeErr != nil {
		return "", closeErr
	}

	return string(data), nil
}
