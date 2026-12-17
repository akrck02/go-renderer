package fontfiles

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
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

// FuzzReadingAFontThroughTheMappedReaderAgreesWithItsBytes reads any file as a font collection
// twice: from its bytes in memory, as Parse does, and through mappedReader, as a fallback font
// is read (mappedFont). Both must take or refuse the same collections and the same fonts, and
// each font taken must give the same glyph and the same outline for a character, or a fallback
// font would draw what its file does not hold. Each piece the reader copies is the file's bytes
// there, as io.ReaderAt promises. It starts from the whole Go Regular and from the subset of it
// FuzzParsingAFontFile starts from, in testdata/fuzz.
func FuzzReadingAFontThroughTheMappedReaderAgreesWithItsBytes(f *testing.F) {
	f.Add(goregular.TTF, 'a', int64(0), 16)
	f.Add(collectionOf(goregular.TTF, 2), 'z', int64(12), 4)
	f.Fuzz(func(test *testing.T, data []byte, character rune, offset int64, length int) {
		checkReadingAPiece(test, data, offset, length)
		fromBytes, bytesErr := opentype.ParseCollection(data)
		mapped, mappedErr := opentype.ParseCollectionReaderAt(mappedReader(data))
		if (bytesErr == nil) != (mappedErr == nil) {
			test.Fatalf("read from its bytes: %v; through the mapped reader: %v", bytesErr, mappedErr)
		}
		if bytesErr != nil {
			return
		}
		if fromBytes.NumFonts() != mapped.NumFonts() {
			test.Fatalf("%d fonts from its bytes, %d through the mapped reader", fromBytes.NumFonts(), mapped.NumFonts())
		}
		for index := range fromBytes.NumFonts() {
			checkTheSameFont(test, mapped, data, index, character)
		}
	})
}

// checkTheSameFont checks that the font at index is taken by Parse, from data, exactly when
// mappedFont takes it through the mapped reader, and that both read the same glyph and outline
// for a character.
func checkTheSameFont(test *testing.T, mapped *opentype.Collection, data []byte, index int, character rune) {
	test.Helper()
	fromBytes, err := Parse(data, index)
	throughReader := mappedFont(mapped, data, index)
	if (throughReader != nil) != (err == nil) {
		test.Fatalf("font %d: read from its bytes: %v; taken through the mapped reader: %t", index, err, throughReader != nil)
	}
	if throughReader == nil {
		return
	}
	glyph, outline := glyphOf(fromBytes, character)
	mappedGlyph, mappedOutline := glyphOf(throughReader, character)
	if glyph != mappedGlyph || !slices.Equal(outline, mappedOutline) {
		test.Fatalf("font %d reads another glyph or outline for %U through the mapped reader", index, character)
	}
}

// A font file cut shorter (four bytes off Go Regular's end, so its last table runs past the
// file) is refused by Parse, which reads its bytes, as x/image checks every table against the
// file's length; through mappedReader, as Fallbacks reads it, x/image cannot know the length and
// took it, and found its glyphs, so mappedFont parses its bytes too. A file being written over on
// disk is such a file. Found by FuzzReadingAFontThroughTheMappedReaderAgreesWithItsBytes
// (testdata/fuzz/…/go-regular-subset-cut-short, the minimised form of what it found).
func TestAFontFileCutShorterIsRefusedThroughTheMappedReaderAsFromItsBytes(test *testing.T) {
	const cutOff = 4
	data := goregular.TTF[:len(goregular.TTF)-cutOff]
	if _, err := Parse(data, 0); err == nil {
		test.Fatal("Parse reads a font whose last table runs past its file")
	}
	path := filepath.Join(test.TempDir(), "CutShort.ttf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		test.Fatal(err)
	}
	fonts, release := readFonts(path)
	defer release()
	if len(fonts) != 0 {
		test.Errorf("Fallbacks reads %d fonts from a file Parse refuses", len(fonts))
	}
}

// largestFuzzedPiece is the most bytes a fuzzed read asks for at once.
const largestFuzzedPiece = 1 << 16

// checkReadingAPiece reads a piece of data through mappedReader, as io.ReaderAt promises: the
// bytes at offset, and an error whenever fewer come back than were asked for.
func checkReadingAPiece(test *testing.T, data []byte, offset int64, length int) {
	test.Helper()
	into := make([]byte, min(max(length, 0), largestFuzzedPiece))
	count, err := mappedReader(data).ReadAt(into, offset)
	if count < 0 || count > len(into) || (count < len(into) && err == nil) {
		test.Fatalf("reading %d bytes at %d gave %d, %v", len(into), offset, count, err)
	}
	if count > 0 && !bytes.Equal(into[:count], data[offset:offset+int64(count)]) {
		test.Fatalf("the %d bytes read at %d are not the file's", count, offset)
	}
}

// glyphOf is a font's glyph for a character, 0 when it cannot be read, and the glyph's outline at
// fuzzedFontSize, nil when that cannot be read.
func glyphOf(parsed *opentype.Font, character rune) (sfnt.GlyphIndex, sfnt.Segments) {
	var buffer sfnt.Buffer
	glyph, err := parsed.GlyphIndex(&buffer, character)
	if err != nil {
		return 0, nil
	}
	outline, err := parsed.LoadGlyph(&buffer, glyph, fixed.I(fuzzedFontSize), nil)
	if err != nil {
		return glyph, nil
	}
	return glyph, slices.Clone(outline) // the buffer owns what LoadGlyph gives
}

// A font file that cannot be read is fontfiles.file-not-read, with the system's error under it.
func TestAFileThatCannotBeReadIsFileNotRead(test *testing.T) {
	missing := filepath.Join(test.TempDir(), "Missing.ttf")
	if _, _, err := MapFile(missing); !errors.Is(err, fileNotRead) || !errors.Is(err, os.ErrNotExist) {
		test.Errorf("mapping a missing file gave %v", err)
	}
	if _, _, err := readWhole(missing); !errors.Is(err, fileNotRead) || !errors.Is(err, os.ErrNotExist) {
		test.Errorf("reading a missing file gave %v", err)
	}
}
