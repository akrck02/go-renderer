package opengl

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// initialisedGL is the OpenGL binding the window loads with gl.Init. go-gl's other bindings
// (all-core, other versions) share the package name gl, so a tool that adds imports may pick one,
// and its functions, never loaded, crash at the first call only when a frame is drawn.
const initialisedGL = "github.com/go-gl/gl/v4.1-core/gl"

// Every file of the package calls OpenGL through the binding gl.Init loads.
func TestEveryFileCallsTheOpenGLBindingThatIsLoaded(test *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			name, _ := strconv.Unquote(imported.Path.Value)
			if strings.HasPrefix(name, "github.com/go-gl/gl/") && name != initialisedGL {
				test.Errorf("%s imports %s, which is never loaded; use %s", path, name, initialisedGL)
			}
		}
	}
}
