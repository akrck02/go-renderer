package gles

import (
	"math"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// SceneRenderer draws a scene.Scene in its simplest form: lit meshes and instances, the light of
// the time of day, a few point lights a draw, fog, translucent surfaces and, over them, the overlay
// (labels, header, notices and the program's draw list). What a frame draws (culling, levels of detail, order) is planned by
// sceneplan, like on the desktop.
//
// It is a first step, not the desktop renderer: there are no shadows, sky dome, waves, wind or
// snow. Of a scene.Material it honours, as the desktop does, the kind, colour, texture,
// transparency, Additive, AlphaCutoff, DoubleSided and DepthBias; it does not read Sway (there
// is no wind to bend a plant) or Foliage (leaves keep their colour through the seasons). OpenGL
// ES 2 cannot draw instances, so each batch of instances is copied into meshes on the processor,
// each small enough for 16-bit indices, and copied again only when the batch changes.
type SceneRenderer struct {
	// OverlayScale is framebuffer pixels per layout pixel, so labels and interfaces keep their
	// size on a high-density screen (0 = 1).
	OverlayScale float32
	// Target is the framebuffer Draw draws into: 0, the screen, unless the caller made one to
	// draw a picture offscreen.
	Target Framebuffer
	// LinearOutput makes the shaders and the clear write linear colour instead of turning it to
	// the screen's gamma: for a target that encodes sRGB itself (a headset's swapchain), which
	// would otherwise apply the gamma twice and wash the picture out.
	LinearOutput bool
	// SeeThrough clears to a transparent background instead of the horizon, so what lies behind
	// the picture shows where nothing is drawn: a headset's view of the room (go-meta-quest's openxr,
	// Options.Passthrough). The surfaces drawn stay opaque.
	SeeThrough bool
	// Seconds is the time since any fixed moment, such as the program's start, that shadings read
	// as time (scene.Shading): the program moves it on before each Draw. The core's own shading
	// stands still.
	Seconds float64

	functions Functions
	program   *program
	self      weak.Pointer[SceneRenderer] // this renderer in the shadings' GPU fields
	shadings  map[*program]struct{}       // the programs built for shadings, for Release
	// releasedShadings holds the programs of shadings the program let go of, deleted at the next
	// frame as the meshes' buffers are; shadingsLetGo is the slice they are taken into, reused.
	releasedShadings *handles.Released[*program]
	shadingsLetGo    []*program
	dataTextures     *dataTextureStore // the shadings' data textures
	// frame is what the frame's programs share, which each is given the first time the frame
	// uses it (useProgram); frameNumber counts the frames (each view of DrawViews is one), so a
	// program knows it was given it.
	frame        frameInputs
	frameNumber  uint64
	quads        *quadPass
	planner      *sceneplan.Planner
	textures     *textureStore
	meshes       *meshStore
	uvsOn        bool                   // the UV attribute is on: the overlay's quads need it off, as they left it
	attributesOn bool                   // the vertex attributes were switched on in the context
	frameLights  []sceneplan.FrameLight // the frame's point lights, which each draw takes a few of
	plans        int                    // frames planned, so tests can tell DrawViews plans once
	drawer       commandDrawer          // what the planner's walk draws through
}

// NewSceneRenderer compiles the shaders and prepares the overlay's atlas; the overlay's text is
// drawn in fonts (overlay.Fonts{} for the default ones). It asks the device for its Limits, which
// what it uploads is fitted to: a context made again needs a new renderer, which asks again.
func NewSceneRenderer(functions Functions, fonts overlay.Fonts) (*SceneRenderer, error) {
	shaders, err := newProgram(functions, sceneVertexShader, sceneFragmentShader, sceneAttributes)
	if err != nil {
		return nil, err
	}
	quads, err := newQuadPass(functions, fonts)
	if err != nil {
		shaders.deleteProgram() // a program that tries again keeps nothing it cannot reach
		return nil, err
	}
	limits, told := quads.limits, quads.notices // the overlay's pass asked the device
	renderer := &SceneRenderer{functions: functions, program: shaders, quads: quads,
		planner:      sceneplan.NewPlanner(sceneplan.MergingStore{}),
		textures:     newTextureStore(functions, limits, told),
		meshes:       newMeshStore(functions, limits, told),
		dataTextures: newDataTextureStore(functions, limits),
		shadings:     map[*program]struct{}{}, releasedShadings: &handles.Released[*program]{}}
	renderer.self = weak.Make(renderer)
	return renderer, nil
}

// Draw draws a frame of the scene seen by the camera, in the target framebuffer of width × height
// pixels.
func (renderer *SceneRenderer) Draw(world *scene.Scene, camera viewpoint.Lens, width, height int) {
	renderer.functions.BindFramebuffer(FramebufferTarget, renderer.Target)
	renderer.quads.target = renderer.Target
	frame := renderer.plan(world, camera, width, height)
	renderer.functions.SetViewport(0, 0, width, height)
	renderer.clear(frame.Light)
	renderer.setFrameUniforms(world.Environment.Effective(), frame.Light, camera.Position, frame.Matrices)
	renderer.drawFrame(frame)
	scale := renderer.OverlayScale
	if scale <= 0 {
		scale = 1
	}
	renderer.quads.paintScene(world, frame.Matrices.ViewProjection, width, height, scale)
}

// View is one picture DrawViews draws: an eye of a headset.
type View struct {
	// Target is the framebuffer it is drawn into, with a depth buffer. Views may share one, each
	// in its own viewport.
	Target Framebuffer
	// X, Y, Width and Height are its viewport in the target, in pixels from the bottom-left.
	X, Y, Width, Height int
	// View and Projection are the eye's matrices (see viewpoint.Rig and
	// graphics.PerspectiveFromFieldOfView).
	View, Projection graphics.Matrix
	// Eye is the eye in the world: lighting, fog and a shading's reflections are worked out from it.
	Eye graphics.Vector
}

// planHeight is the height of the picture DrawViews plans for: the planner only reads the aspect
// from the size, so any height will do.
const planHeight = 1000

// DrawViews plans the frame once, from covering (see viewpoint.CoveringLens) and its aspect (width
// over height), and draws it in every view with the view's own matrices and eye. There is no
// overlay (labels, header, notices, draw list): a headset has no screen to pin it to.
func (renderer *SceneRenderer) DrawViews(world *scene.Scene, covering viewpoint.Lens, aspect float32, views []View) {
	if len(views) == 0 {
		return
	}
	if aspect <= 0 {
		aspect = 1
	}
	frame := renderer.plan(world, covering, int(math.Round(float64(aspect)*planHeight)), planHeight)
	for index, view := range views {
		renderer.functions.BindFramebuffer(FramebufferTarget, view.Target)
		renderer.functions.SetViewport(view.X, view.Y, view.Width, view.Height)
		if !targetDrawnBefore(views[:index], view.Target) {
			renderer.clear(frame.Light) // a clear fills the whole target, so only before its first view
		}
		matrices := sceneplan.CameraMatrices{Projection: view.Projection, View: view.View,
			ViewProjection: view.Projection.Multiply(view.View)}
		renderer.setFrameUniforms(world.Environment.Effective(), frame.Light, view.Eye, matrices)
		renderer.drawFrame(frame)
	}
}

// targetDrawnBefore tells whether one of the views already drew in target.
func targetDrawnBefore(views []View, target Framebuffer) bool {
	for _, view := range views {
		if view.Target == target {
			return true
		}
	}
	return false
}

// plan plans a frame seen by the camera, for a picture of width × height pixels.
func (renderer *SceneRenderer) plan(world *scene.Scene, camera viewpoint.Lens, width, height int) sceneplan.Frame {
	renderer.plans++
	frame := renderer.planner.Plan(world, camera, width, height, sceneplan.ShadowSettings{})
	renderer.frameLights = frame.Lights
	return frame
}

// drawFrame draws the planned surfaces, opaque first, with the frame's uniforms already set. It
// leaves the UV attribute off, as the overlay's quads need it.
func (renderer *SceneRenderer) drawFrame(frame sceneplan.Frame) {
	renderer.meshes.deleteReleased()
	renderer.deleteReleasedShadings()
	renderer.dataTextures.deleteReleased()
	renderer.textures.beginFrame()
	renderer.drawCommands(frame.Opaque, frame.View)
	renderer.drawCommands(frame.Transparent, frame.View)
	renderer.switchUVs(false)
	renderer.meshes.unbindArray() // the overlay's passes describe the context's own
}

// clear fills the bound framebuffer with the colour of the horizon, which stands in for the sky;
// the fog fades into it, so it takes the same gamma as the shaded surfaces. Seen through, it
// clears to nothing at all: no colour, no opacity.
func (renderer *SceneRenderer) clear(light scene.Daylight) {
	functions := renderer.functions
	if renderer.SeeThrough {
		functions.SetClearColor(0, 0, 0, 0)
		functions.Clear(ColorBufferBit | DepthBufferBit)
		return
	}
	horizon := light.Horizon
	if !renderer.LinearOutput {
		horizon = linearToScreen(horizon)
	}
	functions.SetClearColor(horizon[0], horizon[1], horizon[2], 1)
	functions.Clear(ColorBufferBit | DepthBufferBit)
}

// outputExponent is the power the scene shader raises its final colour to: the screen's gamma,
// or 1 to leave it linear.
func (renderer *SceneRenderer) outputExponent() float32 {
	if renderer.LinearOutput {
		return 1
	}
	return 1 / shading.ScreenGamma
}

// frameInputs are what every program that draws a frame's commands is given, once a frame.
type frameInputs struct {
	environment scene.Environment // the effective one (Environment.Effective)
	light       scene.Daylight    // the sun's or the moon's
	eye         graphics.Vector
	matrices    sceneplan.CameraMatrices
}

// setFrameUniforms keeps what every draw of the frame shares, from the effective environment
// (Environment.Effective), for useProgram to give each program the frame uses.
func (renderer *SceneRenderer) setFrameUniforms(environment scene.Environment, light scene.Daylight, eye graphics.Vector, matrices sceneplan.CameraMatrices) {
	renderer.frameNumber++
	renderer.frame = frameInputs{environment: environment, light: light, eye: eye, matrices: matrices}
}

// useProgram makes a scene program the one that draws, giving it what the frame's programs share
// the first time the frame uses it: the core's and each shading's are given it alike.
func (renderer *SceneRenderer) useProgram(program *program) {
	program.use()
	if program.preparedFrame == renderer.frameNumber {
		return
	}
	program.preparedFrame = renderer.frameNumber
	frame := &renderer.frame
	environment, light := &frame.environment, &frame.light
	program.setMatrix("viewProjection", frame.matrices.ViewProjection)
	program.setVector4("depthBiasAxis", sceneplan.DepthBiasAxis(frame.matrices.View, frame.matrices.Projection))
	program.setFloat("verticalScale", environment.VerticalScale)
	program.setFloat("vertexVerticalScale", environment.VerticalScale)
	program.setFloat("outputExponent", renderer.outputExponent())
	program.setVector3("cameraPosition", frame.eye)
	program.setVector3("viewerPosition", frame.eye)
	program.setVector3("sunDirection", light.LightDirection)
	program.setVector3("sunColor", light.LightColor)
	program.setVector3("skyColor", light.SkyLight)
	program.setVector3("horizonColor", light.Horizon)
	program.setVector3("groundColor", light.GroundLight)
	program.setFloat("ambient", environment.Ambient)
	program.setFloat("brightness", light.Brightness)
	program.setVector3("fogColor", light.Fog)
	program.setVector2("fogRange", environment.FogNear, environment.FogFar)
	program.setFloat("time", float32(renderer.Seconds))
	program.setFloat("vertexTime", float32(renderer.Seconds))
	program.setInteger("surfaceTexture", surfaceTextureUnit)
	setShadingSamplers(program)
}

// drawCommands draws commands in order, blending the transparent ones over what is behind them.
func (renderer *SceneRenderer) drawCommands(commands []sceneplan.Command, view sceneplan.Viewpoint) {
	if len(commands) == 0 {
		return
	}
	renderer.useProgram(renderer.program)
	renderer.functions.Enable(DepthTest)
	renderer.functions.SetDepthFunction(LessOrEqual)
	renderer.drawer = commandDrawer{renderer: renderer, program: renderer.program}
	renderer.planner.Walk(commands, view, &renderer.drawer)
}

// commandDrawer makes the GPU calls of the planner's walk over a frame's commands (sceneplan.Drawer).
// It draws with the program of the material it was last given.
type commandDrawer struct {
	renderer *SceneRenderer
	program  *program
}

// SetBlending mixes what is drawn next over what is behind it by alpha, or adds its light; a
// translucent surface does not hide what is drawn after it, so it writes no depth.
func (drawer *commandDrawer) SetBlending(blending sceneplan.Blending) {
	functions := drawer.renderer.functions
	switch blending {
	case sceneplan.BlendNone:
		functions.SetDepthWrite(true)
		functions.Disable(Blend)
		return
	case sceneplan.BlendAdditive:
		functions.SetBlendFactors(SourceAlpha, One, One, OneMinusSourceAlpha)
	default:
		functions.SetBlendFactors(SourceAlpha, OneMinusSourceAlpha, One, OneMinusSourceAlpha)
	}
	functions.Enable(Blend)
	functions.SetDepthWrite(false)
}

// BeginCommand sets the command's program, material, lights and place.
func (drawer *commandDrawer) BeginCommand(command sceneplan.Command) {
	drawer.useProgramFor(command.Material)
	drawer.setCommand(command)
	drawer.renderer.setMaterial(drawer.program, command.Material)
}

// SwitchMaterial sets a level's own material, and its program when it is another, which then
// needs the command's lights and place too.
func (drawer *commandDrawer) SwitchMaterial(command sceneplan.Command, material *scene.Material) {
	if drawer.useProgramFor(material) {
		drawer.setCommand(command)
	}
	drawer.renderer.setMaterial(drawer.program, material)
}

// useProgramFor makes the program a material is drawn with the drawer's, and tells whether it is
// another.
func (drawer *commandDrawer) useProgramFor(material *scene.Material) bool {
	program := drawer.renderer.programFor(material)
	if program == drawer.program {
		return false
	}
	drawer.program = program
	drawer.renderer.useProgram(program)
	return true
}

// setCommand sets the command's lights and place.
func (drawer *commandDrawer) setCommand(command sceneplan.Command) {
	drawer.renderer.setDrawLights(drawer.program, command.Lights)
	setModel(drawer.program, command.World)
	drawer.program.setVector4("tint", graphics.Vector{1, 1, 1, 1})
}

// Draw draws a mesh, or a batch as the meshes holding its copies, one call each.
func (drawer *commandDrawer) Draw(batch sceneplan.Batch, material *scene.Material) {
	instances, _ := batch.Handle.(*sceneplan.MergedBatch)
	if instances == nil {
		drawer.renderer.drawMesh(batch.Mesh, material)
		return
	}
	for _, merged := range instances.MergedFor(batch.Mesh, batch.Count) {
		drawer.renderer.drawMesh(merged, material)
	}
}

// setMaterial sets what a scene program draws a material with: the core's program its kind, a
// shading's program its parameters and data textures.
func (renderer *SceneRenderer) setMaterial(program *program, material *scene.Material) {
	program.setVector4("baseColor", sceneplan.BaseColorOf(material))
	program.setFloat("alphaCutoff", material.AlphaCutoff)
	program.setInteger("singleSided", boolToInteger(!material.DoubleSided))
	program.setFloat("depthBias", material.DepthBias)
	renderer.textures.setTexture(program, material)
	if program != renderer.program {
		program.setInteger("fogMakesOpaque", boolToInteger(material.Shading.OpaqueInFog))
		renderer.setShading(program, material.Shading)
		return
	}
	program.setInteger("kind", int32(material.Kind))
	// glows turn opaque in thick fog, as a shading that asks for it does
	program.setInteger("fogMakesOpaque", boolToInteger(material.Kind == scene.GlowKind))
}

// setModel sets the model matrix, and the normal matrix and handedness that go with it.
func setModel(program *program, model graphics.Matrix) {
	program.setMatrix("model", model)
	program.setMatrix3("normalMatrix", sceneplan.NormalMatrix(model))
	program.setFloat("modelHandedness", sceneplan.Handedness(model))
}

// switchUVs turns the UV attribute on for textured draws and off for the others, only when it
// changes: every call crosses into the platform's bindings, and the textured draws come together.
func (renderer *SceneRenderer) switchUVs(on bool) {
	if on == renderer.uvsOn {
		return
	}
	if on {
		renderer.functions.EnableVertexAttribute(uvAttribute)
	} else {
		renderer.functions.DisableVertexAttribute(uvAttribute)
	}
	renderer.uvsOn = on
}

// uvAttribute is the index of the scene shader's UVs (sceneAttributes). They have a buffer of
// their own, so the interleaved vertices are the same with or without them, and an untextured
// draw only switches the attribute off.
const uvAttribute = 3

// describeSceneVertexLayout tells where position, normal and colour are in sceneplan's interleaved
// vertices, in the bound vertex buffer; with no vertex array objects, before every draw.
func describeSceneVertexLayout(functions Functions) {
	stride := sceneplan.FloatsPerVertex * 4
	functions.DescribeVertexAttribute(0, 3, Float, false, stride, 0)
	functions.DescribeVertexAttribute(1, 3, Float, false, stride, 3*4)
	functions.DescribeVertexAttribute(2, 4, Float, false, stride, 6*4)
}
