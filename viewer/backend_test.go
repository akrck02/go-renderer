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

// wiringFiles are the only files allowed to import each backend: its wiring, which makes its
// renderer a sceneDrawer and runs its window. A backend with none may not be imported at all.
var wiringFiles = map[string][]string{
	"opengl": {"opengl.go"},
	"metal":  {"metal_darwin.go", "metal_other.go"},
}

// The session knows a backend only through sceneDrawer and its wiring file, so choosing, adding or
// removing a backend changes those files and not the session's: a backend, or a package inside
// one, is imported only by that backend's own wiring file.
func TestOnlyABackendsWiringFileImportsIt(test *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(files, name, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			path, _ := strconv.Unquote(imported.Path.Value)
			if backend, isBackend := backendOf(path); isBackend && !slices.Contains(wiringFiles[backend], name) {
				test.Errorf("%s imports %s, part of the %s backend; only %v may", name, path, backend, wiringFiles[backend])
			}
		}
	}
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
