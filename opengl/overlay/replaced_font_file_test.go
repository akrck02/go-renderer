package overlay

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// replacedFontChild names the environment variable that makes the test below run its program in
// a process of its own: a crash it causes must not take the other tests down with it.
const replacedFontChild = "HUNTER_REPLACED_FONT_FILE"

// A system font file can be written over while a program draws with it: a user copying a newer
// version of a font into ~/.local/share/fonts with cp, which empties the file before writing it
// again. The overlay keeps the fallback fonts it found mapped, not copied (mapFile); a page of
// a mapped file past its new end is gone, and reading it kills the program with SIGBUS, which Go
// cannot recover from. Drawing with a font whose file changed may draw wrong, but must not crash.
func TestAFallbackFontFileWrittenOverDoesNotCrashTheProgram(test *testing.T) {
	test.Skip("hunter: a fallback font file emptied on disk (cp over it) kills the program with SIGBUS the next time a size of it is drawn: its pages are mapped, not read (severity 3, pre-existing)")
	if os.Getenv(replacedFontChild) != "" {
		drawWithAFontWrittenOver(test)
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestAFallbackFontFileWrittenOverDoesNotCrashTheProgram$", "-test.v")
	child.Env = append(os.Environ(), replacedFontChild+"=1")
	output, err := child.CombinedOutput()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(output)), "\n")
		test.Errorf("the program died after the font file was written over: %v\n%s", err, strings.Join(lines[:min(len(lines), 6)], "\n"))
	}
}

// drawWithAFontWrittenOver measures a character only a fallback font in a folder of its own has,
// empties that font's file as cp does before writing it again, and measures it at a new size.
func drawWithAFontWrittenOver(test *testing.T) {
	const bolt = '⚡'
	folder := test.TempDir()
	path := filepath.Join(folder, "Bolt-Regular.ttf")
	if err := os.WriteFile(path, goRegularDrawing(test, bolt), 0o644); err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(Fonts{Folders: []string{folder}})
	if err != nil {
		test.Fatal(err)
	}
	if width := measurer.MeasureText(string(bolt), 16, draw2d.Regular, 1).Width; width <= 0 {
		test.Fatalf("the bolt measures %v: the fallback font was not found", width)
	}
	if err := os.Truncate(path, 0); err != nil {
		test.Fatal(err)
	}
	measurer.MeasureText(string(bolt), 40, draw2d.Regular, 1)
}
