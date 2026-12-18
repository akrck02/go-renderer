package overlay

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay/lucide"
	"github.com/akrck02/go-renderer/scene"
	"golang.org/x/image/font/gofont/goregular"
)

// withFontFolder makes a folder of system fonts for a test, with files of these names and fonts,
// and returns the default fonts with it as their only folder.
func withFontFolder(test *testing.T, files map[string][]byte) Fonts {
	test.Helper()
	folder := test.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	return Fonts{Folders: []string{folder}}
}

func TestAFontNamedForTheScriptIsFound(test *testing.T) {
	icons := readFontFile(test, "lucide/lucide.ttf") // in every build, ownicons too
	fonts := withFontFolder(test, map[string][]byte{"NotoSansSymbols-Regular.ttf": goregular.TTF, "NotoSansLucide-Regular.ttf": icons})
	systemFonts, _ := systemFontsIn(fonts.Folders)
	star, _ := lucide.Codepoint("star")
	if systemFonts.FontFor('λ') == nil {
		test.Fatal("a Greek letter is in the folder's Go font")
	}
	if systemFonts.FontFor(star) == nil {
		test.Fatal("a character of no script is looked for in every font, the last resort")
	}
	if systemFonts.FontFor('中') != nil {
		test.Fatal("no font in the folder has Chinese")
	}
}

func TestTextTheFontsLackIsMeasuredInTheSystemsFont(test *testing.T) {
	fonts := withFontFolder(test, map[string][]byte{"Icons.ttf": readFontFile(test, "lucide/lucide.ttf")})
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	star, _ := lucide.Codepoint("star")
	drawn := measurer.MeasureText(string(star), 16, draw2d.Regular, 1)
	question := measurer.MeasureText("?", 16, draw2d.Regular, 1)
	if drawn.Width == question.Width || drawn.Width <= 0 {
		test.Fatalf("the system's glyph, not a question mark: %v and %v", drawn.Width, question.Width)
	}
	nowhere, err := NewMeasurer(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	if measured := nowhere.MeasureText(string(rune(0xe001)), 16, draw2d.Regular, 1); measured.Width != question.Width {
		test.Fatalf("with no system fonts it is a question mark: %v", measured.Width)
	}
}

// goRegularDrawing is the Go Regular font with one more character in it: its private-use U+F800,
// the last single-character range of its character map before the ligatures, moved to the
// character asked for, which must lie between Go's last symbols (U+266B) and U+F800 to keep the
// map in order. No font on the machine is needed, and the outline drawn is Go's own.
func goRegularDrawing(test *testing.T, character rune) []byte {
	test.Helper()
	const movedCharacter = 0xf800
	font := append([]byte(nil), goregular.TTF...)
	cmap := tableOffset(test, font, "cmap")
	moved := 0
	for index := range int(binary.BigEndian.Uint16(font[cmap+2:])) {
		subtable := cmap + int(binary.BigEndian.Uint32(font[cmap+4+index*8+4:]))
		if binary.BigEndian.Uint16(font[subtable:]) != 4 {
			continue
		}
		segments := int(binary.BigEndian.Uint16(font[subtable+6:])) / 2
		ends, starts := subtable+14, subtable+16+segments*2
		deltas := starts + segments*2
		for segment := range segments {
			end, start := ends+segment*2, starts+segment*2
			if binary.BigEndian.Uint16(font[start:]) != movedCharacter || binary.BigEndian.Uint16(font[end:]) != movedCharacter {
				continue
			}
			binary.BigEndian.PutUint16(font[start:], uint16(character))
			binary.BigEndian.PutUint16(font[end:], uint16(character))
			delta := deltas + segment*2
			binary.BigEndian.PutUint16(font[delta:], binary.BigEndian.Uint16(font[delta:])+uint16(movedCharacter-character))
			moved++
		}
	}
	if moved == 0 {
		test.Fatal("Go Regular has no range of U+F800 alone to move")
	}
	return font
}

// tableOffset is where a table of a TrueType font starts.
func tableOffset(test *testing.T, font []byte, tag string) int {
	test.Helper()
	for index := range int(binary.BigEndian.Uint16(font[4:])) {
		record := font[12+index*16:]
		if string(record[:4]) == tag {
			return int(binary.BigEndian.Uint32(record[8:]))
		}
	}
	test.Fatalf("the font has no %s table", tag)
	return 0
}

// replacedFontChild names the environment variable that makes the test below run its program in
// a process of its own: a crash it causes must not take the other tests down with it.
const replacedFontChild = "OVERLAY_DRAW_WITH_A_FONT_WRITTEN_OVER"

// A system font file can be written over while a program draws with it: a user copying a newer
// version of a font into ~/.local/share/fonts with cp, which empties the file before writing it
// again. The overlay keeps the fallback fonts it found mapped, not copied (fontfiles.MapFile); a
// page of a mapped file past its new end is gone, and reading it faults (SIGBUS), which would kill
// the program unless the read is guarded (fontfiles.ReadMapped). Drawing with a font whose file
// changed may draw wrong, but must not crash.
func TestAFallbackFontFileWrittenOverDoesNotCrashTheProgram(test *testing.T) {
	if runtime.GOOS == "js" {
		test.Skip("the browser starts no processes, and reads font files whole")
	}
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
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{Folders: []string{folder}}))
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

// TestMeasurersOnSeveralGoroutinesShareTheSystemFontsSafely measures, from four goroutines at once,
// each with its own Measurer, characters the Go fonts lack, so every one looks in the system's
// fonts and colour emoji, which all measurers share: an interface library may lay out its windows
// on goroutines of their own. Run under -race it proves the sharing is locked; without it, it
// proves every goroutine measures the same widths.
func TestMeasurersOnSeveralGoroutinesShareTheSystemFontsSafely(test *testing.T) {
	const goroutines, rounds = 4, 20
	const text = "Harbour Ωμέγα жар 港口 😀🚲 ok"
	widths := make([]float32, goroutines)
	var measuring sync.WaitGroup
	for index := range goroutines {
		measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{}))
		if err != nil {
			test.Fatal(err)
		}
		measuring.Go(func() {
			for round := range rounds {
				size := float32(10 + round%4)
				widths[index] = measurer.MeasureText(text, size, draw2d.Medium, 1).Width
			}
		})
	}
	measuring.Wait()
	for index, width := range widths {
		if width != widths[0] || width <= 0 {
			test.Errorf("goroutine %d measured %v, goroutine 0 %v", index, width, widths[0])
		}
	}
}

// A character only a system font has is read from that font's mapped file (fontfiles.MapFile)
// each time it is measured, as an interface's layout does every frame. Once its font is found and
// its glyph is in the atlas, a frame that measures and draws it again allocates nothing.
func TestTextFromAMappedFallbackFontDrawnAgainAllocatesNothing(test *testing.T) {
	const bolt = '⚡'
	fonts := withFontFolder(test, map[string][]byte{"Bolt-Regular.ttf": goRegularDrawing(test, bolt)})
	painter, err := NewPainter(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	var list draw2d.List
	list.Text("Storm ⚡ ahead", 0, 20, 16, draw2d.Regular, white)
	overlay, frame := &scene.Overlay{Drawing: &list}, testFrame()
	frameWithBolt := func() {
		measurer.MeasureText("Storm ⚡ ahead", 16, draw2d.Regular, 1)
		painter.paint(overlay, nil, frame)
	}
	frameWithBolt()
	if width := measurer.MeasureText(string(bolt), 16, draw2d.Regular, 1).Width; width <= 0 {
		test.Fatalf("the bolt measures %v: the fallback font was not found", width)
	}
	if allocations := framesAllocations(frameWithBolt); allocations != 0 {
		test.Errorf("%d frames with a fallback font's character allocated %v times", framesCounted, allocations)
	}
}
