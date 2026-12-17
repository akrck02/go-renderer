package opengl

import (
	"time"
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// SceneRenderer draws a scene.Scene: its shadows, sky, instances and overlay. Meshes,
// instances and textures are uploaded once and kept on the GPU, and uploaded again only when they
// change (a mesh marked Dirty, a new picture). What the program lets go of is deleted at the next
// frame; Release deletes the rest.
// Create and use it on the thread that owns the OpenGL context.
type SceneRenderer struct {
	// Shadows says whether the sun casts shadows and how fine its shadow map is; a new resolution
	// makes the map again at the next frame.
	Shadows ShadowSettings
	// Profiling also times each pass on the GPU, into Statistics.GPU. It waits for the GPU at the
	// end of every frame, which slows the frame down: it is for measuring only.
	Profiling  bool
	Statistics FrameStatistics // what the last DrawIn or DrawOver drew, and how long it took
	// OverlayScale is how many framebuffer pixels make one pixel of the overlay (labels, header,
	// notices): 2 on a high-density screen, so they keep their size; 0 = 1.
	OverlayScale float32
	profiler     *passProfiler
	self         contextOwner // this renderer in the handles of the scene's things

	planner      *sceneplan.Planner
	sceneProgram *shaderProgram
	sky          *skyRenderer
	overlay      *FlatRenderer // paints the overlay over the frame, as gles does on phones and in browsers
	// drawnInto and readFrom are the caller's framebuffers, which the frame draws into and the
	// map passes bind again: fields, as GL's pointer would make a local escape
	drawnInto, readFrom int32
	shadow              *shadowMap
	groundDepth         *groundDepthMap
	textures            *textureStore
	dataTextures        *dataTextureStore // the shadings' data textures
	// frame is what the frame's programs share, which each program is given the first time the
	// frame uses it (useProgram); frameNumber counts the frames, so a program knows it was given it.
	frame       frameInputs
	frameNumber uint64
	// parameterValues holds a shading's parameters on their way to OpenGL, as staging does
	parameterValues [4 * scene.MaximumShadingParameters]float32
	frameLights     []sceneplan.FrameLight                     // the frame's point lights, which each draw takes a few of
	lightValues     [2][4 * sceneplan.MaxLightsPerDraw]float32 // the draw's lights as uniforms: positions, colours
	matrices        sceneplan.CameraMatrices                   // the last DrawIn's camera, which the overlay places labels with
	interleaved     []float32                                  // the vertices of the mesh last uploaded, packed (interleavedVertices)
	// meshes are the meshes' buffers it made, deleted at the frame after the program lets go of
	// their mesh (a program that replaces its meshes again and again would otherwise fill the
	// GPU's memory with ones it no longer draws), or by Release.
	meshes *handles.Made[*meshBuffers]
	// meshesByAddress finds the buffers of a mesh the program wrote over in place (*mesh =
	// rebuilt): its GPU slot then holds nothing of them, but its address is the same.
	meshesByAddress map[weak.Pointer[scene.Mesh]]*meshBuffers
	// batches are the instance batches it made: the planner's, deleted when it forgets them
	// (ForgetBatch), and those of instance sets drawn whole (wholeInstances), deleted at the frame
	// after the program lets go of their set, as the meshes are; all of them by Release.
	batches *handles.Made[*instanceBatch]
	// shadings are the programs built for shadings, deleted at the frame after the program lets
	// go of their shading, as the meshes are, or by Release.
	shadings *handles.Made[*shaderProgram]
	drawer   commandDrawer // what the planner's walk draws through
	released bool          // Release ran: the renderer must not draw, and a second Release does nothing
}

// ShadowSettings controls the sun's shadows: whether they are drawn, and the shadow map's
// resolution in texels per side (0 for 4096). One map covers a square around the camera's target
// that grows with the camera's distance: a far view shadows the whole scene coarsely, a close one
// gets sharp shadows nearby.
type ShadowSettings = sceneplan.ShadowSettings

// DefaultShadowSettings turns shadows on, with a map of 4096 texels per side.
func DefaultShadowSettings() ShadowSettings { return sceneplan.DefaultShadowSettings() }

// FrameStatistics describes a frame drawn: its draw calls, triangles and instances, the time it
// took on the processor and, with Profiling, on the GPU.
type FrameStatistics = sceneplan.FrameStatistics

// PassTimes are the GPU's time on each pass of a frame, measured when Profiling is on. The
// transparent pass and the overlay are counted in Scene.
type PassTimes = sceneplan.PassTimes

// contextOwner is a renderer, and so its OpenGL context, as the handles a scene's things keep
// (Mesh.GPU, Instances.GPU, SkyImage.GPU, DataTexture.GPU) name it: two windows each have a
// context and a renderer of their own, and each draws with its own names (see package handles).
type contextOwner = weak.Pointer[SceneRenderer]

// NewSceneRenderer makes a renderer in the current OpenGL context: its shaders, its shadow and
// ground depth maps, and the overlay, whose text is drawn in fonts (overlay.Fonts{} for the default
// ones). Call it after the context exists; Release deletes what it made.
func NewSceneRenderer(fonts overlay.Fonts) (*SceneRenderer, error) {
	return newSceneRenderer(fonts, groundDepthResolution)
}

// newSceneRenderer makes a scene renderer whose ground depth map is groundDepthSide pixels a side. When a
// step fails, what the steps before it made is deleted: a program that tries again with other
// settings, or goes on without a scene, keeps nothing on the GPU it cannot reach.
func newSceneRenderer(fonts overlay.Fonts, groundDepthSide int32) (*SceneRenderer, error) {
	var made undoList
	sceneProgram, err := newShaderProgram(sceneVertexShader, sceneFragmentShader)
	if err != nil {
		return nil, err
	}
	made.add(func() { gl.DeleteProgram(sceneProgram.handle) })
	sky, err := newSkyRenderer()
	if err != nil {
		return nil, made.undo(err)
	}
	made.add(sky.delete)
	renderer := &SceneRenderer{sceneProgram: sceneProgram, sky: sky, Shadows: DefaultShadowSettings(), profiler: newPassProfiler(),
		meshesByAddress: map[weak.Pointer[scene.Mesh]]*meshBuffers{}, batches: handles.NewMade(deleteBatch),
		shadings: handles.NewMade(deleteShadingProgram)}
	renderer.meshes = handles.NewMade(renderer.deleteMesh)
	renderer.self = weak.Make(renderer)
	renderer.planner = sceneplan.NewPlanner(instanceBatches{owner: renderer.self})
	sky.owner = renderer.self
	if renderer.shadow, err = newShadowMap(renderer.Shadows.EffectiveResolution()); err != nil {
		return nil, made.undo(err)
	}
	made.add(renderer.shadow.delete)
	if renderer.groundDepth, err = newGroundDepthMap(groundDepthSide, renderer.self); err != nil {
		return nil, made.undo(err)
	}
	made.add(renderer.groundDepth.delete)
	renderer.textures = newTextureStore()
	made.add(renderer.textures.deleteAll)
	renderer.dataTextures = newDataTextureStore(renderer.self)
	made.add(renderer.dataTextures.deleteAll)
	if renderer.overlay, err = NewFlatRenderer(fonts); err != nil {
		return nil, made.undo(err)
	}
	return renderer, nil
}

// Draw renders the scene from the camera into the current framebuffer of the given size, then its
// overlay on top. seconds is the time since any fixed moment, such as the program's start: it
// moves the wind, the clouds and the shadings that read the time.
func (renderer *SceneRenderer) Draw(world *scene.Scene, camera viewpoint.Lens, width, height int, seconds float64) {
	renderer.DrawIn(world, camera, Area{Width: width, Height: height}, seconds)
	renderer.DrawOverlay(world, width, height)
}

// Area is a rectangle of the framebuffer, in its pixels, from its bottom-left corner as OpenGL
// counts.
type Area struct{ X, Y, Width, Height int }

// DrawIn renders the scene from the camera into an area of the current framebuffer, clearing only
// that area, and without the scene's overlay: several scenes can share a frame (a preview of a
// console's two screens), and an overlay over all of them is drawn once after (DrawOverlay).
func (renderer *SceneRenderer) DrawIn(world *scene.Scene, camera viewpoint.Lens, area Area, seconds float64) {
	renderer.drawArea(world, camera, area, seconds, false)
}

// DrawOver renders the scene from the camera into an area over what the framebuffer holds there:
// it clears only the depth and draws no sky, so the scene floats over the one behind it (a radar
// in a corner of a game's view). Like DrawIn, it leaves the overlay to DrawOverlay.
func (renderer *SceneRenderer) DrawOver(world *scene.Scene, camera viewpoint.Lens, area Area, seconds float64) {
	renderer.drawArea(world, camera, area, seconds, true)
}

// drawArea renders the scene into an area: with its background (the horizon's colour and the sky),
// or over what is there.
func (renderer *SceneRenderer) drawArea(world *scene.Scene, camera viewpoint.Lens, area Area, seconds float64, over bool) {
	started := time.Now()
	renderer.meshes.DeleteReleased()
	renderer.batches.DeleteReleased()
	renderer.shadings.DeleteReleased()
	renderer.dataTextures.made.DeleteReleased()
	frame := renderer.planner.Plan(world, camera, area.Width, area.Height, renderer.Shadows)
	renderer.rememberFramebuffers()
	renderer.measurePass("ground depth", func() { renderer.groundDepth.update(frame.GroundDepth, renderer.textures) })
	var err error
	renderer.measurePass("shadows", func() { err = renderer.renderShadows(world, frame, seconds) })
	renderer.restoreFramebuffers() // the map passes drew into their own
	shadowsReady := err == nil && frame.Shadow.Enabled
	clearFrame(frame.Light, area, over)
	renderer.beginFrame(world, frame, camera, seconds, shadowsReady)
	renderer.frameLights = frame.Lights
	renderer.measurePass("scene", func() { renderer.executeDrawCommands(frame.Opaque, frame.View) })
	if !over {
		renderer.measurePass("sky", func() {
			renderer.sky.draw(world.Environment.Effective(), frame.Light, camera, frame.Matrices, seconds)
		})
		renderer.sky.keepImagesShownBy(world)
	}
	renderer.measurePass("transparent", func() { renderer.executeDrawCommands(frame.Transparent, frame.View) })
	renderer.matrices = frame.Matrices
	renderer.recordStatistics(time.Since(started))
}

// rememberFramebuffers notes the framebuffers the caller bound, which the frame is drawn into.
func (renderer *SceneRenderer) rememberFramebuffers() {
	gl.GetIntegerv(gl.DRAW_FRAMEBUFFER_BINDING, &renderer.drawnInto)
	gl.GetIntegerv(gl.READ_FRAMEBUFFER_BINDING, &renderer.readFrom)
}

// restoreFramebuffers binds the caller's framebuffers again.
func (renderer *SceneRenderer) restoreFramebuffers() {
	gl.BindFramebuffer(gl.DRAW_FRAMEBUFFER, uint32(renderer.drawnInto))
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, uint32(renderer.readFrom))
}

// DrawOverlay draws a scene's overlay (its labels, notices and drawing) over the whole of the
// current framebuffer. Labels follow their nodes with the camera of the last DrawIn or DrawOver.
func (renderer *SceneRenderer) DrawOverlay(world *scene.Scene, width, height int) {
	renderer.rememberFramebuffers()
	renderer.overlay.Target = gles.Framebuffer(renderer.drawnInto) // where the blur and the lights come back to
	renderer.measurePass("overlay", func() {
		renderer.overlay.DrawOverlay(world, renderer.matrices.ViewProjection, width, height, renderer.OverlayScale)
	})
	renderer.restoreFramebuffers() // OpenGL ES binds one framebuffer for both: the glass reads what it draws into
}

// measurePass runs a pass, timing it on the GPU when profiling.
func (renderer *SceneRenderer) measurePass(pass string, run func()) {
	if !renderer.Profiling {
		run()
		return
	}
	renderer.profiler.begin(pass)
	run()
	renderer.profiler.end()
}

func (renderer *SceneRenderer) recordStatistics(processorTime time.Duration) {
	statistics := renderer.planner.Statistics(processorTime)
	if renderer.Profiling {
		statistics.GPU = renderer.profiler.collect()
	}
	renderer.Statistics = statistics
}

// renderShadows draws the shadow map for this frame when shadows are enabled.
func (renderer *SceneRenderer) renderShadows(world *scene.Scene, frame sceneplan.Frame, seconds float64) error {
	if !frame.Shadow.Enabled {
		return nil
	}
	if err := renderer.matchShadowResolution(); err != nil {
		return err
	}
	drawCaster := func(program *shaderProgram, command sceneplan.Command) {
		renderer.drawer = commandDrawer{renderer: renderer, program: program, which: sceneplan.ShadowPass}
		renderer.planner.DrawCommand(command, frame.Shadow.View, sceneplan.ShadowPass, &renderer.drawer)
	}
	renderer.shadow.renderShadowPass(frame.Commands, frame.Shadow.Region, world.Environment.Effective().VerticalScale, world.Environment.Wind, seconds, renderer.textures, drawCaster)
	return nil
}

// matchShadowResolution recreates the shadow map when the requested resolution changes.
func (renderer *SceneRenderer) matchShadowResolution() error {
	wanted := renderer.Shadows.EffectiveResolution()
	if renderer.shadow != nil && renderer.shadow.resolution == wanted {
		return nil
	}
	shadow, err := newShadowMap(wanted)
	if err != nil {
		return err
	}
	if renderer.shadow != nil {
		renderer.shadow.delete() // at 4096 texels a side, its depth texture alone is 64 MiB
	}
	renderer.shadow = shadow
	return nil
}

// clearFrame clears an area of the framebuffer to the horizon's colour, or only its depth when the
// scene is drawn over what is there, and draws the next passes into it.
func clearFrame(light scene.Daylight, area Area, over bool) {
	gl.Viewport(int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
	gl.Scissor(int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
	gl.Enable(gl.SCISSOR_TEST) // a clear ignores the viewport: only the scissor keeps it in the area
	horizon := light.Horizon
	gl.ClearColor(horizon[0], horizon[1], horizon[2], 1)
	cleared := uint32(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
	if over {
		cleared = gl.DEPTH_BUFFER_BIT // what is behind stays: the scene floats over it
	}
	gl.Clear(cleared)
	gl.Disable(gl.SCISSOR_TEST)
	gl.Disable(gl.CULL_FACE)
}

// executeDrawCommands draws commands from the camera, in the main pass, through the planner's walk.
func (renderer *SceneRenderer) executeDrawCommands(commands []sceneplan.Command, view sceneplan.Viewpoint) {
	renderer.useProgram(renderer.sceneProgram)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LEQUAL)
	renderer.drawer = commandDrawer{renderer: renderer, program: renderer.sceneProgram, which: sceneplan.MainPass}
	renderer.planner.Walk(commands, view, &renderer.drawer)
	gl.BindVertexArray(0)
}

// setBlending mixes what is drawn next with what is behind it: over it by alpha, or adding its
// light. Neither writes depth: a translucent surface does not hide what is drawn after it.
func setBlending(blending sceneplan.Blending) {
	if blending == sceneplan.BlendNone {
		disableBlending()
		return
	}
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	if blending == sceneplan.BlendAdditive {
		gl.BlendFunc(gl.SRC_ALPHA, gl.ONE)
	}
	gl.DepthMask(false)
}

func disableBlending() {
	gl.DepthMask(true)
	gl.Disable(gl.BLEND)
}

// setMaterial sets what a scene program draws a material with: the core's program its kind,
// a shading's program its parameters and data textures.
func (renderer *SceneRenderer) setMaterial(program *shaderProgram, material *scene.Material) {
	program.setVector4("baseColor", sceneplan.BaseColorOf(material))
	program.setFloat("alphaCutoff", material.AlphaCutoff)
	program.setInteger("singleSided", boolToInteger(!material.DoubleSided))
	renderer.textures.setTexture(program, material)
	if program != renderer.sceneProgram {
		program.setInteger("fogMakesOpaque", boolToInteger(material.Shading.OpaqueInFog))
		renderer.setShading(program, material.Shading)
		return
	}
	program.setInteger("kind", int32(material.Kind))
	program.setInteger("foliage", boolToInteger(material.Foliage))
	// glows turn opaque in thick fog, as a shading that asks for it does
	program.setInteger("fogMakesOpaque", boolToInteger(material.Kind == scene.GlowKind))
}
