//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>

// prepareScene sets what every scene frame shares: no face culling, since glTF meshes are not
// all wound the same way (gles culls none either). Depth tests keep the greater value: citro3d
// maps the near plane to 1 and the far one to 0, and clears to 0.
static void prepareScene(void) {
	C3D_CullFace(GPU_CULL_NONE);
	// The first colour stage passes the vertex colour through, and the second passes it on (the
	// overlay changes both).
	C3D_TexEnv* environment = C3D_GetTexEnv(0);
	C3D_TexEnvInit(environment);
	C3D_TexEnvSrc(environment, C3D_Both, GPU_PRIMARY_COLOR, 0, 0);
	C3D_TexEnvFunc(environment, C3D_Both, GPU_REPLACE);
	C3D_TexEnvInit(C3D_GetTexEnv(1));
}
*/
import "C"

import (
	_ "embed"
	"time"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The top screen's size, which frames are planned for.
const (
	ScreenWidth  = 400
	ScreenHeight = 240
)

// waterGridDivisions is how many cells per side the water surface has here.
const waterGridDivisions = 32

//go:embed shaders/scene.shbin
var sceneShaderBinary []byte

//go:embed shaders/baked.shbin
var bakedShaderBinary []byte

//go:embed shaders/bakedtextured.shbin
var bakedTexturedShaderBinary []byte

// SceneRenderer draws a scene.Scene on the top screen in gles's simple form: lit meshes and
// instances, the light of the time of day, fog and translucent water. What a frame draws is
// planned by sceneplan, as on every other platform. The PICA200 cannot draw instances either, so
// each node's instances are merged into one mesh on the processor (wholeForest), again only when
// they change.
//
// Lighting every vertex on the GPU was too slow (30 frames a second for the sample island on a
// New 3DS XL), so meshes are drawn with their light worked out on the processor (bake.go) through
// baked.v.pica. The sky sheen (scene.SimpleSkySheen: today's water), whose reflection depends on
// the camera, and moving nodes (scene.Node's
// Moving), whose light changes as they turn, are shaded on the GPU by scene.v.pica, with the four
// lamps each draw takes: baking a ship again each time it turned took most of a frame with a few
// dozen of them.
type SceneRenderer struct {
	screen       *Screen
	shaded       *Shader // scene.v.pica: what is lit at every vertex on the GPU
	baked        *Shader
	textured     *Shader // baked.v.pica with UVs, for textured materials
	shadedPlaces shadedLocations
	bakedPlaces  bakedLocations
	// texturedPlaces are where the textured shader reads the baked shader's uniforms, and its own
	texturedPlaces   bakedLocations
	texturePlacement int
	textures         *textureStore
	planner          *sceneplan.Planner
	meshes           meshesOnGPU

	// this frame's shading, and the shader its uniforms were last set for
	shading        frameShading
	light          lightKey
	planTime       time.Duration // how long sceneplan took for the last frame (PlanTime)
	bound          *Shader
	frame          sceneplan.Frame
	viewProjection graphics.Matrix // of the eye being drawn, in the PICA200's clip space
	release        releaseOnce
}

// shadedLocations are where scene.v.pica reads each uniform.
type shadedLocations struct {
	viewProjection, camera, sunDirection, sunColour, ambientGround, ambientSpan int
	sheenLight, skyReflection, fogColour, settings, fog                         int
	model, normalMatrix, baseColour, weights, minimumAlpha                      int
	lampPosition, lampColour                                                    int
}

// bakedLocations are where baked.v.pica reads each uniform.
type bakedLocations struct {
	viewProjection, camera, settings, fog, fogColour, model int
}

// NewSceneRenderer loads the scene shaders for drawing on the screen.
func NewSceneRenderer(screen *Screen) (*SceneRenderer, error) {
	shaded, err := LoadShader(sceneShaderBinary)
	if err != nil {
		return nil, err
	}
	baked, err := LoadShader(bakedShaderBinary)
	if err != nil {
		shaded.Free()
		return nil, err
	}
	textured, err := LoadShader(bakedTexturedShaderBinary)
	if err != nil {
		shaded.Free()
		baked.Free()
		return nil, err
	}
	planner := sceneplan.NewPlanner(sceneplan.MergingStore{})
	// 256 × 256 cells of water were 131 072 of the sample island's 160 756 triangles, through the
	// slow full shader; without waves 32 × 32 is enough, fine near the camera for the fog.
	planner.WaterGridDivisions = waterGridDivisions
	renderer := &SceneRenderer{screen: screen, shaded: shaded, baked: baked, textured: textured, textures: newTextureStore(),
		planner: planner, meshes: newMeshesOnGPU()}
	renderer.shadedPlaces = shadedLocations{
		viewProjection: shaded.Uniform("viewProjection"), camera: shaded.Uniform("camera"),
		sunDirection: shaded.Uniform("sunDirection"), sunColour: shaded.Uniform("sunColour"),
		ambientGround: shaded.Uniform("ambientGround"), ambientSpan: shaded.Uniform("ambientSpan"),
		// the assembled scene.shbin still names the sheen's light waterLight: renaming it in
		// scene.v.pica means assembling the shader again with picasso
		sheenLight: shaded.Uniform("waterLight"), skyReflection: shaded.Uniform("skyReflection"),
		fogColour: shaded.Uniform("fogColour"), settings: shaded.Uniform("settings"), fog: shaded.Uniform("fog"),
		model: shaded.Uniform("model"), normalMatrix: shaded.Uniform("normalMatrix"),
		baseColour: shaded.Uniform("baseColour"), weights: shaded.Uniform("weights"),
		minimumAlpha: shaded.Uniform("minimumAlpha"),
		lampPosition: shaded.Uniform("lampPosition"), lampColour: shaded.Uniform("lampColour"),
	}
	renderer.bakedPlaces, renderer.texturedPlaces = bakedLocationsOf(baked), bakedLocationsOf(textured)
	renderer.texturePlacement = textured.Uniform("texturePlacement")
	return renderer, nil
}

// bakedLocationsOf are where a baked shader, textured or not, reads each uniform.
func bakedLocationsOf(shader *Shader) bakedLocations {
	return bakedLocations{
		viewProjection: shader.Uniform("viewProjection"), camera: shader.Uniform("camera"),
		settings: shader.Uniform("settings"), fog: shader.Uniform("fog"),
		fogColour: shader.Uniform("fogColour"), model: shader.Uniform("model"),
	}
}

// PlanTime is how long planning the last frame took on the processor, before citro3d's own
// processing time (ProcessingTime) starts.
func (renderer *SceneRenderer) PlanTime() time.Duration {
	return renderer.planTime
}

// Bakes is how many times a mesh's light has been worked out on the processor since the renderer
// was made: when meshes are new, change, or the light changes.
func (renderer *SceneRenderer) Bakes() int {
	return renderer.meshes.bakes
}

// FrameStatistics describes the last frame drawn (see sceneplan.FrameStatistics), under a name a
// program can write: sceneplan is internal to the module.
type FrameStatistics = sceneplan.FrameStatistics

// Statistics are what the last frame drew; processorTime is how long the program took for it.
func (renderer *SceneRenderer) Statistics(processorTime time.Duration) FrameStatistics {
	return renderer.planner.Statistics(processorTime)
}

// Draw plans and draws a frame of the scene seen by the camera, between BeginFrame and EndFrame
// of the screen: Draw calls them itself.
func (renderer *SceneRenderer) Draw(world *scene.Scene, camera viewpoint.Lens) {
	renderer.DrawStereo(world, camera, 0, 0)
}

// DrawStereo draws a frame for both eyes, which stand separation apart and see what lies at the
// focal distance on the plane of the screen. The frame is planned once, for the camera between
// them. With no separation it draws one picture, as Draw. It begins and ends the frame itself; to
// draw the bottom screen in the same frame, use PaintStereo between BeginFrame and EndFrame.
func (renderer *SceneRenderer) DrawStereo(world *scene.Scene, camera viewpoint.Lens, separation, focalDistance float32) {
	BeginFrame()
	renderer.PaintStereo(world, camera, separation, focalDistance)
	EndFrame()
}

// PaintStereo is DrawStereo inside a frame begun with BeginFrame.
func (renderer *SceneRenderer) PaintStereo(world *scene.Scene, camera viewpoint.Lens, separation, focalDistance float32) {
	frame := renderer.planFrame(world, camera, ScreenWidth, ScreenHeight)
	clear := screenColour(frame.Light.Horizon)
	stereo := false
	if separation > 0 && focalDistance > 0 {
		stereo = renderer.screen.ClearStereo(clear) // clears one picture if it cannot do two
	} else {
		renderer.screen.Clear(clear)
	}
	if !stereo {
		renderer.drawEye(GPUViewProjection(frame.Matrices.ViewProjection), frame)
		return
	}
	for _, eye := range []Eye{LeftEye, RightEye} {
		renderer.screen.DrawOn(eye)
		viewProjection := EyeViewProjection(camera, eye, separation, focalDistance, ScreenWidth, ScreenHeight)
		renderer.drawEye(GPUViewProjection(viewProjection), frame)
	}
}

// PaintOn draws a frame of the scene on either screen, in one picture, inside a frame begun with
// BeginFrame: on the bottom one, the scene can be touched.
func (renderer *SceneRenderer) PaintOn(surface Surface, world *scene.Scene, camera viewpoint.Lens) {
	width, height := surface.size()
	frame := renderer.planFrame(world, camera, width, height)
	surface.clear(screenColour(frame.Light.Horizon))
	renderer.drawEye(GPUViewProjection(frame.Matrices.ViewProjection), frame)
}

// planFrame starts a frame: it lets go of what is no longer drawn, plans the frame for a picture
// of this size, timing it, and works out its shading.
func (renderer *SceneRenderer) planFrame(world *scene.Scene, camera viewpoint.Lens, width, height int) sceneplan.Frame {
	renderer.meshes.nextFrame()
	renderer.textures.nextFrame(renderer.meshes.frames)
	planStart := time.Now()
	frame := renderer.planner.Plan(world, camera, width, height, sceneplan.ShadowSettings{})
	renderer.planTime = time.Since(planStart)
	renderer.frame = frame
	renderer.shading = shadingFor(world.Environment, frame.Light, camera)
	renderer.light = lightKeyOf(renderer.shading)
	return frame
}

// drawEye draws the planned frame with one view-projection.
func (renderer *SceneRenderer) drawEye(viewProjection graphics.Matrix, frame sceneplan.Frame) {
	renderer.viewProjection = viewProjection
	renderer.bound = nil
	C.prepareScene()
	renderer.textures.beginEye()
	renderer.drawCommands(frame.Opaque, frame.View)
	renderer.drawCommands(frame.Transparent, frame.View)
}

// bind makes a shader the one drawing, setting its per-frame uniforms the first time this frame.
func (renderer *SceneRenderer) bind(shader *Shader) {
	if renderer.bound == shader {
		return
	}
	shader.Use()
	renderer.bound = shader
	shading := renderer.shading
	viewProjection := renderer.viewProjection
	if shader == renderer.baked || shader == renderer.textured {
		places := renderer.bakedPlaces
		if shader == renderer.textured {
			places = renderer.texturedPlaces
		}
		SetMatrix(places.viewProjection, viewProjection)
		setVector(places.camera, shading.camera)
		setVector(places.settings, shading.settings)
		setVector(places.fog, shading.fog)
		setVector(places.fogColour, inScreenGamma(shading.fogColour))
		return
	}
	places := renderer.shadedPlaces
	SetMatrix(places.viewProjection, viewProjection)
	setVector(places.camera, shading.camera)
	setVector(places.sunDirection, shading.sunDirection)
	setVector(places.sunColour, shading.sunColour)
	setVector(places.ambientGround, shading.ambientGround)
	setVector(places.ambientSpan, shading.ambientSpan)
	setVector(places.sheenLight, shading.sheenLight)
	setVector(places.skyReflection, shading.skyReflection)
	setVector(places.fogColour, shading.fogColour)
	setVector(places.settings, shading.settings)
	setVector(places.fog, shading.fog)
}

// Release lets go of everything the renderer made in the GPU's memory: its shaders, its meshes'
// bakes and uploads and its textures, for a program that makes another renderer and goes on (a
// menu, then a game). It may be called anywhere, inside a frame or between frames: the memory is
// let go of at the next BeginFrame, once the GPU has finished the frames that read it (see
// releasing). The planner and the frame it planned are let go of at once, so a released renderer
// the program still holds keeps no mesh of its scene from the collector. The renderer must not
// draw again; releasing it again does nothing.
func (renderer *SceneRenderer) Release() {
	if !renderer.release.first() {
		return
	}
	renderer.planner, renderer.frame = nil, sceneplan.Frame{}
	released.add(renderer)
}

// releaseOutsideFrame does nothing: a scene renderer holds no render target of its own.
func (renderer *SceneRenderer) releaseOutsideFrame() {}

// releaseAfterTheGPU lets go of the shaders, meshes and textures, once the GPU has finished
// reading them.
func (renderer *SceneRenderer) releaseAfterTheGPU() {
	renderer.shaded.Free()
	renderer.baked.Free()
	renderer.textured.Free()
	renderer.meshes.releaseAll()
	renderer.textures.releaseAll()
}
