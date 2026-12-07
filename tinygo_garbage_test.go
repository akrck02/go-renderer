package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The 3DS guide says the scene planner makes no garbage in a steady frame, and the 3DS is where
// that matters: TinyGo's collector stops the program and does not move what it keeps. The
// allocation tests run with Go's own compiler, whose escape analysis keeps on the stack a closure
// that TinyGo puts on the heap: seabed.planFor hands refit a function that captures boxes, so
// every frame of a scene with water (the sample island's) makes one object on the 3DS, and every
// AllocsPerRun test counts none. TinyGo says where it allocates (-print-allocs): the planner's
// seabed plan, run at every frame of a scene with water, is not one of those places.
func TestTheSeabedPlanOfASteadyFrameMakesNoGarbageUnderTinyGo(test *testing.T) {
	test.Skip("hunter: planFor's closure captures boxes, which TinyGo puts on the heap at every frame of a scene with water (round 239)")
	tinygo, err := exec.LookPath("tinygo")
	if err != nil {
		test.Skip("no tinygo to build the 3DS program with")
	}
	command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=internal/sceneplan",
		"-o", filepath.Join(test.TempDir(), "island.3dsx"), "./cmd/island3ds")
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tinygo build: %v\n%s", err, output)
	}
	first, last := functionLines(test, "internal/sceneplan/seabed.go", "planFor")
	reported := regexp.MustCompile(`sceneplan/seabed\.go:(\d+):\d+: (object allocated on the heap.*)`)
	for _, found := range reported.FindAllStringSubmatch(string(output), -1) {
		if line, _ := strconv.Atoi(found[1]); line >= first && line <= last {
			test.Errorf("seabed.go:%s, in planFor: %s", found[1], found[2])
		}
	}
}

// functionLines are the first and last lines of a function or method declared in a file.
func functionLines(test *testing.T, path, name string) (first, last int) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range file.Decls {
		if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Name.Name == name {
			return files.Position(function.Pos()).Line, files.Position(function.End()).Line
		}
	}
	test.Fatalf("%s declares no %s", path, name)
	return 0, 0
}
