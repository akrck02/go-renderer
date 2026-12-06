package loaders

import (
	"bytes"
	"strings"
	"testing"
)

// Hunter q, round 80: what the .glb fuzz test's seeds (f2eda9d) let the fuzzer reach.

// deepParts are what a .glb's JSON names to reach the loader's deeper paths, each with the path
// it reaches: a fuzzer that only flips bytes seldom writes a whole key the seeds lack.
var deepParts = map[string]string{
	`"indices"`:               "readIndices",
	`"normalized"`:            "normalizeUnsigned and normalizeSigned",
	`"COLOR_0"`:               "readVertexColors",
	`"samplers"`:              "applySampler",
	`"byteStride"`:            "packedValues",
	`"KHR_texture_transform"`: "the transform's apply",
	`"extras"`:                "applyEnvironment, applySky and the other extras",
}

// The fuzz test's seeds are what the fuzzer starts from, so they must be read whole, and between
// them name every part of a file whose reading can go wrong. Seeded so, two million runs of
// FuzzReadingAGLB covered 44% of the package's statements against the tests' 86%: the textured
// seed is refused at its picture ("AAAA" is no PNG), so its sampler is never read, and no seed
// has indices, normalized attributes, vertex colours, strides or extras.
func TestTheGLBFuzzSeedsAreReadAndReachEveryPart(test *testing.T) {
	test.Skip("hunter: the .glb fuzz seeds reach 44% of loaders against the tests' 86%: the textured seed is refused at its picture, so its sampler is never read, and none has indices, normalized attributes, colours, strides or extras (severity 1, new in f2eda9d)")
	var named strings.Builder
	for index, seed := range fuzzSeeds(&testing.F{}) {
		if _, err := ReadScene(bytes.NewReader(glbContainer(seed[0], seed[1]))); err != nil {
			test.Errorf("seed %d is refused: %v", index, err)
		}
		named.Write(seed[0])
	}
	for part, reaches := range deepParts {
		if !strings.Contains(named.String(), part) {
			test.Errorf("no seed names %s, so the fuzzer seldom reaches %s", part, reaches)
		}
	}
}
