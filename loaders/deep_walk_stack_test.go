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

// Hunter q, round 122: the 3DS's stacks. TinyGo's 3DS target runs every goroutine, main too, on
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
	test.Skip("hunter: largestNodeDepth lets a file nest 1,024 levels, and every walk of the scene (Walk, the ground's check, the planner) recurses once a level; on the 3DS, whose goroutines (main too) have 128 KiB stacks that do not grow, walkNode alone takes 152 bytes a level, 155 KiB for 1,024: a deep file overflows the stack (severity 3, pre-existing; unproven on a console)")
	command := exec.Command(os.Args[0], "-test.run", "^TestDeepWalkChild$")
	command.Env = append(os.Environ(), deepWalkChild+"=1")
	printed, err := command.CombinedOutput()
	if want := fmt.Sprintf("walked %d", largestNodeDepth); err != nil || !strings.Contains(string(printed), want) {
		test.Errorf("a scene %d levels deep, walked in %d KiB of stack, ended with %v:\n%.300s", largestNodeDepth, threeDSStackBytes>>10, err, printed)
	}
}
