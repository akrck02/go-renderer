//go:build !js

package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// webGuide is the guide that tells readers how large the island is and what its size test allows;
// fontsGuide tells what the built-in fonts and icons cost a page.
const (
	webGuide   = "../../docs/4-guides/5-web.md"
	fontsGuide = "../../docs/4-guides/17-text-and-fonts.md"
)

// bytesPerMegabyte is the guide's MB: a million bytes, as the size test's limits are written.
const bytesPerMegabyte = 1_000_000

// The web guide repeats the size test's limits to readers who choose a host by them; when the
// limits move (as they did with Go 1.27), the guide must move with them.
func TestTheWebGuideNamesTheLimitsTheSizeTestKeeps(test *testing.T) {
	limits := guideNumbers(test, webGuide, `it fails past ([0-9.]+) MB, or ([0-9.]+) MB compressed`)
	most, mostCompressed := float64(islandMostBytes)/bytesPerMegabyte, float64(islandMostCompressedBytes)/bytesPerMegabyte
	if limits[0] != most || limits[1] != mostCompressed {
		test.Errorf("the web guide says the size test fails past %v MB and %v MB compressed; it allows %v and %v",
			limits[0], limits[1], most, mostCompressed)
	}
}

// The web guide tells a reader what the island weighs, twice; both must be what the program
// built as the guide builds it weighs, give or take the tenth of a megabyte the guide writes.
func TestTheWebGuideGivesTheIslandsSize(test *testing.T) {
	if testing.Short() {
		test.Skip("builds the island for the browser")
	}
	program, compressed := islandSizes(test)
	claims := [][]float64{
		guideNumbers(test, webGuide, `The program is ([0-9.]+) MB.*?compresses it to about ([0-9.]+) MB`),
		guideNumbers(test, webGuide, `The island is a ([0-9.]+) MB `+"`"+`\.wasm`+"`"+` file, about ([0-9.]+) MB compressed`),
	}
	for _, claim := range claims {
		if !roundsTo(program, claim[0]) || !roundsTo(compressed, claim[1]) {
			test.Errorf("the web guide gives %v MB, %v MB compressed; the island is %d bytes, %d compressed",
				claim[0], claim[1], program, compressed)
		}
	}
}

// guideNumbers are the numbers pattern captures in a guide, its lines joined into one.
func guideNumbers(test *testing.T, path, pattern string) []float64 {
	test.Helper()
	guide, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(guide)), " ")
	match := regexp.MustCompile(pattern).FindStringSubmatch(text)
	if match == nil {
		test.Fatalf("%s no longer says %q", path, pattern)
	}
	var numbers []float64
	for _, captured := range match[1:] {
		number, err := strconv.ParseFloat(captured, 64)
		if err != nil {
			test.Fatal(err)
		}
		numbers = append(numbers, number)
	}
	return numbers
}

// guideMegabytesSlack is how far a guide's size, given to one decimal, may be from a build's: the
// same program weighs a few kilobytes more or less on another machine (the CI's 8.55 MB against a
// computer's 8.56), and a size near a rounding edge would otherwise fail on one and pass on the other.
const guideMegabytesSlack = 0.1

// roundsTo tells whether a size in bytes is the guide's megabytes, give or take one decimal.
func roundsTo(size int, megabytes float64) bool {
	return math.Abs(float64(size)/bytesPerMegabyte-megabytes) <= guideMegabytesSlack
}

// The guides tell a reader what the smallfonts tag saves a page, in the island's and the emoji
// page's sizes and in what the fonts and icons cost; each is what the programs built with and
// without the tags weigh, give or take a tenth of a megabyte, or to within 2 % for the kilobytes.
func TestTheGuidesGiveWhatTheFontTagsSaveAPage(test *testing.T) {
	if testing.Short() {
		test.Skip("builds the island and the emoji page for the browser, with and without the font tags")
	}
	whole, cut := wasmSizes(test, ".", ""), wasmSizes(test, ".", "smallfonts")
	emojiWhole, emojiCut := wasmSizes(test, "../web-emoji", ""), wasmSizes(test, "../web-emoji", "smallfonts")
	noIcons := wasmSizes(test, ".", "ownicons")
	megabytes := []struct {
		claim []float64
		sizes []int
	}{
		{guideNumbers(test, webGuide, `without it, the program is ([0-9.]+) MB \(([0-9.]+) MB compressed\)`), []int{whole.program, whole.compressed}},
		{guideNumbers(test, webGuide, `from ([0-9.]+) MB instead of ([0-9.]+)`), []int{emojiCut.program, emojiWhole.program}},
		{guideNumbers(test, fontsGuide, `goes from ([0-9.]+) MB compressed to ([0-9.]+) MB`), []int{whole.compressed, cut.compressed}},
	}
	for _, each := range megabytes {
		for index, size := range each.sizes {
			if !roundsTo(size, each.claim[index]) {
				test.Errorf("a guide gives %v MB where the program is %d bytes", each.claim[index], size)
			}
		}
	}
	kilobytes := guideNumbers(test, fontsGuide, `about ([0-9]+) KB of a web page's compressed download, the icon font alone ([0-9]+) KB`)
	for index, size := range []int{whole.compressed - cut.compressed, whole.compressed - noIcons.compressed} {
		if math.Abs(float64(size)/bytesPerKilobyte-kilobytes[index]) > kilobytes[index]*kilobytesTolerance {
			test.Errorf("the fonts guide gives %v KB where the difference is %d bytes", kilobytes[index], size)
		}
	}
}

// bytesPerKilobyte is the guides' KB, and kilobytesTolerance how far an "about" may be from it.
const (
	bytesPerKilobyte   = 1_000
	kilobytesTolerance = 0.02
)

// wasmSize is a page's program in bytes, and compressed as a host compresses it.
type wasmSize struct{ program, compressed int }

// wasmSizes builds a page's program, a folder beside the island's, for the browser with the tags,
// and weighs it.
func wasmSizes(test *testing.T, folder, tags string) wasmSize {
	test.Helper()
	output := filepath.Join(test.TempDir(), "page.wasm")
	build := exec.Command("go", "build", "-tags", tags, "-o", output, ".")
	build.Dir, build.Env = folder, append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if printed, err := build.CombinedOutput(); err != nil {
		test.Fatalf("building %s with %q: %v\n%s", folder, tags, err, printed)
	}
	program, err := os.ReadFile(output)
	if err != nil {
		test.Fatal(err)
	}
	return wasmSize{program: len(program), compressed: compressedSize(test, program)}
}
