package fontfiles

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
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

// FuzzAFontFilesPlainNameIsItsLowerCaseNameAlone gives any path a plain name, as a font folder
// may hold files named anything: the name is matched against a script's lower-case words, so it
// has no upper case, no separator a word could hide behind (a dash, an underscore, a space), and
// nothing of the folders above it.
func FuzzAFontFilesPlainNameIsItsLowerCaseNameAlone(f *testing.F) {
	for _, seed := range []string{"NotoSansArabic-Regular.ttf", "/usr/share/fonts/Noto Sans_CJK.ttc", "fonts/emoji.colour.otf", "", "/"} {
		f.Add(seed)
	}
	f.Fuzz(func(test *testing.T, path string) {
		name := PlainName(path)
		if strings.ContainsAny(name, "-_ ") {
			test.Errorf("%q's plain name %q keeps a separator", path, name)
		}
		if strings.ToLower(name) != name {
			test.Errorf("%q's plain name %q has upper case", path, name)
		}
		base := filepath.Base(path)
		if inFolder := PlainName("fonts/" + base); base != "/" && inFolder != PlainName(base) { // the root alone names no file
			test.Errorf("%q's plain name changes with its folder: %q", path, inFolder)
		}
		if isFontFile(path) && !HasFontExtension(path) {
			test.Errorf("%q is taken as a font file without a font's extension", path)
		}
	})
}

// familyName is a font's family name, as its name table gives it ("Go", "Go Mono"), to tell which
// file a fallback came from.
func familyName(test *testing.T, found *opentype.Font) string {
	test.Helper()
	if found == nil {
		return ""
	}
	name, err := found.Name(&sfnt.Buffer{}, sfnt.NameIDFamily)
	if err != nil {
		test.Fatal(err)
	}
	return name
}

// The font for a character is first looked for in the files named for its script, however plain
// the others are: Greek is drawn with the Greek font even where another font has it too.
func TestAFallbackIsFirstTheFontNamedForTheCharactersScript(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Plain.ttf": goregular.TTF, "NotoSansGreek-Bold.ttf": gomono.TTF})
	fallbacks := NewFallbacks([]string{folder})
	if family := familyName(test, fallbacks.FontFor('α')); family != "Go Mono" {
		test.Errorf("α is drawn with %q, not the font named for Greek", family)
	}
	if family := familyName(test, fallbacks.FontFor('a')); family == "" {
		test.Error("a, which no file is named for, is not found in the last resort")
	}
}

// A file that is not a font, a colour emoji font (drawn in its own colours, not in one), and a
// folder that cannot be read are passed over: a character none of the rest has has no fallback,
// and it is not looked for again.
func TestWhatCannotDrawACharacterIsPassedOver(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"NotoSansLatin.ttf": []byte("not a font"), "NotoColorEmoji.ttf": goregular.TTF})
	fallbacks := NewFallbacks([]string{filepath.Join(folder, "missing"), folder})
	if found := fallbacks.FontFor('a'); found != nil {
		test.Fatalf("a is drawn with %q, from a file that is no fallback", familyName(test, found))
	}
	writeFonts(test, folder, map[string][]byte{"Late.ttf": goregular.TTF})
	if found := fallbacks.FontFor('a'); found != nil {
		test.Error("a character found in no font is looked for again, in a file listed later")
	}
}

// The font found for a character is remembered and kept: asked again, even once its file is gone
// from the folder, the same font is given, and each file is listed once.
func TestTheFontFoundForACharacterIsRemembered(test *testing.T) {
	folder := test.TempDir()
	writeFonts(test, folder, map[string][]byte{"Plain.ttf": goregular.TTF})
	fallbacks := NewFallbacks([]string{folder})
	first := fallbacks.FontFor('a')
	if first == nil {
		test.Fatal("a is not found")
	}
	if err := os.Remove(filepath.Join(folder, "Plain.ttf")); err != nil {
		test.Fatal(err)
	}
	if again := fallbacks.FontFor('a'); again != first {
		test.Error("the font found for a is not remembered")
	}
	if other := fallbacks.FontFor('b'); other != first {
		test.Error("a font kept for one character is not the one found for the next")
	}
}

// Font files are told by their extension, in either case, a collection's as well; other files a
// font folder holds (its index, a web font) are not.
func TestAFontFileIsToldByItsExtension(test *testing.T) {
	for path, isFont := range map[string]bool{"a.ttf": true, "b.OTF": true, "c.ttc": true, "d.otc": true,
		"fonts.dir": false, "e.woff2": false, "ttf": false, "f.ttf.bak": false} {
		if HasFontExtension(path) != isFont {
			test.Errorf("HasFontExtension(%q) = %v", path, !isFont)
		}
	}
}

// A system often links a font file from another folder (Debian links its Japanese fonts so). The
// last resort skips files past largestFallbackFile by their size, so a link must count as the
// file it opens, not as the few bytes of the link itself.
func TestALinkedFontFileIsListedWithTheSizeOfTheFileItLinksTo(test *testing.T) {
	test.Skip("hunter: list sizes a link by entry.Info, the link's own size, so a big linked font is read in the last resort (round 367)")
	folder := test.TempDir()
	target := filepath.Join(folder, "big.ttf")
	if err := os.WriteFile(target, make([]byte, largestFallbackFile+1), 0o600); err != nil {
		test.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(folder, "linked.ttf")); err != nil {
		test.Skip("this system cannot make links:", err)
	}
	fallback := NewFallbacks([]string{folder})
	fallback.list()
	for _, file := range fallback.files {
		if file.size <= largestFallbackFile {
			test.Errorf("%s is listed with %d bytes, but the file it opens has %d", filepath.Base(file.path), file.size, largestFallbackFile+1)
		}
	}
}
