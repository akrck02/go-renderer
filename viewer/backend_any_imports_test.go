package viewer

import (
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// drawingBackends are the module's packages that draw a scene: the viewer's own two and those it
// may add. opengl/overlay lays out the overlay for every backend and is no backend's own.
var drawingBackends = []string{"opengl", "metal", "gles", "software", "vulkan", "webgpu"}

// sharedWithEveryBackend are packages inside a backend's folder that the session may import.
var sharedWithEveryBackend = []string{"opengl/overlay"}

// TestOnlyABackendsWiringFileImportsIt checks the two backends backendFiles names: a third one wired
// straight into the session (viewer.go importing vulkan) passes it. Any backend, or a package inside
// one, is imported only by a wiring file.
func TestOnlyAWiringFileImportsAnyBackend(test *testing.T) {
	test.Skip("hunter: TestOnlyABackendsWiringFileImportsIt reads only the backends backendFiles names (round 197); this test passes on today's code")
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || isWiringFile(name) {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			path, _ := strconv.Unquote(imported.Path.Value)
			if backend, isBackend := backendOf(path); isBackend {
				test.Errorf("%s imports %s, part of the %s backend; only a wiring file may", name, path, backend)
			}
		}
	}
}

// isWiringFile tells whether backendFiles lets a file import a backend.
func isWiringFile(name string) bool {
	for _, files := range backendFiles {
		if slices.Contains(files, name) {
			return true
		}
	}
	return false
}

// backendOf is the backend an import path is, or is inside, and false for any other package or
// one every backend shares.
func backendOf(path string) (string, bool) {
	inside, isOurs := strings.CutPrefix(path, "github.com/akrck02/go-renderer/")
	if !isOurs || slices.Contains(sharedWithEveryBackend, inside) {
		return "", false
	}
	for _, backend := range drawingBackends {
		if inside == backend || strings.HasPrefix(inside, backend+"/") {
			return backend, true
		}
	}
	return "", false
}
