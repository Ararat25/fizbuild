package domain

import "testing"

func TestEvaluate(t *testing.T) {
	greenListing := Listing{
		Opened: true,
		Entries: []Entry{
			{Name: "main.go", Size: 120},
			{Name: "README.md", Size: 40},
		},
		ReadmeName:    "README.md",
		ReadmeContent: "1234567890",
	}

	tests := []struct {
		name        string
		fileSize    int64
		listing     Listing
		wantSuccess bool
		wantPassed  []bool
	}{
		{
			name:        "green report",
			fileSize:    100,
			listing:     greenListing,
			wantSuccess: true,
			wantPassed:  []bool{true, true, true, true, true, true},
		},
		{
			name:        "empty file",
			fileSize:    0,
			listing:     Listing{Opened: false},
			wantSuccess: false,
			wantPassed:  []bool{false, false, false, false, false, false},
		},
		{
			name:        "archive not opened",
			fileSize:    10,
			listing:     Listing{Opened: false},
			wantSuccess: false,
			wantPassed:  []bool{true, false, false, false, false, false},
		},
		{
			name:        "opened archive without files",
			fileSize:    10,
			listing:     Listing{Opened: true},
			wantSuccess: false,
			wantPassed:  []bool{true, false, true, false, false, false},
		},
		{
			name:     "no sources",
			fileSize: 10,
			listing: Listing{
				Opened:        true,
				Entries:       []Entry{{Name: "README.md", Size: 10}},
				ReadmeName:    "README.md",
				ReadmeContent: "1234567890",
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, true, false, true, true},
		},
		{
			name:     "no readme",
			fileSize: 10,
			listing: Listing{
				Opened:  true,
				Entries: []Entry{{Name: "main.go", Size: 10}},
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, true, true, false, false},
		},
		{
			name:     "empty readme",
			fileSize: 10,
			listing: Listing{
				Opened:        true,
				Entries:       []Entry{{Name: "main.go", Size: 10}, {Name: "README.md", Size: 2}},
				ReadmeName:    "README.md",
				ReadmeContent: "  \n\t ",
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, true, true, true, false},
		},
		{
			name:     "readme with 9 non-whitespace chars",
			fileSize: 10,
			listing: Listing{
				Opened:        true,
				Entries:       []Entry{{Name: "main.go", Size: 10}, {Name: "README.md", Size: 20}},
				ReadmeName:    "README.md",
				ReadmeContent: "12345 6789",
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, true, true, true, false},
		},
		{
			name:     "unsafe path with parent dir",
			fileSize: 10,
			listing: Listing{
				Opened:        true,
				Entries:       []Entry{{Name: "../main.go", Size: 10}, {Name: "README.md", Size: 10}},
				ReadmeName:    "README.md",
				ReadmeContent: "1234567890",
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, false, true, true, true},
		},
		{
			name:     "unsafe absolute path",
			fileSize: 10,
			listing: Listing{
				Opened:        true,
				Entries:       []Entry{{Name: "/etc/passwd.go", Size: 10}, {Name: "README.md", Size: 10}},
				ReadmeName:    "README.md",
				ReadmeContent: "1234567890",
			},
			wantSuccess: false,
			wantPassed:  []bool{true, true, false, true, true, true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checks, success := Evaluate(test.fileSize, test.listing)
			if success != test.wantSuccess {
				t.Fatalf("success = %v, want %v", success, test.wantSuccess)
			}
			if len(checks) != 6 {
				t.Fatalf("len(checks) = %d, want 6", len(checks))
			}
			wantNames := []string{
				CheckNonEmptyFile,
				CheckValidZip,
				CheckSafeArchive,
				CheckHasSources,
				CheckHasReadme,
				CheckReadmeNotEmpty,
			}
			for i, check := range checks {
				if check.Name != wantNames[i] {
					t.Errorf("checks[%d].Name = %q, want %q", i, check.Name, wantNames[i])
				}
				if check.Passed != test.wantPassed[i] {
					t.Errorf("checks[%d] (%s).Passed = %v, want %v; details = %q", i, check.Name, check.Passed, test.wantPassed[i], check.Details)
				}
				if check.Details == "" {
					t.Errorf("checks[%d] (%s).Details is empty", i, check.Name)
				}
			}
		})
	}
}

func TestSkippedDetails(t *testing.T) {
	checks, _ := Evaluate(0, Listing{Opened: false})
	const want = "пропущено: архив не открыт"
	for _, check := range checks[2:] {
		if check.Details != want {
			t.Errorf("%s details = %q, want %q", check.Name, check.Details, want)
		}
	}
}

func TestSafeArchiveLimits(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
		want    bool
	}{
		{
			name:    "exactly max entries",
			entries: makeEntries(MaxArchiveEntries, 1),
			want:    true,
		},
		{
			name:    "too many entries",
			entries: makeEntries(MaxArchiveEntries+1, 1),
			want:    false,
		},
		{
			name:    "exactly max total size",
			entries: []Entry{{Name: "main.go", Size: MaxArchiveUncompressedBytes}},
			want:    true,
		},
		{
			name:    "total size exceeded",
			entries: []Entry{{Name: "main.go", Size: MaxArchiveUncompressedBytes}, {Name: "extra.go", Size: 1}},
			want:    false,
		},
		{
			name:    "negative size",
			entries: []Entry{{Name: "main.go", Size: -1}},
			want:    false,
		},
		{
			name:    "backslash parent dir",
			entries: []Entry{{Name: `dir\..\main.go`, Size: 1}},
			want:    false,
		},
		{
			name:    "windows drive path",
			entries: []Entry{{Name: `C:\main.go`, Size: 1}},
			want:    false,
		},
		{
			name:    "double dot in file name is allowed",
			entries: []Entry{{Name: "a..b/main.go", Size: 1}},
			want:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			listing := Listing{Opened: true, Entries: test.entries}
			check := checkSafeArchive(listing)
			if check.Passed != test.want {
				t.Fatalf("checkSafeArchive().Passed = %v, want %v; details = %q", check.Passed, test.want, check.Details)
			}
		})
	}
}

func TestHasSourcesExtensions(t *testing.T) {
	for _, ext := range SourceExtensions {
		t.Run(ext, func(t *testing.T) {
			listing := Listing{Opened: true, Entries: []Entry{{Name: "dir/file" + ext, Size: 1}}}
			if check := checkHasSources(listing); !check.Passed {
				t.Fatalf("checkHasSources() failed for %q: %s", ext, check.Details)
			}
		})
	}

	t.Run("case insensitive extension", func(t *testing.T) {
		listing := Listing{Opened: true, Entries: []Entry{{Name: "Main.GO", Size: 1}}}
		if check := checkHasSources(listing); !check.Passed {
			t.Fatalf("checkHasSources() failed: %s", check.Details)
		}
	})

	t.Run("unknown extension", func(t *testing.T) {
		listing := Listing{Opened: true, Entries: []Entry{{Name: "main.txt", Size: 1}}}
		if check := checkHasSources(listing); check.Passed {
			t.Fatalf("checkHasSources() passed for unknown extension")
		}
	})
}

func TestReadmeNotEmptyCountsNonWhitespace(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{name: "exactly ten", content: "0123456789", want: true},
		{name: "whitespace ignored", content: " 1 2 3 4 5 6 7 8 9 0 ", want: true},
		{name: "unicode letters", content: "Привет, мир!", want: true},
		{name: "too short", content: "123456789", want: false},
		{name: "only whitespace", content: " \n\t\r ", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			listing := Listing{Opened: true, ReadmeName: "README.md", ReadmeContent: test.content}
			check := checkReadmeNotEmpty(listing)
			if check.Passed != test.want {
				t.Fatalf("checkReadmeNotEmpty().Passed = %v, want %v; details = %q", check.Passed, test.want, check.Details)
			}
		})
	}
}

func TestIsReadmePath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "root readme", path: "README.md", want: true},
		{name: "root readme without extension", path: "README", want: true},
		{name: "lowercase", path: "readme.txt", want: true},
		{name: "mixed case", path: "ReadMe.rst", want: true},
		{name: "first level dir", path: "project/README.md", want: true},
		{name: "backslash separator", path: `project\README.md`, want: true},
		{name: "too deep", path: "project/docs/README.md", want: false},
		{name: "wrong name", path: "README.pdf", want: false},
		{name: "macos resource fork", path: "__MACOSX/README.md", want: false},
		{name: "parent dir", path: "../README.md", want: false},
		{name: "absolute", path: "/README.md", want: false},
		{name: "empty", path: "", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsReadmePath(test.path); got != test.want {
				t.Fatalf("IsReadmePath(%q) = %v, want %v", test.path, got, test.want)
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
		{name: "path traversal", id: "../7b9e2a54-3c1d-4f6a-9d0e-5a8c1b2f4e63", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidSubmissionID(test.id); got != test.want {
				t.Fatalf("IsValidSubmissionID(%q) = %v, want %v", test.id, got, test.want)
			}
		})
	}
}

func makeEntries(count int, size int64) []Entry {
	entries := make([]Entry, count)
	for i := range entries {
		entries[i] = Entry{Name: "file.go", Size: size}
	}
	return entries
}
