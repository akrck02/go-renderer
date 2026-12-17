package metal

import (
	"testing"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The shader's static_asserts check its side; these check the Go side against the same numbers.
func TestUniformBlocksHaveTheShadersSizes(test *testing.T) {
	sizes := map[string][2]uintptr{
		"FrameUniforms":         {unsafe.Sizeof(frameUniforms{}), 496},
		"DrawUniforms":          {unsafe.Sizeof(drawUniforms{}), 272},
		"ShadingUniforms":       {unsafe.Sizeof(shadingUniforms{}), 128},
		"SkyUniforms":           {unsafe.Sizeof(skyUniforms{}), 352},
		"ConstellationUniforms": {unsafe.Sizeof(constellationUniforms{}), 176},
		"OverlaySizes":          {unsafe.Sizeof(overlaySizes{}), 32},
	}
	for name, size := range sizes {
		if size[0] != size[1] {
			test.Errorf("%s is %d bytes in Go, %d in the shader", name, size[0], size[1])
		}
	}
}

// A few offsets after the vectors, where a forgotten field would shift everything that follows.
func TestUniformFieldsSitWhereTheShaderReadsThem(test *testing.T) {
	var frame frameUniforms
	var sky skyUniforms
	var draw drawUniforms
	offsets := map[string][2]uintptr{
		"draw.lightCount":       {unsafe.Offsetof(draw.lightCount), 64 + 16 + 7*4},
		"draw.fogMakesOpaque":   {unsafe.Offsetof(draw.fogMakesOpaque), 64 + 16 + 10*4},
		"draw.lightPositions":   {unsafe.Offsetof(draw.lightPositions), 128},
		"draw.lightColors":      {unsafe.Offsetof(draw.lightColors), 128 + 4*16},
		"draw.texturePlacement": {unsafe.Offsetof(draw.texturePlacement), 128 + 8*16},
		"frame.windDirection":   {unsafe.Offsetof(frame.windDirection), 4*64 + 10*16},
		"frame.verticalScale":   {unsafe.Offsetof(frame.verticalScale), 4*64 + 10*16 + 4*8},
		"frame.shadowsEnabled":  {unsafe.Offsetof(frame.shadowsEnabled), 4*64 + 10*16 + 4*8 + 9*4},
		"sky.cloudOffset":       {unsafe.Offsetof(sky.cloudOffset), 2*64 + 9*16},
		"sky.moonEnabled":       {unsafe.Offsetof(sky.moonEnabled), 2*64 + 9*16 + 2*8 + 13*4},
	}
	for name, offset := range offsets {
		if offset[0] != offset[1] {
			test.Errorf("%s is at byte %d, the shader reads it at %d", name, offset[0], offset[1])
		}
	}
}

func TestMetalClipSpaceKeepsThePictureAndHalvesTheDepthRange(test *testing.T) {
	projection := graphics.PerspectiveOpenGL(0.8, 1.5, 1, 100)
	converted := metalClipSpace(projection)
	for _, depth := range []float32{-1, -10, -100} {
		point := graphics.Vector{2, 3, depth, 1}
		opengl, metal := projection.Apply(point), converted.Apply(point)
		if opengl[0] != metal[0] || opengl[1] != metal[1] || opengl[3] != metal[3] {
			test.Fatalf("x, y and w must not change: %v and %v", opengl, metal)
		}
		openglDepth, metalDepth := opengl[2]/opengl[3], metal[2]/metal[3]
		if difference := metalDepth - (openglDepth*0.5 + 0.5); difference > 1e-6 || difference < -1e-6 {
			test.Errorf("depth %v in OpenGL should be %v in Metal, got %v", openglDepth, openglDepth*0.5+0.5, metalDepth)
		}
	}
}

func TestATexturedDrawTellsTheShaderHowToReadItsTexture(test *testing.T) {
	texture := &scene.Texture{Picture: draw2d.NewBlankImage(8, 8), Wrap: scene.Mirror, Sharp: true}
	material := &scene.Material{Texture: texture, TextureScale: [2]float32{4, 2}, TextureOffset: [2]float32{0.5, 0}}
	uniforms := drawUniformsFor(sceneplan.Command{Material: material}, nil)
	if uniforms.textured != 1 || uniforms.textureSampling != 2*2+1 || uniforms.texturePlacement != [4]float32{4, 2, 0.5, 0} {
		test.Errorf("textured %d, sampler %d, placement %v", uniforms.textured, uniforms.textureSampling, uniforms.texturePlacement)
	}
	if plain := drawUniformsFor(sceneplan.Command{Material: &scene.Material{}}, nil); plain.textured != 0 {
		test.Error("a plain material is drawn textured")
	}
}

// A program may write scene.Scene{} and leave its light unset: OpenGL and gles light it as the
// default environment (Environment.Effective), its ambient and the sky's sun too. Metal must
// show the same frame, so its uniforms are filled from the effective light, not the zeros.
func TestAZeroEnvironmentIsLitAndItsSkyShowsTheSunAsTheDefaultOne(test *testing.T) {
	defaults := scene.DefaultEnvironment()
	frame := frameUniformsFor(scene.Environment{}, sceneplan.Frame{}, viewpoint.Lens{}, 0, false)
	if frame.ambient != defaults.Ambient {
		test.Errorf("a zero environment's ambient is %v; the default one's is %v", frame.ambient, defaults.Ambient)
	}
	sky := skyUniformsFor(scene.Environment{}, scene.Daylight{}, viewpoint.Lens{}, graphics.Identity(), 0)
	if sky.sunDirection != defaults.SunDirection.Normalize() || sky.sunColor != defaults.SunColor {
		test.Errorf("a zero environment's sky has the sun at %v in %v; the default one's is at %v in %v",
			sky.sunDirection, sky.sunColor, defaults.SunDirection.Normalize(), defaults.SunColor)
	}
}

// With ExactLight a program's zeros mean none (a cave with no ambient, a night with no sun), as
// on OpenGL: Metal must not fill them with the default light, and a field set keeps its value.
func TestAnExactLightKeepsItsZerosAndItsValuesOnMetal(test *testing.T) {
	exact := scene.Environment{ExactLight: true, SunColor: graphics.Vector{0.5, 0.5, 0.5, 1}}
	frame := frameUniformsFor(exact, sceneplan.Frame{}, viewpoint.Lens{}, 0, false)
	if frame.ambient != 0 {
		test.Errorf("an exact light with no ambient is lit with ambient %v", frame.ambient)
	}
	sky := skyUniformsFor(exact, scene.Daylight{}, viewpoint.Lens{}, graphics.Identity(), 0)
	if sky.sunDirection != (graphics.Vector{}) || sky.sunColor != exact.SunColor {
		test.Errorf("an exact light's sky has the sun at %v in %v, want none at all in %v", sky.sunDirection, sky.sunColor, exact.SunColor)
	}
	partial := scene.Environment{Ambient: 0.2}
	if frame := frameUniformsFor(partial, sceneplan.Frame{}, viewpoint.Lens{}, 0, false); frame.ambient != 0.2 {
		test.Errorf("an ambient set to 0.2 is drawn as %v", frame.ambient)
	}
	if sky := skyUniformsFor(partial, scene.Daylight{}, viewpoint.Lens{}, graphics.Identity(), 0); sky.sunColor != scene.DefaultEnvironment().SunColor {
		test.Errorf("an environment that sets only its ambient has a sun of %v, want the default one", sky.sunColor)
	}
}

// A river on an orthographic map is drawn with a depth bias so the ground's simpler far versions
// do not hide it. Pulled towards the camera's position, as Metal did, it slid towards the middle
// of the map and shrank; pulled along the camera's axis, as OpenGL and gles pull it, it keeps its
// place and width. The shader reads that axis from the frame (sceneplan.DepthBiasAxis).
func TestAnOrthographicFrameBiasesDepthAlongTheCamerasAxis(test *testing.T) {
	view := graphics.LookAt(graphics.Vector{0, 10, 0, 1}, graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 0, -1, 0})
	matrices := sceneplan.CameraMatrices{View: view, Projection: graphics.OrthographicOpenGL(-10, 10, -10, 10, 1, 100)}
	frame := frameUniformsFor(scene.Environment{}, sceneplan.Frame{Matrices: matrices}, viewpoint.Lens{}, 0, false)
	if axis := frame.depthBiasAxis; axis != (graphics.Vector{0, -1, 0, 1}) {
		test.Errorf("a map seen from above biases depth along %v, want straight down and orthographic (0, -1, 0, 1)", axis)
	}
}

// The sun's shadow map sees the world from elsewhere and is given no camera position, so a
// biased caster pulled towards the camera there would be pulled towards the world's origin and
// cast its shadow out of place. OpenGL draws no bias in its depth-only passes (passBias).
func TestAShadowCasterIsDrawnWithoutItsDepthBias(test *testing.T) {
	command := sceneplan.Command{World: graphics.Identity(), Material: &scene.Material{DepthBias: 0.01, Sway: 0.5}}
	caster := casterUniforms(command)
	if caster.depthBias != 0 || caster.sway != 0.5 || caster.model != command.World {
		test.Errorf("a caster is drawn with %+v, want its model and sway and no depth bias", caster)
	}
}

// A leaf card is a square whose picture is cut under its AlphaCutoff. Drawn whole, it shows and
// casts a square; so its main draw carries the cutoff, and its casters in the shadow and ground depth
// passes carry what the cut reads (colour, cutoff, texture), as OpenGL's depth programs set them.
// A caster that is not masked carries none of it and reads no texture.
func TestAMaskedMaterialIsCutInEveryPass(test *testing.T) {
	leaf := &scene.Material{AlphaCutoff: 0.5, BaseColor: graphics.Vector{1, 1, 1, 0.8},
		Texture: &scene.Texture{Picture: draw2d.NewBlankImage(1, 1)}}
	command := sceneplan.Command{World: graphics.Identity(), Material: leaf}
	if drawn := drawUniformsFor(command, nil); drawn.alphaCutoff != 0.5 {
		test.Errorf("a leaf is drawn with a cutoff of %v, want 0.5", drawn.alphaCutoff)
	}
	caster := casterUniforms(command)
	if caster.alphaCutoff != 0.5 || caster.textured != 1 || caster.baseColor != sceneplan.BaseColorOf(leaf) {
		test.Errorf("a leaf casts with %+v, want its cutoff, colour and texture", caster)
	}
	if plain := casterUniforms(sceneplan.Command{Material: &scene.Material{Texture: leaf.Texture}}); plain.alphaCutoff != 0 || plain.textured != 0 {
		test.Errorf("a plain caster reads %+v, want no cut and no texture", plain)
	}
}

// An instanced node's simpler versions may have materials of their own (a far tree drawn as a cut
// card), and each batch is shaded in its level's (sceneplan.Planner.DrawCommand), as on OpenGL. So the
// uniforms made for the finer material, given the coarser one, must shade as the coarser's in
// every field, in the main pass and as a caster: nothing of how the finer material looks may be
// left behind. Only the sway stays the command's, since every level bends alike, as on OpenGL
// (TestASimplerLevelInItsOwnMaterialSwaysAsTheCommandsMaterialSaysAsOnOpenGL).
func TestABatchsLevelMaterialReplacesTheFinerOnesInTheUniforms(test *testing.T) {
	finer := &scene.Material{BaseColor: graphics.Vector{0.2, 0.6, 0.2, 1}, Sway: 0.5, DepthBias: 0.01, Foliage: true,
		Kind: scene.GlowKind, AlphaCutoff: 0.4, Texture: &scene.Texture{Picture: draw2d.NewBlankImage(1, 1), Sharp: true}}
	coarser := &scene.Material{BaseColor: graphics.Vector{0.4, 0.4, 0.4, 1}, Sway: finer.Sway}
	command := sceneplan.Command{World: graphics.Identity(), Material: finer}
	coarse := command
	coarse.Material = coarser
	drawn := drawUniformsFor(command, nil)
	drawn.setMaterial(coarser, true)
	if want := drawUniformsFor(coarse, nil); drawn != want {
		test.Errorf("a coarser batch is shaded with %+v, want %+v", drawn, want)
	}
	cast := casterUniforms(command)
	cast.setMaterial(coarser, false)
	if want := casterUniforms(coarse); cast != want {
		test.Errorf("a coarser batch casts with %+v, want %+v", cast, want)
	}
}

// glTF's default is single-sided: a material not DoubleSided hides its back faces, as OpenGL and
// gles hide them since a83. The shadow and ground depth passes draw both sides, as OpenGL's depth
// programs do, so a single-sided wall still casts its shadow when the sun is behind it.
func TestOnlyASingleSidedMaterialHidesItsBackAndOnlyInTheMainPass(test *testing.T) {
	command := sceneplan.Command{World: graphics.Identity(), Material: &scene.Material{}}
	if drawn := drawUniformsFor(command, nil); drawn.singleSided != 1 {
		test.Error("a single-sided material shows its back")
	}
	if cast := casterUniforms(command); cast.singleSided != 0 {
		test.Error("a single-sided caster casts only from its front")
	}
	command.Material = &scene.Material{DoubleSided: true}
	if drawn := drawUniformsFor(command, nil); drawn.singleSided != 0 {
		test.Error("a double-sided material hides its back")
	}
}

// OpenGL shades an instanced node's simpler level in the level's own material (SwitchMaterial),
// but bends it with the wind of the command's material, in every pass: its commandDrawer sets
// sway from command.Material (opengl/detail.go). So a tree whose far
// version has a material of its own, with no sway, still sways as its near one does, and does
// not stop at the level switch. Metal must draw it the same.
func TestASimplerLevelInItsOwnMaterialSwaysAsTheCommandsMaterialSaysAsOnOpenGL(test *testing.T) {
	near := &scene.Material{Sway: 0.5}
	far := &scene.Material{BaseColor: graphics.Vector{0.2, 0.4, 0.2, 1}}
	main := drawUniformsFor(sceneplan.Command{Material: near}, nil)
	main.setMaterial(far, true)
	if main.sway != near.Sway {
		test.Errorf("the far level sways %v in the main pass; OpenGL's sways %v", main.sway, near.Sway)
	}
	caster := casterUniforms(sceneplan.Command{Material: near})
	caster.setMaterial(far, false)
	if caster.sway != near.Sway {
		test.Errorf("the far level's shadow sways %v; OpenGL's sways %v", caster.sway, near.Sway)
	}
}

// Thick fog makes a surface opaque when its shading says so; drawn by the core's pipelines,
// as the core's glows are, which is also how a shading that failed to build is fogged, as
// OpenGL fogs one its program could not build.
func TestFogMakesASurfaceOpaqueAsThePipelinesThatDrawItSay(test *testing.T) {
	cases := []struct {
		name              string
		material          *scene.Material
		drawnByItsShading bool
		opaque            bool
	}{
		{"a lit material", &scene.Material{}, false, false},
		{"the core's glow", &scene.Material{Kind: scene.GlowKind}, false, true},
		{"a shading opaque in fog", &scene.Material{Shading: &scene.Shading{OpaqueInFog: true}}, true, true},
		{"a shading clear in fog, of a glow", &scene.Material{Kind: scene.GlowKind, Shading: &scene.Shading{}}, true, false},
		{"a glow whose shading failed", &scene.Material{Kind: scene.GlowKind, Shading: &scene.Shading{}}, false, true},
		{"a shading opaque in fog that failed", &scene.Material{Shading: &scene.Shading{OpaqueInFog: true}}, false, false},
	}
	for _, each := range cases {
		if opaque := fogMakesOpaque(each.material, each.drawnByItsShading); opaque != each.opaque {
			test.Errorf("%s: opaque in fog %v, want %v", each.name, opaque, each.opaque)
		}
	}
}
