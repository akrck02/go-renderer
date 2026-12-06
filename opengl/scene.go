package opengl

import (
	"time"
	"unsafe"
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// SceneRenderer draws a scene.Scene. Meshes and instances are uploaded once and kept on the
// GPU; they are uploaded again only when marked Dirty (for simulations).
// It must be created and used on the thread that owns the OpenGL context.
type SceneRenderer struct {
	Shadows    ShadowSettings
	Profiling  bool            // measure CPU and GPU times into Statistics (waits for the GPU every frame)
	Statistics FrameStatistics // the last frame drawn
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
	levelVariation      *levelVariationTexture
	seabed              *seabedMap
	textures            *textureStore
	frameLights         []sceneplan.FrameLight                     // the frame's point lights, which each draw takes a few of
	lightValues         [2][4 * sceneplan.MaxLightsPerDraw]float32 // the draw's lights as uniforms: positions, colours
	matrices            sceneplan.CameraMatrices                   // the last DrawIn's camera, which the overlay places labels with
	// releasedMeshes holds the buffers of meshes the program let go of, deleted at the next frame;
	// letGo is the slice they are taken into, reused.
	releasedMeshes *handles.Released[*meshBuffers]
	letGo          []*meshBuffers
}

// ShadowSettings controls the sun shadows (see sceneplan.ShadowSettings).
type ShadowSettings = sceneplan.ShadowSettings

// DefaultShadowSettings returns enabled shadows with automatic sizes.
func DefaultShadowSettings() ShadowSettings { return sceneplan.DefaultShadowSettings() }

// FrameStatistics describes the last frame drawn (see sceneplan.FrameStatistics).
type FrameStatistics = sceneplan.FrameStatistics

// PassTimes are GPU durations of the passes of one frame.
type PassTimes = sceneplan.PassTimes

// shaderProgram is a linked program with its uniform locations cached by name.
type shaderProgram struct {
	handle    uint32
	locations map[string]int32
	// staging holds a matrix or a vector on its way to OpenGL: a pointer to a value on the stack
	// would move the value to the heap at every call, as cgo's arguments must.
	staging [16]float32
}

// contextOwner is a renderer, and so its OpenGL context, as the handles a scene's things keep
// (Mesh.GPU, Instances.GPU, SkyImage.GPU, LevelVariation.GPU) name it: two windows each have a
// context and a renderer of their own, and each draws with its own names (see package handles).
type contextOwner = weak.Pointer[SceneRenderer]

type meshBuffers struct {
	vertexArray, vertexBuffer, indexBuffer uint32
	uvBuffer                               uint32 // 0 until the mesh is drawn with a texture or has UVs
	elementCount                           int32
	indexed                                bool
}

const bytesPerFloat = 4

// firstFloat points GL at a slice's first value, or at nothing for an empty slice. gl.Ptr does
// the same, but takes an interface: handing it the slice copies the slice's header to the heap
// on every call, which a frame cannot afford.
func firstFloat(values []float32) unsafe.Pointer {
	if len(values) == 0 {
		return nil
	}
	return unsafe.Pointer(&values[0])
}

// NewSceneRenderer compiles the scene shaders; the overlay's text is drawn in fonts
// (overlay.Fonts{} for the default ones). Call it after the OpenGL context exists.
func NewSceneRenderer(fonts overlay.Fonts) (*SceneRenderer, error) {
	sceneProgram, err := newShaderProgram(sceneVertexShader, sceneFragmentShader)
	if err != nil {
		return nil, err
	}
	sky, err := newSkyRenderer()
	if err != nil {
		return nil, err
	}
	renderer := &SceneRenderer{sceneProgram: sceneProgram, sky: sky, Shadows: DefaultShadowSettings(), profiler: newPassProfiler(),
		releasedMeshes: &handles.Released[*meshBuffers]{}}
	renderer.self = weak.Make(renderer)
	renderer.planner = sceneplan.NewPlanner(instanceBatches{owner: renderer.self})
	sky.owner = renderer.self
	if renderer.shadow, err = newShadowMap(renderer.Shadows.EffectiveResolution()); err != nil {
		return nil, err
	}
	if renderer.seabed, err = newSeabedMap(seabedResolution, renderer.self); err != nil {
		return nil, err
	}
	renderer.levelVariation = newLevelVariationTexture(renderer.self)
	renderer.textures = newTextureStore()
	if renderer.overlay, err = NewFlatRenderer(fonts); err != nil {
		return nil, err
	}
	return renderer, nil
}

func newShaderProgram(vertexSource, fragmentSource string) (*shaderProgram, error) {
	handle, err := newProgram(vertexSource, fragmentSource)
	if err != nil {
		return nil, err
	}
	return &shaderProgram{handle: handle, locations: map[string]int32{}}, nil
}

func (program *shaderProgram) location(name string) int32 {
	if location, cached := program.locations[name]; cached {
		return location
	}
	location := gl.GetUniformLocation(program.handle, gl.Str(name+"\x00"))
	program.locations[name] = location
	return location
}

func (program *shaderProgram) setVector3(name string, value graphics.Vector) {
	gl.Uniform3f(program.location(name), value[0], value[1], value[2])
}

func (program *shaderProgram) setVector4(name string, value graphics.Vector) {
	copy(program.staging[:], value[:])
	gl.Uniform4fv(program.location(name), 1, &program.staging[0])
}

func (program *shaderProgram) setMatrix(name string, value graphics.Matrix) {
	copy(program.staging[:], value[:])
	gl.UniformMatrix4fv(program.location(name), 1, false, &program.staging[0])
}

// setModel places a draw: its model matrix, the matrix that turns its normals and its handedness,
// worked out here rather than in every vertex (a model with no inverse, flattened along an axis,
// has no determinant to read them from).
func (program *shaderProgram) setModel(model graphics.Matrix) {
	program.setMatrix("model", model)
	normals := sceneplan.NormalMatrix(model)
	copy(program.staging[:], normals[:])
	gl.UniformMatrix3fv(program.location("normalMatrix"), 1, false, &program.staging[0])
	program.setFloat("modelHandedness", sceneplan.Handedness(model))
}

func (program *shaderProgram) setFloat(name string, value float32) {
	gl.Uniform1f(program.location(name), value)
}

func (program *shaderProgram) setInteger(name string, value int32) {
	gl.Uniform1i(program.location(name), value)
}

// boolToInteger is 1 for true and 0 for false: a shader's switch, for an int uniform.
func boolToInteger(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// Draw renders the scene from the camera into the current framebuffer of the given size, then its
// overlay on top. seconds is the elapsed time, which animates water and waterfalls.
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
	renderer.deleteReleasedMeshes()
	frame := renderer.planner.Plan(world, camera, area.Width, area.Height, renderer.Shadows)
	renderer.rememberFramebuffers()
	renderer.measurePass("seabed", func() { renderer.seabed.update(frame.Seabed, renderer.textures) })
	var err error
	renderer.measurePass("shadows", func() { err = renderer.renderShadows(world, frame, seconds) })
	renderer.restoreFramebuffers() // the map passes drew into their own
	shadowsReady := err == nil && frame.Shadow.Enabled
	clearFrame(frame.Light, area, over)
	renderer.setFrameUniforms(world.Environment.EffectiveLight(), frame.Light, camera, frame.Matrices, seconds)
	renderer.shadow.bindForLighting(renderer.sceneProgram, frame.Shadow.Region, shadowsReady)
	renderer.seabed.bindForWater(renderer.sceneProgram, world.Environment.Water)
	renderer.levelVariation.bind(renderer.sceneProgram, world.Environment.Water)
	renderer.textures.beginFrame(renderer.sceneProgram)
	renderer.frameLights = frame.Lights
	renderer.measurePass("scene", func() { renderer.executeDrawCommands(frame.Opaque, frame.View) })
	if !over {
		renderer.measurePass("sky", func() {
			renderer.sky.draw(world.Environment.EffectiveLight(), frame.Light, camera, frame.Matrices, seconds)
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
// current framebuffer, with the camera of the last DrawIn.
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
		renderer.drawGeometry(program, command, frame.Shadow.View, sceneplan.ShadowPass)
	}
	renderer.shadow.renderShadowPass(frame.Commands, frame.Shadow.Region, world.Environment.EffectiveVerticalScale(), world.Environment.Wind, seconds, renderer.textures, drawCaster)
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

// setFrameUniforms sets what every draw of the frame shares; the light is the sun or the moon.
func (renderer *SceneRenderer) setFrameUniforms(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens, matrices sceneplan.CameraMatrices, seconds float64) {
	program := renderer.sceneProgram
	gl.UseProgram(program.handle)
	program.setMatrix("projection", matrices.Projection)
	program.setMatrix("view", matrices.View)
	program.setVector4("depthBiasAxis", sceneplan.DepthBiasAxis(matrices.View, matrices.Projection))
	program.setFloat("verticalScale", environment.EffectiveVerticalScale())
	program.setVector3("sunDirection", light.LightDirection)
	program.setVector3("sunColor", light.LightColor)
	program.setVector3("skyColor", light.SkyLight)
	program.setVector3("horizonColor", light.Horizon)
	program.setVector3("groundColor", light.GroundLight)
	program.setFloat("ambient", environment.Ambient)
	program.setVector3("fogColor", light.Fog)
	program.setFloat("brightness", light.Brightness)
	setWind(program, environment.Wind)
	gl.Uniform2f(program.location("fogRange"), environment.FogNear, environment.FogFar)
	setSeason(program, environment)
	program.setVector3("cameraPosition", camera.Position)
	program.setFloat("time", float32(seconds))
	program.setFloat("waveLength", sceneplan.WaveLengthFor(environment.Water))
}

// setSeason sets the snow and the colour of the foliage.
func setSeason(program *shaderProgram, environment scene.Environment) {
	program.setVector4("foliageTint", environment.FoliageTint)
	if environment.Snow == nil {
		program.setInteger("snowEnabled", 0)
		return
	}
	program.setInteger("snowEnabled", 1)
	program.setFloat("snowLevel", environment.Snow.Level)
	program.setFloat("snowBlend", max(environment.Snow.Blend, 1e-6))
	program.setVector3("snowColor", environment.Snow.Color)
}

func (renderer *SceneRenderer) executeDrawCommands(commands []sceneplan.Command, view sceneplan.Viewpoint) {
	gl.UseProgram(renderer.sceneProgram.handle)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LEQUAL)
	blending := sceneplan.BlendNone
	for _, command := range commands {
		if wanted := sceneplan.BlendingOf(command); wanted != blending {
			setBlending(wanted)
			blending = wanted
		}
		renderer.drawNode(command, view)
	}
	if blending != sceneplan.BlendNone {
		disableBlending()
	}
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

func (renderer *SceneRenderer) drawNode(command sceneplan.Command, view sceneplan.Viewpoint) {
	program := renderer.sceneProgram
	renderer.setMaterial(command.Material)
	program.setInteger("levelVariationEnabled", boolToInteger(command.SeaSurface && renderer.levelVariation.active))
	program.setInteger("seaSurface", boolToInteger(command.SeaSurface))
	renderer.setDrawLights(command.Lights)
	renderer.drawGeometry(program, command, view, sceneplan.MainPass)
}

// setMaterial sets what the scene shader draws a material with.
func (renderer *SceneRenderer) setMaterial(material *scene.Material) {
	program := renderer.sceneProgram
	program.setVector4("baseColor", sceneplan.BaseColorOf(material))
	program.setFloat("alphaCutoff", material.AlphaCutoff)
	program.setInteger("singleSided", boolToInteger(!material.DoubleSided))
	program.setInteger("kind", int32(material.Kind))
	program.setInteger("foliage", boolToInteger(material.Foliage))
	renderer.textures.setTexture(program, material)
}

func drawSingle(program *shaderProgram, buffers *meshBuffers) {
	program.setInteger("instanced", 0)
	gl.BindVertexArray(buffers.vertexArray)
	if buffers.indexed {
		gl.DrawElementsWithOffset(gl.TRIANGLES, buffers.elementCount, gl.UNSIGNED_INT, 0)
	} else {
		gl.DrawArrays(gl.TRIANGLES, 0, buffers.elementCount)
	}
}

func drawInstanced(program *shaderProgram, batch *instanceBatch, count int) {
	program.setInteger("instanced", 1)
	gl.BindVertexArray(batch.vertexArray)
	if batch.mesh.indexed {
		gl.DrawElementsInstanced(gl.TRIANGLES, batch.mesh.elementCount, gl.UNSIGNED_INT, unsafe.Pointer(nil), int32(count))
	} else {
		gl.DrawArraysInstanced(gl.TRIANGLES, 0, batch.mesh.elementCount, int32(count))
	}
}

// uploadMesh returns a mesh's GPU buffers in the owner's context, creating them the first time and
// filling them again when the mesh changed: Dirty, or a version other than the one they hold
// (another window's renderer cleared the mark).
func uploadMesh(owner contextOwner, mesh *scene.Mesh) *meshBuffers {
	mesh.ClearDirty() // counted in its version, which each context's buffers are compared with
	contexts := handles.In[SceneRenderer, *meshBuffers](&mesh.GPU)
	if len(*contexts) > 1 {
		contexts.DropGone() // a renderer replaced before a collection leaves its buffers here
	}
	buffers, version, found := contexts.Of(owner)
	if found && version == mesh.Version() {
		return buffers
	}
	if !found {
		buffers = newMeshBuffers()
		if renderer := owner.Value(); renderer != nil { // it draws, so it lives
			handles.ReleaseWhenCollected(mesh, weak.Make(renderer.releasedMeshes), buffers)
		}
	}
	contexts.Set(owner, buffers, mesh.Version())
	gl.BindVertexArray(buffers.vertexArray)
	fillVertexBuffer(buffers.vertexBuffer, sceneplan.InterleaveVertices(mesh))
	describeVertexLayout()
	fillIndexBuffer(buffers, mesh)
	uvs := sceneplan.UVsToDraw(mesh, mesh.Material)
	if uvs == nil && buffers.uvBuffer != 0 {
		uvs = mesh.SurfaceUVs() // it was drawn textured before: its UVs must follow its new vertices
	}
	if uvs != nil {
		fillUVs(buffers, uvs)
		attachUVs(buffers.vertexArray, buffers.uvBuffer)
	}
	gl.BindVertexArray(0)
	return buffers
}

// uvAttribute is the vertex attribute of the UVs. They have a buffer of their own, so a mesh
// without a texture keeps the vertices it had before textures; with no buffer attached, the
// attribute reads (0, 0), which an untextured draw does not use.
const uvAttribute = 8

// fillUVs uploads a mesh's UVs, making their buffer the first time.
func fillUVs(buffers *meshBuffers, uvs []float32) {
	if buffers.uvBuffer == 0 {
		gl.GenBuffers(1, &buffers.uvBuffer)
	}
	fillVertexBuffer(buffers.uvBuffer, uvs)
}

// attachUVs makes a vertex array read the UVs of a buffer.
func attachUVs(vertexArray, uvBuffer uint32) {
	gl.BindVertexArray(vertexArray)
	gl.BindBuffer(gl.ARRAY_BUFFER, uvBuffer)
	gl.EnableVertexAttribArray(uvAttribute)
	gl.VertexAttribPointerWithOffset(uvAttribute, 2, gl.FLOAT, false, 2*bytesPerFloat, 0)
}

// ensureUVs gives a mesh's buffers UVs when it is drawn with a texture but was uploaded without
// (a simpler version of a textured mesh, a material given a texture later), once.
func ensureUVs(buffers *meshBuffers, mesh *scene.Mesh, material *scene.Material) {
	if buffers.uvBuffer != 0 || !sceneplan.IsTextured(material) {
		return
	}
	fillUVs(buffers, sceneplan.UVsToDraw(mesh, material))
	attachUVs(buffers.vertexArray, buffers.uvBuffer)
	gl.BindVertexArray(0)
}

// deleteReleasedMeshes deletes the buffers and vertex arrays of the meshes the program let go of
// since the last frame (and the collector freed): a program that replaces its meshes again and
// again would otherwise fill the GPU's memory with ones it no longer draws.
func (renderer *SceneRenderer) deleteReleasedMeshes() {
	renderer.letGo = renderer.releasedMeshes.Take(renderer.letGo)
	for _, buffers := range renderer.letGo {
		gl.DeleteVertexArrays(1, &buffers.vertexArray)
		gl.DeleteBuffers(1, &buffers.vertexBuffer)
		gl.DeleteBuffers(1, &buffers.indexBuffer)
		if buffers.uvBuffer != 0 {
			gl.DeleteBuffers(1, &buffers.uvBuffer)
		}
	}
	clear(renderer.letGo)
}

func newMeshBuffers() *meshBuffers {
	buffers := &meshBuffers{}
	gl.GenVertexArrays(1, &buffers.vertexArray)
	gl.GenBuffers(1, &buffers.vertexBuffer)
	gl.GenBuffers(1, &buffers.indexBuffer)
	return buffers
}

func fillVertexBuffer(buffer uint32, data []float32) {
	gl.BindBuffer(gl.ARRAY_BUFFER, buffer)
	if len(data) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(data)*bytesPerFloat, gl.Ptr(data), gl.STATIC_DRAW)
	}
}

func describeVertexLayout() {
	stride := int32(sceneplan.FloatsPerVertex * bytesPerFloat)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, stride, 0)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointerWithOffset(1, 3, gl.FLOAT, false, stride, 3*bytesPerFloat)
	gl.EnableVertexAttribArray(2)
	gl.VertexAttribPointerWithOffset(2, 4, gl.FLOAT, false, stride, 6*bytesPerFloat)
}

func fillIndexBuffer(buffers *meshBuffers, mesh *scene.Mesh) {
	buffers.indexed = len(mesh.Indices) > 0
	if !buffers.indexed {
		buffers.elementCount = int32(mesh.VertexCount())
		return
	}
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.indexBuffer)
	gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(mesh.Indices)*4, gl.Ptr(mesh.Indices), gl.STATIC_DRAW)
	buffers.elementCount = int32(len(mesh.Indices))
}

func fillInstanceBuffer(buffer uint32, data []float32) {
	gl.BindBuffer(gl.ARRAY_BUFFER, buffer)
	if len(data) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(data)*bytesPerFloat, firstFloat(data), gl.DYNAMIC_DRAW)
	}
}

// describeInstanceLayout binds attributes 3-6 (matrix columns) and 7 (color), one per instance.
func describeInstanceLayout() {
	stride := int32(sceneplan.FloatsPerInstance * bytesPerFloat)
	for column := uint32(0); column < 5; column++ {
		attribute := 3 + column
		gl.EnableVertexAttribArray(attribute)
		gl.VertexAttribPointerWithOffset(attribute, 4, gl.FLOAT, false, stride, uintptr(column*4*bytesPerFloat))
		gl.VertexAttribDivisor(attribute, 1)
	}
}
