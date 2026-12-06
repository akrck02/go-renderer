package colourfont

import (
	"encoding/binary"
	"errors"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/internal/colourfont/colourfonttest"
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

// Hunter q, round 43: what wraps where int has 32 bits.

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
