package metal

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Metal -framework QuartzCore
#include <stdlib.h>
#include "scene_darwin.h"
*/
import "C"

import (
	"image"
	"image/draw"
	"time"
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	camera "github.com/akrck02/go-renderer/viewpoint" // the parameters named camera keep their type
)

// SceneRenderer draws a scene.Scene through Metal: the same frame as the OpenGL scene renderer
// (sceneplan decides what to draw; the shaders are a faithful translation), with its sky, water,
// shadows, levels of detail, instancing and overlay. Meshes and instances are uploaded once and
// kept on the GPU, again only when they change. Create and use it on the main thread.
type SceneRenderer struct {
	Shadows    ShadowSettings
	Profiling  bool            // measure the GPU time of each frame (waits for the GPU every frame)
	Statistics FrameStatistics // the last frame drawn
	// OverlayScale is how many framebuffer pixels make one pixel of the overlay (labels, header,
	// notices): 2 on a high-density screen, so they keep their size; 0 = 1.
	OverlayScale float32

	device    unsafe.Pointer
	planner   *sceneplan.Planner
	pipelines struct {
		scene                                                                         scenePipelines // the core's surface
		depthOnly, depthMasked, sky, constellationLines, constellationPoints, overlay unsafe.Pointer
	}
	depthStates struct {
		drawing, blended, shadow, overlay unsafe.Pointer
	}
	shadowMap        unsafe.Pointer
	shadowResolution int32
	seabedMap        unsafe.Pointer
	maskedDepthInUse bool // the masked depth pipeline is in use in the depth-only pass being drawn
	placeholders     struct{ panorama, cube, levelVariation, shadingData, instances, uvs unsafe.Pointer }
	noShading        shadingUniforms // what the core's pipelines read where a shading's parameters go
	texels           []float32       // a data texture's texels on their way to the GPU, reused
	textures         *textureStore
	constellations   *constellationBuffer
	collected        *collectedCopies // what the scene objects the program let go of held on the GPU
	overlay          overlayLayer
	// capturing draws frames into an off-screen picture (captured) instead of the window.
	capturing bool
	captured  *image.NRGBA
	drawer    commandDrawer // what the planner's walk draws through
}

// seabedResolution is the texels per side of the seabed map, as in the OpenGL renderer.
const seabedResolution = 2048

// NewSceneRenderer puts a Metal layer in a window made with no OpenGL context and prepares the
// shaders, the shadow and seabed maps; the overlay's text is drawn in fonts (overlay.Fonts{} for
// the default ones).
func NewSceneRenderer(window *glfw.Window, vsync bool, fonts overlay.Fonts) (*SceneRenderer, error) {
	var problem *C.char
	device := C.sceneDeviceCreate(window.GetCocoaWindow(), C.int(boolean(vsync)), &problem)
	if device == nil {
		return nil, takeFailure(problem)
	}
	painter, err := overlay.NewPainter(fonts)
	if err != nil {
		return nil, err
	}
	renderer := &SceneRenderer{device: device, Shadows: DefaultShadowSettings(), overlay: overlayLayer{painter: painter}, collected: newCollectedCopies()}
	renderer.planner = sceneplan.NewPlanner(metalBatches{renderer})
	if err := renderer.preparePipelines(); err != nil {
		renderer.Close()
		return nil, err
	}
	renderer.prepareTextures()
	renderer.prepareSurfaceTextures()
	return renderer, nil
}

// takeFailure turns a message from the Objective-C side into an error, freeing it.
func takeFailure(problem *C.char) error {
	defer C.free(unsafe.Pointer(problem))
	return failure.Wrap(Unavailable, C.GoString(problem), nil)
}

func (renderer *SceneRenderer) preparePipelines() error {
	source := C.CString(sceneShaderSource)
	defer C.free(unsafe.Pointer(source))
	var problem *C.char
	library := C.sceneLibraryCreate(renderer.device, source, &problem)
	if library == nil {
		return takeFailure(problem)
	}
	defer C.sceneRelease(library)
	pipelines := &renderer.pipelines
	for _, wanted := range []struct {
		into             *unsafe.Pointer
		vertex, fragment string
		blending         C.int
	}{
		{&pipelines.scene.opaque, "sceneVertex", "sceneFragment", C.sceneBlendNone},
		{&pipelines.scene.blended, "sceneVertex", "sceneFragment", C.sceneBlendAlpha},
		{&pipelines.scene.additive, "sceneVertex", "sceneFragment", C.sceneBlendAdditive},
		{&pipelines.depthOnly, "sceneVertex", "", C.sceneBlendNone},
		{&pipelines.depthMasked, "sceneVertex", "maskedDepthFragment", C.sceneBlendNoColour},
		{&pipelines.sky, "skyVertex", "skyFragment", C.sceneBlendNone},
		{&pipelines.constellationLines, "constellationVertex", "constellationLineFragment", C.sceneBlendAlpha},
		{&pipelines.constellationPoints, "constellationVertex", "constellationPointFragment", C.sceneBlendAlpha},
		{&pipelines.overlay, "overlayVertex", "overlayFragment", C.sceneBlendOverlay},
	} {
		pipeline, err := renderer.makePipeline(library, wanted.vertex, wanted.fragment, wanted.blending)
		if err != nil {
			return err
		}
		*wanted.into = pipeline
	}
	states := &renderer.depthStates
	states.drawing = C.sceneDepthStateCreate(renderer.device, C.sceneCompareLessEqual, 1)
	states.blended = C.sceneDepthStateCreate(renderer.device, C.sceneCompareLessEqual, 0)
	states.shadow = C.sceneDepthStateCreate(renderer.device, C.sceneCompareLess, 1)
	states.overlay = C.sceneDepthStateCreate(renderer.device, C.sceneCompareAlways, 0)
	return nil
}

// makePipeline makes a pipeline; an empty fragment name makes one that draws only depth.
func (renderer *SceneRenderer) makePipeline(library unsafe.Pointer, vertex, fragment string, blending C.int) (unsafe.Pointer, error) {
	vertexName := C.CString(vertex)
	defer C.free(unsafe.Pointer(vertexName))
	var fragmentName *C.char
	if fragment != "" {
		fragmentName = C.CString(fragment)
		defer C.free(unsafe.Pointer(fragmentName))
	}
	var problem *C.char
	pipeline := C.scenePipelineCreate(renderer.device, library, vertexName, fragmentName, blending, &problem)
	if pipeline == nil {
		return nil, takeFailure(problem)
	}
	return pipeline, nil
}

// prepareTextures makes the seabed map and the placeholders bound where a shader declares a
// texture the frame has none for: Metal needs every declared texture bound.
func (renderer *SceneRenderer) prepareTextures() {
	renderer.seabedMap = C.sceneTextureCreate(renderer.device, C.sceneFormatDepth32, seabedResolution, seabedResolution, 0, 0, 1)
	black := []byte{0, 0, 0, 255}
	placeholders := &renderer.placeholders
	placeholders.panorama = renderer.newTexture(C.sceneFormatRGBA8, 1, 1, false, false)
	C.sceneTextureWrite(placeholders.panorama, 0, 1, 1, unsafe.Pointer(&black[0]), 4)
	placeholders.cube = renderer.newTexture(C.sceneFormatRGBA8, 1, 1, true, false)
	for face := 0; face < 6; face++ {
		C.sceneTextureWrite(placeholders.cube, C.int(face), 1, 1, unsafe.Pointer(&black[0]), 4)
	}
	flat := []float32{0, 0}
	placeholders.levelVariation = renderer.newTexture(C.sceneFormatRG32Float, 1, 1, false, false)
	C.sceneTextureWrite(placeholders.levelVariation, 0, 1, 1, unsafe.Pointer(&flat[0]), 8)
	zeros := [texelChannels]float32{}
	placeholders.shadingData = renderer.newTexture(C.sceneFormatRGBA32Float, 1, 1, false, false)
	C.sceneTextureWrite(placeholders.shadingData, 0, 1, 1, unsafe.Pointer(&zeros[0]), C.long(len(zeros)*4))
	placeholders.instances = renderer.newBuffer(nil)
}

func (renderer *SceneRenderer) newTexture(format C.int, width, height int, cube, mipmapped bool) unsafe.Pointer {
	return C.sceneTextureCreate(renderer.device, format, C.int(width), C.int(height), C.int(boolean(cube)), C.int(boolean(mipmapped)), 0)
}

// newBuffer makes a GPU buffer holding the values (an empty one when there are none).
func (renderer *SceneRenderer) newBuffer(values []float32) unsafe.Pointer {
	if len(values) == 0 {
		return C.sceneBufferCreate(renderer.device, nil, 0)
	}
	return C.sceneBufferCreate(renderer.device, unsafe.Pointer(&values[0]), C.long(len(values)*4))
}

// Close lets go of the renderer's GPU objects. What it keeps in the scene's GPU fields (the
// buffers and textures of meshes, instances, level variations and sky images) is let go of in the
// first frame after the program lets go of their object; what is still kept when the renderer
// closes, and the planner's batches, stay.
// TODO(akrck02): let go of those too when the renderer closes.
func (renderer *SceneRenderer) Close() {
	for _, object := range []unsafe.Pointer{
		renderer.pipelines.scene.opaque, renderer.pipelines.scene.blended, renderer.pipelines.scene.additive, renderer.pipelines.depthOnly, renderer.pipelines.depthMasked, renderer.pipelines.sky,
		renderer.pipelines.constellationLines, renderer.pipelines.constellationPoints, renderer.pipelines.overlay,
		renderer.depthStates.drawing, renderer.depthStates.blended, renderer.depthStates.shadow, renderer.depthStates.overlay,
		renderer.shadowMap, renderer.seabedMap, renderer.placeholders.panorama, renderer.placeholders.cube,
		renderer.placeholders.levelVariation, renderer.placeholders.shadingData, renderer.placeholders.instances, renderer.placeholders.uvs, renderer.textures.placeholder,
		renderer.overlay.atlas, renderer.overlay.buffer,
		renderer.device,
	} {
		C.sceneRelease(object)
	}
	renderer.device = nil
}

// Draw renders the scene from the camera into the window (width × height framebuffer pixels),
// then its overlay on top, and shows the frame. seconds is the elapsed time, which animates water
// and waterfalls.
func (renderer *SceneRenderer) Draw(world *scene.Scene, camera camera.Lens, width, height int, seconds float64) {
	if width <= 0 || height <= 0 {
		return
	}
	frame := C.sceneFrameBegin(renderer.device, C.int(width), C.int(height), C.int(boolean(renderer.capturing)))
	if frame == nil {
		return // the window has nothing to draw into (hidden, or being closed)
	}
	for _, object := range renderer.collected.take() { // the previous frame, which drew them last, is done
		C.sceneRelease(object)
	}
	started := time.Now()
	plan := renderer.planner.Plan(world, camera, width, height, renderer.Shadows)
	renderer.drawSeabed(frame, plan.GroundDepth)
	shadowsReady := renderer.drawShadows(frame, world.Environment, plan, seconds)
	horizon := plan.Light.Horizon
	clear := [4]C.float{C.float(horizon[0]), C.float(horizon[1]), C.float(horizon[2]), 1}
	encoder := C.scenePassBeginMain(frame, &clear[0])
	uniforms := frameUniformsFor(world.Environment, plan, camera, seconds, shadowsReady)
	levelVariation, levelVariationActive := renderer.levelVariationTexture(world.Environment.Water)
	scenePass := sceneResources{uniforms: &uniforms, levelVariation: levelVariation, levelVariationActive: levelVariationActive, lights: plan.Lights}
	renderer.drawCommands(encoder, plan.Opaque, plan.View, scenePass, false)
	renderer.drawSky(encoder, world.Environment, plan, camera, seconds)
	renderer.drawCommands(encoder, plan.Transparent, plan.View, scenePass, true)
	renderer.drawOverlay(encoder, world, plan.Matrices, width, height)
	C.sceneEncoderEnd(encoder)
	renderer.finish(frame, width, height, started)
}

// finish sends the frame, reading it back when capturing and timing it when profiling.
func (renderer *SceneRenderer) finish(frame unsafe.Pointer, width, height int, started time.Time) {
	processorTime := time.Since(started)
	var pixels *C.uint8_t
	var picture *image.NRGBA
	if renderer.capturing {
		picture = image.NewNRGBA(image.Rect(0, 0, width, height))
		pixels = (*C.uint8_t)(unsafe.Pointer(&picture.Pix[0]))
	}
	var gpuSeconds C.double
	var timing *C.double
	if renderer.Profiling {
		timing = &gpuSeconds
	}
	C.sceneFrameFinish(frame, pixels, timing)
	renderer.Statistics = renderer.planner.Statistics(processorTime)
	if renderer.Profiling {
		renderer.Statistics.GPU = PassTimes{Scene: time.Duration(float64(gpuSeconds) * float64(time.Second))}
	}
	if picture != nil {
		swapRedAndBlue(picture)
		renderer.captured = picture
	}
}

// swapRedAndBlue turns Metal's BGRA into RGBA, and makes the frame opaque.
func swapRedAndBlue(picture *image.NRGBA) {
	for index := 0; index < len(picture.Pix); index += 4 {
		picture.Pix[index], picture.Pix[index+2] = picture.Pix[index+2], picture.Pix[index]
		picture.Pix[index+3] = 255
	}
}

// sceneResources are what the scene shaders read besides a draw's own uniforms.
type sceneResources struct {
	uniforms             *frameUniforms
	levelVariation       unsafe.Pointer
	levelVariationActive bool
	lights               []sceneplan.FrameLight // the frame's point lights, which each draw takes a few of
}

// bindScene sets the core's scene pipeline and what it reads: the frame's uniforms, the level
// variation, the shadow and ground depth maps. Called again after the sky, which binds its own in
// the same places.
func (renderer *SceneRenderer) bindScene(encoder unsafe.Pointer, resources sceneResources, blended bool) {
	C.sceneEncoderSetPipeline(encoder, renderer.pipelines.scene.pipeline(blended, false))
	if blended {
		C.sceneEncoderSetDepthState(encoder, renderer.depthStates.blended)
	} else {
		C.sceneEncoderSetDepthState(encoder, renderer.depthStates.drawing)
	}
	size := C.long(unsafe.Sizeof(*resources.uniforms))
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(resources.uniforms), size, 2)
	C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(resources.uniforms), size, 0)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.shadowMapOrPlaceholder(), 0)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.seabedMap, 1)
	renderer.bindCoreShading(encoder, resources.levelVariation)
}

// drawCommands draws opaque or transparent commands from the camera, through the planner's walk.
func (renderer *SceneRenderer) drawCommands(encoder unsafe.Pointer, commands []sceneplan.Command, view sceneplan.Viewpoint, resources sceneResources, blended bool) {
	if len(commands) == 0 {
		return
	}
	renderer.bindScene(encoder, resources, blended)
	renderer.drawer = commandDrawer{renderer: renderer, encoder: encoder, which: sceneplan.MainPass, resources: resources,
		pipelines: &renderer.pipelines.scene, blended: blended}
	renderer.planner.Walk(commands, view, &renderer.drawer)
}

// commandDrawer makes the GPU calls of the planner's walk over a frame's commands
// (sceneplan.Drawer) in a pass, into an encoder, with the uniforms of the command being drawn.
type commandDrawer struct {
	renderer  *SceneRenderer
	encoder   unsafe.Pointer
	which     sceneplan.Pass
	resources sceneResources // the main pass's: its lights and level variation
	uniforms  drawUniforms
	pipelines *scenePipelines // the main pass's: the core's, or a shading's
	blended   bool            // the main pass draws the transparent commands
	additive  bool            // the transparent commands are drawn adding light
}

// SetBlending switches between the blended pipelines: by alpha, or adding light.
func (drawer *commandDrawer) SetBlending(blending sceneplan.Blending) {
	additive := blending == sceneplan.BlendAdditive
	if blending == sceneplan.BlendNone || additive == drawer.additive {
		return
	}
	drawer.additive = additive
	C.sceneEncoderSetPipeline(drawer.encoder, drawer.pipelines.pipeline(drawer.blended, additive))
}

// BeginCommand fills the uniforms of the command's draws: all of its material, lights and place
// in the main pass, with the pipelines its material is drawn by; what its depth needs in the
// shadow pass.
func (drawer *commandDrawer) BeginCommand(command sceneplan.Command) {
	if drawer.which == sceneplan.MainPass {
		drawer.uniforms = drawUniformsFor(command, drawer.resources.levelVariationActive, drawer.resources.lights)
		drawer.useShadingOf(command.Material)
	} else {
		drawer.uniforms = casterUniforms(command)
	}
	if command.Node.Instances != nil {
		drawer.uniforms.instanced = 1
	}
}

// SwitchMaterial writes a level's own material into the uniforms, with its pipelines in the main
// pass; a caster's depth pipeline follows it (plain or masked).
func (drawer *commandDrawer) SwitchMaterial(_ sceneplan.Command, material *scene.Material) {
	main := drawer.which == sceneplan.MainPass
	drawer.uniforms.setMaterial(material, main)
	if main {
		drawer.useShadingOf(material)
		return
	}
	drawer.renderer.setDepthPipeline(drawer.encoder, material)
}

// Draw draws a mesh, or a batch of instances, in one call.
func (drawer *commandDrawer) Draw(batch sceneplan.Batch, material *scene.Material) {
	renderer := drawer.renderer
	instances, count := renderer.placeholders.instances, 0
	if handle, _ := batch.Handle.(*metalBatch); handle != nil {
		instances, count = handle.buffer, batch.Count
	}
	buffers := renderer.uploadMesh(batch.Mesh)
	renderer.bindSurface(drawer.encoder, batch.Mesh, buffers, material, drawer.which == sceneplan.MainPass || isMasked(material))
	renderer.drawMesh(drawer.encoder, buffers, instances, count, &drawer.uniforms)
}

// bindSurface binds what a draw reads of its texture when its fragment function reads one (the
// main pass, and a masked caster's cut): the mesh's UVs and the texture. A plain caster of a
// depth-only pass has no fragment function, so it binds the placeholder UVs alone.
func (renderer *SceneRenderer) bindSurface(encoder unsafe.Pointer, mesh *scene.Mesh, buffers *metalMesh, material *scene.Material, readsTexture bool) {
	if !readsTexture {
		C.sceneEncoderSetVertexBuffer(encoder, renderer.placeholders.uvs, uvBufferIndex)
		return
	}
	C.sceneEncoderSetVertexBuffer(encoder, renderer.meshUVs(mesh, buffers, material), uvBufferIndex)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.surfaceTexture(material), surfaceTextureIndex)
}

// drawMesh makes one draw call of a mesh, instanced when instances is above 0.
func (renderer *SceneRenderer) drawMesh(encoder unsafe.Pointer, mesh *metalMesh, instanceBuffer unsafe.Pointer, instances int, uniforms *drawUniforms) {
	size := C.long(unsafe.Sizeof(*uniforms))
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(uniforms), size, 3)
	C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(uniforms), size, 1)
	C.sceneEncoderSetVertexBuffer(encoder, mesh.vertices, 0)
	C.sceneEncoderSetVertexBuffer(encoder, instanceBuffer, 1)
	if mesh.count == 0 {
		return
	}
	if mesh.indices != nil {
		C.sceneEncoderDrawIndexed(encoder, C.int(mesh.count), mesh.indices, C.int(instances))
		return
	}
	C.sceneEncoderDraw(encoder, C.scenePrimitiveTriangles, 0, C.int(mesh.count), C.int(instances))
}

// drawShadows draws the shadow map from the sun when shadows are enabled, and tells whether the
// lighting can use it.
func (renderer *SceneRenderer) drawShadows(frame unsafe.Pointer, environment scene.Environment, plan sceneplan.Frame, seconds float64) bool {
	if !plan.Shadow.Enabled {
		return false
	}
	renderer.matchShadowResolution()
	encoder := C.scenePassBeginDepth(frame, renderer.shadowMap)
	renderer.beginDepthPass(encoder)
	C.sceneEncoderSetDepthState(encoder, renderer.depthStates.shadow)
	// the OpenGL renderer's PolygonOffset(2, 4): pushes casters back so lit surfaces do not shadow themselves
	C.sceneEncoderSetDepthBias(encoder, 4, 2)
	uniforms := shadowPassUniforms(environment, plan.Shadow.Region, seconds)
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(&uniforms), C.long(unsafe.Sizeof(uniforms)), 2)
	renderer.bindCoreShading(encoder, renderer.placeholders.levelVariation)
	renderer.drawer = commandDrawer{renderer: renderer, encoder: encoder, which: sceneplan.ShadowPass}
	for _, command := range plan.Commands {
		if !sceneplan.CastsShadow(command) {
			continue
		}
		renderer.setDepthPipeline(encoder, command.Material)
		renderer.planner.DrawCommand(command, plan.Shadow.View, sceneplan.ShadowPass, &renderer.drawer)
	}
	C.sceneEncoderEnd(encoder)
	return true
}

// matchShadowResolution makes the shadow map again when the requested resolution changes.
func (renderer *SceneRenderer) matchShadowResolution() {
	wanted := renderer.Shadows.EffectiveResolution()
	if renderer.shadowMap != nil && renderer.shadowResolution == wanted {
		return
	}
	C.sceneRelease(renderer.shadowMap)
	renderer.shadowMap = C.sceneTextureCreate(renderer.device, C.sceneFormatDepth32, C.int(wanted), C.int(wanted), 0, 0, 1)
	renderer.shadowResolution = wanted
}

// shadowMapOrPlaceholder is the shadow map, or the seabed map before the first shadow is drawn:
// the shader reads neither then, but Metal wants a depth texture bound.
func (renderer *SceneRenderer) shadowMapOrPlaceholder() unsafe.Pointer {
	if renderer.shadowMap != nil {
		return renderer.shadowMap
	}
	return renderer.seabedMap
}

// setDepthPipeline puts in use, in a depth-only pass, the pipeline a caster in a material needs,
// when it differs from the one in use: the masked one, which cuts the caster under its
// AlphaCutoff, or the plain one.
func (renderer *SceneRenderer) setDepthPipeline(encoder unsafe.Pointer, material *scene.Material) {
	wanted := isMasked(material)
	if wanted == renderer.maskedDepthInUse {
		return
	}
	pipeline := renderer.pipelines.depthOnly
	if wanted {
		pipeline = renderer.pipelines.depthMasked
	}
	C.sceneEncoderSetPipeline(encoder, pipeline)
	renderer.maskedDepthInUse = wanted
}

// beginDepthPass puts the plain depth-only pipeline in use for a pass just begun.
func (renderer *SceneRenderer) beginDepthPass(encoder unsafe.Pointer) {
	C.sceneEncoderSetPipeline(encoder, renderer.pipelines.depthOnly)
	renderer.maskedDepthInUse = false
}

// drawSeabed draws the depth of the ground seen from above when the plan says it changed.
func (renderer *SceneRenderer) drawSeabed(frame unsafe.Pointer, plan sceneplan.GroundDepthPlan) {
	if !plan.Redraw || !plan.Available {
		return
	}
	encoder := C.scenePassBeginDepth(frame, renderer.seabedMap)
	renderer.beginDepthPass(encoder)
	C.sceneEncoderSetDepthState(encoder, renderer.depthStates.shadow)
	uniforms := seabedPassUniforms(plan.Region)
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(&uniforms), C.long(unsafe.Sizeof(uniforms)), 2)
	renderer.bindCoreShading(encoder, renderer.placeholders.levelVariation)
	for _, command := range plan.Casters {
		// the whole mesh, without culling or levels of detail
		renderer.setDepthPipeline(encoder, command.Material)
		ground := casterUniforms(command)
		mesh := renderer.uploadMesh(command.Node.Mesh)
		renderer.bindSurface(encoder, command.Node.Mesh, mesh, command.Material, isMasked(command.Material))
		if command.Node.Instances != nil {
			ground.instanced = 1
			renderer.drawMesh(encoder, mesh, renderer.uploadInstances(command.Node.Instances), len(command.Node.Instances.Transforms), &ground)
			continue
		}
		renderer.drawMesh(encoder, mesh, renderer.placeholders.instances, 0, &ground)
	}
	C.sceneEncoderEnd(encoder)
}

// levelVariationTexture returns the texture of the water's level variation, uploading it when new
// or changed, and whether there is one; without one, a flat placeholder.
func (renderer *SceneRenderer) levelVariationTexture(water *scene.Water) (unsafe.Pointer, bool) {
	variation := levelVariationOf(water)
	if variation == nil {
		return renderer.placeholders.levelVariation, false
	}
	current := variation.TakeChanges()
	texture := copyIn[*metalVariation](renderer.collected, &variation.GPU)
	if !texture.outdated(current) {
		return texture.handle, true
	}
	if texture == nil {
		texture = &metalVariation{}
		keepCopy(renderer.collected, variation, &variation.GPU, texture)
	}
	C.sceneRelease(texture.handle)
	data := sceneplan.InterleaveHarmonics(variation)
	*texture = metalVariation{handle: renderer.newTexture(C.sceneFormatRG32Float, variation.Columns, variation.Rows, false, false), version: current}
	if len(data) > 0 {
		C.sceneTextureWrite(texture.handle, 0, C.int(variation.Columns), C.int(variation.Rows), unsafe.Pointer(&data[0]), C.long(variation.Columns*8))
	}
	return texture.handle, true
}

// drawSky paints the sky where the opaque scene left the far plane uncovered, then the
// constellations, as the OpenGL sky renderer does.
func (renderer *SceneRenderer) drawSky(encoder unsafe.Pointer, environment scene.Environment, plan sceneplan.Frame, camera camera.Lens, seconds float64) {
	inverse, invertible := plan.Matrices.ViewProjection.Inverse()
	if !invertible {
		return
	}
	sky := environment.Effective().Sky
	uniforms := skyUniformsFor(environment, plan.Light, camera, inverse, seconds)
	C.sceneEncoderSetPipeline(encoder, renderer.pipelines.sky)
	C.sceneEncoderSetDepthState(encoder, renderer.depthStates.blended)
	C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(&uniforms), C.long(unsafe.Sizeof(uniforms)), 0)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.skyTexture(sky.DayImage, false), 0)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.skyTexture(sky.NightImage, false), 1)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.skyTexture(sky.DayImage, true), 2)
	C.sceneEncoderSetFragmentTexture(encoder, renderer.skyTexture(sky.NightImage, true), 3)
	C.sceneEncoderDraw(encoder, C.scenePrimitiveTriangles, 0, 3, 0)
	renderer.drawConstellations(encoder, sky, plan, camera)
}

// skyTexture returns the texture of a sky image where the shader reads it as a panorama (cube
// false) or a cube, or a placeholder when the image is absent or the other kind.
func (renderer *SceneRenderer) skyTexture(skyImage *scene.SkyImage, cube bool) unsafe.Pointer {
	if skyImage == nil || skyImage.IsCube() != cube {
		if cube {
			return renderer.placeholders.cube
		}
		return renderer.placeholders.panorama
	}
	if texture := copyIn[*metalTexture](renderer.collected, &skyImage.GPU); texture != nil {
		return texture.handle
	}
	texture := &metalTexture{}
	keepCopy(renderer.collected, skyImage, &skyImage.GPU, texture)
	if cube {
		size := skyImage.Faces[0].Bounds().Dx()
		texture.handle = renderer.newTexture(C.sceneFormatRGBA8, size, size, true, false)
		for face, picture := range skyImage.Faces {
			writePicture(texture.handle, face, picture)
		}
	} else {
		bounds := skyImage.Equirectangular.Bounds()
		texture.handle = renderer.newTexture(C.sceneFormatRGBA8, bounds.Dx(), bounds.Dy(), false, true)
		writePicture(texture.handle, 0, skyImage.Equirectangular)
		C.sceneTextureGenerateMipmaps(renderer.device, texture.handle)
	}
	return texture.handle
}

// writePicture fills a texture slice with a picture's pixels, as RGBA.
func writePicture(texture unsafe.Pointer, slice int, picture image.Image) {
	bounds := picture.Bounds()
	pixels, isRGBA := picture.(*image.RGBA)
	if !isRGBA || pixels.Stride != bounds.Dx()*4 {
		pixels = image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(pixels, pixels.Bounds(), picture, bounds.Min, draw.Src)
	}
	C.sceneTextureWrite(texture, C.int(slice), C.int(bounds.Dx()), C.int(bounds.Dy()), unsafe.Pointer(&pixels.Pix[0]), C.long(pixels.Stride))
}

// constellationBuffer holds the stars and lines of the constellations of one sky.
type constellationBuffer struct {
	sky        *scene.Sky
	buffer     unsafe.Pointer
	pointCount int32
	lineRanges []sceneplan.LineRange
}

// drawConstellations draws the lines and stars of every constellation, fading them with daylight.
func (renderer *SceneRenderer) drawConstellations(encoder unsafe.Pointer, sky *scene.Sky, plan sceneplan.Frame, camera camera.Lens) {
	if len(sky.Constellations) == 0 {
		return
	}
	buffer := renderer.constellationBufferFor(sky)
	uniforms := constellationUniforms{viewProjection: metalClipSpace(plan.Matrices.ViewProjection),
		starRotation: plan.Light.StarRotation, cameraPosition: camera.Position,
		visibility: sceneplan.ConstellationVisibility(sky, plan.Light), pointSize: 5}
	size := C.long(unsafe.Sizeof(uniforms))
	C.sceneEncoderSetPipeline(encoder, renderer.pipelines.constellationLines)
	C.sceneEncoderSetVertexBuffer(encoder, buffer.buffer, 0)
	for _, lines := range buffer.lineRanges {
		uniforms.lineColor = sceneplan.LineColor(lines.Color)
		C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(&uniforms), size, 1)
		C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(&uniforms), size, 0)
		if lines.Count > 0 {
			C.sceneEncoderDraw(encoder, C.scenePrimitiveLines, C.int(lines.First), C.int(lines.Count), 0)
		}
	}
	uniforms.lineColor = graphics.Vector{1, 1, 1, 1}
	C.sceneEncoderSetPipeline(encoder, renderer.pipelines.constellationPoints)
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(&uniforms), size, 1)
	C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(&uniforms), size, 0)
	C.sceneEncoderDraw(encoder, C.scenePrimitivePoints, 0, C.int(buffer.pointCount), 0)
}

// constellationBufferFor uploads the constellations of a sky the first time it is drawn.
func (renderer *SceneRenderer) constellationBufferFor(sky *scene.Sky) *constellationBuffer {
	if renderer.constellations != nil && renderer.constellations.sky == sky {
		return renderer.constellations
	}
	if renderer.constellations != nil {
		C.sceneRelease(renderer.constellations.buffer)
	}
	vertices, pointCount, lineRanges := sceneplan.ConstellationVertices(sky.Constellations)
	renderer.constellations = &constellationBuffer{sky: sky, buffer: renderer.newBuffer(vertices), pointCount: pointCount, lineRanges: lineRanges}
	return renderer.constellations
}

// uploadMesh returns the GPU buffers of a mesh, making or refreshing them when needed. A frame
// waits for the previous one to finish, so replacing buffers here never pulls them from under it.
// They are refilled in place: the copy handed to keepCopy stays the mesh's.
func (renderer *SceneRenderer) uploadMesh(mesh *scene.Mesh) *metalMesh {
	current := mesh.TakeChanges()
	buffers := copyIn[*metalMesh](renderer.collected, &mesh.GPU)
	if !buffers.outdated(current) {
		return buffers
	}
	if buffers == nil {
		buffers = &metalMesh{}
		keepCopy(renderer.collected, mesh, &mesh.GPU, buffers)
	}
	C.sceneRelease(buffers.vertices)
	C.sceneRelease(buffers.indices)
	C.sceneRelease(buffers.uvs)
	*buffers = metalMesh{vertices: renderer.newBuffer(sceneplan.InterleaveVertices(mesh)), count: sceneplan.ElementCount(mesh), version: current}
	if len(mesh.Indices) > 0 {
		buffers.indices = C.sceneBufferCreate(renderer.device, unsafe.Pointer(&mesh.Indices[0]), C.long(len(mesh.Indices)*4))
	}
	return buffers
}

// uploadInstances returns the GPU buffer of every instance of a node, filling it again when the
// instances changed.
func (renderer *SceneRenderer) uploadInstances(instances *scene.Instances) unsafe.Pointer {
	current := instances.TakeChanges()
	buffers := copyIn[*metalInstances](renderer.collected, &instances.GPU)
	if !buffers.outdated(current) {
		return buffers.buffer
	}
	if buffers == nil {
		buffers = &metalInstances{}
		keepCopy(renderer.collected, instances, &instances.GPU, buffers)
	}
	C.sceneRelease(buffers.buffer)
	*buffers = metalInstances{buffer: renderer.newBuffer(sceneplan.PackInstances(instances)), version: current}
	return buffers.buffer
}

// metalBatch is the buffer of one instance batch the planner chose.
type metalBatch struct {
	buffer   unsafe.Pointer
	capacity int // floats the buffer holds
}

// metalBatches keeps the planner's instance batches in Metal buffers.
type metalBatches struct{ renderer *SceneRenderer }

var _ sceneplan.BatchStore = metalBatches{}

// FillBatch writes a batch's instances, in its buffer when they fit, else in a larger one.
func (batches metalBatches) FillBatch(handle any, mesh *scene.Mesh, packed []float32) any {
	batch, _ := handle.(*metalBatch)
	if batch == nil || batch.capacity < len(packed) {
		if batch != nil {
			C.sceneRelease(batch.buffer)
		}
		batch = &metalBatch{buffer: batches.renderer.newBuffer(packed), capacity: len(packed)}
		return batch
	}
	if len(packed) > 0 {
		C.sceneBufferWrite(batch.buffer, 0, unsafe.Pointer(&packed[0]), C.long(len(packed)*4))
	}
	return batch
}

// ForgetBatch lets go of the buffer of a batch the planner will not draw again. The frame that
// drew it last is finished: Draw waits for it before planning.
func (metalBatches) ForgetBatch(handle any) {
	if batch, _ := handle.(*metalBatch); batch != nil {
		C.sceneRelease(batch.buffer)
	}
}

// RewriteInstances replaces some instances of a batch in place.
func (batches metalBatches) RewriteInstances(handle any, position int, packed []float32) {
	batch := handle.(*metalBatch)
	offset := position * sceneplan.FloatsPerInstance * 4
	C.sceneBufferWrite(batch.buffer, C.long(offset), unsafe.Pointer(&packed[0]), C.long(len(packed)*4))
}
