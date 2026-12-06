//go:build !js

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Hunter q, round 101: what the island's page (index.html, 00922b3) shows a visitor when the
// program cannot start. The page's own script runs under Node with a tiny page around it
// (testdata/page.js), as the browser package's tests run their WebAssembly.

// pageTimeout is the longest a page's run may take, its build included.
const pageTimeout = 3 * time.Minute

// islandBuild is the island built for the browser once for all the tests, as the guide builds
// it: each build takes seconds.
var islandBuild struct {
	once    sync.Once
	program []byte
	failure string
}

// islandProgram is the island's WebAssembly, built with the smallfonts tag as the web guide says.
func islandProgram(test *testing.T) []byte {
	test.Helper()
	islandBuild.once.Do(func() {
		folder, err := os.MkdirTemp("", "island-build")
		if err != nil {
			islandBuild.failure = err.Error()
			return
		}
		defer os.RemoveAll(folder) // the program is kept in memory: the disk gets it back at once
		build := exec.Command("go", "build", "-tags", "smallfonts", "-o", filepath.Join(folder, "island.wasm"), ".")
		build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		if output, err := build.CombinedOutput(); err != nil {
			islandBuild.failure = err.Error() + "\n" + string(output)
			return
		}
		islandBuild.program, err = os.ReadFile(filepath.Join(folder, "island.wasm"))
		if err != nil {
			islandBuild.failure = err.Error()
		}
	})
	if islandBuild.failure != "" {
		test.Fatalf("building the island: %s", islandBuild.failure)
	}
	return islandBuild.program
}

// shownPage builds the island for the browser into a folder, runs the page's script against a
// canvas without WebGL2, and returns what the page shows at the end. program changes the folder
// before the page runs (to take the program away).
func shownPage(test *testing.T, program func(folder string)) string {
	test.Helper()
	return shownPageWith(test, "none", program)
}

// shownPageWith is shownPage over a canvas whose context is of a kind: "none", no WebGL2,
// "lost", a WebGL2 context the browser took away, or "throwing", one whose every call throws.
func shownPageWith(test *testing.T, contextKind string, program func(folder string)) string {
	test.Helper()
	if testing.Short() {
		test.Skip("builds the island for the browser")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		test.Skip("needs Node, as the browser package's tests do")
	}
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "island.wasm"), islandProgram(test), 0o644); err != nil {
		test.Fatal(err)
	}
	support, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		test.Skip("no wasm_exec.js in this Go: ", err)
	}
	if err := os.WriteFile(filepath.Join(folder, "wasm_exec.js"), support, 0o644); err != nil {
		test.Fatal(err)
	}
	program(folder)
	run := exec.Command(node, filepath.Join("testdata", "page.js"), ".", folder, contextKind)
	output, err := run.CombinedOutput()
	if err != nil {
		test.Fatalf("running the page: %v\n%s", err, output)
	}
	for _, line := range strings.Split(string(output), "\n") {
		if shown, found := strings.CutPrefix(line, "PAGE "); found {
			return shown
		}
	}
	test.Fatalf("the page reported nothing:\n%s", output)
	return ""
}

// A page whose program cannot be fetched or compiled says it could not start, and why.
func TestThePageSaysWhenTheProgramCannotBeLoaded(test *testing.T) {
	shown := shownPage(test, func(folder string) {
		if err := os.WriteFile(filepath.Join(folder, "island.wasm"), []byte("not a program"), 0o644); err != nil {
			test.Fatal(err)
		}
	})
	if !strings.Contains(shown, "Could not start") || strings.Contains(shown, "Loading") {
		test.Errorf("the page shows %s", shown)
	}
}

// A browser without WebGL2 (an older Safari, a machine whose GPU the browser turned off) lets
// the program load and then fail at once: the page says it could not start, and why, as it does
// when the program cannot be loaded, instead of a blank colour where the loading message was.
func TestThePageSaysWhyTheIslandCouldNotStart(test *testing.T) {
	shown := shownPage(test, func(string) {})
	if !strings.Contains(shown, "Could not start") || !strings.Contains(shown, "WebGL2") {
		test.Errorf("the page shows %s, want why it could not start", shown)
	}
}

// A program that stops by a panic, not an error (here a WebGL call that throws, as a browser's
// can when its GPU process has gone), shows the visitor why too, not a blank colour.
func TestThePageSaysWhyWhenTheProgramPanics(test *testing.T) {
	shown := shownPageWith(test, "throwing", func(string) {})
	if !strings.Contains(shown, "Could not start") || !strings.Contains(shown, "the GPU process has gone") {
		test.Errorf("the page shows %s, want why the program stopped", shown)
	}
}
