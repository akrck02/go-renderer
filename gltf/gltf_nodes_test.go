package gltf

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// brokenTrees break the triangle document's tree of nodes, each in one way a file from a stranger
// may: a node that is not there, or a loop no walk of the tree would leave.
var brokenTrees = map[string]func(document map[string]any){
	"a scene naming a missing root": func(document map[string]any) {
		document["scenes"] = []any{map[string]any{"nodes": []int{5}}}
	},
	"a node naming a missing child": func(document map[string]any) {
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{4}
	},
	"two nodes that are each other's child": func(document map[string]any) {
		document["nodes"] = append(document["nodes"].([]any), map[string]any{"name": "back", "children": []int{0}})
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{1}
	},
	"a loop of nodes in a file without scenes": func(document map[string]any) {
		delete(document, "scenes")
		delete(document, "scene")
		document["nodes"] = append(document["nodes"].([]any), map[string]any{"name": "back", "children": []int{0}})
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{1}
	},
}

func TestABrokenTreeOfNodesIsInvalidGLTF(test *testing.T) {
	for name, breakDocument := range brokenTrees {
		test.Run(name, func(test *testing.T) { expectInvalidGLTF(test, breakDocument) })
	}
}

// insideTheLoop names the environment variable that makes the test below read the looping scene
// in a process of its own: a stack overflow cannot be recovered, and would stop the whole suite.
const insideTheLoop = "GO_RENDERER_HUNTER_NODE_LOOP"

func TestANodeThatIsItsOwnChildIsInvalidGLTF(test *testing.T) {
	if os.Getenv(insideTheLoop) == "1" {
		readNodeLoop(test)
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestANodeThatIsItsOwnChildIsInvalidGLTF$")
	command.Env = append(os.Environ(), insideTheLoop+"=1")
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("reading the scene stopped the process: %v\n%.400s", err, output)
	}
}

func readNodeLoop(test *testing.T) {
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "loop", "children": []int{0}}},
	}
	content, err := os.ReadFile(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

func TestADeepChainOfNodesIsRead(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	const depth = 50
	nodes := make([]any, depth)
	for index := range nodes {
		node := map[string]any{"name": "link", "mesh": 0}
		if index+1 < depth {
			node["children"] = []int{index + 1}
		}
		nodes[index] = node
	}
	document["nodes"] = nodes
	if err := readBrokenScene(test, document, positions); err != nil {
		test.Fatal(err)
	}
}

// countNodes counts a scene's nodes, children included.
func countNodes(nodes []*scene.Node) int {
	total := len(nodes)
	for _, node := range nodes {
		total += countNodes(node.Children)
	}
	return total
}

// TestNodesSharingAChildAreInvalidGLTF reads a chain of nodes where each lists the next one twice.
// glTF wants nodes to form trees (no node has two parents); built as a tree, the chain doubles at
// every node: 2^n nodes for a file of n. Twelve keep the test fast; thirty would never finish.
func TestNodesSharingAChildAreInvalidGLTF(test *testing.T) {
	const chainLength = 12
	nodes := make([]any, chainLength)
	for number := range nodes {
		node := map[string]any{"name": "link"}
		if number+1 < chainLength {
			node["children"] = []int{number + 1, number + 1}
		}
		nodes[number] = node
	}
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  nodes,
	}
	content, err := os.ReadFile(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if errors.Is(err, InvalidGLTF) {
		return
	}
	if err != nil {
		test.Fatal(err)
	}
	test.Fatalf("a file of %d nodes built %d nodes, not %s", chainLength, countNodes(loaded.Nodes), InvalidGLTF.Name())
}

func TestAFileWithoutScenesHasItsParentlessNodesAsRoots(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	delete(document, "scene")
	delete(document, "scenes")
	document["nodes"] = []any{
		map[string]any{"name": "child", "mesh": 0},
		map[string]any{"name": "parent", "children": []int{0}},
	}
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Nodes) != 1 || loaded.Nodes[0].Name != "parent" || countNodes(loaded.Nodes) != 2 {
		test.Fatalf("%d roots, %d nodes in all; want the parent alone at the root, holding its child", len(loaded.Nodes), countNodes(loaded.Nodes))
	}
}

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

// builtWithRaceDetector is whether the test binary was built with -race, which its build
// information records.
func builtWithRaceDetector() bool {
	information, found := debug.ReadBuildInfo()
	return found && slices.ContainsFunc(information.Settings, func(setting debug.BuildSetting) bool {
		return setting.Key == "-race" && setting.Value == "true"
	})
}

// Nodes count against the file's allowance: a million written {} in 3 MB are 296 MB once read and
// built on a 64-bit machine, past what 3 MB may take, and are refused before they are built. On a
// 32-bit machine a node takes about half as much, the million fit, and they load. The child that
// loads them may use 2 GB, so the test cannot take the machine's memory.
func TestAMillionEmptyNodesCountAgainstTheFilesAllowance(test *testing.T) {
	if builtWithRaceDetector() {
		test.Skip("the race detector's shadow memory does not fit under the child's cap of address space (ulimit -v)")
	}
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

// instancedTreesFile is a forest of instanced trees whose mesh has a primitive for each material
// (a trunk and a crown), as Blender writes a mesh of two materials with EXT_mesh_gpu_instancing.
func instancedTreesFile(test *testing.T, primitives int) string {
	test.Helper()
	const trees = 100
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 1, 0)
	var placements []float32
	for tree := range trees {
		placements = append(placements, float32(tree%10)*3, 0, -10-float32(tree/10)*3)
	}
	translations := littleEndianFloats(placements...)
	binaryData := slices.Concat(positions, translations)
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0}}
	meshPrimitives := []any{}
	for range primitives {
		meshPrimitives = append(meshPrimitives, primitive)
	}
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{map[string]any{"name": "forest", "mesh": 0,
			"extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{"attributes": map[string]int{"TRANSLATION": 1}}}}},
		"meshes": []any{map[string]any{"primitives": meshPrimitives}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": trees, "type": "VEC3"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(translations)},
		},
		"buffers": []any{map[string]any{"byteLength": len(binaryData)}},
	}
	return writeGLB(test, document, binaryData)
}

// A still forest is planned without work once its instances are sorted into cells: a frame that
// changes nothing allocates nothing. The node a glTF mesh of two primitives makes (one child for
// the second) must be so too, not sorted again at every frame for each primitive.
func TestAStillForestOfTwoPrimitivesIsPlannedWithoutAllocating(test *testing.T) {
	world, err := LoadScene(instancedTreesFile(test, 2))
	if err != nil {
		test.Fatal(err)
	}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}
	planner := sceneplan.NewPlanner(sceneplan.MergingStore{})
	frame := func() {
		plan := planner.Plan(world, lens, 800, 600, sceneplan.ShadowSettings{})
		for _, command := range plan.Commands {
			if command.Node.Instances == nil {
				continue
			}
			for _, batch := range planner.InstanceBatches(command, plan.View, sceneplan.MainPass) {
				if batch.Count > 0 {
					batch.Handle.(*sceneplan.MergedBatch).MergedFor(batch.Mesh, batch.Count)
				}
			}
		}
	}
	frame()
	frame()
	if allocations := testing.AllocsPerRun(5, frame); allocations != 0 {
		test.Errorf("a still forest of two primitives allocates %v times a frame, sorted again each time", allocations)
	}
}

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

// primitivesBombSide is how many primitives the mesh has, and how many nodes show it: every node
// gets a child node for each primitive but its first, so the file of about 250 KB asks for 36
// million nodes, gigabytes.
const primitivesBombSide = 6_000

// primitivesBomb writes a .glb whose one mesh has primitivesBombSide primitives, all of one small
// triangle, shown by primitivesBombSide nodes.
func primitivesBomb(test *testing.T) string {
	test.Helper()
	data := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	primitives := make([]any, primitivesBombSide)
	for index := range primitives {
		primitives[index] = map[string]any{"attributes": map[string]int{"POSITION": 0}}
	}
	nodes, roots := make([]any, primitivesBombSide), make([]int, primitivesBombSide)
	for index := range nodes {
		nodes[index], roots[index] = map[string]any{"mesh": 0}, index
	}
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": roots}},
		"nodes":       nodes,
		"meshes":      []any{map[string]any{"primitives": primitives}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(data)}},
		"buffers":     []any{map[string]any{"byteLength": len(data)}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "primitives.glb")
	if err := os.WriteFile(path, glbContainer(jsonData, data), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// Hunter q, round 275: buildNode gives a node showing a mesh of several primitives a child node
// for each primitive but its first (attachPrimitives), so nodes times primitives is the file's to
// inflate, as primitives times detail levels is: a file of 250 KB, 6,000 nodes of one mesh of
// 6,000 primitives, asks for 36 million nodes. They must count against the file's allowance, so
// the file is refused with loaders.declares-too-much, as the docs promise, before the loader
// dies with "fatal error: out of memory", which no program recovers from. The child that loads
// it may use 2 GB, so the test cannot take the machine's memory.
func TestManyNodesOfAMeshOfManyPrimitivesAreRefused(test *testing.T) {
	if builtWithRaceDetector() {
		test.Skip("the race detector's shadow memory does not fit under the child's cap of address space (ulimit -v)")
	}
	printed, err := loadInChild(test, primitivesBomb(test))
	if err != nil || !strings.Contains(printed, "loaded: loaders.declares-too-much") {
		test.Errorf("the child ended with %v and printed:\n%.600s", err, printed)
	}
}

// A node's children are the child nodes made for its mesh's other primitives, if it shows a mesh,
// and the children the file gives it. Its list of them is made once at its full length, which the
// allowance counts: grown by appending instead, it could double past what was counted.
func TestANodesChildrenAreHeldInAListOfExactlyTheirNumber(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	document := triangleDocument(positions)
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0}}
	document["meshes"] = []any{map[string]any{"primitives": []any{primitive, primitive, primitive}}}
	document["nodes"] = []any{
		map[string]any{"name": "parent", "mesh": 0, "children": []int{1}},
		map[string]any{"name": "group", "children": []int{2, 3, 4}},
		map[string]any{"name": "first"}, map[string]any{"name": "second"}, map[string]any{"name": "third"},
	}
	loaded, err := LoadScene(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	parent := loaded.Nodes[0]
	group := parent.Children[2]
	for _, node := range []*scene.Node{parent, group} {
		if len(node.Children) != 3 || cap(node.Children) != 3 {
			test.Errorf("%s holds %d children in room for %d; want 3 in room for 3", node.Name, len(node.Children), cap(node.Children))
		}
	}
}

// Counting the child nodes of a mesh's other primitives runs on every node that shows the mesh,
// so while they fit it allocates nothing: the error's message is written only for a refusal.
func TestCountingThePrimitivesChildNodesAllocatesNothingWhileTheyFit(test *testing.T) {
	file := &gltfFile{}
	const largeNodeNumber = 1_000_000
	allocations := testing.AllocsPerRun(100, func() {
		if err := file.reservePrimitiveNodes(largeNodeNumber, 3); err != nil {
			test.Fatal(err)
		}
	})
	if allocations != 0 {
		test.Errorf("counting the child nodes allocated %v times; want none", allocations)
	}
}

// glTF 2.0 places a node by its matrix, column by column, or else by T × R × S: scaled first,
// turned, then moved. The same placement written both ways puts the triangle in the same place.
func TestANodesTranslationRotationAndScaleApplyAsItsMatrixDoes(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	read := func(node map[string]any) graphics.Matrix {
		document := triangleDocument(positions)
		document["nodes"] = []any{node}
		content, err := os.ReadFile(writeGLB(test, document, positions))
		if err != nil {
			test.Fatal(err)
		}
		world, err := ReadScene(bytes.NewReader(content))
		if err != nil {
			test.Fatal(err)
		}
		return world.Nodes[0].Transform
	}
	// twice as wide, a quarter turn about y (x towards -z), then moved by (1, 2, 3)
	byParts := read(map[string]any{"mesh": 0, "translation": []float32{1, 2, 3},
		"rotation": []float32{0, 0.70710678, 0, 0.70710678}, "scale": []float32{2, 1, 1}})
	byMatrix := read(map[string]any{"mesh": 0, "matrix": []float32{0, 0, -2, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1, 2, 3, 1}})
	want := graphics.Vector{1, 2, 1, 1} // (1, 0, 0): (2, 0, 0), then (0, 0, -2), then moved
	for name, transform := range map[string]graphics.Matrix{"translation, rotation and scale": byParts, "matrix": byMatrix} {
		got := transform.Apply(graphics.Vector{1, 0, 0, 1})
		for axis := range 3 {
			if math.Abs(float64(got[axis]-want[axis])) > 1e-5 {
				test.Errorf("by its %s, the node puts (1, 0, 0) at %v, want %v", name, got, want)
				break
			}
		}
	}
}

// glTF's schema gives a node's matrix 16 numbers, its translation and scale 3 and its rotation
// 4. A file with fewer is broken, as one naming a missing part is: the loader refuses it as
// invalid-gltf rather than read the numbers it lacks as the identity's, and draw it where its
// maker never put it. So is a matrix whose bottom row is not 0 0 0 1, a projection that no
// translation, rotation and scale make.
func TestANodeTransformOfTheWrongLengthIsInvalidGLTF(test *testing.T) {
	for name, transform := range map[string]map[string]any{
		"a matrix of four numbers": {"matrix": []float32{2, 0, 0, 0}},
		"a translation of two":     {"translation": []float32{5, 5}},
		"a rotation of three":      {"rotation": []float32{0, 1, 0}},
		"a scale of two":           {"scale": []float32{2, 2}},
		"a scale of four":          {"scale": []float32{2, 2, 2, 2}},
		"an empty translation":     {"translation": []float32{}},
		"a projective matrix":      {"matrix": []float32{1, 0, 0, 0.5, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}},
		"a perspective matrix":     {"matrix": []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, -1, 0, 0, 0, 1}},
		"a matrix scaled by its w": {"matrix": []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 2}},
	} {
		test.Run(name, func(test *testing.T) {
			expectInvalidGLTF(test, func(document map[string]any) {
				node := document["nodes"].([]any)[0].(map[string]any)
				for key, value := range transform {
					node[key] = value
				}
			})
		})
	}
}
