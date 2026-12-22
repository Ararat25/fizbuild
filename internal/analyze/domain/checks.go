package domain

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
)

// Evaluate выполняет все шесть проверок в фиксированном порядке.
func Evaluate(fileSize int64, listing Listing) ([]CheckResult, bool) {
	checks := []CheckResult{
		checkNonEmptyFile(fileSize),
		checkValidZip(listing),
		checkSafeArchive(listing),
		checkHasSources(listing),
		checkHasReadme(listing),
		checkReadmeNotEmpty(listing),
	}

	success := true
	for _, check := range checks {
		if !check.Passed {
			success = false
			break
		}
	}

	return checks, success
}

func skipped(name string) CheckResult {
	return CheckResult{Name: name, Passed: false, Details: "пропущено: архив не открыт"}
}

func checkNonEmptyFile(size int64) CheckResult {
	if size > 0 {
		return CheckResult{Name: CheckNonEmptyFile, Passed: true, Details: fmt.Sprintf("размер файла: %d байт", size)}
	}
	return CheckResult{Name: CheckNonEmptyFile, Passed: false, Details: "файл пустой"}
}

func checkValidZip(listing Listing) CheckResult {
	if !listing.Opened {
		return CheckResult{Name: CheckValidZip, Passed: false, Details: "архив не открывается"}
	}
	if len(listing.Entries) == 0 {
		return CheckResult{Name: CheckValidZip, Passed: false, Details: "в архиве нет файлов"}
	}

	return CheckResult{Name: CheckValidZip, Passed: true, Details: fmt.Sprintf("архив открыт, файлов: %d", len(listing.Entries))}
}

func checkSafeArchive(listing Listing) CheckResult {
	if !listing.Opened {
		return skipped(CheckSafeArchive)
	}

	for _, entry := range listing.Entries {
		if isUnsafePath(entry.Name) {
			return CheckResult{Name: CheckSafeArchive, Passed: false, Details: fmt.Sprintf("небезопасный путь: %s", entry.Name)}
		}
	}

	if len(listing.Entries) > MaxArchiveEntries {
		return CheckResult{
			Name:    CheckSafeArchive,
			Passed:  false,
			Details: fmt.Sprintf("записей: %d, максимум %d", len(listing.Entries), MaxArchiveEntries),
		}
	}

	var total int64
	for _, entry := range listing.Entries {
		if entry.Size < 0 || entry.Size > MaxArchiveUncompressedBytes || total > MaxArchiveUncompressedBytes-entry.Size {
			return CheckResult{
				Name:    CheckSafeArchive,
				Passed:  false,
				Details: fmt.Sprintf("суммарный распакованный размер больше %d байт", MaxArchiveUncompressedBytes),
			}
		}
		total += entry.Size
	}

	return CheckResult{
		Name:    CheckSafeArchive,
		Passed:  true,
		Details: fmt.Sprintf("небезопасных путей нет, записей: %d", len(listing.Entries)),
	}
}

func isUnsafePath(name string) bool {
	normalized := normalizePath(name)
	if strings.HasPrefix(normalized, "/") || hasDrivePrefix(normalized) {
		return true
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func checkHasSources(listing Listing) CheckResult {
	if !listing.Opened {
		return skipped(CheckHasSources)
	}

	count := 0
	for _, entry := range listing.Entries {
		if isSourceFile(entry.Name) {
			count++
		}
	}

	if count == 0 {
		return CheckResult{Name: CheckHasSources, Passed: false, Details: "файлов с исходным кодом не найдено"}
	}

	return CheckResult{Name: CheckHasSources, Passed: true, Details: fmt.Sprintf("файлов с исходным кодом: %d", count)}
}

func isSourceFile(name string) bool {
	ext := strings.ToLower(path.Ext(normalizePath(name)))
	return slices.Contains(SourceExtensions, ext)
}

func checkHasReadme(listing Listing) CheckResult {
	if !listing.Opened {
		return skipped(CheckHasReadme)
	}
	if listing.ReadmeName == "" {
		return CheckResult{Name: CheckHasReadme, Passed: false, Details: "README не найден"}
	}
	return CheckResult{Name: CheckHasReadme, Passed: true, Details: "найден " + listing.ReadmeName}
}

func checkReadmeNotEmpty(listing Listing) CheckResult {
	if !listing.Opened {
		return skipped(CheckReadmeNotEmpty)
	}
	if listing.ReadmeName == "" {
		return CheckResult{Name: CheckReadmeNotEmpty, Passed: false, Details: "README не найден"}
	}

	count := 0
	for _, r := range listing.ReadmeContent {
		if !unicode.IsSpace(r) {
			count++
		}
	}

	if count < MinReadmeNonWhitespace {
		return CheckResult{
			Name:    CheckReadmeNotEmpty,
			Passed:  false,
			Details: fmt.Sprintf("в README непробельных символов: %d, нужно не меньше %d", count, MinReadmeNonWhitespace),
		}
	}

	return CheckResult{Name: CheckReadmeNotEmpty, Passed: true, Details: fmt.Sprintf("в README %d непробельных символов", count)}
}
