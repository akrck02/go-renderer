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

// textMadeOnceOrOnGrowth are the places in the overlay and its font packages where TinyGo puts
// something on the heap, none of them on a frame that only draws again: each runs when something
// is made, or the first time a size, a character, a picture or an emoji is drawn. Each is held by
// what it allocates, not by its function, so a new allocation in a function listed here (one
// that also runs every frame) is told too, and must be shown not to run every frame first.
var textMadeOnceOrOnGrowth = []allowedHeapSite{
	{heapSite{"internal/colourfont/colourfont.go", "Parse", "Font{…}"}, "a colour emoji font is read once"},
	{heapSite{"internal/fontfiles/fallbacks.go", "NewFallbacks", "Fallbacks{…}"}, "made once"},
	{heapSite{"internal/fontfiles/fallbacks.go", "hasCharacter", "buffer"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"internal/fontfiles/fallbacks.go", "list", "fallback"}, "the font folders are listed once"},
	{heapSite{"internal/fontfiles/fallbacks.go", "readFonts", "mappedReader(data)"}, "a fallback font file is read the first time a character needs it"},
	{heapSite{"internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"internal/fontfiles/fallbacks.go", "scriptNames", "[]string{…}"}, "a fallback is looked for once per character, and what is found is kept"},
	{heapSite{"internal/fontfiles/mapped.go", "ReadAt", "(func() literal)"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"internal/fontfiles/mapped.go", "ReadAt", "count"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"internal/fontfiles/mapped.go", "ReadAt", "data"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"internal/fontfiles/mapped.go", "ReadAt", "into"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"internal/fontfiles/mapped.go", "ReadAt", "offset"}, "TinyGo keeps on the heap the closure it hands ReadMapped, which Go keeps on the stack; only a fallback font is read so, and the 3DS finds none"},
	{heapSite{"opengl/overlay/atlas.go", "NewAtlas", "Atlas{…}"}, "made once"},
	{heapSite{"opengl/overlay/atlas.go", "discMask", "radius"}, "a disc of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "ringMask", "(func(distance float64) float64 literal)"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "ringMask", "radius"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "ringMask", "width"}, "a ring of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "shadowMask", "(func(distance float64) float64 literal)"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "shadowMask", "inner"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/atlas.go", "shadowMask", "outer"}, "a shadow of a new size is drawn into the atlas"},
	{heapSite{"opengl/overlay/emboldened.go", "newEmboldened", "emboldened{…}"}, "a made-up bold face is made once per size"},
	{heapSite{"opengl/overlay/emoji.go", "emoji", "emojiGlyph{…}"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji.go", "newEmojiFont", "emojiFont{…}"}, "made once"},
	{heapSite{"opengl/overlay/emoji_files.go", "colourEmojiFiles", "found"}, "the emoji font files are listed once"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "(func() literal)"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "character"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "decoded"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "emojiGlyph{…}"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "files"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "make", "picture"}, "an emoji is made once per size"},
	{heapSite{"opengl/overlay/emoji_files.go", "newFontFileEmoji", "fontFileEmoji{…}"}, "made once"},
	{heapSite{"opengl/overlay/emoji_system.go", "emojiSourceFor", "emojiSources{…}"}, "made once"},
	{heapSite{"opengl/overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"opengl/overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"opengl/overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"opengl/overlay/fallback.go", "DefaultFontFolders", "[]string{…}"}, "asked once, when the fonts are loaded"},
	{heapSite{"opengl/overlay/fonts.go", "face", "opentype.FaceOptions{…}"}, "a face is made once per name and size, and kept; the CI's TinyGo (LLVM 22) does not inline opentype.NewFace, so its options escape"},
	{heapSite{"opengl/overlay/fonts.go", "faceFor", "opentype.FaceOptions{…}"}, "a fallback face is made once per font and size, and kept; as in face, its options escape"},
	{heapSite{"opengl/overlay/fonts.go", "loadFonts", "fonts{…}"}, "made once"},
	{heapSite{"opengl/overlay/lines.go", "glyph", "placedGlyphs{…}"}, "a face's glyph entries are made once"},
	{heapSite{"opengl/overlay/lines.go", "lineFace", "lineFace{…}"}, "a face is kept once per size"},
	{heapSite{"opengl/overlay/painter.go", "NewPainter", "Painter{…}"}, "made once"},
	{heapSite{"opengl/overlay/pictures.go", "NewPictures", "Pictures{…}"}, "made once"},
	{heapSite{"opengl/overlay/pictures.go", "keep", "pictureEntry{…}"}, "a picture is kept the first frame it is drawn"},
}

// textFolders are the module's packages a 3DS program draws its text through.
var textFolders = []string{"opengl/overlay", "internal/grapheme", "internal/deadkeys", "internal/colourfont", "internal/fontfiles"}

// The overlay's per-frame paths are tested with AllocsPerRun on Go's compiler, which keeps on the
// stack closures TinyGo puts on the heap (sorting a layered list once made one at every frame).
// This asks TinyGo where it allocates in the overlay and its font packages, in every 3DS program,
// and holds each place to one that runs only when something is made or grows. It runs in the
// CI's nintendo3ds job, the one with TinyGo.
func TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo, err := exec.LookPath("tinygo")
	if err != nil {
		test.Skip("no tinygo to build the 3DS programs with")
	}
	checkHeapSites(test, tinygo, textFolders, textMadeOnceOrOnGrowth)
}

// face and faceFor allocate (their FaceOptions) and run at every frame: a list's text is measured
// and laid out through them, character by character (lines.go), and only the first time a name,
// a size or a fallback is met do they make anything. textMadeOnceOrOnGrowth allows what they make
// then, not the functions, so an allocation added to their lookup, in a copy of the module, must
// be told (addedWhereAFrameRuns).
func TestAnAllocationAddedToAFaceLookupIsToldUnderTinyGo(test *testing.T) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	}
	checkTold(test, "face", "faceFor")
}
