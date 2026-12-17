package nintendo3ds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A program that hands LoadShader nothing (a file embedded empty) can tell it from a GPU that
// refused the shader only by the code.
func TestAnEmptyShaderBinaryIsInvalidShader(test *testing.T) {
	if err := checkShaderBinary(nil); !errors.Is(err, InvalidShader) {
		test.Errorf("an empty binary gave %v, want InvalidShader", err)
	}
	if err := checkShaderBinary([]byte{1}); err != nil {
		test.Errorf("a binary with bytes gave %v, want none", err)
	}
}

// NewVertexBuffer refuses values that do not make whole vertices before it touches the GPU's
// memory, with a code a program can check.
func TestValuesThatDoNotMakeWholeVerticesAreInvalidVertices(test *testing.T) {
	positionAndColour := []uint8{3, 4}
	cases := []struct {
		values []float32
		sizes  []uint8
	}{
		{make([]float32, 13), positionAndColour}, // one vertex and six values over
		{nil, positionAndColour},                 // no vertex at all
		{make([]float32, 7), nil},                // no attribute to read them as
	}
	for _, sample := range cases {
		if _, err := floatsPerVertex(sample.values, sample.sizes); !errors.Is(err, InvalidVertices) {
			test.Errorf("%d values of sizes %v gave %v, want InvalidVertices", len(sample.values), sample.sizes, err)
		}
	}
	if floats, err := floatsPerVertex(make([]float32, 14), positionAndColour); floats != 7 || err != nil {
		test.Errorf("two whole vertices gave %d floats each and %v, want 7 and none", floats, err)
	}
}

// The binaries in shaders/ are assembled by hand with picasso, which this module's checks do not
// run: a source changed without its binary built again (a uniform renamed in the .v.pica, its
// .shbin still naming the old one) builds and loads, and the renderer then finds no uniform of
// the new name and draws with zeros. Each binary declares the uniforms its source does, each over
// as many registers.
func TestEveryShaderBinaryDeclaresTheUniformsOfItsSource(test *testing.T) {
	sources, err := filepath.Glob("shaders/*.v.pica")
	if err != nil || len(sources) == 0 {
		test.Fatalf("no shader sources: %v", err)
	}
	for _, source := range sources {
		text, err := os.ReadFile(source)
		if err != nil {
			test.Fatal(err)
		}
		assembled, err := os.ReadFile(strings.TrimSuffix(source, ".v.pica") + ".shbin")
		if err != nil {
			test.Fatal(err)
		}
		declared, built := uniformsOfSource(string(text)), uniformsOfBinary(test, assembled)
		if !maps.Equal(declared, built) {
			test.Errorf("%s declares the uniforms %v, its binary %v: assemble it again with picasso", source, declared, built)
		}
	}
}

// uniformDeclaration is a uniform's line in a .v.pica source: its kind, its name and the number
// of registers of an array.
var uniformDeclaration = regexp.MustCompile(`(?m)^\.(?:fvec|ivec|bool)\s+(\w+)(?:\[(\d+)\])?`)

// uniformsOfSource are the uniforms a .v.pica source declares, with how many registers each
// takes.
func uniformsOfSource(text string) map[string]int {
	uniforms := map[string]int{}
	for _, found := range uniformDeclaration.FindAllStringSubmatch(text, -1) {
		registers := 1
		if found[2] != "" {
			registers, _ = strconv.Atoi(found[2]) // the pattern let through digits only
		}
		uniforms[found[1]] = registers
	}
	return uniforms
}

// Where a .shbin's shader (its DVLE part) says its uniforms are, from the DVLE's start: the
// table's offset and its count of entries, then the symbol table's offset. Each entry is the
// offset of its name in the symbol table and its first and last registers (3dbrew.org/wiki/SHBIN).
const (
	uniformTableField  = 0x30
	uniformCountField  = 0x34
	symbolTableField   = 0x38
	uniformEntryLength = 8
)

// uniformsOfBinary are the uniforms a .shbin's first shader declares, with how many registers
// each takes.
func uniformsOfBinary(test *testing.T, assembled []byte) map[string]int {
	test.Helper()
	start := bytes.Index(assembled, []byte("DVLE"))
	if start < 0 || start+symbolTableField+4 > len(assembled) {
		test.Fatal("the binary has no shader (DVLE)")
	}
	field := func(offset int) int { return int(binary.LittleEndian.Uint32(assembled[start+offset:])) }
	table, count, symbols := start+field(uniformTableField), field(uniformCountField), start+field(symbolTableField)
	uniforms := map[string]int{}
	for index := range count {
		entry := assembled[table+index*uniformEntryLength:]
		name := assembled[symbols+int(binary.LittleEndian.Uint32(entry)):]
		first, last := binary.LittleEndian.Uint16(entry[4:]), binary.LittleEndian.Uint16(entry[6:])
		uniforms[string(name[:bytes.IndexByte(name, 0)])] = int(last-first) + 1
	}
	return uniforms
}
