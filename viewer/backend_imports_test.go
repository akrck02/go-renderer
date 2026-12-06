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

// backendFiles are the only files allowed to import each backend: its wiring, which makes its
// renderer a sceneDrawer and runs its window.
var backendFiles = map[string][]string{
	"github.com/akrck02/go-renderer/opengl": {"opengl.go"},
	"github.com/akrck02/go-renderer/metal":  {"metal_darwin.go", "metal_other.go"},
}

// The session knows a backend only through sceneDrawer and its wiring file, so choosing,
// adding or removing a backend changes those files and not the session's.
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
			allowed, isBackend := backendFiles[path]
			if isBackend && !slices.Contains(allowed, name) {
				test.Errorf("%s imports %s; only %v may", name, path, allowed)
			}
		}
	}
}
