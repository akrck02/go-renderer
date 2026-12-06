package loaders

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// nodesGLB is a .glb of count nodes written as briefly as glTF allows, each the only child of the
// one before when chained, or each on its own, and gives its path.
func nodesGLB(test *testing.T, count int, chained bool) string {
	test.Helper()
	var document strings.Builder
	document.WriteString(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[`)
	for index := range count {
		if index > 0 {
			document.WriteByte(',')
		}
		if chained && index+1 < count {
			document.WriteString(`{"children":[` + strconv.Itoa(index+1) + `]}`)
			continue
		}
		document.WriteString(`{}`)
	}
	document.WriteString(`]}`)
	path := filepath.Join(test.TempDir(), "nodes.glb")
	if err := os.WriteFile(path, glbContainer([]byte(document.String()), nil), 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// A tree of nodes deeper than the loader builds is refused with its code: every walk of a scene
// recurses once a level, and 200,000 levels in 4 MB took 128 MB of stack to build. A tree as deep
// as is built still loads.
func TestNodesNestedTooDeepAreRefused(test *testing.T) {
	if _, err := LoadScene(nodesGLB(test, largestNodeDepth+1, true)); !errors.Is(err, NodesTooDeep) {
		test.Errorf("%d nested nodes: %v, not %s", largestNodeDepth+1, err, NodesTooDeep.Name())
	}
	if _, err := LoadScene(nodesGLB(test, largestNodeDepth, true)); err != nil {
		test.Errorf("%d nested nodes were refused: %v", largestNodeDepth, err)
	}
}

// Nodes count against the file's allowance: a million written {} in 3 MB are 296 MB once read and
// built on a 64-bit machine, past what 3 MB may take, and are refused before they are built. On a
// 32-bit machine a node takes about half as much, the million fit, and they load. The child that
// loads them may use 2 GB, so the test cannot take the machine's memory.
func TestAMillionEmptyNodesCountAgainstTheFilesAllowance(test *testing.T) {
	const count = 1_000_000
	path := nodesGLB(test, count, false)
	information, err := os.Stat(path)
	if err != nil {
		test.Fatal(err)
	}
	want := "loaded: <nil>"
	if count*bytesPerNode > max(smallestAllowance, information.Size()*allowancePerFileByte) {
		want = "loaded: loaders.declares-too-much: the nodes"
	}
	printed, err := loadInChild(test, path)
	if err != nil || !strings.Contains(printed, want) {
		test.Errorf("%d empty nodes: the child ended with %v and printed:\n%.300s\nwant %q", count, err, printed, want)
	}
}
