package rules

import (
	"strings"
	"testing"
)

// backendPickers are the packages that pick a backend, and so may import the OpenGL one: the
// module's root program, the viewer, and the commands (a folder ending in a slash holds them all).
var backendPickers = []string{".", "viewer", "cmd/"}

// The overlay (text, icons, pictures and 2D lights as quads) knows no OpenGL: gles, Metal and the
// 3DS draw it too. A backend reaching into another backend's folder says the overlay, or whatever
// it takes, is OpenGL's, and ties every backend to the desktop one's path: only the OpenGL backend
// itself and the programs that pick a backend import packages under opengl/.
func TestNoOtherBackendImportsAPackageUnderOpenGL(test *testing.T) {
	for name, found := range modulePackages(test) {
		if isUnderOpenGL(name) || picksABackend(name) {
			continue
		}
		for imported := range found.imports {
			if isUnderOpenGL(imported) {
				test.Errorf("%s imports %s", name, imported)
			}
		}
	}
}

// isUnderOpenGL tells whether a package, by its path in the module, is the OpenGL backend or one
// of its packages.
func isUnderOpenGL(name string) bool {
	return name == "opengl" || strings.HasPrefix(name, "opengl/")
}

// picksABackend tells whether a package, by its path in the module, is one of backendPickers, or
// under one ending in a slash.
func picksABackend(name string) bool {
	for _, picker := range backendPickers {
		if name == picker || strings.HasSuffix(picker, "/") && strings.HasPrefix(name, picker) {
			return true
		}
	}
	return false
}
