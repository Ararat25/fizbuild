package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/Ararat25/fizbuild"

type packageKind int

const (
	kindDomain packageKind = iota
	kindUsecase
	kindAdapter
	kindPlatform
)

func (k packageKind) String() string {
	switch k {
	case kindDomain:
		return "domain"
	case kindUsecase:
		return "usecase"
	case kindAdapter:
		return "adapter"
	case kindPlatform:
		return "platform"
	default:
		return "unknown"
	}
}

// TestLayerImports проверяет, что зависимости направлены внутрь,
// а сервисы не импортируют друг друга.
func TestLayerImports(t *testing.T) {
	root := moduleRoot(t)
	internalDir := filepath.Join(root, "internal")

	err := filepath.WalkDir(internalDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "internal/archtest" || rel == "internal/e2e" {
			return filepath.SkipDir
		}
		kind, ok := kindOf(rel)
		if !ok {
			return nil
		}
		return checkPackage(t, path, rel, kind)
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func kindOf(rel string) (packageKind, bool) {
	if rel == "internal/platform" || strings.HasPrefix(rel, "internal/platform/") {
		return kindPlatform, true
	}
	parts := strings.Split(rel, "/")
	if len(parts) < 3 || parts[0] != "internal" {
		return 0, false
	}
	if !isService(parts[1]) {
		return 0, false
	}
	switch parts[2] {
	case "domain":
		return kindDomain, true
	case "usecase":
		return kindUsecase, true
	case "adapter":
		return kindAdapter, true
	default:
		return 0, false
	}
}

func isService(name string) bool {
	return name == "gateway" || name == "store" || name == "analyze"
}

func serviceOf(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) >= 2 && parts[0] == "internal" {
		return parts[1]
	}
	return ""
}

func checkPackage(t *testing.T, dir, rel string, kind packageKind) error {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		filename := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, filename, nil, 0)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			checkImport(t, rel, kind, importPath)
		}
		if kind == kindDomain {
			checkDomainStructs(t, fset, file)
		}
		if kind == kindDomain || kind == kindUsecase {
			checkClockUsage(t, fset, file)
		}
	}
	return nil
}

func checkImport(t *testing.T, rel string, kind packageKind, importPath string) {
	t.Helper()
	switch {
	case importPath == modulePath:
		t.Errorf("%s: importing the module root is not allowed", rel)
	case strings.HasPrefix(importPath, modulePath+"/"):
		checkInternalImport(t, rel, kind, importPath)
	case isStdlib(importPath):
		checkStdlibImport(t, rel, kind, importPath)
	default:
		if !isAllowedThirdParty(importPath) {
			t.Errorf("%s: external dependency %q is not allowed", rel, importPath)
		}
		if kind == kindDomain || kind == kindUsecase {
			t.Errorf("%s: %s must not import third-party packages", rel, kind)
		}
	}
}

func checkInternalImport(t *testing.T, rel string, kind packageKind, importPath string) {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(importPath, modulePath+"/"), "/")
	if len(parts) < 2 || parts[0] != "internal" {
		t.Errorf("%s: internal import %q is not allowed", rel, importPath)
		return
	}
	target := parts[1]
	switch target {
	case "platform":
		if kind == kindDomain || kind == kindUsecase {
			t.Errorf("%s: %s must not import platform", rel, kind)
		}
		return
	case "gateway", "store", "analyze":
		if kind == kindPlatform {
			t.Errorf("%s: platform must not import business package %q", rel, importPath)
			return
		}
		if serviceOf(rel) != target {
			t.Errorf("%s: services must not import each other (%q)", rel, importPath)
			return
		}
		layer := ""
		if len(parts) >= 3 {
			layer = parts[2]
		}
		switch kind {
		case kindDomain:
			if layer != "domain" {
				t.Errorf("%s: domain may import only its own domain package (%q)", rel, importPath)
			}
		case kindUsecase:
			if layer != "domain" {
				t.Errorf("%s: usecase may import only its own domain package (%q)", rel, importPath)
			}
		case kindAdapter:
			switch layer {
			case "domain", "usecase":
				return
			case "adapter":
				t.Errorf("%s: adapter must not import other adapter packages (%q)", rel, importPath)
			default:
				t.Errorf("%s: adapter may import only its own domain/usecase (%q)", rel, importPath)
			}
		}
	default:
		t.Errorf("%s: internal import %q is not allowed", rel, importPath)
	}
}

func checkStdlibImport(t *testing.T, rel string, kind packageKind, importPath string) {
	t.Helper()
	switch kind {
	case kindDomain:
		if !allowedStdlib(importPath, domainStdlib) {
			t.Errorf("%s: domain must not import %q", rel, importPath)
		}
	case kindUsecase:
		if !allowedStdlib(importPath, usecaseStdlib) {
			t.Errorf("%s: usecase must not import %q", rel, importPath)
		}
	}
	checkCrossCutting(t, rel, importPath)
}

var domainStdlib = []string{
	"errors",
	"fmt",
	"strings",
	"time",
	"regexp",
	"unicode",
	"path",
	"sort",
	"slices",
}

var usecaseStdlib = []string{
	"errors",
	"fmt",
	"strings",
	"time",
	"regexp",
	"unicode",
	"path",
	"sort",
	"slices",
	"context",
	"io",
	"bytes",
	"log/slog",
}

func allowedStdlib(importPath string, allowed []string) bool {
	for _, pkg := range allowed {
		if importPath == pkg || strings.HasPrefix(importPath, pkg+"/") {
			return true
		}
	}
	return false
}

func checkCrossCutting(t *testing.T, rel, importPath string) {
	t.Helper()
	switch {
	case importPath == "database/sql":
		if !isAdapterSubpackage(rel, "sqlite") && !isPlatformSubpackage(rel, "sqlitex") {
			t.Errorf("%s: SQL is allowed only in adapter/sqlite and platform/sqlitex", rel)
		}
	case importPath == "os":
		if !isAdapterSubpackage(rel, "fs") {
			t.Errorf("%s: os is allowed only in adapter/fs", rel)
		}
	case strings.HasPrefix(importPath, "archive/"):
		if !isAdapterSubpackage(rel, "zipinspect") {
			t.Errorf("%s: archive is allowed only in adapter/zipinspect", rel)
		}
	case importPath == "net/http":
		if !isAdapterSubpackage(rel, "http") && !isAdapterSubpackage(rel, "client") && !isPlatformSubpackage(rel, "httpx") {
			t.Errorf("%s: net/http is allowed only in adapter/http, adapter/client and platform/httpx", rel)
		}
	}
}

func isAdapterSubpackage(rel, name string) bool {
	parts := strings.Split(rel, "/")
	return len(parts) >= 4 &&
		parts[0] == "internal" &&
		isService(parts[1]) &&
		parts[2] == "adapter" &&
		parts[3] == name
}

func isPlatformSubpackage(rel, name string) bool {
	return strings.HasPrefix(rel, "internal/platform/"+name)
}

func isStdlib(importPath string) bool {
	first := importPath
	if i := strings.IndexByte(first, '/'); i >= 0 {
		first = first[:i]
	}
	return !strings.Contains(first, ".")
}

func isAllowedThirdParty(importPath string) bool {
	return importPath == "github.com/google/uuid" || importPath == "modernc.org/sqlite"
}

func checkDomainStructs(t *testing.T, fset *token.FileSet, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		structType, ok := node.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range structType.Fields.List {
			if field.Tag != nil && strings.Contains(field.Tag.Value, `json:"`) {
				t.Errorf("%s: domain structs must not have json tags", fset.Position(field.Pos()))
			}
		}
		return true
	})
}

func checkClockUsage(t *testing.T, fset *token.FileSet, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		if ident.Name == "time" && selector.Sel.Name == "Now" {
			t.Errorf("%s: time.Now is allowed only via the Clock port", fset.Position(call.Pos()))
		}
		return true
	})
}
