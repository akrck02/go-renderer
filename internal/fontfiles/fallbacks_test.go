package fontfiles

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

func TestACharacterIsLookedForInTheFontNamedForItsScript(test *testing.T) {
	for character, words := range map[rune][]string{
		'ب': {"arabic"}, '中': {"cjk", "han", "droidsansfallback"}, 'か': {"cjk", "hiragana", "droidsansfallback"},
		'क': {"devanagari"}, '★': {"symbols", "math"}, 0xe000: nil,
	} {
		if got := scriptNames(character); !equalWords(got, words) {
			test.Errorf("%q: %v, want %v", character, got, words)
		}
	}
}

func equalWords(first, second []string) bool {
	if len(first) != len(second) {
		return false
	}
	for index := range first {
		if first[index] != second[index] {
			return false
		}
	}
	return true
}

func TestThePlainestFontComesFirst(test *testing.T) {
	files := []fontFile{{name: PlainName("NotoSerifArabic-Bold.ttf")}, {name: PlainName("NotoNaskhArabic-Regular.ttf")},
		{name: PlainName("NotoSansArabic-Italic.ttf")}, {name: PlainName("NotoSansArabic-Regular.ttf")}}
	sorted := byPreference(files)
	if sorted[0].name != "notonaskharabicregular" || sorted[1].name != "notosansarabicregular" || sorted[3].name != "notoserifarabicbold" {
		test.Fatalf("regular upright first, a bold serif last: %v", sorted)
	}
	if isFontFile("NotoColorEmoji.ttf") || !isFontFile("NotoSansCJK-Regular.ttc") || isFontFile("fonts.xml") {
		test.Fatal("colour emoji are left out of the fonts drawn in one colour")
	}
}

func TestAFontFilesPlainNameAllocatesOnlyItsText(test *testing.T) {
	PlainName("Warm-up.ttf") // the shared replacer is built on its first use
	allocations := testing.AllocsPerRun(100, func() { PlainName("Noto Sans_Arabic-Bold.ttf") })
	const atMost = 3 // the lower-case name, the plain one and their joining
	if allocations > atMost {
		test.Errorf("a plain name costs %.0f allocations, want at most %d", allocations, atMost)
	}
}

// Finding and reading font files knows nothing of drawing: of the module it imports failure
// alone, so the overlay, or any other painter, finds its fonts with it.
func TestFindingFontFilesImportsOnlyFailureOfTheModule(test *testing.T) {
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
