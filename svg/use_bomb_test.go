// A web page cannot start a child process, so these tests run everywhere but WebAssembly.

//go:build !js

package svg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Hunter q, round 90: an SVG that uses one long path many times.

// useBombChild names, in the environment of this test binary run again, the SVG file a child
// process reads and draws; its answer goes to its standard output.
const useBombChild = "GO_RENDERER_SVG_CHILD"

// svgChildMemoryKilobytes is the address space the child may use, so a reader that allocates
// without bound fails in the child, not on the machine; svgChildLongest is how long it may take.
const (
	svgChildMemoryKilobytes = 2_000_000
	svgChildLongest         = 20 * time.Second
)

// TestSVGChild is the child's side: it reads the file and draws it small.
func TestSVGChild(test *testing.T) {
	path := os.Getenv(useBombChild)
	if path == "" {
		test.Skip("run only as the child of TestAPathUsedManyTimesIsReadWithinBoundedMemory")
	}
	source, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	drawing, err := Read(source)
	if err == nil {
		drawing.Picture(32, 32)
	}
	fmt.Printf("read: %v\n", err)
}

// A file of 420 KB, one path of 20,000 lines used 20,000 times, is refused or drawn within a
// bounded share of memory: each use reads the path's data again and keeps its own copy of its
// 20,000 steps, 400 million in all, so the reader asks for gigabytes. The child that reads it may
// use 2 GB, so the test cannot take the machine's memory.
func TestAPathUsedManyTimesIsReadWithinBoundedMemory(test *testing.T) {
	path := test.TempDir() + "/uses.svg"
	if err := os.WriteFile(path, []byte(usedPath(20000, 20000)), 0o644); err != nil {
		test.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), svgChildLongest)
	defer cancel()
	command := exec.CommandContext(deadline, "sh", "-c", fmt.Sprintf("ulimit -v %d; exec \"$0\" -test.run '^TestSVGChild$'", svgChildMemoryKilobytes), os.Args[0])
	command.Env = append(os.Environ(), useBombChild+"="+path)
	printed, err := command.CombinedOutput()
	if deadline.Err() != nil || err != nil || !strings.Contains(string(printed), "read: ") {
		test.Errorf("the child ended with %v (deadline: %v) and printed:\n%.300s", err, deadline.Err(), printed)
	}
}
