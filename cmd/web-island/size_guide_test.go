//go:build !js

package main

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// webGuide is the guide that tells readers how large the island is and what its size test allows.
const webGuide = "../../docs/4-guides/5-web.md"

// bytesPerMegabyte is the guide's MB: a million bytes, as the size test's limits are written.
const bytesPerMegabyte = 1_000_000

// The web guide repeats the size test's limits to readers who choose a host by them; when the
// limits move (as they did with Go 1.27), the guide must move with them.
func TestTheWebGuideNamesTheLimitsTheSizeTestKeeps(test *testing.T) {
	test.Skip("hunter: the web guide says the test fails past 7 MB or 2 MB compressed; it allows 8 and 2.2 since Go 1.27 (round 230)")
	limits := guideMegabytes(test, `it fails past ([0-9.]+) MB, or ([0-9.]+) MB compressed`)
	most, mostCompressed := float64(islandMostBytes)/bytesPerMegabyte, float64(islandMostCompressedBytes)/bytesPerMegabyte
	if limits[0] != most || limits[1] != mostCompressed {
		test.Errorf("the web guide says the size test fails past %v MB and %v MB compressed; it allows %v and %v",
			limits[0], limits[1], most, mostCompressed)
	}
}

// The web guide tells a reader what the island weighs, twice; both must be what the program
// built as the guide builds it weighs, to the tenth of a megabyte the guide writes.
func TestTheWebGuideGivesTheIslandsSize(test *testing.T) {
	test.Skip("hunter: the web guide gives 6.4 MB (1.8 compressed) and 7.5 MB (2.3 compressed); the island is 7.8 MB, 2.1 compressed (round 230)")
	if testing.Short() {
		test.Skip("builds the island for the browser")
	}
	program, compressed := islandSizes(test)
	claims := [][]float64{
		guideMegabytes(test, `The program is ([0-9.]+) MB.*?compresses it to about ([0-9.]+) MB`),
		guideMegabytes(test, `The island is a ([0-9.]+) MB `+"`"+`\.wasm`+"`"+` file, about ([0-9.]+) MB compressed`),
	}
	for _, claim := range claims {
		if !roundsTo(program, claim[0]) || !roundsTo(compressed, claim[1]) {
			test.Errorf("the web guide gives %v MB, %v MB compressed; the island is %d bytes, %d compressed",
				claim[0], claim[1], program, compressed)
		}
	}
}

// guideMegabytes are the numbers pattern captures in the web guide, its lines joined into one.
func guideMegabytes(test *testing.T, pattern string) []float64 {
	test.Helper()
	guide, err := os.ReadFile(webGuide)
	if err != nil {
		test.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(guide)), " ")
	match := regexp.MustCompile(pattern).FindStringSubmatch(text)
	if match == nil {
		test.Fatalf("the web guide no longer says %q", pattern)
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

// roundsTo tells whether a size in bytes is megabytes, to one decimal.
func roundsTo(size int, megabytes float64) bool {
	return math.Round(float64(size)/bytesPerMegabyte*10) == math.Round(megabytes*10)
}
