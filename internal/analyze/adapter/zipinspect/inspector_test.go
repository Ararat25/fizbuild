package zipinspect

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/Ararat25/fizbuild/internal/analyze/domain"
)

type zipFile struct {
	name    string
	content string
	dir     bool
}

func buildZip(t *testing.T, files []zipFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, file := range files {
		header := &zip.FileHeader{Name: file.name, Method: zip.Deflate}
		if file.dir {
			header.SetMode(fs.ModeDir | 0o755)
		}
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", file.name, err)
		}
		if _, err := entry.Write([]byte(file.content)); err != nil {
			t.Fatalf("write zip entry %q: %v", file.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestInspectInvalidArchive(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty file", data: nil},
		{name: "plain text", data: []byte("not a zip archive")},
		{name: "truncated zip", data: buildZip(t, []zipFile{{name: "main.go", content: "package main"}})[:10]},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := New().Inspect(test.data)
			if !errors.Is(err, domain.ErrInvalidArchive) {
				t.Fatalf("Inspect() error = %v, want ErrInvalidArchive", err)
			}
		})
	}
}

func TestInspectListing(t *testing.T) {
	data := buildZip(t, []zipFile{
		{name: "src/", dir: true},
		{name: "src/main.go", content: "package main"},
		{name: "README.md", content: "Hello, FizBuild!"},
		{name: "__MACOSX/._main.go", content: "resource fork"},
		{name: "__MACOSX/", dir: true},
		{name: ".DS_Store", content: "metadata"},
		{name: "src/.hidden.go", content: "hidden"},
	})

	listing, err := New().Inspect(data)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if !listing.Opened {
		t.Fatal("Opened = false, want true")
	}
	if listing.ReadmeName != "README.md" {
		t.Fatalf("ReadmeName = %q, want %q", listing.ReadmeName, "README.md")
	}
	if listing.ReadmeContent != "Hello, FizBuild!" {
		t.Fatalf("ReadmeContent = %q, want %q", listing.ReadmeContent, "Hello, FizBuild!")
	}

	wantNames := []string{"src/main.go", "README.md"}
	if len(listing.Entries) != len(wantNames) {
		t.Fatalf("Entries = %+v, want names %v", listing.Entries, wantNames)
	}
	for i, name := range wantNames {
		if listing.Entries[i].Name != name {
			t.Errorf("Entries[%d].Name = %q, want %q", i, listing.Entries[i].Name, name)
		}
		if listing.Entries[i].Size <= 0 {
			t.Errorf("Entries[%d].Size = %d, want positive", i, listing.Entries[i].Size)
		}
	}
}

func TestInspectReadmeLocation(t *testing.T) {
	tests := []struct {
		name       string
		files      []zipFile
		wantReadme string
		wantText   string
	}{
		{
			name: "root README",
			files: []zipFile{
				{name: "README", content: "root readme text"},
			},
			wantReadme: "README",
			wantText:   "root readme text",
		},
		{
			name: "first level README with mixed case",
			files: []zipFile{
				{name: "project/ReadMe.TXT", content: "first level readme"},
			},
			wantReadme: "project/ReadMe.TXT",
			wantText:   "first level readme",
		},
		{
			name: "too deep README is ignored",
			files: []zipFile{
				{name: "project/docs/README.md", content: "deep readme"},
			},
		},
		{
			name: "README in __MACOSX is ignored",
			files: []zipFile{
				{name: "__MACOSX/README.md", content: "macos readme"},
			},
		},
		{
			name: "first README wins",
			files: []zipFile{
				{name: "README.md", content: "first"},
				{name: "other/README.txt", content: "second"},
			},
			wantReadme: "README.md",
			wantText:   "first",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			listing, err := New().Inspect(buildZip(t, test.files))
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}
			if listing.ReadmeName != test.wantReadme {
				t.Fatalf("ReadmeName = %q, want %q", listing.ReadmeName, test.wantReadme)
			}
			if listing.ReadmeContent != test.wantText {
				t.Fatalf("ReadmeContent = %q, want %q", listing.ReadmeContent, test.wantText)
			}
		})
	}
}

func TestInspectReadmeIsLimited(t *testing.T) {
	long := strings.Repeat("a", domain.ReadmeLimitBytes+1000)
	listing, err := New().Inspect(buildZip(t, []zipFile{{name: "README.md", content: long}}))
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if len(listing.ReadmeContent) != domain.ReadmeLimitBytes {
		t.Fatalf("len(ReadmeContent) = %d, want %d", len(listing.ReadmeContent), domain.ReadmeLimitBytes)
	}
}

func TestInspectKeepsUnsafePathsForDomain(t *testing.T) {
	data := buildZip(t, []zipFile{
		{name: "../evil.go", content: "package evil"},
		{name: "/abs/main.go", content: "package main"},
	})

	listing, err := New().Inspect(data)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if len(listing.Entries) != 2 {
		t.Fatalf("len(Entries) = %d, want 2", len(listing.Entries))
	}
	if listing.Entries[0].Name != "../evil.go" || listing.Entries[1].Name != "/abs/main.go" {
		t.Fatalf("Entries = %+v, want unsafe paths preserved", listing.Entries)
	}
}
