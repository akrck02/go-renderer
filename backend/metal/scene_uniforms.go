package metal

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	camera "github.com/akrck02/go-renderer/viewpoint" // the parameters named camera keep their type
)

// The uniform blocks of the scene shaders (scene_shaders.go), byte for byte: every field is four
// bytes, and the matrices and vectors come first so nothing needs padding. Tests check the sizes
// and offsets against the shader's.

type frameUniforms struct {
	projection                graphics.Matrix // Metal clip space
	view                      graphics.Matrix
	lightViewProjection       graphics.Matrix // Metal clip space
	groundDepthViewProjection graphics.Matrix // Metal clip space
	sunDirection              graphics.Vector
	sunColor                  graphics.Vector
	skyColor                  graphics.Vector
	horizonColor              graphics.Vector
	groundColor               graphics.Vector
	fogColor                  graphics.Vector
	cameraPosition            graphics.Vector
	foliageTint               graphics.Vector
	snowColor                 graphics.Vector
	waterShallowColor         graphics.Vector
	levelVariationArea        graphics.Vector
	depthBiasAxis             graphics.Vector // sceneplan.DepthBiasAxis: what a depth bias pulls a surface along
	windDirection             [2]float32
	fogRange                  [2]float32
	groundDepthHeightRange    [2]float32
	unusedPair                [2]float32
	verticalScale             float32
	windStrength              float32
	ambient                   float32
	brightness                float32
	time                      float32
	waveLength                float32
	shadowTexelSize           float32
	shadowNormalOffset        float32
	waterColorDepth           float32
	shoreFadeDepth            float32
	snowLevel                 float32
	snowBlend                 float32
	levelVariationAngle       float32
	shadowsEnabled            int32
	groundDepthAvailable      int32 // 1: the ground depth map was drawn
	snowEnabled               int32
}

type drawUniforms struct {
	model                 graphics.Matrix
	baseColor             graphics.Vector
	sway                  float32
	depthBias             float32
	textured              int32 // 1: the material's texture multiplies its colour
	instanced             int32
	kind                  int32
	textureSampling       int32 // which of the shader's surface samplers: textureSamplingOf
	foliage               int32
	levelVariationEnabled int32
	seaSurface            int32
	lightCount            int32                                       // the point lights this draw takes, up to sceneplan.MaxLightsPerDraw
	alphaCutoff           float32                                     // under it the surface is cut away (scene.Material.AlphaCutoff)
	singleSided           int32                                       // 1: the surface's back is not drawn (scene.Material.DoubleSided false)
	lightPositions        [sceneplan.MaxLightsPerDraw]graphics.Vector // xyz: where, w: the outer radius
	lightColors           [sceneplan.MaxLightsPerDraw]graphics.Vector // rgb: linear colour times intensity, w: the inner radius
	texturePlacement      [4]float32                                  // scale along u and v, then offset along u and v
	fogMakesOpaque        int32                                       // 1: thick fog makes the surface opaque (fogMakesOpaque)
	unused                [3]int32
}

// shadingUniforms are a scene.Shading's parameters, as its Metal source reads them
// (shading.parameters).
type shadingUniforms struct {
	parameters [scene.MaximumShadingParameters]graphics.Vector
}

type skyUniforms struct {
	inverseViewProjection graphics.Matrix // OpenGL convention: the sky works it out from the screen
	starRotation          graphics.Matrix
	cameraPosition        graphics.Vector
	sunDirection          graphics.Vector
	sunColor              graphics.Vector
	skyColor              graphics.Vector
	horizonColor          graphics.Vector
	twilightColor         graphics.Vector
	moonDirection         graphics.Vector
	moonColor             graphics.Vector
	cloudColor            graphics.Vector
	cloudOffset           [2]float32
	windDirection         [2]float32
	time                  float32
	sunVisible            float32
	dayAmount             float32
	twilightAmount        float32
	starDensity           float32
	starBrightness        float32
	starTwinkle           float32
	starDaytimeVisibility float32
	moonRadius            float32
	moonPhase             float32
	cloudCoverage         float32
	cloudSpeed            float32
	cloudScale            float32
	moonEnabled           int32
	dayImageKind          int32
	nightImageKind        int32
}

type constellationUniforms struct {
	viewProjection graphics.Matrix // Metal clip space
	starRotation   graphics.Matrix
	cameraPosition graphics.Vector
	lineColor      graphics.Vector
	visibility     float32
	pointSize      float32
	unused         [2]int32
}

type overlaySizes struct {
	screen, atlas, pictures, unused [2]float32
}

// metalClipSpace turns an OpenGL projection (depth from -1 to 1) into Metal's (depth from 0 to
// 1): the same picture, and the same depths once stored.
func metalClipSpace(projection graphics.Matrix) graphics.Matrix {
	correction := graphics.Identity()
	correction[10], correction[14] = 0.5, 0.5 // z' = z/2 + w/2
	return correction.Multiply(projection)
}

// frameUniformsFor fills what every draw of the main pass shares, as the OpenGL renderer's
// setFrameUniforms, bindForLighting, bindForWater and the level variation do. A light left zero
// is the default one (Environment.Effective), as there.
func frameUniformsFor(environment scene.Environment, frame sceneplan.Frame, camera camera.Lens, seconds float64, shadowsReady bool) frameUniforms {
	environment = environment.Effective()
	light := frame.Light
	uniforms := frameUniforms{
		projection: metalClipSpace(frame.Matrices.Projection), view: frame.Matrices.View,
		sunDirection: light.LightDirection, sunColor: light.LightColor, skyColor: light.SkyLight,
		horizonColor: light.Horizon, groundColor: light.GroundLight, fogColor: light.Fog,
		cameraPosition: camera.Position, foliageTint: environment.FoliageTint,
		depthBiasAxis: sceneplan.DepthBiasAxis(frame.Matrices.View, frame.Matrices.Projection),
		fogRange:      [2]float32{environment.FogNear, environment.FogFar},
		verticalScale: environment.VerticalScale, windStrength: environment.Wind.Strength,
		ambient: environment.Ambient, brightness: light.Brightness, time: float32(seconds),
		waveLength: sceneplan.WaveLengthFor(environment.Water),
	}
	uniforms.windDirection[0], uniforms.windDirection[1] = sceneplan.WindDirection(environment.Wind)
	if snow := environment.Snow; snow != nil {
		uniforms.snowEnabled, uniforms.snowLevel, uniforms.snowColor = 1, snow.Level, snow.Color
		uniforms.snowBlend = max(snow.Blend, 1e-6)
	}
	region := frame.Shadow.Region
	uniforms.lightViewProjection = metalClipSpace(region.LightViewProjection())
	uniforms.shadowTexelSize, uniforms.shadowNormalOffset = region.TexelSize, region.NormalOffset
	uniforms.shadowsEnabled = boolean(shadowsReady)
	if variation := levelVariationOf(environment.Water); variation != nil {
		uniforms.levelVariationArea = graphics.Vector{variation.MinimumX, variation.MinimumZ, variation.MaximumX, variation.MaximumZ}
		uniforms.levelVariationAngle = variation.Angle
	}
	if !frame.GroundDepth.Available {
		return uniforms
	}
	uniforms.groundDepthAvailable = 1
	uniforms.groundDepthViewProjection = metalClipSpace(frame.GroundDepth.Region.ViewProjection)
	uniforms.groundDepthHeightRange = [2]float32{frame.GroundDepth.Region.Top, frame.GroundDepth.Region.Bottom}
	if water := environment.Water; water != nil {
		uniforms.waterShallowColor = sceneplan.ShallowColorOf(water)
		effective := water.Effective()
		uniforms.waterColorDepth, uniforms.shoreFadeDepth = effective.ColorDepth, effective.ShoreFade
	}
	return uniforms
}

// shadowPassUniforms are the shadow pass's: the sun's view, and only what moves the geometry (the
// OpenGL depth program sets nothing else, so the rest stays zero, as it does there).
func shadowPassUniforms(environment scene.Environment, region sceneplan.ShadowRegion, seconds float64) frameUniforms {
	uniforms := frameUniforms{projection: metalClipSpace(region.LightProjection), view: region.LightView,
		verticalScale: environment.Effective().VerticalScale, time: float32(seconds), windStrength: environment.Wind.Strength}
	uniforms.windDirection[0], uniforms.windDirection[1] = sceneplan.WindDirection(environment.Wind)
	return uniforms
}

// casterUniforms are a caster's in the depth-only passes (the sun's shadow map, the seabed): where
// it is and how it sways, with no depth bias, and for a masked material what its cut reads (its
// colour, cutoff and texture), as OpenGL's depth programs set them. The bias pulls a surface
// towards the camera in the main pass; those passes have no camera, as OpenGL's passBias says.
func casterUniforms(command sceneplan.Command) drawUniforms {
	uniforms := drawUniforms{model: command.World, sway: command.Material.Sway}
	uniforms.setMaterial(command.Material, false)
	return uniforms
}

// setMaterial writes how a draw shades its material, in place of any written before: an
// instanced node's batches each take their level's material (sceneplan.Planner.DrawCommand). The main
// pass reads all of it; a depth-only pass (main false) only what the cut reads when the material
// is masked, as casterUniforms says. The sway is not the level's: every level of a command bends
// by the command's material, as on OpenGL, so a far card keeps swaying at the level switch.
func (uniforms *drawUniforms) setMaterial(material *scene.Material, main bool) {
	uniforms.baseColor, uniforms.alphaCutoff = graphics.Vector{}, 0
	uniforms.depthBias, uniforms.kind, uniforms.foliage, uniforms.singleSided, uniforms.fogMakesOpaque = 0, 0, 0, 0, 0
	uniforms.textured, uniforms.textureSampling, uniforms.texturePlacement = 0, 0, [4]float32{}
	if !main && !isMasked(material) {
		return
	}
	uniforms.baseColor, uniforms.alphaCutoff = sceneplan.BaseColorOf(material), material.AlphaCutoff
	if sceneplan.IsTextured(material) {
		uniforms.textured, uniforms.textureSampling = 1, textureSamplingOf(material.Texture)
		uniforms.texturePlacement = sceneplan.TexturePlacement(material)
	}
	if main {
		uniforms.depthBias, uniforms.kind, uniforms.foliage = material.DepthBias, int32(material.Kind), boolean(material.Foliage)
		uniforms.singleSided = boolean(!material.DoubleSided)
		uniforms.fogMakesOpaque = boolean(fogMakesOpaque(material))
	}
}

// fogMakesOpaque tells whether thick fog makes a material opaque: its shading says so when Metal
// draws it with its own source (scene.Shading.OpaqueInFog); the core's water, waterfalls and
// glows, the kinds from 2 on, are.
func fogMakesOpaque(material *scene.Material) bool {
	if hasMetalShading(material) {
		return material.Shading.OpaqueInFog
	}
	return material.Kind >= scene.WaterKind
}

// hasMetalShading tells whether a material carries a shading with a Metal source, which draws it
// with pipelines of its own.
func hasMetalShading(material *scene.Material) bool {
	return material.Shading != nil && material.Shading.Sources.Metal != ""
}

// isMasked tells whether a material is cut under its AlphaCutoff (a leaf or fence card): its
// casters are drawn with the masked depth pipeline, which reads its texture.
func isMasked(material *scene.Material) bool {
	return material.AlphaCutoff > 0
}

// seabedPassUniforms look straight down on the ground, without vertical exaggeration.
func seabedPassUniforms(region sceneplan.GroundDepthRegion) frameUniforms {
	return frameUniforms{projection: metalClipSpace(region.ViewProjection), view: graphics.Identity(), verticalScale: 1}
}

// drawUniformsFor fills a draw of a command's material, as the OpenGL renderer's commandDrawer does.
func drawUniformsFor(command sceneplan.Command, levelVariationActive bool, frameLights []sceneplan.FrameLight) drawUniforms {
	uniforms := drawUniforms{model: command.World, sway: command.Material.Sway,
		levelVariationEnabled: boolean(command.SeaSurface && levelVariationActive), seaSurface: boolean(command.SeaSurface)}
	uniforms.setMaterial(command.Material, true)
	uniforms.lightCount = int32(command.Lights.Count)
	for slot, index := range command.Lights.Indices[:command.Lights.Count] {
		light := &frameLights[index]
		uniforms.lightPositions[slot] = graphics.Vector{light.Position[0], light.Position[1], light.Position[2], light.Outer}
		uniforms.lightColors[slot] = graphics.Vector{light.Color[0], light.Color[1], light.Color[2], light.Inner}
	}
	return uniforms
}

// skyUniformsFor fills the sky dome's, as the OpenGL sky renderer does: its sun is the default
// one when the environment leaves it zero (Environment.Effective).
func skyUniformsFor(environment scene.Environment, light scene.Daylight, camera camera.Lens, inverse graphics.Matrix, seconds float64) skyUniforms {
	environment = environment.Effective()
	sky := environment.Sky
	uniforms := skyUniforms{inverseViewProjection: inverse, starRotation: light.StarRotation,
		cameraPosition: camera.Position, sunDirection: environment.SunDirection.Normalize(), sunColor: environment.SunColor,
		skyColor: light.Zenith, horizonColor: light.Horizon, twilightColor: sky.TwilightColor,
		cloudColor: sceneplan.ColorOrWhite(sky.Clouds.Color), cloudOffset: [2]float32{sky.Clouds.Offset[0], sky.Clouds.Offset[2]},
		time: float32(seconds), sunVisible: light.SunVisible, dayAmount: light.DayAmount, twilightAmount: light.TwilightAmount,
		starDensity: sky.Stars.Density, starBrightness: sky.Stars.Brightness, starTwinkle: sky.Stars.Twinkle,
		starDaytimeVisibility: sky.Stars.DaytimeVisibility, cloudCoverage: sky.Clouds.Coverage,
		cloudSpeed: sky.Clouds.Speed, cloudScale: sceneplan.ScaleOrOne(sky.Clouds.Scale),
		dayImageKind: imageKind(sky.DayImage), nightImageKind: imageKind(sky.NightImage)}
	uniforms.windDirection[0], uniforms.windDirection[1] = sceneplan.WindDirection(environment.Wind)
	if moon := sky.Moon; moon != nil {
		uniforms.moonEnabled, uniforms.moonDirection = 1, light.MoonDirection
		uniforms.moonRadius, uniforms.moonColor, uniforms.moonPhase = moon.AngularSize/2, moon.Color, moon.Phase
	}
	return uniforms
}

// imageKind tells the sky shader whether an image is absent (0), a panorama (1) or a cube (2).
func imageKind(image *scene.SkyImage) int32 {
	switch {
	case image == nil:
		return 0
	case image.IsCube():
		return 2
	default:
		return 1
	}
}

func levelVariationOf(water *scene.Water) *scene.LevelVariation {
	if water == nil {
		return nil
	}
	return water.Variation
}

func boolean(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// textureSamplingOf picks which of the scene shader's six surface samplers reads a texture: its
// wrap (repeat, clamp, mirror) times two, plus one when sharp. Metal's samplers are declared in the
// shader, so each way of reading is one of them.
func textureSamplingOf(texture *scene.Texture) int32 {
	wrap := int32(texture.Wrap)
	if wrap < 0 || wrap > int32(scene.Mirror) {
		wrap = int32(scene.Repeat)
	}
	return 2*wrap + boolean(texture.Sharp)
}
