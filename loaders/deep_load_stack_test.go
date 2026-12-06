package loaders

import (
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// deepLoadChild names the variable that makes TestDeepLoadChild load the file it names.
const deepLoadChild = "GO_RENDERER_DEEP_LOAD_CHILD"

// TestDeepLoadChild loads the file deepLoadChild names, puts walkable ground under its deepest
// node and asks for the ground's height, on a goroutine whose stack may not pass the 3DS's, and
// prints how deep the ground was found.
func TestDeepLoadChild(test *testing.T) {
	path := os.Getenv(deepLoadChild)
	if path == "" {
		test.Skip("run only as the child of TestASceneAsDeepAsTheLoaderAllowsLoadsAndFindsItsGroundInA3DSStack")
	}
	debug.SetMaxStack(threeDSStackBytes)
	done := make(chan string)
	go func() {
		loaded, err := LoadScene(path)
		if err != nil {
			done <- err.Error()
			return
		}
		depth, deepest := 1, loaded.Nodes[0]
		for len(deepest.Children) > 0 {
			depth, deepest = depth+1, deepest.Children[0]
		}
		deepest.Mesh = &scene.Mesh{Ground: true, Positions: []float32{0, 2, 0, 0, 2, 1, 1, 2, 0}}
		height, found := loaded.GroundHeight(0.25, 0.25)
		done <- fmt.Sprintf("ground %d levels down at %v, %v", depth, height, found)
	}()
	fmt.Println(<-done)
}

// A file as deep as the loader takes is loaded, and its ground found, within a 3DS goroutine's
// stack, as Walk is: the loader and the ground's check went down the tree by recursion too.
func TestASceneAsDeepAsTheLoaderAllowsLoadsAndFindsItsGroundInA3DSStack(test *testing.T) {
	command := exec.Command(os.Args[0], "-test.run", "^TestDeepLoadChild$")
	command.Env = append(os.Environ(), deepLoadChild+"="+nodesGLB(test, largestNodeDepth, true))
	printed, err := command.CombinedOutput()
	if want := fmt.Sprintf("ground %d levels down at 2, true", largestNodeDepth); err != nil || !strings.Contains(string(printed), want) {
		test.Errorf("a file %d levels deep, loaded in %d KiB of stack, ended with %v:\n%.300s", largestNodeDepth, threeDSStackBytes>>10, err, printed)
	}
}
