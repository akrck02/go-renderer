package colourfont

import (
	"bytes"
	"encoding/binary"
	"errors"
	"go/parser"
	"go/token"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/overlay/internal/colourfont/colourfonttest"
)

const wave = '🌊'

func TestAColourFontsPictureIsFoundWithItsMetrics(test *testing.T) {
	font, err := Parse(colourfonttest.Font(wave))
	if err != nil {
		test.Fatal(err)
	}
	picture, found := font.Picture(wave)
	if !found || picture.Width != 1 || picture.Height != 1 || picture.Top != 7.0/8 || picture.Advance != 9.0/8 {
		test.Fatalf("the wave, an em square from 7/8 above the baseline: %+v", picture)
	}
	decoded, err := picture.Decode()
	if err != nil {
		test.Fatal(err)
	}
	if red, _, _, _ := decoded.At(1, 1).RGBA(); red != 0xffff {
		test.Fatal("its own colours")
	}
	if _, found := font.Picture('😀'); found {
		test.Fatal("a character the font lacks has no picture")
	}
	if _, err := Parse(colourfonttest.FileOf(map[string][]byte{"cmap": nil})); err == nil {
		test.Fatal("a font without bitmap tables is no colour font")
	}
}

func TestABrokenColourFontIsInvalid(test *testing.T) {
	broken := map[string][]byte{
		"too short":         []byte("short"),
		"no colour tables":  make([]byte, 12),
		"directory too big": {0, 1, 0, 0, 0, 9, 0, 0, 0, 0, 0, 0},
	}
	for name, data := range broken {
		if _, err := Parse(data); !errors.Is(err, invalid) {
			test.Errorf("%s: %v, not %s", name, err, invalid.Name())
		}
	}
}

// A colour glyph's PNG length near 2^31 is refused, not sliced: 4 + length wraps negative where
// int has 32 bits and passes the check against the record's length.
func TestAColourGlyphWithAHugeLengthIsRefused(test *testing.T) {
	record := make([]byte, 5+4+8)
	record[0], record[1], record[4] = 8, 8, 8 // small metrics: an 8 × 8 picture
	binary.BigEndian.PutUint32(record[5:], 0x7FFFFFFF)
	font := &Font{bitmapData: record, strike: bitmapStrike{pixelsPerEm: 8}}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("reading the glyph panicked: %v", recovered)
		}
	}()
	if _, found := font.readPicture(0, 17, nil); found {
		test.Error("a glyph whose PNG runs past the table was read")
	}
}

// The reader knows fonts only: of the module it imports failure alone, so the overlay, or any
// other painter, draws with it and it never leans on what draws.
func TestTheColourFontReaderImportsOnlyFailureOfTheModule(test *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			name := strings.Trim(imported.Path.Value, `"`)
			if strings.HasPrefix(name, "github.com/akrck02/go-renderer/") && name != "github.com/akrck02/go-renderer/failure" {
				test.Errorf("%s imports %s", path, name)
			}
		}
	}
}

// Fonts list their pictures in index subtables of five formats; Android's uses one, others may
// use any. Each format finds every picture, the last as well as the first, with its metrics.
func TestEveryIndexFormatFindsEachPicture(test *testing.T) {
	characters := []rune{'🌊', '🌋', '🌌'}
	wantRed := []uint32{0xffff, 0, 0}
	for indexFormat := uint16(1); indexFormat <= 5; indexFormat++ {
		font, err := Parse(colourfonttest.FontIndexedBy(indexFormat, characters...))
		if err != nil {
			test.Fatalf("format %d: %v", indexFormat, err)
		}
		for index, character := range characters {
			picture, found := font.Picture(character)
			if !found || picture.Width != 1 || picture.Top != 7.0/8 || picture.Advance != 9.0/8 {
				test.Errorf("format %d, picture %d: %+v, found %v", indexFormat, index, picture, found)
				continue
			}
			decoded, err := picture.Decode()
			if err != nil {
				test.Fatalf("format %d, picture %d: %v", indexFormat, index, err)
			}
			if red, green, _, _ := decoded.At(1, 1).RGBA(); red != wantRed[index] || (index == 1) != (green == 0xffff) {
				test.Errorf("format %d, picture %d is another picture's colour", indexFormat, index)
			}
		}
	}
}

// fuzzedCharacters are the characters the fuzzed fonts are built with, and asked for.
var fuzzedCharacters = []rune{'🌊', '🌋', '🌌'}

// FuzzReadingAColourFont reads any file as a colour emoji font, as a font file found on disk may
// hold anything: a file it refuses is invalid, and a font it reads finds each picture inside the
// font's bitmap data, with finite metrics, the same each time it is asked for.
func FuzzReadingAColourFont(f *testing.F) {
	for indexFormat := uint16(1); indexFormat <= 5; indexFormat++ {
		f.Add(colourfonttest.FontIndexedBy(indexFormat, fuzzedCharacters...), fuzzedCharacters[0])
	}
	f.Add(colourfonttest.Font(wave), wave)
	f.Fuzz(func(test *testing.T, data []byte, character rune) {
		font, err := Parse(data)
		if err != nil {
			if !errors.Is(err, invalid) {
				test.Fatalf("a font refused with %v, not %s", err, invalid.Name())
			}
			return
		}
		for _, asked := range append([]rune{character}, fuzzedCharacters...) {
			picture, found := font.Picture(asked)
			again, foundAgain := font.Picture(asked)
			if found != foundAgain || !slices.Equal(picture.png, again.png) {
				test.Fatalf("%U is found differently when asked for again", asked)
			}
			if found {
				checkFuzzedPicture(test, font, picture, asked)
			}
		}
	})
}

// checkFuzzedPicture checks a picture a fuzzed font gave: a PNG of some bytes, lying in the
// font's bitmap data, with metrics that are numbers; its PNG decodes or is refused, never panics.
func checkFuzzedPicture(test *testing.T, font *Font, picture Picture, character rune) {
	test.Helper()
	if len(picture.png) == 0 || len(picture.png) > len(font.bitmapData) {
		test.Fatalf("%U's picture has %d bytes, in bitmap data of %d", character, len(picture.png), len(font.bitmapData))
	}
	for _, metric := range []float32{picture.Left, picture.Top, picture.Width, picture.Height, picture.Advance} {
		if math.IsNaN(float64(metric)) || math.IsInf(float64(metric), 0) {
			test.Fatalf("%U's picture has a metric that is no number: %+v", character, picture)
		}
	}
	_, _ = picture.Decode() // an error is a refusal, which is what a broken picture should get
}

// tableOffset is where a font's table of a tag starts, as its directory says.
func tableOffset(test *testing.T, data []byte, tag string) int {
	test.Helper()
	for index := range int(binary.BigEndian.Uint16(data[4:])) {
		record := 12 + 16*index
		if string(data[record:record+4]) == tag {
			return int(binary.BigEndian.Uint32(data[record+8:]))
		}
	}
	test.Fatalf("the font has no %s table", tag)
	return 0
}

// withNumber is a copy of a font with a 32-bit number written at an offset into one of its tables.
func withNumber(test *testing.T, font []byte, tag string, offset int, number uint32) []byte {
	test.Helper()
	changed := slices.Clone(font)
	binary.BigEndian.PutUint32(changed[tableOffset(test, changed, tag)+offset:], number)
	return changed
}

// parsedWithoutPanic is Parse's error, or a panic turned into a test failure.
func parsedWithoutPanic(test *testing.T, name string, data []byte) error {
	test.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Errorf("%s: reading the font panicked: %v", name, recovered)
		}
	}()
	_, err := Parse(data)
	return err
}

// A colour font's offsets, lengths and counts are 32-bit numbers; where int has 32 bits (the 3DS,
// older phones, GOARCH=386), one past 2³¹ turns negative and a sum of two wraps, so each must be
// refused before it is sliced with. On 64 bits these fonts are invalid; with 32-bit ints each
// panicked: a table whose offset and length overflow together (the input
// FuzzReadingAColourFont found under GOARCH=386, testdata/fuzz/FuzzReadingAColourFont/44fdb586116ff5d3),
// a strike listing 2³²−1 index subtables, a cmap record pointing 16 bytes before its table, and a
// cmap of 2³²−1 groups. It fails under GOARCH=386 until each is checked.
func TestAColourFontsNumbersPastIntsRangeAreRefusedWhereIntHas32Bits(test *testing.T) {
	wholeFont := colourfonttest.Font(wave)
	const strikeIndexCount, cmapFirstRecordOffset, groupCount = 8 + 8, 4 + 4, 12 + 12
	fonts := map[string][]byte{
		"a table past the end": []byte("000000000000000000000000X000"),
		"a strike's count":     withNumber(test, wholeFont, "CBLC", strikeIndexCount, 0xFFFFFFFF),
		"a cmap record":        withNumber(test, wholeFont, "cmap", cmapFirstRecordOffset, 0xFFFFFFF0),
		"a cmap's groups":      withNumber(test, wholeFont, "cmap", groupCount, 0xFFFFFFFF),
	}
	for name, data := range fonts {
		if err := parsedWithoutPanic(test, name, data); !errors.Is(err, invalid) {
			test.Errorf("%s: %v, not %s", name, err, invalid.Name())
		}
	}
}

// A picture's offset is the sum of 32-bit numbers: where its subtable's images start, and the
// pictures' one size times its place among them. Where int has 32 bits a size of 2³¹ is negative,
// and twice it wraps to 0: the third picture would be read where the first one is. Like a 64-bit
// int, the reader must find no picture 2³² bytes into the bitmap data.
func TestAPicturesOffsetPastIntsRangeFindsNoPicture(test *testing.T) {
	font, err := Parse(colourfonttest.FontIndexedBy(2, fuzzedCharacters...))
	if err != nil {
		test.Fatal(err)
	}
	const imageSizeOffset = 8 // after the subtable's header: its formats and where its images start
	const halfOfTwoToThe32 = 1 << 31
	subtable := font.strike.indexArrayStart + int(binary.BigEndian.Uint32(font.strike.indexArray[4:]))
	binary.BigEndian.PutUint32(font.bitmapLookup[subtable+imageSizeOffset:], halfOfTwoToThe32)
	if picture, found := font.Picture(fuzzedCharacters[2]); found {
		test.Errorf("the third picture, 2³² bytes in, was found: %d bytes", len(picture.png))
	}
}

// A PNG's header may say any size, and decoding allocates what it says before reading a pixel: a
// picture wider than its metrics can say is refused before it is decoded, and one as wide as they
// can say is read.
func TestAPictureLargerThanItsMetricsCanSayIsRefused(test *testing.T) {
	for _, width := range []int{largestPictureSide, largestPictureSide + 1} {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, width, 1))); err != nil {
			test.Fatal(err)
		}
		_, err := Picture{png: encoded.Bytes()}.Decode()
		if refused := errors.Is(err, invalid); refused != (width > largestPictureSide) {
			test.Errorf("a picture %d pixels wide: %v", width, err)
		}
	}
}

// tableOf is a copy of a font's table of a tag, as its directory says.
func tableOf(test *testing.T, data []byte, tag string) []byte {
	test.Helper()
	for index := range int(binary.BigEndian.Uint16(data[4:])) {
		record := 12 + 16*index
		if string(data[record:record+4]) == tag {
			offset, length := binary.BigEndian.Uint32(data[record+8:]), binary.BigEndian.Uint32(data[record+12:])
			return slices.Clone(data[offset : offset+length])
		}
	}
	test.Fatalf("the font has no %s table", tag)
	return nil
}

// A font whose picture index (CBLC) or character map is empty, as a directory record of length 0
// leaves it, is invalid, with the package's code.
func TestAColourFontWithAnEmptyIndexOrCharacterMapIsInvalid(test *testing.T) {
	whole := colourfonttest.Font(wave)
	for _, empty := range []string{"CBLC", "cmap"} {
		tables := map[string][]byte{}
		for _, tag := range []string{"CBDT", "CBLC", "cmap"} {
			if tag != empty {
				tables[tag] = tableOf(test, whole, tag)
			}
		}
		if _, err := Parse(colourfonttest.FileOf(tables)); !errors.Is(err, invalid) {
			test.Errorf("with an empty %s: %v, not %s", empty, err, invalid.Name())
		}
	}
}

// Numbers that are no Unicode character (below 0, past U+10FFFF) have no picture.
func TestARuneOutsideUnicodeHasNoPicture(test *testing.T) {
	font, err := Parse(colourfonttest.Font(wave))
	if err != nil {
		test.Fatal(err)
	}
	for _, character := range []rune{-1, 0x110000, math.MaxInt32, wave + 0x110000} {
		if picture, found := font.Picture(character); found {
			test.Errorf("%#x has a picture: %+v", character, picture)
		}
	}
}

// In index formats 1 and 3 a glyph's picture runs from its offset to the next glyph's, and the
// OpenType specification says a glyph whose two offsets are equal has no picture (a gap in the
// range the subtable covers). The reader reads only the first offset, so such a glyph shows the
// next glyph's picture: the second of three characters, given no picture, is drawn blue, as the
// third.
func TestAGlyphWhoseOffsetsAreEqualHasNoPicture(test *testing.T) {
	test.Skip("hunter: a glyph with no picture in index formats 1 and 3 shows the next glyph's (round 330)")
	const bodyStart = 8 + 48 + 8 + 8 // CBLC's header, its strike, the index array, the subtable's header
	characters := []rune{'🌊', '🌋', '🌌'}
	for indexFormat, offsetSize := range map[uint16]int{1: 4, 3: 2} {
		font := colourfonttest.FontIndexedBy(indexFormat, characters...)
		offsets := font[tableOffset(test, font, "CBLC")+bodyStart:]
		copy(offsets[offsetSize:2*offsetSize], offsets[2*offsetSize:3*offsetSize]) // the second glyph ends where it starts
		parsed, err := Parse(font)
		if err != nil {
			test.Fatal(err)
		}
		if _, found := parsed.Picture(characters[1]); found {
			test.Errorf("format %d: a glyph with no picture has one", indexFormat)
		}
		if _, found := parsed.Picture(characters[2]); !found {
			test.Errorf("format %d: the glyph after it lost its picture", indexFormat)
		}
	}
}

// A format 12 group maps a run of characters to glyphs from its first, and glyphs are 16-bit:
// a run from 0xFFFF goes past the last glyph there is. The reader cuts the sum to 16 bits, so
// the third character of a run starting at glyph 0xFFFF becomes glyph 1 and is drawn with another
// character's picture, where the textbook gives it none.
func TestACharacterPastTheLastGlyphHasNoPicture(test *testing.T) {
	test.Skip("hunter: a cmap group past glyph 0xFFFF wraps round to another character's picture (round 330)")
	whole := colourfonttest.Font(wave)
	big := binary.BigEndian
	characterMap := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12}
	subtable := make([]byte, 16+12)
	big.PutUint16(subtable, 12)
	big.PutUint32(subtable[4:], uint32(len(subtable)))
	big.PutUint32(subtable[12:], 1)
	big.PutUint32(subtable[16:], 0x10000)
	big.PutUint32(subtable[20:], 0x10002)
	big.PutUint32(subtable[24:], 0xFFFF)
	font, err := Parse(colourfonttest.FileOf(map[string][]byte{
		"CBDT": tableOf(test, whole, "CBDT"), "CBLC": tableOf(test, whole, "CBLC"), "cmap": append(characterMap, subtable...),
	}))
	if err != nil {
		test.Fatal(err)
	}
	if picture, found := font.Picture(0x10002); found {
		test.Errorf("U+10002, mapped past the last glyph, has a picture: %+v", picture)
	}
}

// Every error colourfont makes carries a code (rules.codedPackages lists it), but Decode hands on
// image/png's own error for a picture that is no PNG, or one cut short after its header: no
// colourfont.invalid, so the error says nothing a program or a person can look up.
func TestAPictureThatIsNoPNGIsInvalid(test *testing.T) {
	test.Skip("hunter: Decode returns image/png's error without the invalid code (round 331)")
	whole, err := Parse(colourfonttest.Font(wave))
	if err != nil {
		test.Fatal(err)
	}
	picture, _ := whole.Picture(wave)
	for name, broken := range map[string][]byte{"no PNG": []byte("not a picture"), "cut after its header": picture.png[:33]} {
		if _, err := (Picture{png: broken}).Decode(); !errors.Is(err, invalid) {
			test.Errorf("%s: %v, not %s", name, err, invalid.Name())
		}
	}
}
