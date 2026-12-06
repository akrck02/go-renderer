package overlay

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// module is this module's import path.
const module = "github.com/akrck02/go-renderer"

// importsOfEveryPackage gives each package of the module with the packages it imports directly.
func importsOfEveryPackage(test *testing.T) map[string][]string {
	test.Helper()
	if runtime.GOOS == "js" {
		test.Skip("the browser starts no processes, so go list cannot run")
	}
	command := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", module+"/...")
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list: %v", err)
	}
	imports := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		imports[fields[0]] = fields[1:]
	}
	return imports
}

// The overlay (text, icons, pictures and 2D lights as quads) knows no OpenGL: gles, Metal and the
// 3DS draw it too. A backend reaching into another backend's folder for it says the overlay is
// OpenGL's, and ties every backend to the desktop one's path: only the OpenGL backend itself and
// the programs that pick a backend (the viewer, the root package and the commands) import
// packages under opengl/.
func TestNoOtherBackendImportsAPackageUnderOpenGL(test *testing.T) {
	test.Skip("hunter: the overlay knows no OpenGL, but it lives at opengl/overlay, so gles, metal and nintendo3ds import a package from the desktop backend's folder: a generic part named for one platform (severity 2, pre-existing)")
	openGL := module + "/opengl"
	pickers := []string{module, module + "/viewer", module + "/cmd/"}
	for path, imported := range importsOfEveryPackage(test) {
		if path == openGL || strings.HasPrefix(path, openGL+"/") || isPicker(path, pickers) {
			continue
		}
		for _, dependency := range imported {
			if dependency == openGL || strings.HasPrefix(dependency, openGL+"/") {
				test.Errorf("%s imports %s", strings.TrimPrefix(path, module+"/"), strings.TrimPrefix(dependency, module+"/"))
			}
		}
	}
}

// isPicker tells whether a package is one that picks a backend: one of pickers, or under one
// ending in a slash.
func isPicker(path string, pickers []string) bool {
	for _, picker := range pickers {
		if path == picker || strings.HasSuffix(picker, "/") && strings.HasPrefix(path, picker) {
			return true
		}
	}
	return false
}
