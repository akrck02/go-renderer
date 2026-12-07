package loaders

import (
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// The 3DS's stacks. TinyGo's 3DS target runs every goroutine, main too, on
// a stack of default-stack-size, 128 KiB (tinygo targets/nintendo3ds.json, scheduler "tasks"),
// that does not grow. scene.Walk recurses once a level: built with TinyGo for the 3DS, walkNode
// keeps 152 bytes a level (six registers and d0-d15; the matrices stay in registers), so the
// 1,024 levels largestNodeDepth lets a file have take 155 KiB, past the stack, before anything
// above Walk. Read from the 3DS build's disassembly, not run on a console. Go's own frames are
// larger (352 bytes on 386), so here the stack runs out sooner, past about 400 levels.

// threeDSStackBytes is the 3DS target's default-stack-size.
const threeDSStackBytes = 128 << 10

// deepWalkChild names the variable that makes TestDeepWalkChild walk a scene that many levels deep.
const deepWalkChild = "GO_RENDERER_DEEP_WALK_CHILD"

// TestDeepWalkChild walks a chain of nodes as deep as the loader allows, on a goroutine whose
// stack may not pass the 3DS's, and prints how many it walked.
func TestDeepWalkChild(test *testing.T) {
	if os.Getenv(deepWalkChild) == "" {
		test.Skip("run only as the child of TestASceneAsDeepAsTheLoaderAllowsWalksInA3DSStack")
	}
	debug.SetMaxStack(threeDSStackBytes)
	root := &scene.Node{Transform: graphics.Identity()}
	node := root
	for range largestNodeDepth - 1 {
		child := &scene.Node{Transform: graphics.Identity()}
		node.Children = []*scene.Node{child}
		node = child
	}
	world := scene.New()
	world.Nodes = []*scene.Node{root}
	walked := make(chan int)
	go func() {
		count := 0
		world.Walk(func(*scene.Node, graphics.Matrix) { count++ })
		walked <- count
	}()
	fmt.Printf("walked %d\n", <-walked)
}

// A scene as deep as the loader takes is walked within a 3DS goroutine's stack: past it, the
// console's stack runs into the heap below it.
func TestASceneAsDeepAsTheLoaderAllowsWalksInA3DSStack(test *testing.T) {
	command := exec.Command(os.Args[0], "-test.run", "^TestDeepWalkChild$")
	command.Env = append(os.Environ(), deepWalkChild+"=1")
	printed, err := command.CombinedOutput()
	if want := fmt.Sprintf("walked %d", largestNodeDepth); err != nil || !strings.Contains(string(printed), want) {
		test.Errorf("a scene %d levels deep, walked in %d KiB of stack, ended with %v:\n%.300s", largestNodeDepth, threeDSStackBytes>>10, err, printed)
	}
}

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
