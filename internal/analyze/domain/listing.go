package domain

import (
	"path"
	"strings"
)

const (
	MaxArchiveEntries           = 5000
	MaxArchiveUncompressedBytes = int64(100 << 20)
	ReadmeLimitBytes            = 64 << 10
	MinReadmeNonWhitespace      = 10
)

// SourceExtensions — расширения файлов, которые считаются исходным кодом.
var SourceExtensions = []string{
	".go", ".py", ".java", ".kt", ".c", ".cc", ".cpp", ".cxx", ".h", ".hpp",
	".cs", ".js", ".ts", ".rs", ".rb", ".php", ".swift", ".scala",
}

// Entry — учитываемая запись архива.
type Entry struct {
	Name string
	Size int64
}

// Listing — то, что известно о содержимом архива для проверок.
// Opened=false означает, что архив не открылся.
type Listing struct {
	Opened        bool
	Entries       []Entry
	ReadmeName    string
	ReadmeContent string
}

// IsReadmePath проверяет, что файл — README в корне или каталоге первого уровня.
func IsReadmePath(name string) bool {
	normalized := normalizePath(name)
	if normalized == "" || strings.HasPrefix(normalized, "/") || hasDrivePrefix(normalized) {
		return false
	}

	if normalized == "__MACOSX" || strings.HasPrefix(normalized, "__MACOSX/") {
		return false
	}

	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return false
		}
	}

	dir := path.Dir(normalized)
	if dir != "." && strings.Contains(dir, "/") {
		return false
	}

	switch strings.ToLower(path.Base(normalized)) {
	case "readme", "readme.md", "readme.txt", "readme.rst":
		return true
	default:
		return false
	}
}

func normalizePath(name string) string {
	return strings.ReplaceAll(name, "\\", "/")
}

func hasDrivePrefix(name string) bool {
	if len(name) < 2 || name[1] != ':' {
		return false
	}
	c := name[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
