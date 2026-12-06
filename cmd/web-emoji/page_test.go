//go:build !js

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Hunter q, round 103: what the emoji page shows when its program cannot start (ddb1bfb), through
// the island page's harness (../web-island/testdata/page.js), which runs the page's own script
// under Node with a canvas without WebGL2.

// A browser without WebGL2 shows the emoji page's visitor why it could not start, as the island's.
func TestTheEmojiPageSaysWhyItCouldNotStart(test *testing.T) {
	if testing.Short() {
		test.Skip("builds the page's program for the browser")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		test.Skip("needs Node, as the browser package's tests do")
	}
	folder := test.TempDir()
	build := exec.Command("go", "build", "-tags", "smallfonts", "-o", filepath.Join(folder, "emoji.wasm"), ".")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := build.CombinedOutput(); err != nil {
		test.Fatalf("building the page's program: %v\n%s", err, output)
	}
	support, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		test.Skip("no wasm_exec.js in this Go: ", err)
	}
	if err := os.WriteFile(filepath.Join(folder, "wasm_exec.js"), support, 0o644); err != nil {
		test.Fatal(err)
	}
	output, err := exec.Command(node, filepath.Join("..", "web-island", "testdata", "page.js"), ".", folder).CombinedOutput()
	if err != nil {
		test.Fatalf("running the page: %v\n%s", err, output)
	}
	shown := ""
	for _, line := range strings.Split(string(output), "\n") {
		if text, found := strings.CutPrefix(line, "PAGE "); found {
			shown = text
		}
	}
	if !strings.Contains(shown, "Could not start") || !strings.Contains(shown, "WebGL2") {
		test.Errorf("the page shows %s, want why it could not start\n%s", shown, output)
	}
}
