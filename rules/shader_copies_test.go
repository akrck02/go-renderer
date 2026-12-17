package rules

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// sceneShaderSources are the files that hold a scene fragment shader written from another: opengl's
// first, then gles's and metal's, each in its own language.
var sceneShaderSources = []string{"backend/opengl/scene_fragment_shaders.go", "backend/gles/scene_shaders.go", "backend/metal/scene_shaders.go"}

// copiedFormulas start the lines each scene shader repeats from the others: the glow of a glowing
// material at night and the fog over every surface. Each is matched from its start to the end of
// its block.
var copiedFormulas = map[string]string{
	"glow": `color.rgb = max(shadeLit(`,
	"fog":  `fogRange.y > `,
}

// shaderDialect is what differs between the copies only by language or by where a value lives:
// metal reads the frame's values from structs, names vectors by size and hands shadeLit what
// GLSL reads as globals (the side seen, the uniforms, the shadow map).
var shaderDialect = strings.NewReplacer("frame.", "", "draw.", "", ".xyz", "", "float3", "vec3", "float4", "vec4",
	"float(kind)", "kind", "float(draw.kind)", "kind", ", input, front, frame, draw, shadowMap", "")

var spaces = regexp.MustCompile(`\s+`)

// formulaIn is a formula's block in a shader source, from its start to its first closing brace or
// the end of its line, in one dialect and with its spaces collapsed.
func formulaIn(source, start string) (string, bool) {
	at := strings.Index(source, start)
	if at < 0 {
		return "", false
	}
	block := source[at:]
	if end := strings.IndexAny(block, "}"); end >= 0 && strings.Contains(block[:end], "{") {
		block = block[:end]
	} else {
		block, _, _ = strings.Cut(block, "\n")
	}
	return spaces.ReplaceAllString(shaderDialect.Replace(block), " "), true
}

// The scene shaders of opengl, gles and metal are three copies of one shading, each in its own
// language, and nothing but their readers keeps them alike. What each repeats from the others
// must stay the same in all three, so that a scene looks the same wherever it is drawn: gles's
// fog once lost the line that makes translucent water opaque as the fog takes it (hunter q,
// round 206).
func TestTheSceneShadersRepeatTheirSharedFormulasAlike(test *testing.T) {
	for name, start := range copiedFormulas {
		var first string
		for index, path := range sceneShaderSources {
			source, err := os.ReadFile(path)
			if err != nil {
				test.Fatal(err)
			}
			formula, found := formulaIn(string(source), start)
			if !found {
				test.Errorf("%s: no %s formula", path, name)
				continue
			}
			if index == 0 {
				first = formula
				continue
			}
			if formula != first {
				test.Errorf("%s's %s is not %s's:\n%s\n%s", path, name, sceneShaderSources[0], formula, first)
			}
		}
	}
}
