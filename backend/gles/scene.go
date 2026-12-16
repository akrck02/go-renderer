package gles

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// SceneRenderer draws a scene.Scene in its simplest form: lit meshes and instances, the light of
// the time of day, a few point lights a draw, fog, translucent water and, over them, the overlay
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

	functions    Functions
	program      *program
	quads        *quadPass
	planner      *sceneplan.Planner
	textures     *textureStore
	meshes       *meshStore
	uvsOn        bool                   // the UV attribute is on: the overlay's quads need it off, as they left it
	attributesOn bool                   // the vertex attributes were switched on in the context
	frameLights  []sceneplan.FrameLight // the frame's point lights, which each draw takes a few of
	plans        int                    // frames planned, so tests can tell DrawViews plans once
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
	return &SceneRenderer{functions: functions, program: shaders, quads: quads,
		planner:  sceneplan.NewPlanner(sceneplan.MergingStore{}),
		textures: newTextureStore(functions, limits, told),
		meshes:   newMeshStore(functions, limits, told)}, nil
}

// Draw draws a frame of the scene seen by the camera, in the target framebuffer of width × height
// pixels.
func (renderer *SceneRenderer) Draw(world *scene.Scene, camera viewpoint.Lens, width, height int) {
	renderer.functions.BindFramebuffer(FramebufferTarget, renderer.Target)
	renderer.quads.target = renderer.Target
	frame := renderer.plan(world, camera, width, height)
	renderer.functions.SetViewport(0, 0, width, height)
	renderer.clear(frame.Light)
	renderer.setFrameUniforms(world.Environment.EffectiveLight(), frame.Light, camera.Position, frame.Matrices)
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
	// Eye is the eye in the world: lighting, fog and the water's reflection are worked out from it.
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
		renderer.setFrameUniforms(world.Environment.EffectiveLight(), frame.Light, view.Eye, matrices)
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
	renderer.textures.beginFrame(renderer.program)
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

func (renderer *SceneRenderer) setFrameUniforms(environment scene.Environment, light scene.Daylight, eye graphics.Vector, matrices sceneplan.CameraMatrices) {
	program := renderer.program
	program.use()
	program.setMatrix("viewProjection", matrices.ViewProjection)
	program.setVector4("depthBiasAxis", sceneplan.DepthBiasAxis(matrices.View, matrices.Projection))
	program.setFloat("verticalScale", environment.EffectiveVerticalScale())
	program.setFloat("outputExponent", renderer.outputExponent())
	program.setVector3("cameraPosition", eye)
	program.setVector3("viewerPosition", eye)
	program.setVector3("sunDirection", light.LightDirection)
	program.setVector3("sunColor", light.LightColor)
	program.setVector3("skyColor", light.SkyLight)
	program.setVector3("groundColor", light.GroundLight)
	program.setFloat("ambient", environment.Ambient)
	program.setFloat("brightness", light.Brightness)
	program.setVector3("fogColor", light.Fog)
	program.setVector2("fogRange", environment.FogNear, environment.FogFar)
}

// drawCommands draws commands in order, blending the transparent ones over what is behind them.
func (renderer *SceneRenderer) drawCommands(commands []sceneplan.Command, view sceneplan.Viewpoint) {
	if len(commands) == 0 {
		return
	}
	functions := renderer.functions
	renderer.program.use()
	functions.Enable(DepthTest)
	functions.SetDepthFunction(LessOrEqual)
	transparent := commands[0].Transparent
	if transparent {
		functions.Enable(Blend)
		functions.SetDepthWrite(false) // translucent surfaces do not hide what is drawn after them
	}
	blending := sceneplan.BlendNone
	for _, command := range commands {
		if wanted := sceneplan.BlendingOf(command); transparent && wanted != blending {
			renderer.blendFor(wanted)
			blending = wanted
		}
		renderer.drawCommand(command, view)
	}
	if transparent {
		functions.SetDepthWrite(true)
		functions.Disable(Blend)
	}
}

// blendFor mixes what is drawn next over what is behind it by alpha, or adds its light.
func (renderer *SceneRenderer) blendFor(blending sceneplan.Blending) {
	if blending == sceneplan.BlendAdditive {
		renderer.functions.SetBlendFactors(SourceAlpha, One, One, OneMinusSourceAlpha)
		return
	}
	renderer.functions.SetBlendFactors(SourceAlpha, OneMinusSourceAlpha, One, OneMinusSourceAlpha)
}

func (renderer *SceneRenderer) drawCommand(command sceneplan.Command, view sceneplan.Viewpoint) {
	program := renderer.program
	renderer.setMaterial(command.Material)
	renderer.setDrawLights(command.Lights)
	if command.Node.Instances != nil {
		renderer.drawInstances(command, view)
		return
	}
	mesh, visible := renderer.planner.MeshToDraw(command, view)
	if !visible {
		return
	}
	renderer.setModel(command.World)
	program.setVector4("tint", graphics.Vector{1, 1, 1, 1})
	renderer.drawMesh(mesh, command.Material)
	renderer.planner.Count(sceneplan.MainPass, mesh, 0)
}

// setMaterial sets what the scene shader draws a material with.
func (renderer *SceneRenderer) setMaterial(material *scene.Material) {
	program := renderer.program
	program.setVector4("baseColor", sceneplan.BaseColorOf(material))
	program.setFloat("alphaCutoff", material.AlphaCutoff)
	program.setInteger("singleSided", boolToInteger(!material.DoubleSided))
	program.setFloat("depthBias", material.DepthBias)
	program.setInteger("kind", int32(material.Kind))
	renderer.textures.setTexture(program, material)
}

// drawInstances draws the visible instances of a node at the level of detail the planner chose
// for their cell: each batch as meshes holding its copies, one call each, in its level's material.
func (renderer *SceneRenderer) drawInstances(command sceneplan.Command, view sceneplan.Viewpoint) {
	drawn := command.Material // the material set for the command
	for _, batch := range renderer.planner.InstanceBatches(command, view, sceneplan.MainPass) {
		instances, _ := batch.Handle.(*sceneplan.MergedBatch)
		if instances == nil || batch.Count == 0 {
			continue
		}
		if material := sceneplan.LevelMaterial(batch.Mesh, command.Material); material != drawn {
			renderer.setMaterial(material)
			drawn = material
		}
		renderer.setModel(command.World)
		renderer.program.setVector4("tint", graphics.Vector{1, 1, 1, 1})
		for _, merged := range instances.MergedFor(batch.Mesh, batch.Count) {
			renderer.drawMesh(merged, drawn)
		}
		renderer.planner.Count(sceneplan.MainPass, batch.Mesh, batch.Count)
	}
}

// setModel sets the model matrix, and the normal matrix and handedness that go with it.
func (renderer *SceneRenderer) setModel(model graphics.Matrix) {
	renderer.program.setMatrix("model", model)
	renderer.program.setMatrix3("normalMatrix", sceneplan.NormalMatrix(model))
	renderer.program.setFloat("modelHandedness", sceneplan.Handedness(model))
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
