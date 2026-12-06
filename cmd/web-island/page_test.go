//go:build !js

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Hunter q, round 101: what the island's page (index.html, 00922b3) shows a visitor when the
// program cannot start. The page's own script runs under Node with a tiny page around it
// (testdata/page.js), as the browser package's tests run their WebAssembly.

// pageTimeout is the longest a page's run may take, its build included.
const pageTimeout = 3 * time.Minute

// shownPage builds the island for the browser into a folder, runs the page's script against a
// canvas without WebGL2, and returns what the page shows at the end. program changes the folder
// before the page runs (to take the program away).
func shownPage(test *testing.T, program func(folder string)) string {
	test.Helper()
	return shownPageWith(test, "none", program)
}

// shownPageWith is shownPage over a canvas whose context is of a kind: "none", no WebGL2, or
// "lost", a WebGL2 context the browser took away.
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
	build := exec.Command("go", "build", "-tags", "smallfonts", "-o", filepath.Join(folder, "island.wasm"), ".")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := build.CombinedOutput(); err != nil {
		test.Fatalf("building the island: %v\n%s", err, output)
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

// A page opened while the browser has taken its WebGL context away (a GPU reset, too many
// contexts on the page) cannot draw: the page says it could not start, as it does for an error,
// even though making the renderer panics there rather than returning one (q102).
func TestThePageSaysWhyWhenTheProgramPanics(test *testing.T) {
	test.Skip("hunter: a program that stops by a panic (the renderer made over a lost WebGL context, q102) leaves the page blank: showOnPage writes only errors that run returns (severity 2, regression ddb1bfb)")
	shown := shownPageWith(test, "lost", func(string) {})
	if !strings.Contains(shown, "Could not start") {
		test.Errorf("the page shows %s, want why the program stopped", shown)
	}
}
