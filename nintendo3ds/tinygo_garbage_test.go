package nintendo3ds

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

// moduleRoot is where the module's go.mod is, seen from this package: TinyGo builds the 3DS
// programs from there, and the paths it reports are read from there. These tests live here, not
// at the root, because the root package needs the desktop's window headers to build, which the
// CI's devkitPro image does not have.
const moduleRoot = ".."

// The 3DS guide says the scene planner makes no garbage in a steady frame, and the 3DS is where
// that matters: TinyGo's collector stops the program and does not move what it keeps. The
// allocation tests run with Go's own compiler, whose escape analysis keeps on the stack closures
// TinyGo puts on the heap, so a closure that captures a variable (the planner's mesh boxes) would
// make one object at every frame on the 3DS and none in AllocsPerRun. TinyGo says where it
// allocates (-print-allocs): the seabed plan, run at every frame of a scene with water, is not
// one of those places. It runs in the CI's nintendo3ds job, the one with TinyGo.
func TestTheSeabedPlanOfASteadyFrameMakesNoGarbageUnderTinyGo(test *testing.T) {
	tinygo, err := exec.LookPath("tinygo")
	if err != nil {
		test.Skip("no tinygo to build the 3DS program with")
	}
	command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=internal/sceneplan",
		"-o", filepath.Join(test.TempDir(), "island.3dsx"), "./cmd/island3ds")
	command.Dir = moduleRoot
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

// textMadeOnceOrOnGrowth are the functions of the overlay and its font packages where TinyGo puts
// something on the heap, none of them on a frame that only draws again: each runs when something
// is made, or the first time a size, a character, a picture or an emoji is drawn. A function not
// listed here that TinyGo allocates in is new, and must be shown not to run every frame first.
var textMadeOnceOrOnGrowth = map[string]string{
	"Parse":              "a colour emoji font is read once",
	"readFonts":          "a fallback font file is read the first time a character needs it",
	"hasCharacter":       "a fallback is looked for once per character, and what is found is kept",
	"scriptNames":        "a fallback is looked for once per character, and what is found is kept",
	"NewFallbacks":       "made once",
	"list":               "the font folders are listed once",
	"ReadAt":             "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none",
	"NewAtlas":           "made once",
	"discMask":           "a disc of a new size is drawn into the atlas",
	"ringMask":           "a ring of a new size is drawn into the atlas",
	"shadowMask":         "a shadow of a new size is drawn into the atlas",
	"newEmboldened":      "a made-up bold face is made once per size",
	"emoji":              "an emoji is made once per size",
	"newEmojiFont":       "made once",
	"make":               "an emoji is made once per size",
	"newFontFileEmoji":   "made once",
	"colourEmojiFiles":   "the emoji font files are listed once",
	"emojiSourceFor":     "made once",
	"DefaultFontFolders": "asked once, when the fonts are loaded",
	"loadFonts":          "made once",
	"lineFace":           "a face is kept once per size",
	"face":               "a face is made once per name and size, and kept",
	"faceFor":            "a fallback face is made once per font and size, and kept",
	"glyph":              "a face's glyph entries are made once",
	"NewPainter":         "made once",
	"keep":               "a picture is kept the first frame it is drawn",
	"NewPictures":        "made once",
}

// textPackages are the module's packages a 3DS program draws its text through, as TinyGo's
// -print-allocs pattern and as the folders its report names.
var textPackages = regexp.MustCompile(`/(opengl/overlay|internal/grapheme|internal/deadkeys|internal/colourfont|internal/fontfiles)/(\w+\.go):(\d+):\d+: object allocated on the heap`)

// The overlay's per-frame paths are tested with AllocsPerRun on Go's compiler, which keeps on the
// stack closures TinyGo puts on the heap (sorting a layered list once made one at every frame).
// This asks TinyGo where it allocates in the overlay and its font packages, in every 3DS program,
// and holds each place to a function that runs only when something is made or grows. It runs in
// the CI's nintendo3ds job, the one with TinyGo.
func TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo, err := exec.LookPath("tinygo")
	if err != nil {
		test.Skip("no tinygo to build the 3DS programs with")
	}
	programs, err := filepath.Glob(filepath.Join(moduleRoot, "cmd", "*3ds"))
	if err != nil || len(programs) == 0 {
		test.Fatalf("no 3DS program found (%v)", err)
	}
	told := map[string]bool{}
	for _, program := range programs {
		command := exec.Command(tinygo, "build", "-target=nintendo3ds", "-print-allocs=opengl/overlay|internal/grapheme|internal/deadkeys|internal/colourfont|internal/fontfiles",
			"-o", filepath.Join(test.TempDir(), "program.3dsx"), "./cmd/"+filepath.Base(program))
		command.Dir = moduleRoot
		output, err := command.CombinedOutput()
		if err != nil {
			test.Fatalf("tinygo build %s: %v\n%s", program, err, output)
		}
		for _, found := range textPackages.FindAllStringSubmatch(string(output), -1) {
			path := found[1] + "/" + found[2]
			line, _ := strconv.Atoi(found[3]) // the pattern's digits always read as a number
			function := functionAt(test, path, line)
			if _, known := textMadeOnceOrOnGrowth[function]; !known && !told[path+found[3]] {
				test.Errorf("%s:%d: TinyGo allocates in %s, which may run every frame", path, line, function)
				told[path+found[3]] = true
			}
		}
	}
}

// functionAt is the name of the function, or of the package variable, a line of a file is in.
func functionAt(test *testing.T, path string, line int) string {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, filepath.Join(moduleRoot, path), nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range file.Decls {
		if files.Position(declaration.Pos()).Line > line || files.Position(declaration.End()).Line < line {
			continue
		}
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			return declared.Name.Name
		case *ast.GenDecl:
			return declared.Specs[0].(*ast.ValueSpec).Names[0].Name
		}
	}
	return "nothing"
}
