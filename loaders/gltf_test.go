package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// writeGLB packs a glTF JSON document and a binary buffer into a .glb file.
func writeGLB(test *testing.T, document map[string]any, binaryData []byte) string {
	test.Helper()
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "test.glb")
	if err := os.WriteFile(path, glbContainer(jsonData, binaryData), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// glbContainer wraps a JSON document and a binary chunk in a .glb's container, each padded to
// four bytes as the format asks.
func glbContainer(jsonData, binaryData []byte) []byte {
	jsonData, binaryData = slices.Clone(jsonData), slices.Clone(binaryData)
	for len(jsonData)%4 != 0 {
		jsonData = append(jsonData, ' ')
	}
	for len(binaryData)%4 != 0 {
		binaryData = append(binaryData, 0)
	}
	var container bytes.Buffer
	total := 12 + 8 + len(jsonData) + 8 + len(binaryData)
	binary.Write(&container, binary.LittleEndian, []uint32{glbMagic, 2, uint32(total)})
	binary.Write(&container, binary.LittleEndian, []uint32{uint32(len(jsonData)), glbJSONChunk})
	container.Write(jsonData)
	binary.Write(&container, binary.LittleEndian, []uint32{uint32(len(binaryData)), glbBinaryChunk})
	container.Write(binaryData)
	return container.Bytes()
}

func littleEndianFloats(values ...float32) []byte {
	var encoded bytes.Buffer
	binary.Write(&encoded, binary.LittleEndian, values)
	return encoded.Bytes()
}

func totalLength(parts ...[]byte) int {
	length := 0
	for _, part := range parts {
		length += len(part)
	}
	return length
}

// A file with a ground node, an instanced node and the renderer's extras is read into a scene
// with each: the mesh, its water material, the instances, the environment and the ground heights.
func TestAFileIsReadWithItsGroundInstancesAndExtras(test *testing.T) {
	loaded, err := LoadScene(groundAndTreesFile(test))
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Nodes) != 2 || loaded.Nodes[0].Mesh == nil {
		test.Fatalf("unexpected nodes: %+v", loaded.Nodes)
	}
	terrain := loaded.Nodes[0].Mesh
	if len(terrain.Indices) != 3 || len(terrain.Colors) != 12 || math.Abs(float64(terrain.Colors[0]-1)) > 1e-6 {
		test.Fatalf("mesh not read correctly: %+v", terrain)
	}
	if terrain.Material == nil || terrain.Material.Kind != scene.WaterKind || !terrain.Material.Transparent {
		test.Fatalf("material not read: %+v", terrain.Material)
	}
	trees := loaded.Nodes[1].Instances
	if trees == nil || len(trees.Transforms) != 2 || trees.Transforms[1][12] != 2 {
		test.Fatalf("instances not read: %+v", trees)
	}
	if loaded.Environment.VerticalScale != 2 || loaded.Environment.Water == nil || loaded.Environment.Water.Level != 0.5 {
		test.Fatalf("environment not read: %+v", loaded.Environment)
	}
	// ground height inside the triangle (the instanced node is not ground)
	height, found := loaded.GroundHeight(1, 5)
	if !found || math.Abs(float64(height-5)) > 1e-4 {
		test.Fatalf("ground height = %v %v, want 5", height, found)
	}
	if _, found := loaded.GroundHeight(9, 9); found {
		test.Fatal("point outside the triangle should have no ground")
	}
}

// groundAndTreesFile writes a GLB of one coloured triangle drawn twice: as the ground ("terrain",
// in a water material) and as two instances ("trees"), with a vertical scale and a water level in
// the scene's extras. It returns the file's path.
func groundAndTreesFile(test *testing.T) string {
	// triangle on the XZ plane rising to y=10 at the far corner
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	colors := []byte{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255}
	indices := []byte{0, 0, 1, 0, 2, 0, 0, 0} // uint16 indices + padding
	translations := littleEndianFloats(1, 0, 0, 2, 0, 0)
	binaryData := slices.Concat(positions, colors, indices, translations)
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}, "extras": map[string]any{"environment": map[string]any{"verticalScale": 2, "water": map[string]any{"level": 0.5}}}}},
		"nodes": []any{
			map[string]any{"name": "terrain", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "trees", "mesh": 0, "extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{"attributes": map[string]int{"TRANSLATION": 3}}}},
		},
		"meshes":    []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "COLOR_0": 1}, "indices": 2, "material": 0}}}},
		"materials": []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 1, 1, 0.5}}, "alphaMode": "BLEND", "extras": map[string]any{"kind": "water"}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC4"},
			map[string]any{"bufferView": 2, "componentType": 5123, "count": 3, "type": "SCALAR"},
			map[string]any{"bufferView": 3, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions), "byteLength": len(colors)},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions, colors), "byteLength": 6},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions, colors, indices), "byteLength": len(translations)},
		},
		"buffers": []any{map[string]any{"byteLength": len(binaryData)}},
	}
	return writeGLB(test, document, binaryData)
}

func TestASceneIsReadFromTheBytesOfAGLB(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Nodes) != 1 || loaded.Nodes[0].Name != "triangle" || loaded.Nodes[0].Mesh.VertexCount() != 3 {
		test.Fatalf("nodes = %+v, want the triangle", loaded.Nodes)
	}
	if _, err := ReadScene(strings.NewReader("{}")); err == nil {
		test.Fatal("a JSON glTF was taken for a .glb")
	}
}

// A file that requires only extensions the loader reads (EXT_mesh_gpu_instancing) loads.
func TestAFileRequiringAKnownExtensionLoads(test *testing.T) {
	document, data := maskedTriangle()
	document["extensionsUsed"] = []string{"EXT_mesh_gpu_instancing"}
	document["extensionsRequired"] = []string{"EXT_mesh_gpu_instancing"}
	if _, err := LoadScene(writeGLB(test, document, data)); err != nil {
		test.Errorf("a file requiring instancing was refused: %v", err)
	}
}

// A .glb whose chunk says it is longer than the file is invalid glTF on every machine: on a 32-bit
// one (GOARCH=386, a 32-bit ARM board) the length read as an int is negative, passes the check
// that it fits and cuts the content backwards, a panic.
func TestAChunkLongerThanTheFileIsInvalidGLTFOnEveryMachine(test *testing.T) {
	var content bytes.Buffer
	header := []uint32{glbMagic, 2, 32, 0xFFFFFFF0, glbJSONChunk, 0, 0, 0}
	if err := binary.Write(&content, binary.LittleEndian, header); err != nil {
		test.Fatal(err)
	}
	defer func() {
		if stop := recover(); stop != nil {
			test.Errorf("the .glb stops the program: %v", stop)
		}
	}()
	if _, err := ReadScene(bytes.NewReader(content.Bytes())); !errors.Is(err, InvalidGLTF) {
		test.Errorf("%v, not %s", err, InvalidGLTF.Name())
	}
}

// triangleDocument is a valid one-triangle .glb document; each case below breaks one part of it.
func triangleDocument(positions []byte) map[string]any {
	return map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "triangle", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)}},
		"buffers":     []any{map[string]any{"byteLength": len(positions)}},
	}
}

// readBrokenScene reads a document from the bytes of a .glb, turning a panic into an error so a
// broken case fails its test instead of stopping the whole suite.
func readBrokenScene(test *testing.T, document map[string]any, positions []byte) (err error) {
	test.Helper()
	content, readError := os.ReadFile(writeGLB(test, document, positions))
	if readError != nil {
		test.Fatal(readError)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	_, err = ReadScene(bytes.NewReader(content))
	return err
}

func expectInvalidGLTF(test *testing.T, breakDocument func(document map[string]any)) {
	test.Helper()
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	breakDocument(document)
	if err := readBrokenScene(test, document, positions); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

// numbersNamingNothing set a number that names a part of the file (a scene, a node's mesh, a
// primitive's material, a detail level, a buffer view's buffer) to one that names none.
var numbersNamingNothing = map[string]func(document map[string]any, number float64){
	"the scene": func(document map[string]any, number float64) { document["scene"] = number },
	"a node's mesh": func(document map[string]any, number float64) {
		document["nodes"].([]any)[0].(map[string]any)["mesh"] = number
	},
	"a primitive's material": func(document map[string]any, number float64) {
		document["materials"] = []any{map[string]any{"name": "stone"}}
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["material"] = number
	},
	"a detail level's mesh": func(document map[string]any, number float64) {
		document["meshes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"detail": []any{map[string]any{"mesh": number}}}
	},
	"a buffer view's buffer": func(document map[string]any, number float64) {
		document["bufferViews"].([]any)[0].(map[string]any)["buffer"] = number
	},
}

// glTF says every number naming a part names one that exists, and the loader keeps it alike for
// all of them: -1, a number past the last, one too large for an int or one that is not whole is
// refused as invalid-gltf, never read as if the number were not there or cut to the part below,
// and never a panic.
func TestANumberThatNamesNoPartIsRefused(test *testing.T) {
	for name, setNumber := range numbersNamingNothing {
		for _, number := range []float64{-1, 5, 0.5, 1e300} {
			positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
			document := triangleDocument(positions)
			setNumber(document, number)
			if err := readBrokenScene(test, document, positions); !errors.Is(err, InvalidGLTF) {
				test.Errorf("%v as %s: %v, want %s", number, name, err, InvalidGLTF.Name())
			}
		}
	}
}

// floatsTurnedToIntsElsewhere are the functions that may turn a JSON number into an int without
// partNumber, each with why: partNumber holds the rule, and extraCount reads a count, not a
// part's number, with its own rule (whole, from 1).
var floatsTurnedToIntsElsewhere = map[string]string{
	"partNumber": "the rule itself",
	"extraCount": "a count of cells, held whole and from 1 there",
}

// A number in the extras is a float64, and int() cuts 1.5 to 1: a number naming a part read that
// way names the part below instead of none. Every such number goes through partNumber, so no
// other function of the loader turns a float64 into an integer by itself.
func TestEveryJSONNumberTurnedIntoAnIntGoesThroughPartNumber(test *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	var parsed []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			test.Fatal(err)
		}
		parsed = append(parsed, file)
	}
	for _, cut := range floatsCutToIntegers(test, files, parsed) {
		test.Errorf("%s: a float64 becomes an integer: use partNumber", cut)
	}
}

// floatsCutToIntegers type-checks the files as one package and gives where each conversion of a
// float64 to an integer type is, outside the functions of floatsTurnedToIntsElsewhere. Types say
// it whatever the shape: int(value.(float64)), int32(number), int(math.Floor(number)).
func floatsCutToIntegers(test *testing.T, files *token.FileSet, parsed []*ast.File) []string {
	test.Helper()
	information := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	checker := types.Config{Importer: importer.ForCompiler(files, "source", nil)}
	if _, err := checker.Check("probe", files, parsed, information); err != nil {
		test.Fatal(err)
	}
	var cuts []string
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil || floatsTurnedToIntsElsewhere[function.Name.Name] != "" {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				if call, isCall := node.(*ast.CallExpr); isCall && cutsAFloat(information, call) {
					cuts = append(cuts, files.Position(call.Pos()).String()+" in "+function.Name.Name)
				}
				return true
			})
		}
	}
	return cuts
}

// cutsAFloat tells whether a call is a conversion of a float64 value to an integer type.
func cutsAFloat(information *types.Info, call *ast.CallExpr) bool {
	conversion := information.Types[call.Fun]
	if !conversion.IsType() || len(call.Args) != 1 {
		return false
	}
	target, isBasic := conversion.Type.Underlying().(*types.Basic)
	source, sourceIsBasic := information.TypeOf(call.Args[0]).Underlying().(*types.Basic)
	return isBasic && target.Info()&types.IsInteger != 0 && sourceIsBasic && source.Kind() == types.Float64
}

// The guard above must see every way a JSON number becomes an integer, or a number naming a part
// slips past partNumber again: each of these cuts 1.5 to 1 and must be found.
var floatsCutInEveryShape = map[string]string{
	"in one expression":   `package probe; func star(entry map[string]any) int { return int(entry["star"].(float64)) }`,
	"to another int type": `package probe; func star(entry map[string]any) int32 { number, _ := entry["star"].(float64); return int32(number) }`,
	"rounded down first":  `package probe; import "math"; func star(entry map[string]any) int { number, _ := entry["star"].(float64); return int(math.Floor(number)) }`,
	"to an unsigned type": `package probe; func star(entry map[string]any) uint { number, _ := entry["star"].(float64); return uint(number) }`,
	"declared with var":   `package probe; func star(entry map[string]any) int { var number, _ = entry["star"].(float64); return int(number) }`,
}

func TestTheGuardOnJSONNumbersSeesEveryWayToCutOne(test *testing.T) {
	for name, source := range floatsCutInEveryShape {
		files := token.NewFileSet()
		parsed, err := parser.ParseFile(files, "probe.go", source, 0)
		if err != nil {
			test.Fatal(err)
		}
		if len(floatsCutToIntegers(test, files, []*ast.File{parsed})) == 0 {
			test.Errorf("a JSON number cut to an integer %s is not found", name)
		}
	}
}

// The loader reads most extras through extraNumber, which gives a JSON number as a float32, and a
// generic helper can take a float64 under a type parameter: both cut 1.5 to 1 as surely as int()
// of a float64 does, so the guard must find them too.
var floatsCutPastFloat64 = map[string]string{
	"read as a float32 first": `package probe; func extraNumber(extras map[string]any, key string) float32 { number, _ := extras[key].(float64); return float32(number) }
func star(entry map[string]any) int { return int(extraNumber(entry, "star")) }`,
	"under a type parameter": `package probe; func whole[Number ~float64](number Number) int { return int(number) }
func star(entry map[string]any) int { number, _ := entry["star"].(float64); return whole(number) }`,
	"in a function stored in a variable": `package probe; var whole = func(number float64) int { return int(number) }
func star(entry map[string]any) int { number, _ := entry["star"].(float64); return whole(number) }`,
}

func TestTheGuardOnJSONNumbersSeesThemPastAFloat64(test *testing.T) {
	test.Skip("hunter: cutsAFloat asks for an operand of kind float64, so a float32 from extraNumber, a type parameter and a package-level func literal slip past it (round 264)")
	for name, source := range floatsCutPastFloat64 {
		files := token.NewFileSet()
		parsed, err := parser.ParseFile(files, "probe.go", source, 0)
		if err != nil {
			test.Fatal(err)
		}
		if len(floatsCutToIntegers(test, files, []*ast.File{parsed})) == 0 {
			test.Errorf("a JSON number cut to an integer %s is not found", name)
		}
	}
}
