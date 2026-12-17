//go:build ignore

// generate_compositions writes compositions.go: every letter Unicode composes from another
// character and one mark, and every mark's canonical combining class, taken from Unicode's own
// data, so no letter or mark is left out by hand. Go's standard library has no NFC composition, and the project adds no dependencies, so
// the table is made once here. Run it with go generate ./internal/grapheme, which downloads the
// Unicode Character Database files of unicodeVersion from unicode.org.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// unicodeVersion is the version of the Unicode Character Database the table is made from.
const unicodeVersion = "15.1.0"

func main() {
	exclusions, err := excludedCompositions()
	if err != nil {
		fail(err)
	}
	characters, err := databaseLines("UnicodeData.txt")
	if err != nil {
		fail(err)
	}
	pairs, err := canonicalPairs(characters, exclusions)
	if err != nil {
		fail(err)
	}
	classes, err := combiningClasses(characters)
	if err != nil {
		fail(err)
	}
	source, err := format.Source(tableSource(pairs, classes))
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
// with no <tag>) is a base and a mark (Mn, as grapheme.IsMark tells, or a spacing mark, Mc, the
// second half of a two-part vowel sign), less the excluded ones. lines are UnicodeData.txt's.
func canonicalPairs(lines []string, excluded map[rune]bool) ([]composition, error) {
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
		if unicode.In(rune(accent), unicode.Mn, unicode.Mc) && !excluded[rune(composed)] {
			pairs = append(pairs, composition{rune(base), rune(accent), rune(composed)})
		}
	}
	return pairs, nil
}

// combiningClass is a mark's canonical combining class: the order NFC puts marks in.
type combiningClass struct {
	mark  rune
	class uint64
}

// combiningClasses are the characters whose canonical combining class (UnicodeData.txt, field 3)
// is not 0. lines are UnicodeData.txt's; none of them is a range, as no mark is.
func combiningClasses(lines []string) ([]combiningClass, error) {
	var classes []combiningClass
	for _, line := range lines {
		fields := strings.Split(line, ";")
		mark, errMark := strconv.ParseUint(fields[0], 16, 32)
		class, errClass := strconv.ParseUint(fields[3], 10, 8)
		if errMark != nil || errClass != nil {
			return nil, fmt.Errorf("UnicodeData.txt: %q", line)
		}
		if class != 0 {
			classes = append(classes, combiningClass{rune(mark), class})
		}
	}
	return classes, nil
}

// tableSource is the Go source of the tables.
func tableSource(pairs []composition, classes []combiningClass) []byte {
	var source bytes.Buffer
	fmt.Fprintf(&source, "// Code generated by generate_compositions.go from Unicode %s; DO NOT EDIT.\n\n", unicodeVersion)
	source.WriteString("package grapheme\n\n")
	source.WriteString("// compositions are the letters Unicode composes from a character and a combining mark,\n")
	source.WriteString("// by the two: its canonical compositions, as NFC makes them.\n")
	source.WriteString("var compositions = map[[2]rune]rune{\n")
	for _, each := range pairs {
		fmt.Fprintf(&source, "\t{%#x, %#x}: %#x, // %c\n", each.base, each.accent, each.composed, each.composed)
	}
	source.WriteString("}\n\n")
	source.WriteString("// combiningClasses are the canonical combining classes of the marks that have one: NFC puts\n")
	source.WriteString("// the marks after a letter in the order of their classes. A character not here has class 0.\n")
	source.WriteString("var combiningClasses = map[rune]uint8{\n")
	for _, each := range classes {
		fmt.Fprintf(&source, "\t%#x: %d,\n", each.mark, each.class)
	}
	source.WriteString("}\n")
	return source.Bytes()
}
