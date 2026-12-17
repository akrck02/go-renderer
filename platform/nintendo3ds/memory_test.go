package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// everyPathProgram is the folder, from the module's root, of a program that calls everything
// this package exports, so TinyGo compiles and reports the paths no program of cmd takes.
const everyPathProgram = "platform/nintendo3ds/testdata/everypath"

// tinyGoRequired is the environment variable the CI's 3DS job sets: there a missing TinyGo fails
// the tests instead of skipping them, so a broken install cannot leave the job green with nothing
// built.
const tinyGoRequired = "GO_RENDERER_TINYGO_REQUIRED"

// tinyGoOrSkip is the path of TinyGo, to build the 3DS programs with. Without it the test is
// skipped, as on most computers and in every other job, or fails where tinyGoRequired is set.
func tinyGoOrSkip(test *testing.T) string {
	tinygo, err := exec.LookPath("tinygo")
	if err == nil {
		return tinygo
	}
	if os.Getenv(tinyGoRequired) != "" {
		test.Fatalf("%s is set, and TinyGo is not on the PATH: %v", tinyGoRequired, err)
	}
	test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	return ""
}

// heapSite is a place TinyGo puts something on the heap, named so that it stays the same when
// lines move: the file from the module's root, the function (or package variable) it is in, and
// the expression allocated, as go/types writes it (a composite literal's fields as "…").
type heapSite struct {
	file, function, allocated string
}

// allowedHeapSite is a heap site that runs only when something is made or grows, and why. A
// site listed twice may be reported at two places: a function that makes the same thing twice.
type allowedHeapSite struct {
	heapSite
	reason string
}

// threeDSPrograms are the folders, from the module's root, of the programs the CI's 3DS job
// builds: those of cmd whose main.go has a //go:build nintendo3ds line, found as that job finds
// them. The program that calls every export of this package comes last.
func threeDSPrograms(test *testing.T) []string {
	mains, err := filepath.Glob(filepath.Join(moduleRoot, "cmd", "*", "main.go"))
	if err != nil {
		test.Fatal(err)
	}
	programs := []string{}
	for _, main := range mains {
		source, err := os.ReadFile(main)
		if err != nil {
			test.Fatal(err)
		}
		if threeDSBuildLine.Match(source) {
			programs = append(programs, filepath.ToSlash(filepath.Join("cmd", filepath.Base(filepath.Dir(main)))))
		}
	}
	if len(programs) == 0 {
		test.Fatal("no 3DS program found in cmd")
	}
	return append(programs, everyPathProgram)
}

// threeDSBuildLine is the build constraint of a program made for the 3DS.
var threeDSBuildLine = regexp.MustCompile(`(?m)^//go:build nintendo3ds$`)

// tinyGoReport is one line of TinyGo's -print-allocs: a file, line and column, and why.
var tinyGoReport = regexp.MustCompile(`(?m)^(.+\.go):(\d+):(\d+): object allocated on the heap: (.*)$`)

// checkHeapSites builds every 3DS program with TinyGo, asks where it allocates in the module's
// folders given, and fails for each heap site found at more places than allowed lists it.
func checkHeapSites(test *testing.T, tinygo string, folders []string, allowed []allowedHeapSite) {
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		test.Fatal(err)
	}
	places := map[heapSite]map[string]string{} // each site's places, and why TinyGo allocates there
	files := map[string]*parsedFile{}
	for _, program := range threeDSPrograms(test) {
		for _, found := range tinyGoReport.FindAllStringSubmatch(allocationsOf(test, tinygo, program), -1) {
			path, err := filepath.Rel(root, found[1])
			if err != nil || !slices.Contains(folders, filepath.ToSlash(filepath.Dir(path))) {
				continue // the standard library's, TinyGo's, or another package's
			}
			line, _ := strconv.Atoi(found[2])   // the pattern's digits always read as a number
			column, _ := strconv.Atoi(found[3]) // the same
			site := siteAt(test, files, filepath.ToSlash(path), line, column)
			if places[site] == nil {
				places[site] = map[string]string{}
			}
			places[site][found[1][len(root)+1:]+":"+found[2]+":"+found[3]] = found[4]
		}
	}
	for site, at := range places {
		if listed := allowedCount(allowed, site); len(at) > listed {
			test.Errorf("TinyGo allocates %s in %s (%s) at %d places, %d of them allowed, and it may run every frame: %v",
				site.allocated, site.function, site.file, len(at), listed, at)
		}
	}
}

// builtPrograms are what TinyGo printed as it built each 3DS program with -print-allocs for the
// whole module: the tests that read it share one build of each program, the slowest part.
var builtPrograms = struct {
	sync.Mutex
	printed map[string]string
}{printed: map[string]string{}}

// allocationsOf builds a 3DS program, the first time it is asked for, and gives what TinyGo's
// -print-allocs says of the module's packages.
func allocationsOf(test *testing.T, tinygo, program string) string {
	builtPrograms.Lock()
	defer builtPrograms.Unlock()
	if printed, built := builtPrograms.printed[program]; built {
		return printed
	}
	command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=github.com/akrck02/go-renderer/",
		"-o", filepath.Join(test.TempDir(), "program.3dsx"), "./"+program)
	command.Dir = moduleRoot
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tinygo build %s: %v\n%s", program, err, output)
	}
	builtPrograms.printed[program] = string(output)
	return string(output)
}

// allowedCount is how many times allowed lists a site.
func allowedCount(allowed []allowedHeapSite, site heapSite) int {
	count := 0
	for _, entry := range allowed {
		if entry.heapSite == site {
			count++
		}
	}
	return count
}

// parsedFile is a file of the module, parsed once for every place reported in it.
type parsedFile struct {
	positions *token.FileSet
	syntax    *ast.File
}

// siteAt names the heap site at a line and column of a file of the module: the function or
// package variable around it, and the expression TinyGo points at. TinyGo points at a call or a
// composite literal by its opening bracket, and at anything else, a variable or a closure, by
// where it starts.
func siteAt(test *testing.T, files map[string]*parsedFile, path string, line, column int) heapSite {
	file := parsedOnce(test, files, path)
	site := heapSite{file: path, function: "nothing", allocated: "nothing"}
	at := func(position token.Pos) bool {
		place := file.positions.Position(position)
		return place.Line == line && place.Column == column
	}
	for _, declaration := range file.syntax.Decls {
		if file.positions.Position(declaration.Pos()).Line > line || file.positions.Position(declaration.End()).Line < line {
			continue
		}
		site.function = declaredName(declaration)
		ast.Inspect(declaration, func(node ast.Node) bool {
			if site.allocated != "nothing" {
				return false
			}
			switch expression := node.(type) {
			case *ast.CallExpr:
				if at(expression.Lparen) {
					site.allocated = types.ExprString(expression)
				}
			case *ast.CompositeLit:
				if at(expression.Lbrace) {
					site.allocated = types.ExprString(expression)
				}
			}
			if expression, isExpression := node.(ast.Expr); isExpression && site.allocated == "nothing" && at(expression.Pos()) {
				site.allocated = types.ExprString(expression)
			}
			return site.allocated == "nothing"
		})
	}
	return site
}

// declaredName is the name of a function, or of the first variable or constant declared.
func declaredName(declaration ast.Decl) string {
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		return declared.Name.Name
	case *ast.GenDecl:
		if value, isValue := declared.Specs[0].(*ast.ValueSpec); isValue {
			return value.Names[0].Name
		}
	}
	return "nothing"
}

// parsedOnce parses a file of the module the first time a place in it is asked for.
func parsedOnce(test *testing.T, files map[string]*parsedFile, path string) *parsedFile {
	if file := files[path]; file != nil {
		return file
	}
	positions := token.NewFileSet()
	syntax, err := parser.ParseFile(positions, filepath.Join(moduleRoot, path), nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	files[path] = &parsedFile{positions, syntax}
	return files[path]
}

// madeOnceOrOnGrowth are the places in this package where TinyGo puts something on the heap, none
// of them on a frame that only draws again: each runs when something is made, uploaded, or grows
// past what it had. Each is held by what it allocates, not by its function, so a new allocation in
// a function listed here (bakedFor runs at every draw of every mesh) is told too, and must be
// shown not to run every frame before it is added.
var madeOnceOrOnGrowth = []allowedHeapSite{
	{heapSite{"platform/nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"platform/nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"platform/nintendo3ds/bake.go", "grownTo", "make([]Element, size)"}, "a buffer grows, once, to the largest mesh"},
	{heapSite{"platform/nintendo3ds/flat.go", "NewFlatRenderer", "FlatRenderer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/light_layout.go", "lightDiscs", "make([]byte, discTextureSide * discTextureSide)"}, "the discs' texture is made once, with the 2D lights"},
	{heapSite{"platform/nintendo3ds/lights.go", "writeLights", "make([]float32, cornersPerLight)"}, "a list's room for one light's corners is made once"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "bakedFor", "bakedMesh{…}"}, "a mesh's bakes are kept the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "uploadPieces", "meshOnGPU{}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "uploadShaded", "shadedMesh{…}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "wholeForest", "mergedForest{…}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "wholeForest", "scene.Mesh{}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/nintendo3ds.go", "OpenScreen", "Screen{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene.go", "NewSceneRenderer", "SceneRenderer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene_textures.go", "newTextureStore", "textureStore{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene_textures.go", "upload", "surfaceTexture{…}"}, "a texture is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/second_screen.go", "OpenSecondScreen", "SecondScreen{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/shader.go", "LoadShader", "Shader{}"}, "made once"},
	{heapSite{"platform/nintendo3ds/shader.go", "NewVertexBuffer", "VertexBuffer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "make([]meshPiece, len(shared))"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "make([]uint32, vertexCount)"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/texture_encoding.go", "tileForPICA", "make([]byte, size * size)"}, "a texture's buffer grows, once, to the largest texture"},
	{heapSite{"platform/nintendo3ds/texture_encoding.go", "tileRGBAForPICA", "make([]byte, size * size * 4)"}, "the pictures' buffer grows, once, to the largest atlas"},
}

// The allocation tests run on the computer's Go, whose escape analysis is not TinyGo's: a local
// that Go keeps on the stack, TinyGo may put on the heap (a 2D light's corners did, once for each
// light of each frame). This asks TinyGo itself where it allocates in this package, building every
// 3DS program and the one that calls every export with -print-allocs, and holds each place to one
// that runs only when something is made or grows. It needs TinyGo with the nintendo3ds target
// and devkitPro, as the CI's 3DS job has; elsewhere it is skipped.
func TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo := tinyGoOrSkip(test)
	checkHeapSites(test, tinygo, []string{"platform/nintendo3ds"}, madeOnceOrOnGrowth)
}

// frameAllocation is an allocation put where a frame runs, in a copy of the module: in file, from
// the module's root, after anchor (or before it), with what the TinyGo tests must then tell.
type frameAllocation struct {
	name, file, anchor, allocation string
	before                         bool
	told                           string
}

// addedWhereAFrameRuns are the allocations the hunter tests add, all in one copy of the module, so
// TinyGo builds the programs once for all of them, not once for each.
var addedWhereAFrameRuns = []frameAllocation{
	{name: "bakedFor", file: "platform/nintendo3ds/meshes_on_gpu.go", anchor: "\tbaked.lastDrawn = meshes.frames\n",
		allocation: "\tframeList := make([]int, meshes.frames%8+1)\n\tframeList[0] = meshes.frames\n\tbaked.lastDrawn = frameList[meshes.frames%len(frameList)]\n",
		told:       "in bakedFor (platform/nintendo3ds/meshes_on_gpu.go)"},
	{name: "Apply", file: "platform/nintendo3ds/controls.go", anchor: "\tchanged := reading.Held ^ controls.previous.Held\n",
		allocation: "\tframeList := make([]float32, int(changed)%8+1)\n\tframeList[0] = controls.touchX\n\tcontrols.touchX = frameList[int(changed)%len(frameList)]\n",
		told:       "in Apply (platform/nintendo3ds/controls.go)"},
	{name: "face", file: "overlay/fonts.go", anchor: "func (loaded *fonts) face(name faceName, size int) font.Face {\n\tkey := faceKey{name, size}\n",
		allocation: "\tframeSizes := make([]int, size%8+1)\n\tframeSizes[0] = size\n\tkey.size = frameSizes[size%len(frameSizes)]\n",
		told:       "in face (overlay/fonts.go)"},
	// before the lookup, so the character it looks up is the one made
	{name: "faceFor", file: "overlay/fonts.go", anchor: "\tif _, found := face.GlyphAdvance(character); found || name == iconFace {\n",
		allocation: "\tframeCharacters := make([]rune, int(character)%8+1)\n\tframeCharacters[0] = character\n\tcharacter = frameCharacters[int(character)%len(frameCharacters)]\n",
		before:     true, told: "in faceFor (overlay/fonts.go)"},
}

// told is what the TinyGo tests say of a copy of the module with every allocation of
// addedWhereAFrameRuns in it, worked out by the first hunter test that asks.
var told struct {
	once    sync.Once
	printed string
}

// toldOfTheAddedAllocations runs the TinyGo tests of nintendo3ds and the overlay on a copy of the
// module with the allocations added, and gives what they print.
func toldOfTheAddedAllocations(test *testing.T) string {
	told.once.Do(func() {
		module := copyOfTheModule(test)
		for _, allocation := range addedWhereAFrameRuns {
			addAllocation(test, module, allocation)
		}
		command := exec.Command("go", "test", "-count=1", "-run",
			"^(TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo|TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo)$", "./platform/nintendo3ds")
		command.Dir = module
		printed, _ := command.CombinedOutput() // it must fail: what it prints says how
		told.printed = string(printed)
	})
	return told.printed
}

// addAllocation writes an allocation into a file of a copy of the module.
func addAllocation(test *testing.T, module string, allocation frameAllocation) {
	path := filepath.Join(module, allocation.file)
	source, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	if strings.Count(string(source), allocation.anchor) != 1 {
		test.Fatalf("%s: its anchor is not once in %s", allocation.name, allocation.file)
	}
	added := allocation.anchor + allocation.allocation
	if allocation.before {
		added = allocation.allocation + allocation.anchor
	}
	changed := strings.Replace(string(source), allocation.anchor, added, 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		test.Fatal(err)
	}
}

// checkTold fails for each named allocation the TinyGo tests did not tell.
func checkTold(test *testing.T, names ...string) {
	printed := toldOfTheAddedAllocations(test)
	for _, allocation := range addedWhereAFrameRuns {
		if slices.Contains(names, allocation.name) && !strings.Contains(printed, allocation.told) {
			test.Errorf("an allocation added to %s was not told by the TinyGo tests:\n%s", allocation.name, printed)
		}
	}
}

// An allocation added where a frame runs could slip by the TinyGo test in two ways: inside a
// function that is allowed to allocate once but runs every frame (bakedFor looks a mesh's bake up
// at every draw of every mesh, and only allocates the first time), and in what no program of cmd
// calls (Controls.Apply feeds the input at every frame of a program that reads it). The test holds
// each allocation by what it allocates, and builds the program that calls every export, so each,
// put in a copy of the module, must be told.
func TestAnAllocationAddedWhereAFrameRunsIsToldUnderTinyGo(test *testing.T) {
	tinyGoOrSkip(test)
	checkTold(test, "bakedFor", "Apply")
}

// copyOfTheModule copies the module this package is in, without its history, to a folder of its
// own, and gives the folder.
func copyOfTheModule(test *testing.T) string {
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		test.Fatal(err)
	}
	copied := test.TempDir()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path) // path is inside root: WalkDir gives no other
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(copied, relative), 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil // a link or a device is no part of the source
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(copied, relative), content, 0o600)
	})
	if err != nil {
		test.Fatal(err)
	}
	return copied
}

// moduleRoot is where the module's go.mod is, seen from this package: TinyGo builds the 3DS
// programs from there, and the paths it reports are read from there. These tests live here, not
// at the root, because the root package needs the desktop's window headers to build, which the
// CI's devkitPro image does not have.
const moduleRoot = "../.."

// The 3DS guide says the scene planner makes no garbage in a steady frame, and the 3DS is where
// that matters: TinyGo's collector stops the program and does not move what it keeps. The
// allocation tests run with Go's own compiler, whose escape analysis keeps on the stack closures
// TinyGo puts on the heap, so a closure that captures a variable (the planner's mesh boxes) would
// make one object at every frame on the 3DS and none in AllocsPerRun. TinyGo says where it
// allocates (-print-allocs): the ground depth plan, run at every frame of a scene whose sea reads the ground's depth, is
// not one of those places. It runs in the CI's nintendo3ds job, the one with TinyGo.
func TestTheGroundDepthPlanOfASteadyFrameMakesNoGarbageUnderTinyGo(test *testing.T) {
	tinygo := tinyGoOrSkip(test)
	command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=internal/sceneplan",
		"-o", filepath.Join(test.TempDir(), "island.3dsx"), "./cmd/island3ds")
	command.Dir = moduleRoot
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tinygo build: %v\n%s", err, output)
	}
	first, last := functionLines(test, "internal/sceneplan/ground_depth.go", "planFor")
	reported := regexp.MustCompile(`sceneplan/ground_depth\.go:(\d+):\d+: (object allocated on the heap.*)`)
	for _, found := range reported.FindAllStringSubmatch(string(output), -1) {
		if line, _ := strconv.Atoi(found[1]); line >= first && line <= last {
			test.Errorf("ground_depth.go:%s, in planFor: %s", found[1], found[2])
		}
	}
}

// functionLines are the first and last lines of a function or method declared in a file.
func functionLines(test *testing.T, path, name string) (first, last int) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, filepath.Join(moduleRoot, path), nil, parser.SkipObjectResolution)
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

// textMadeOnceOrOnGrowth are the places in the overlay and its font packages where TinyGo puts
// something on the heap, none of them on a frame that only draws again: each runs when something
// is made, or the first time a size, a character, a picture or an emoji is drawn. Each is held by
// what it allocates, not by its function, so a new allocation in a function listed here (one
// that also runs every frame) is told too, and must be shown not to run every frame first.
var textMadeOnceOrOnGrowth = []allowedHeapSite{
	{heapSite{"overlay/internal/colourfont/colourfont.go", "Parse", "Font{…}"}, "a colour emoji font is read once"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "NewFallbacks", "Fallbacks{…}"}, "made once"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "hasCharacter", "buffer"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "list", "fallback"}, "the font folders are listed once"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "readFonts", "mappedReader(data)"}, "a fallback font file is read for each new character looked for in it, unless it was kept; each character is looked for once"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"overlay/internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "ReadAt", "(func() literal)"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "ReadAt", "count"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "ReadAt", "data"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "ReadAt", "into"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "ReadAt", "offset"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "mappedFont", "(func() literal)"}, "TinyGo keeps on the heap the closure that parses a font's bytes through ReadMapped; mappedFont runs only from readFonts, when a fallback font file is read: a file lacking the character is let go and read again for the next new character, but each character is looked for once (Fallbacks.FontFor keeps the answer), never every frame"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "mappedFont", "data"}, "TinyGo keeps on the heap the closure that parses a font's bytes through ReadMapped; mappedFont runs only from readFonts, when a fallback font file is read: a file lacking the character is let go and read again for the next new character, but each character is looked for once (Fallbacks.FontFor keeps the answer), never every frame"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "mappedFont", "err"}, "TinyGo keeps on the heap the closure that parses a font's bytes through ReadMapped; mappedFont runs only from readFonts, when a fallback font file is read: a file lacking the character is let go and read again for the next new character, but each character is looked for once (Fallbacks.FontFor keeps the answer), never every frame"},
	{heapSite{"overlay/internal/fontfiles/mapped.go", "mappedFont", "index"}, "TinyGo keeps on the heap the closure that parses a font's bytes through ReadMapped; mappedFont runs only from readFonts, when a fallback font file is read: a file lacking the character is let go and read again for the next new character, but each character is looked for once (Fallbacks.FontFor keeps the answer), never every frame"},
	{heapSite{"overlay/atlas.go", "newAtlas", "Atlas{…}"}, "made once"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Disc", "radius"}, "a disc of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Ring", "(func(distance float64) float64 literal)"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Ring", "radius"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Ring", "width"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Shadow", "(func(distance float64) float64 literal)"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Shadow", "inner"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"overlay/internal/circlemask/circlemask.go", "Shadow", "outer"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"overlay/emboldened.go", "newEmboldened", "emboldened{…}"}, "a made-up bold face is made once per size"},
	{heapSite{"overlay/emoji.go", "emoji", "emojiGlyph{…}"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji.go", "newEmojiFont", "emojiFont{…}"}, "made once"},
	{heapSite{"overlay/emoji_files.go", "colourEmojiFiles", "found"}, "the emoji font files are listed once"},
	{heapSite{"overlay/emoji_files.go", "make", "(func() literal)"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "make", "character"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "make", "decoded"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "make", "emojiGlyph{…}"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "make", "files"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "make", "picture"}, "an emoji is made once per size"},
	{heapSite{"overlay/emoji_files.go", "newFontFileEmoji", "fontFileEmoji{…}"}, "made once"},
	{heapSite{"overlay/emoji_system.go", "emojiSourceFor", "emojiSources{…}"}, "made once"},
	{heapSite{"overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"overlay/fonts.go", "face", "opentype.FaceOptions{…}"}, "a face is made once per name and size, and kept; the CI's TinyGo (LLVM 22) does not inline opentype.NewFace, so its options escape"},
	{heapSite{"overlay/fonts.go", "faceFor", "opentype.FaceOptions{…}"}, "a fallback face is made once per font and size, and kept; as in face, its options escape"},
	{heapSite{"overlay/fonts.go", "loadFonts", "fonts{…}"}, "made once"},
	{heapSite{"overlay/lines.go", "glyph", "placedGlyphs{…}"}, "a face's glyph entries are made once"},
	{heapSite{"overlay/lines.go", "lineFace", "lineFace{…}"}, "a face is kept once per size"},
	{heapSite{"overlay/painter.go", "NewPainter", "Painter{…}"}, "made once"},
	{heapSite{"overlay/pictures.go", "newPictures", "Pictures{…}"}, "made once"},
	{heapSite{"overlay/pictures.go", "keep", "pictureEntry{…}"}, "a picture is kept the first frame it is drawn"},
}

// textFolders are the module's packages a 3DS program draws its text through.
var textFolders = []string{"overlay", "overlay/lucide", "internal/grapheme", "overlay/internal/colourfont", "overlay/internal/fontfiles", "overlay/internal/circlemask"}

// The overlay's per-frame paths are tested with AllocsPerRun on Go's compiler, which keeps on the
// stack closures TinyGo puts on the heap (sorting a layered list once made one at every frame).
// This asks TinyGo where it allocates in the overlay and its font packages, in every 3DS program,
// and holds each place to one that runs only when something is made or grows. It runs in the
// CI's nintendo3ds job, the one with TinyGo.
func TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo := tinyGoOrSkip(test)
	checkHeapSites(test, tinygo, textFolders, textMadeOnceOrOnGrowth)
}

// face and faceFor allocate (their FaceOptions) and run at every frame: a list's text is measured
// and laid out through them, character by character (lines.go), and only the first time a name,
// a size or a fallback is met do they make anything. textMadeOnceOrOnGrowth allows what they make
// then, not the functions, so an allocation added to their lookup, in a copy of the module, must
// be told (addedWhereAFrameRuns).
func TestAnAllocationAddedToAFaceLookupIsToldUnderTinyGo(test *testing.T) {
	tinyGoOrSkip(test)
	checkTold(test, "face", "faceFor")
}
