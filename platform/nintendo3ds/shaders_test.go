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

// Fog is a smoothstep from the fog's near distance to its far one in every backend's shaders (gles,
// opengl, metal) and in scene.v.pica, the 3DS's shader for what is lit on the GPU. The baked
// shaders, which draw everything that stands still, fog linearly: at a quarter of the way a baked
// mesh is 25 % fog and a moving one beside it 16 %. Each shader that fogs works t² (3 - 2t) out
// between reading how much fog and moving towards the fog's colour.
func TestEveryShaderThatFogsFogsWithASmoothstep(test *testing.T) {
	test.Skip("hunter: baked.v.pica and bakedtextured.v.pica fog linearly (the 3DS guide says so, to save instructions), scene.v.pica and the other backends with a smoothstep (round 341)")
	sources, err := filepath.Glob("shaders/*.v.pica")
	if err != nil || len(sources) == 0 {
		test.Fatalf("no shader sources (%v)", err)
	}
	for _, source := range sources {
		text, err := os.ReadFile(source)
		if err != nil {
			test.Fatal(err)
		}
		block, fogs := fogBlock(string(text))
		if fogs && !strings.Contains(block, "threes") {
			test.Errorf("%s fogs without a smoothstep (no 3 - 2t between how much fog and the fog's colour)", filepath.Base(source))
		}
	}
}

// In gles, opengl and metal thick fog makes a glow opaque, and a shading that asks for it
// (scene.Shading.OpaqueInFog, as the water does): alpha moves towards one by how much fog, so
// what lies behind a translucent glow far away does not show through the fog's colour. Each 3DS
// shader that fogs would then write the colour's alpha between reading the fog's colour and
// giving out the colour; today they fog red, green and blue only, and nothing on the 3DS reads
// OpaqueInFog.
func TestEveryShaderThatFogsMakesWhatAsksOpaqueInThickFog(test *testing.T) {
	test.Skip("hunter: the 3DS's shaders fog only red, green and blue, so a translucent glow or water stays translucent in thick fog, where the other backends make it opaque (round 342)")
	sources, err := filepath.Glob("shaders/*.v.pica")
	if err != nil || len(sources) == 0 {
		test.Fatalf("no shader sources (%v)", err)
	}
	readsFogColour := regexp.MustCompile(`(?m)^\s*mov r\d+\.xyz, fogColour`)
	writesAlpha := regexp.MustCompile(`(?m)^\s*[a-z0-9]+ r\d+(\.[xyz]*w)?,`)
	for _, source := range sources {
		text, err := os.ReadFile(source)
		if err != nil {
			test.Fatal(err)
		}
		if _, fogs := fogBlock(string(text)); !fogs {
			continue
		}
		afterFog := string(text)[readsFogColour.FindStringIndex(string(text))[1]:]
		afterFog = afterFog[:strings.Index(afterFog, "outColour")] // up to the colour's output
		if !writesAlpha.MatchString(afterFog) {
			test.Errorf("%s never moves alpha towards one with the fog", filepath.Base(source))
		}
	}
}

// fogBlock is the part of a shader's source that works out how much fog: from the line after
// the fog is read (mov …, fog) to the line that reads the fog's colour; fogs is false for a shader
// that never reads it.
func fogBlock(source string) (block string, fogs bool) {
	start := regexp.MustCompile(`(?m)^\s*mov r\d+, fog\s*$`).FindStringIndex(source)
	end := regexp.MustCompile(`(?m)^\s*mov r\d+\.xyz, fogColour`).FindStringIndex(source)
	if start == nil || end == nil || end[0] < start[1] {
		return "", false
	}
	return source[start[1]:end[0]], true
}
