package fontfiles

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// writeFonts writes font files into a folder, each name with its bytes.
func writeFonts(test *testing.T, folder string, files map[string][]byte) {
	test.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o644); err != nil {
			test.Fatal(err)
		}
	}
}

func TestTheSystemFontIsTheFirstOneFoundWithBothWeights(test *testing.T) {
	folder := test.TempDir()
	nested := filepath.Join(folder, "truetype", "noto")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		test.Fatal(err)
	}
	writeFonts(test, nested, map[string][]byte{"OnlyRegular.ttf": gomono.TTF, "Noto.ttf": goregular.TTF, "NotoBold.ttf": gobold.TTF})
	faces := []systemFace{{"OnlyRegular.ttf", "Missing.ttf"}, {"Noto.ttf", "NotoBold.ttf"}}
	regular, bold, found := interfaceFontsIn([]string{folder}, faces)
	if !found || !bytes.Equal(regular.Data, goregular.TTF) || !bytes.Equal(bold.Data, gobold.TTF) {
		test.Errorf("the fonts found are not Noto's regular and bold")
	}
}

func TestWithoutASystemFontNoneIsFound(test *testing.T) {
	fonts, found := InterfaceFontsIn([]string{test.TempDir()}, "linux")
	if found || fonts.Regular.Data != nil || fonts.Mono.Data != nil {
		test.Errorf("fonts found in an empty folder: %v", fonts)
	}
}

func TestAVariableFontIsReadOnceForBothWeights(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Variable.ttf": goregular.TTF})
	regular, bold, found := interfaceFontsIn([]string{folder}, []systemFace{{"Variable.ttf", "Variable.ttf"}})
	if !found {
		test.Fatal("the variable font is not found")
	}
	if &regular.Data[0] != &bold.Data[0] {
		test.Errorf("the regular and bold weights of one file are two copies in memory")
	}
}

func TestTheSystemMonospacedFontIsTheFirstOneFound(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Second.ttf": gomono.TTF})
	if mono := monoFontIn([]string{folder}, []string{"First.ttf", "Second.ttf"}); !bytes.Equal(mono, gomono.TTF) {
		test.Errorf("the monospaced font read is not the first one found")
	}
	if mono := monoFontIn([]string{folder}, []string{"Missing.ttf"}); mono != nil {
		test.Errorf("a monospaced font %q is read where there is none", mono)
	}
}

// A file named as a font that a painter cannot read (not a font, or one x/image refuses) is
// passed over for the next face on the list: no font is handed out that Parse, which a painter
// reads its fonts with, refuses.
func TestAFontFileAPainterCannotReadIsPassedOver(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Broken.ttf": []byte("not a font"), "Good.ttf": goregular.TTF})
	regular, _, found := interfaceFontsIn([]string{folder}, []systemFace{{"Broken.ttf", "Broken.ttf"}, {"Good.ttf", "Good.ttf"}})
	if !found || !bytes.Equal(regular.Data, goregular.TTF) {
		test.Fatal("the unreadable font was not passed over")
	}
	if _, err := Parse(regular.Data, regular.Index); err != nil {
		test.Fatalf("the font found is refused: %v", err)
	}
}

// collectionOf puts a font file count times in a collection (.ttc), as a system keeps the weights
// of one family in a file: a collection's header, then the font once, each entry pointing at it.
// A collection's table offsets count from the start of the file, so the font's are moved past the
// header.
func collectionOf(fontFile []byte, count int) []byte {
	const collectionHeader, offsetBytes, tableRecordBytes, tableDirectoryHeader = 12, 4, 16, 12
	headerSize := collectionHeader + offsetBytes*count
	collection := binary.BigEndian.AppendUint32([]byte("ttcf"), 0x00010000)
	collection = binary.BigEndian.AppendUint32(collection, uint32(count))
	for range count {
		collection = binary.BigEndian.AppendUint32(collection, uint32(headerSize))
	}
	moved := bytes.Clone(fontFile)
	tables := int(binary.BigEndian.Uint16(moved[4:]))
	for index := range tables {
		offset := moved[tableDirectoryHeader+tableRecordBytes*index+8:]
		binary.BigEndian.PutUint32(offset, binary.BigEndian.Uint32(offset)+uint32(headerSize))
	}
	return append(collection, moved...)
}

// fuzzedFontSize is the size, in pixels, a fuzzed font is asked about, as a painter draws text.
const fuzzedFontSize = 16

// largestFuzzedGlyphPixels is the most pixels a fuzzed font's glyph may cover at fuzzedFontSize to
// be drawn here: a font may declare a glyph thousands of pixels wide, whose mask would take
// gigabytes on a machine shared with other work. Those are told apart by their bounds, read
// without drawing.
const largestFuzzedGlyphPixels = 1 << 20

// FuzzParsingAFontFile reads any file as a font, at any index, as a file named as a font on disk
// may hold anything: Parse gives a font only for an index the file holds, and a font it gives
// answers what a painter asks of it (a glyph, its advance and outline, the kerning, the glyph
// drawn) with a value or an error, never a panic. Besides the whole Go fonts, it starts from
// testdata/fuzz/FuzzParsingAFontFile/go-regular-subset: Go Regular (golang.org/x/image/font/gofont,
// BSD licence) cut down to four glyphs with fontTools' pyftsubset, small enough for the fuzzer to
// change its tables thousands of times a second.
func FuzzParsingAFontFile(f *testing.F) {
	f.Add(goregular.TTF, 0, 'a')
	f.Add(gomono.TTF, 0, '{')
	f.Add(collectionOf(gobold.TTF, 2), 1, 'g')
	f.Fuzz(func(test *testing.T, data []byte, index int, character rune) {
		parsed, err := Parse(data, index)
		if err != nil {
			return // a refusal, which is what a broken file should get
		}
		collection, err := opentype.ParseCollection(data)
		if err != nil || index < 0 || index >= collection.NumFonts() {
			test.Fatalf("font %d was read from a file of %d fonts (%v)", index, collection.NumFonts(), err)
		}
		askLikeAPainter(test, parsed, character)
	})
}

// askLikeAPainter asks a font what a painter asks of a character it draws; an error is a refusal,
// and what it gives must be a size a glyph can have.
func askLikeAPainter(test *testing.T, parsed *opentype.Font, character rune) {
	test.Helper()
	var buffer sfnt.Buffer
	glyph, err := parsed.GlyphIndex(&buffer, character)
	if err != nil {
		return
	}
	size := fixed.I(fuzzedFontSize)
	if advance, err := parsed.GlyphAdvance(&buffer, glyph, size, font.HintingNone); err == nil && advance < 0 {
		test.Errorf("%U's glyph moves the pen back, by %v", character, advance)
	}
	_, _ = parsed.LoadGlyph(&buffer, glyph, size, nil)                // an error is a refusal of a broken outline
	_, _ = parsed.Kern(&buffer, glyph, glyph, size, font.HintingNone) // as above
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: fuzzedFontSize, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return
	}
	defer face.Close()
	bounds, _, found := face.GlyphBounds(character)
	covered := int64(bounds.Max.X.Ceil()-bounds.Min.X.Floor()) * int64(bounds.Max.Y.Ceil()-bounds.Min.Y.Floor())
	if !found || covered > largestFuzzedGlyphPixels {
		return
	}
	face.Glyph(fixed.Point26_6{}, character)
}

// Bytes that are no font, or a font asked for at an index the file has not, are fontfiles.not-a-font.
func TestBytesThatAreNoFontAreNotAFont(test *testing.T) {
	if _, err := Parse([]byte("not a font"), 0); !errors.Is(err, notAFont) {
		test.Errorf("parsing no font gave %v", err)
	}
	if _, err := Parse(goregular.TTF, 3); !errors.Is(err, notAFont) {
		test.Errorf("parsing a font at an index it has not gave %v", err)
	}
}
