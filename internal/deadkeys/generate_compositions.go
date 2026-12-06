//go:build ignore

// generate_compositions writes compositions.go: every letter Unicode composes from
// another character and one of the accents dead keys type, taken from Unicode's own data, so no
// letter is left out by hand. Go's standard library has no NFC composition, and the project adds
// no dependencies, so the table is made once here. Run it with go generate ./internal/deadkeys, which
// downloads the Unicode Character Database files of unicodeVersion from unicode.org.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
)

// unicodeVersion is the version of the Unicode Character Database the table is made from.
const unicodeVersion = "15.1.0"

// deadKeyAccents are the combining accents a dead key may stand for, the ones the table composes:
// Android's KeyCharacterMap's own (ACCENT_GRAVE to ACCENT_OGONEK), the horn, and every other its
// sAccentToCombining takes (a turned comma, the Greek breathings, a comma above right, a vertical
// line below, a macron below, a short stroke). Those Unicode composes nothing with add no row.
var deadKeyAccents = []rune{0x300, 0x301, 0x302, 0x303, 0x304, 0x306, 0x307, 0x308, 0x309, 0x30a, 0x30b,
	0x30c, 0x312, 0x313, 0x314, 0x315, 0x31b, 0x323, 0x327, 0x328, 0x329, 0x331, 0x335}

func main() {
	exclusions, err := excludedCompositions()
	if err != nil {
		fail(err)
	}
	pairs, err := canonicalPairs(exclusions)
	if err != nil {
		fail(err)
	}
	source, err := format.Source(tableSource(pairs))
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile("compositions.go", source, 0o644); err != nil {
		fail(err)
	}
}

// fail reports an error and stops: a half-written table must not be kept.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "generate_compositions:", err)
	os.Exit(1)
}

// databaseLines are the lines of one file of the Unicode Character Database, without comments.
func databaseLines(name string) ([]string, error) {
	response, err := http.Get("https://www.unicode.org/Public/" + unicodeVersion + "/ucd/" + name)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", name, response.Status)
	}
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	var lines []string
	for scanner := bufio.NewScanner(bytes.NewReader(content)); scanner.Scan(); {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// excludedCompositions are the characters NFC never composes to: those DerivedNormalizationProps.txt
// marks Full_Composition_Exclusion. That is CompositionExclusions.txt's list, and also the
// characters that decompose to one other (singletons) or to a sequence that starts with a combining
// mark (non-starter decompositions, as U+0344, the dialytika with tonos).
func excludedCompositions() (map[rune]bool, error) {
	lines, err := databaseLines("DerivedNormalizationProps.txt")
	if err != nil {
		return nil, err
	}
	excluded := map[rune]bool{}
	for _, line := range lines {
		codes, property, found := strings.Cut(line, ";")
		if !found || strings.TrimSpace(property) != "Full_Composition_Exclusion" {
			continue
		}
		first, last, err := codeRange(strings.TrimSpace(codes))
		if err != nil {
			return nil, fmt.Errorf("DerivedNormalizationProps.txt: %q", line)
		}
		for code := first; code <= last; code++ {
			excluded[code] = true
		}
	}
	return excluded, nil
}

// codeRange reads a code point or a range of them ("0340" or "0340..0341").
func codeRange(text string) (first, last rune, err error) {
	firstText, lastText, isRange := strings.Cut(text, "..")
	if !isRange {
		lastText = firstText
	}
	start, errStart := strconv.ParseUint(firstText, 16, 32)
	end, errEnd := strconv.ParseUint(lastText, 16, 32)
	if errStart != nil || errEnd != nil {
		return 0, 0, fmt.Errorf("not a code point or a range: %q", text)
	}
	return rune(start), rune(end), nil
}

// composition is a character Unicode composes from a base and a combining accent.
type composition struct{ base, accent, composed rune }

// canonicalPairs are the characters whose canonical decomposition (UnicodeData.txt, field 5,
// with no <tag>) is a base and one of the dead keys' accents, less the excluded ones.
func canonicalPairs(excluded map[rune]bool) ([]composition, error) {
	lines, err := databaseLines("UnicodeData.txt")
	if err != nil {
		return nil, err
	}
	var pairs []composition
	for _, line := range lines {
		fields := strings.Split(line, ";")
		parts := strings.Fields(fields[5])
		if len(parts) != 2 || strings.HasPrefix(parts[0], "<") {
			continue
		}
		composed, errComposed := strconv.ParseUint(fields[0], 16, 32)
		base, errBase := strconv.ParseUint(parts[0], 16, 32)
		accent, errAccent := strconv.ParseUint(parts[1], 16, 32)
		if errComposed != nil || errBase != nil || errAccent != nil {
			return nil, fmt.Errorf("UnicodeData.txt: %q", line)
		}
		if slices.Contains(deadKeyAccents, rune(accent)) && !excluded[rune(composed)] {
			pairs = append(pairs, composition{rune(base), rune(accent), rune(composed)})
		}
	}
	return pairs, nil
}

// tableSource is the Go source of the table.
func tableSource(pairs []composition) []byte {
	var source bytes.Buffer
	fmt.Fprintf(&source, "// Code generated by generate_compositions.go from Unicode %s; DO NOT EDIT.\n\n", unicodeVersion)
	source.WriteString("package deadkeys\n\n")
	source.WriteString("// compositions are the letters Unicode composes from a character and a dead key's accent,\n")
	source.WriteString("// by the two: its canonical compositions, as NFC makes them.\n")
	source.WriteString("var compositions = map[[2]rune]rune{\n")
	for _, each := range pairs {
		fmt.Fprintf(&source, "\t{%#x, %#x}: %#x, // %c\n", each.base, each.accent, each.composed, each.composed)
	}
	source.WriteString("}\n")
	return source.Bytes()
}
