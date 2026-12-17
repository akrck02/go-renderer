package gles

import (
	"math"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// lavaSource is a made-up surface in GLSL ES 1.00 that is not water: it glows with its first
// parameter where its data texture is hot, over its second, the crust.
const lavaSource = `
vec4 surfaceShading(vec4 color, vec3 towardsCamera) {
    float heat = texture2D(shadingDataFirst, (worldPosition.xz + 10.0) / 20.0).r;
    return vec4(mix(shadingParameters[1].rgb, shadingParameters[0].rgb, heat), 1.0);
}
`

// The scene program of a shading is the core's prelude and main around the shading's own
// surfaceShading: a source reads the documented inputs and gets the fog and the gamma, and the
// core's water is not in it.
func TestTheLavaShadingsGLSLESSourceJoinsTheSceneProgram(test *testing.T) {
	fake, renderer, lens := newTexturedScene(test)
	lava := &scene.Shading{Name: "lava", Sources: scene.ShadingSources{OpenGLES: lavaSource}}
	lava.Parameters[0] = graphics.Vector{1, 0.25, 0, 1}
	lava.DataTextures[0] = &scene.DataTexture{Columns: 1, Rows: 1, Channels: 1, Values: []float32{1}}
	world := scene.New()
	world.Nodes = append(world.Nodes, triangle(&scene.Material{Shading: lava}, []float32{0, 0, 1, 0, 0, 1}))
	renderer.Draw(world, lens, 640, 480)
	joined := fake.sourcesWith(lavaSource)
	if len(joined) != 1 {
		test.Fatalf("the lava's source is in %d shaders, want the fragment shader alone", len(joined))
	}
	for _, part := range []string{"#version 100\n#define FRAGMENT_STAGE\n", "uniform vec4 shadingParameters[8];", "uniform sampler2D shadingDataFirst;", "float groundHeightBelow(", "gl_FragColor = "} {
		if !strings.Contains(joined[0], part) {
			test.Errorf("the lava's fragment shader lacks %q", part)
		}
	}
	if strings.Contains(joined[0], "shadeWater") {
		test.Error("the lava's fragment shader holds the core's water")
	}
	if built := renderer.shadingProgramOf(lava); built.program == nil {
		test.Errorf("the lava has no program of its own: %v", built.err)
	}
}

// A data texture is sent to the GPU as half floats: each number becomes the nearest one a half
// float holds, so a shading reads what the program wrote, to its precision.
func TestADataTextureIsSentAsTheNearestHalfFloats(test *testing.T) {
	cases := []struct {
		value float32
		bits  uint16
	}{
		{0, 0x0000}, {1, 0x3c00}, {-2, 0xc000}, {0.5, 0x3800}, {65504, 0x7bff},
		{1e6, 0x7c00},                     // past the largest: infinity
		{1.0 / 16777216, 0x0001},          // the smallest subnormal
		{1e-9, 0x0000},                    // below it: zero
		{1 + 1.0/2048 + 1.0/8192, 0x3c01}, // rounded to the nearest
		{float32(math.NaN()), 0x7e00},
		{65530, 0x7c00},           // rounded up past the largest: infinity
		{1.5 / 33554432, 0x0001},  // three quarters of the smallest subnormal: rounded up to it
		{-1.0 / 16777216, 0x8001}, // a subnormal keeps its sign
		{2.75 / 16777216, 0x0003}, // a subnormal rounded to the nearest
		{1.5 / 32768, 0x0300},     // just under the smallest normal: still a subnormal
	}
	for _, each := range cases {
		if bits := halfFloatBits(each.value); bits != each.bits {
			test.Errorf("%v is sent as %#04x, want %#04x", each.value, bits, each.bits)
		}
	}
}

// A shading the program no longer uses has its program and its data texture deleted at a later
// frame, as a mesh let go of has its buffers: a page that makes its shadings again and again (a
// scene opened anew) would otherwise fill the GPU with programs it no longer draws.
func TestAShadingThatIsNoLongerUsedHasItsProgramAndDataTextureFreed(test *testing.T) {
	counter := newGPUCounter()
	renderer := sceneRendererOn(test, counter)
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	drawALavaTriangleOnce(renderer, lens)
	programsLeft := func() int { return counter.made["program"] - counter.deleted["program"] }
	withLava := programsLeft()
	plain := scene.New()
	plain.Nodes = append(plain.Nodes, triangle(&scene.Material{}, nil))
	// the planner forgets the meshes it stopped meeting only every so many frames: draw on
	collectortest.WaitFor(func() bool { return programsLeft() < withLava && counter.deleted["texture"] > 0 },
		func() { renderer.Draw(plain, lens, 640, 480) })
	if programsLeft() != withLava-1 {
		test.Errorf("%d programs are left after the lava was let go of, want %d", programsLeft(), withLava-1)
	}
	if counter.deleted["texture"] == 0 {
		test.Error("the lava's data texture is still on the GPU")
	}
}

// drawALavaTriangleOnce draws a triangle of lava, with a data texture, and lets go of it.
func drawALavaTriangleOnce(renderer *SceneRenderer, lens viewpoint.Lens) {
	lava := &scene.Shading{Name: "lava", Sources: scene.ShadingSources{OpenGLES: lavaSource}}
	lava.DataTextures[0] = &scene.DataTexture{Columns: 1, Rows: 1, Channels: 1, Values: []float32{1}}
	world := scene.New()
	world.Nodes = append(world.Nodes, triangle(&scene.Material{Shading: lava}, nil))
	renderer.Draw(world, lens, 640, 480)
}

// samplerCompiledAway is a device whose compiler dropped shadingDataFirst, as a driver drops a
// sampler its source never reads: the uniform has no location.
type samplerCompiledAway struct{ *gpuCounter }

func (device samplerCompiledAway) UniformLocation(program Program, name string) Uniform {
	if name == "shadingDataFirst" {
		return -1
	}
	return device.gpuCounter.UniformLocation(program, name)
}

// A data texture its shading's source never reads is not uploaded, as the sea skips its tide grid
// here; one it reads is.
func TestADataTextureTheSourceDoesNotReadIsNotUploaded(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	for _, reads := range []bool{true, false} {
		var device Functions = newGPUCounter()
		if !reads {
			device = samplerCompiledAway{newGPUCounter()}
		}
		heat := &scene.DataTexture{Columns: 1, Rows: 1, Channels: 1, Values: []float32{1}}
		lava := &scene.Shading{Name: "lava", Sources: scene.ShadingSources{OpenGLES: lavaSource}}
		lava.DataTextures[0] = heat
		world := scene.New()
		world.Nodes = append(world.Nodes, triangle(&scene.Material{Shading: lava}, nil))
		sceneRendererOn(test, device).Draw(world, lens, 640, 480)
		if uploaded := heat.GPU != nil; uploaded != reads {
			test.Errorf("a source that reads its data texture: %v; uploaded: %v", reads, uploaded)
		}
	}
}

// A data texture is read between its cells and stops at its edges, as a tide's heights rise
// smoothly from cell to cell. Without a filter of its own, OpenGL ES samples a texture with no
// mipmaps as incomplete, so every cell would read zero.
func TestADataTextureIsReadBetweenItsCellsAndClampedAtItsEdges(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	device := &halfFloatSampling{gpuCounter: newGPUCounter(), parameters: map[Enum]int32{}}
	lava := &scene.Shading{Name: "lava", Sources: scene.ShadingSources{OpenGLES: lavaSource}}
	lava.DataTextures[0] = &scene.DataTexture{Columns: 2, Rows: 2, Channels: 1, Values: []float32{0, 1, 1, 0}}
	world := scene.New()
	world.Nodes = append(world.Nodes, triangle(&scene.Material{Shading: lava}, nil))
	sceneRendererOn(test, device).Draw(world, lens, 640, 480)
	want := map[Enum]int32{TextureMinFilter: int32(Linear), TextureMagFilter: int32(Linear),
		TextureWrapS: int32(ClampToEdge), TextureWrapT: int32(ClampToEdge)}
	for name, value := range want {
		if device.parameters[name] != value {
			test.Errorf("the data texture's parameter %#x is %#x, want %#x", name, device.parameters[name], value)
		}
	}
}

// halfFloatSampling is a fake context that keeps the texture parameters set after a half-float
// texture is sent: a data texture's.
type halfFloatSampling struct {
	*gpuCounter
	sentHalfFloats bool
	parameters     map[Enum]int32
}

func (device *halfFloatSampling) SetTextureImage(target Enum, level int, internal Enum, width, height int, format, kind Enum, pixels []byte) {
	device.sentHalfFloats = kind == HalfFloat
	device.gpuCounter.SetTextureImage(target, level, internal, width, height, format, kind, pixels)
}

func (device *halfFloatSampling) SetTextureParameter(target Enum, name Enum, value int32) {
	if device.sentHalfFloats {
		device.parameters[name] = value
	}
	device.gpuCounter.SetTextureParameter(target, name, value)
}
