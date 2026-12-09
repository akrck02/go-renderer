package fontfiles

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestAMappedFileReadsAsItsContents(test *testing.T) {
	path := filepath.Join(test.TempDir(), "Font.ttf")
	if err := os.WriteFile(path, []byte("every glyph"), 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	if string(data) != "every glyph" {
		test.Errorf("mapped %q", data)
	}
}

func TestAnEmptyFileIsReadRatherThanMapped(test *testing.T) {
	path := filepath.Join(test.TempDir(), "Empty.ttf")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil || len(data) != 0 {
		test.Errorf("an empty file gave %q, %v", data, err)
	}
	release()
}

func TestAMappedFontCostsTheProgramsMemoryNothing(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	path := filepath.Join(test.TempDir(), "Large.ttf")
	const size = 8 << 20
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	runtime.ReadMemStats(&after)
	if grown := after.TotalAlloc - before.TotalAlloc; grown > size/2 {
		test.Errorf("mapping %d bytes allocated %d in the program's memory", len(data), grown)
	}
}

// A font file a program keeps mapped can be cut shorter on disk by any other program; what is
// read of it after must come back as an error, not end the program (q161).
func TestAMappedFileCutShorterReadsAsAnErrorRatherThanACrash(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	path := filepath.Join(test.TempDir(), "Font.ttf")
	const size = 1 << 16
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		test.Fatal(err)
	}
	data, release, err := MapFile(path)
	if err != nil {
		test.Fatal(err)
	}
	defer release()
	if err := os.Truncate(path, 0); err != nil {
		test.Fatal(err)
	}
	if _, err := mappedReader(data).ReadAt(make([]byte, 16), size/2); !errors.Is(err, fileChanged) {
		test.Errorf("reading a page cut off gave %v, not fileChanged", err)
	}
}

// A fallback font is read through mappedReader each time a glyph of it is looked up, measured or
// drawn, so the first draw of characters new to a frame reads it. On desktop and Android, where
// fonts are mapped, that read must cost the frame nothing: ReadAt hands ReadMapped a closure,
// which Go keeps on the stack (TinyGo would not, which platform/nintendo3ds/memory_test.go
// allows only because the 3DS maps no fonts).
func TestReadingNewGlyphsFromAMappedFontAllocatesNothing(test *testing.T) {
	path := filepath.Join(test.TempDir(), "Go-Regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o644); err != nil {
		test.Fatal(err)
	}
	fonts, release := readFonts(path)
	defer release()
	if len(fonts) != 1 {
		test.Fatalf("read %d fonts from one font file", len(fonts))
	}
	const characters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	const size = 16
	var buffer sfnt.Buffer
	next := 0
	readGlyph := func() {
		index, err := fonts[0].GlyphIndex(&buffer, rune(characters[next]))
		if err != nil || index == 0 {
			test.Fatalf("Go Regular has no %q: %v", characters[next], err)
		}
		_, _ = fonts[0].GlyphAdvance(&buffer, index, fixed.I(size), font.HintingNone) // read to measure its cost; the glyph is there
		if _, err := fonts[0].LoadGlyph(&buffer, index, fixed.I(size), nil); err != nil {
			test.Fatal(err)
		}
		next++
	}
	readGlyph() // the buffer grows to the largest glyph once
	if allocations := testing.AllocsPerRun(len(characters)-2, readGlyph); allocations != 0 {
		test.Errorf("reading a glyph not read before allocated %v times", allocations)
	}
}
