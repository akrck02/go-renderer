package viewer

import (
	"bytes"
	"flag"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The tutorial's pages are code a newcomer copies, so the code must build as the pages show it.
// These tests take each lesson's code blocks exactly as they appear, put them together the way
// the page says (a block that starts with func, const or a comment goes beside the others, the
// rest in main), and build each lesson in a module of its own. Building the viewer's cgo takes a
// while, so they run only when GO_RENDERER_TUTORIAL_TESTS is set:
//
//	GO_RENDERER_TUTORIAL_TESTS=1 go test ./viewer -run Tutorial
//
// With -update-tutorial-pictures (and a display, or xvfb-run), they also draw the pictures of
// lessons 3 and 4 again from those programs.

var updateTutorialPictures = flag.Bool("update-tutorial-pictures", false, "draw the pictures of lessons 3 and 4 from their programs")

// tutorialPictureWidth and tutorialPictureHeight are the size of the lessons' pictures, in pixels.
const (
	tutorialPictureWidth  = "800"
	tutorialPictureHeight = "450"
	// tutorialPictureSeconds is when the pictures are drawn: the trees lean in a gust by then.
	tutorialPictureSeconds = "2"
	// tutorialPictureQuality is the pictures' JPEG quality, from 1 to 100.
	tutorialPictureQuality = 85
)

// lessonBlocks gives a lesson's Go code blocks, up to its bonus or final challenge.
func lessonBlocks(test *testing.T, name string) []string {
	test.Helper()
	page := readLesson(test, name)
	page, _, _ = strings.Cut(page, "## Bonus")
	page, _, _ = strings.Cut(page, "## Final challenge")
	var blocks []string
	for _, match := range regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(page, -1) {
		blocks = append(blocks, match[1])
	}
	return blocks
}

// standsAlone tells whether a block goes beside the functions, not in main.
func standsAlone(block string) bool {
	return strings.HasPrefix(block, "func ") || strings.HasPrefix(block, "//") || strings.HasPrefix(block, "const ")
}

// describesAType tells whether a block shows a type of the viewer's, to read rather than copy.
func describesAType(block string) bool { return strings.HasPrefix(block, "type ") }

// indented indents a block by one tab, as code inside main is.
func indented(block string) string {
	lines := strings.SplitAfter(block, "\n")
	for index, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[index] = "\t" + line
		}
	}
	return strings.Join(lines, "")
}

// tutorialPrograms are the lessons' programs, by name, put together from their pages.
func tutorialPrograms(test *testing.T) map[string]string {
	test.Helper()
	one := lessonBlocks(test, "1-meshes-and-nodes.md")
	if len(one) != 4 {
		test.Fatalf("lesson 1 has %d code blocks, want 4 (the file's start, hill, box and main)", len(one))
	}
	header, hill, box, mainOfOne := one[0], one[1], one[2], one[3]
	mainStart, _, found := strings.Cut(mainOfOne, "\tif err := viewer.Run")
	if !found {
		test.Fatal("lesson 1's main no longer ends with viewer.Run")
	}
	headerOfTwo, functions, fragments := splitLesson(test, lessonBlocks(test, "2-making-things-move.md"))
	if len(fragments) != 3 {
		test.Fatalf("lesson 2 has %d snippets for main, want 3 (lamp, turning, forest)", len(fragments))
	}
	lamp, turn, forest := fragments[0], fragments[1], fragments[2]
	program := func(header string, functions, body []string, update string) string {
		return header + strings.Join(append([]string{hill, box}, functions...), "") + mainStart +
			indented(strings.Join(body, "")) + indented(update) + "}\n"
	}
	_, _, three := splitLesson(test, append([]string{""}, lessonBlocks(test, "3-light-sky-and-water.md")...))
	headerOfFour, functionsOfFour, four := splitLesson(test, lessonBlocks(test, "4-labels-and-the-overlay.md"))
	redraw := four[len(four)-1]
	if !strings.HasPrefix(redraw, "drawWindCard(") {
		test.Fatal("lesson 4's last snippet is no longer the update function's drawWindCard")
	}
	turnOfFour := strings.Replace(turn, "RotateY(angle))\n", "RotateY(angle))\n"+redraw, 1)
	_, whole, _ := strings.Cut(readLesson(test, "5-editing-with-the-pointer.md"), "## The whole program")
	six := lessonBlocks(test, "6-scenes-from-files.md")
	return map[string]string{
		"lesson-1": header + hill + box + mainOfOne,
		"lesson-2": program(headerOfTwo, functions, []string{lamp, forest}, turn),
		"lesson-3": program(headerOfTwo, functions, append([]string{lamp, forest}, three...), turn),
		"lesson-4": program(headerOfFour, append(functions, functionsOfFour...),
			append(append([]string{lamp, forest}, three...), four[:len(four)-1]...), turnOfFour),
		"lesson-5":       regexp.MustCompile("(?s)```go\n(.*?)```").FindStringSubmatch(whole)[1],
		"lesson-6":       lessonSix(test, six),
		"lesson-6-embed": six[len(six)-1],
	}
}

// splitLesson parts a lesson's blocks into the file's start (its first block), what goes beside
// the functions, and what goes in main, leaving out blocks that describe a type.
func splitLesson(test *testing.T, blocks []string) (header string, functions, fragments []string) {
	test.Helper()
	if len(blocks) == 0 {
		test.Fatal("a lesson has no code blocks")
	}
	for _, block := range blocks[1:] {
		switch {
		case describesAType(block):
		case standsAlone(block):
			functions = append(functions, block)
		default:
			fragments = append(fragments, block)
		}
	}
	return blocks[0], functions, fragments
}

// lessonSix is lesson 6's program that opens island.glb from a file and finds its lamp.
func lessonSix(test *testing.T, blocks []string) string {
	test.Helper()
	if len(blocks) != 4 {
		test.Fatalf("lesson 6 has %d code blocks, want 4 (opening, findNode, its call, the embedding program)", len(blocks))
	}
	opening, findNode, call := blocks[0], blocks[1], blocks[2]
	opening = strings.Replace(opening, "if err := viewer.Run", call+"_ = lamp\nif err := viewer.Run", 1)
	return "package main\n\nimport (\n\t\"flag\"\n\t\"log\"\n\n" +
		"\t\"github.com/akrck02/go-renderer/loaders\"\n\t\"github.com/akrck02/go-renderer/scene\"\n\t\"github.com/akrck02/go-renderer/viewer\"\n)\n\n" +
		findNode + "func main() {\n\toptions := viewer.DefaultOptions()\n\toptions.RegisterFlags(flag.CommandLine)\n\tflag.Parse()\n\n" +
		indented(opening) + "}\n"
}

// goCommand runs the go command in a folder and fails the test with its output if it fails.
func goCommand(test *testing.T, folder string, arguments ...string) {
	test.Helper()
	command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), arguments...)
	command.Dir = folder
	command.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	if output, err := command.CombinedOutput(); err != nil {
		test.Fatalf("go %s in %s: %v\n%s", strings.Join(arguments, " "), folder, err, output)
	}
}

// tutorialModule writes the lessons' programs into a module of their own, which takes Go Renderer
// from this repository, and gives its folder.
func tutorialModule(test *testing.T) string {
	test.Helper()
	repository, err := filepath.Abs("..")
	if err != nil {
		test.Fatal(err)
	}
	module := test.TempDir()
	goModule := "module example.com/island\n\ngo 1.25\n\nrequire github.com/akrck02/go-renderer v0.0.0\n\n" +
		"replace github.com/akrck02/go-renderer => " + repository + "\n"
	sums, err := os.ReadFile(filepath.Join(repository, "go.sum"))
	if err != nil {
		test.Fatal(err)
	}
	island, err := os.ReadFile(filepath.Join(repository, tutorialIsland))
	if err != nil {
		test.Fatal(err)
	}
	files := map[string][]byte{"go.mod": []byte(goModule), "go.sum": sums, "lesson-6-embed/island.glb": island}
	for name, program := range tutorialPrograms(test) {
		files[filepath.Join(name, "main.go")] = []byte(program)
	}
	for name, content := range files {
		path := filepath.Join(module, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	goCommand(test, module, "mod", "tidy")
	return module
}

// Every lesson's program, put together from its page as a newcomer would, builds and passes vet.
func TestEveryTutorialLessonBuildsAsItsPageShowsIt(test *testing.T) {
	if os.Getenv("GO_RENDERER_TUTORIAL_TESTS") == "" {
		test.Skip("set GO_RENDERER_TUTORIAL_TESTS=1 to build the tutorial's lessons (a cgo build of the viewer)")
	}
	module := tutorialModule(test)
	goCommand(test, module, "vet", "./...")
	if !*updateTutorialPictures {
		return
	}
	pictures := map[string][]string{
		"tutorial-3.jpg":       {"lesson-3"},
		"tutorial-3-night.jpg": {"lesson-3", "-night"},
		"tutorial-4.jpg":       {"lesson-4"},
	}
	for picture, run := range pictures {
		drawTutorialPicture(test, module, picture, run[0], run[1:]...)
	}
}

// drawTutorialPicture runs a lesson's program to capture one frame, the size of the lessons'
// pictures, and keeps it as a JPEG among the tutorial's images.
func drawTutorialPicture(test *testing.T, module, picture, lesson string, flags ...string) {
	test.Helper()
	captured := filepath.Join(test.TempDir(), "frame.png")
	arguments := append([]string{"run", "./" + lesson, "-width", tutorialPictureWidth, "-height", tutorialPictureHeight,
		"-time", tutorialPictureSeconds, "-capture", captured}, flags...)
	goCommand(test, module, arguments...)
	content, err := os.ReadFile(captured)
	if err != nil {
		test.Fatal(err)
	}
	frame, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, frame, &jpeg.Options{Quality: tutorialPictureQuality}); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("..", "docs", "images", "tutorial", picture), encoded.Bytes(), 0o644); err != nil {
		test.Fatal(err)
	}
}
