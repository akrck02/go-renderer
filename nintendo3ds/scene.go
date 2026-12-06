//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>

static void setVector(int location, float x, float y, float z, float w) {
	C3D_FVUnifSet(GPU_VERTEX_SHADER, location, x, y, z, w);
}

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

// setBlending switches between opaque surfaces (0), which write depth, and translucent ones,
// blended over what is behind them by alpha (1) or adding their light (2), without hiding what is
// drawn after them.
static void setBlending(int blending) {
	if (blending == 2) {
		C3D_AlphaBlend(GPU_BLEND_ADD, GPU_BLEND_ADD, GPU_SRC_ALPHA, GPU_ONE, GPU_ONE, GPU_ONE_MINUS_SRC_ALPHA);
		C3D_DepthTest(true, GPU_GEQUAL, GPU_WRITE_COLOR);
		return;
	}
	if (blending == 1) {
		C3D_AlphaBlend(GPU_BLEND_ADD, GPU_BLEND_ADD, GPU_SRC_ALPHA, GPU_ONE_MINUS_SRC_ALPHA, GPU_ONE, GPU_ONE_MINUS_SRC_ALPHA);
		C3D_DepthTest(true, GPU_GEQUAL, GPU_WRITE_COLOR);
		return;
	}
	C3D_AlphaBlend(GPU_BLEND_ADD, GPU_BLEND_ADD, GPU_ONE, GPU_ZERO, GPU_ONE, GPU_ZERO);
	C3D_DepthTest(true, GPU_GEQUAL, GPU_WRITE_ALL);
}

// setAlphaCutoff cuts away the pixels whose alpha is under cutoff, from 0 to 255, with the GPU's
// alpha test, the PICA200's own discard; 0 cuts nothing.
static void setAlphaCutoff(int cutoff) {
	C3D_AlphaTest(cutoff > 0, GPU_GEQUAL, cutoff);
}

// drawBakedElements draws a piece of a baked mesh: interleaved position (3 floats) and colour (4
// bytes), and 16-bit indices.
static void drawBakedElements(void* vertices, void* indices, int count) {
	C3D_AttrInfo* attributeInfo = C3D_GetAttrInfo();
	AttrInfo_Init(attributeInfo);
	AttrInfo_AddLoader(attributeInfo, 0, GPU_FLOAT, 3);
	AttrInfo_AddLoader(attributeInfo, 1, GPU_UNSIGNED_BYTE, 4);
	C3D_BufInfo* bufferInfo = C3D_GetBufInfo();
	BufInfo_Init(bufferInfo);
	BufInfo_Add(bufferInfo, vertices, 3 * sizeof(float) + 4, 2, 0x10);
	C3D_DrawElements(GPU_TRIANGLES, count, C3D_UNSIGNED_SHORT, indices);
}

// drawBakedTexturedElements draws a piece of a baked textured mesh: position (3 floats), colour (4
// bytes) and UV (2 floats), and 16-bit indices.
static void drawBakedTexturedElements(void* vertices, void* indices, int count) {
	C3D_AttrInfo* attributeInfo = C3D_GetAttrInfo();
	AttrInfo_Init(attributeInfo);
	AttrInfo_AddLoader(attributeInfo, 0, GPU_FLOAT, 3);
	AttrInfo_AddLoader(attributeInfo, 1, GPU_UNSIGNED_BYTE, 4);
	AttrInfo_AddLoader(attributeInfo, 2, GPU_FLOAT, 2);
	C3D_BufInfo* bufferInfo = C3D_GetBufInfo();
	BufInfo_Init(bufferInfo);
	BufInfo_Add(bufferInfo, vertices, 3 * sizeof(float) + 4 + 2 * sizeof(float), 3, 0x210);
	C3D_DrawElements(GPU_TRIANGLES, count, C3D_UNSIGNED_SHORT, indices);
}

// drawSceneElements draws a piece of a mesh: interleaved position (3), normal (3) and colour (4)
// floats, and 16-bit indices.
static void drawSceneElements(void* vertices, void* indices, int count) {
	C3D_AttrInfo* attributeInfo = C3D_GetAttrInfo();
	AttrInfo_Init(attributeInfo);
	AttrInfo_AddLoader(attributeInfo, 0, GPU_FLOAT, 3);
	AttrInfo_AddLoader(attributeInfo, 1, GPU_FLOAT, 3);
	AttrInfo_AddLoader(attributeInfo, 2, GPU_FLOAT, 4);
	C3D_BufInfo* bufferInfo = C3D_GetBufInfo();
	BufInfo_Init(bufferInfo);
	BufInfo_Add(bufferInfo, vertices, 10 * sizeof(float), 3, 0x210);
	C3D_DrawElements(GPU_TRIANGLES, count, C3D_UNSIGNED_SHORT, indices);
}
*/
import "C"

import (
	_ "embed"
	"time"
	"unsafe"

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
// baked.v.pica. Water, whose reflection depends on the camera, and moving nodes (scene.Node's
// Moving), whose light changes as they turn, are shaded on the GPU by scene.v.pica, with the four
// lamps each draw takes: baking a ship again each time it turned took most of a frame with a few
// dozen of them.
type SceneRenderer struct {
	screen      *Screen
	water       *Shader
	baked       *Shader
	textured    *Shader // baked.v.pica with UVs, for textured materials
	waterPlaces waterLocations
	bakedPlaces bakedLocations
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
}

// waterLocations are where scene.v.pica reads each uniform.
type waterLocations struct {
	viewProjection, camera, sunDirection, sunColour, ambientGround, ambientSpan int
	waterLight, skyReflection, fogColour, settings, fog                         int
	model, normalMatrix, baseColour, weights, minimumAlpha                      int
	lampPosition, lampColour                                                    int
}

// bakedLocations are where baked.v.pica reads each uniform.
type bakedLocations struct {
	viewProjection, camera, settings, fog, fogColour, model int
}

// NewSceneRenderer loads the scene shaders for drawing on the screen.
func NewSceneRenderer(screen *Screen) (*SceneRenderer, error) {
	water, err := LoadShader(sceneShaderBinary)
	if err != nil {
		return nil, err
	}
	baked, err := LoadShader(bakedShaderBinary)
	if err != nil {
		water.Free()
		return nil, err
	}
	textured, err := LoadShader(bakedTexturedShaderBinary)
	if err != nil {
		water.Free()
		baked.Free()
		return nil, err
	}
	planner := sceneplan.NewPlanner(sceneplan.MergingStore{})
	// 256 × 256 cells of water were 131 072 of the sample island's 160 756 triangles, through the
	// slow full shader; without waves 32 × 32 is enough, fine near the camera for the fog.
	planner.WaterGridDivisions = waterGridDivisions
	renderer := &SceneRenderer{screen: screen, water: water, baked: baked, textured: textured, textures: newTextureStore(),
		planner: planner, meshes: newMeshesOnGPU()}
	renderer.waterPlaces = waterLocations{
		viewProjection: water.Uniform("viewProjection"), camera: water.Uniform("camera"),
		sunDirection: water.Uniform("sunDirection"), sunColour: water.Uniform("sunColour"),
		ambientGround: water.Uniform("ambientGround"), ambientSpan: water.Uniform("ambientSpan"),
		waterLight: water.Uniform("waterLight"), skyReflection: water.Uniform("skyReflection"),
		fogColour: water.Uniform("fogColour"), settings: water.Uniform("settings"), fog: water.Uniform("fog"),
		model: water.Uniform("model"), normalMatrix: water.Uniform("normalMatrix"),
		baseColour: water.Uniform("baseColour"), weights: water.Uniform("weights"),
		minimumAlpha: water.Uniform("minimumAlpha"),
		lampPosition: water.Uniform("lampPosition"), lampColour: water.Uniform("lampColour"),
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
	places := renderer.waterPlaces
	SetMatrix(places.viewProjection, viewProjection)
	setVector(places.camera, shading.camera)
	setVector(places.sunDirection, shading.sunDirection)
	setVector(places.sunColour, shading.sunColour)
	setVector(places.ambientGround, shading.ambientGround)
	setVector(places.ambientSpan, shading.ambientSpan)
	setVector(places.waterLight, shading.waterLight)
	setVector(places.skyReflection, shading.skyReflection)
	setVector(places.fogColour, shading.fogColour)
	setVector(places.settings, shading.settings)
	setVector(places.fog, shading.fog)
}

func (renderer *SceneRenderer) drawCommands(commands []sceneplan.Command, view sceneplan.Viewpoint) {
	if len(commands) == 0 {
		return
	}
	blending := sceneplan.BlendingOf(commands[0])
	C.setBlending(C.int(blending))
	cutoff := 0
	for _, command := range commands {
		if wanted := sceneplan.BlendingOf(command); wanted != blending {
			blending = wanted
			C.setBlending(C.int(blending)) // the numbers are sceneplan's Blending: 0, 1, 2
		}
		if wanted := alphaCutoffByte(command.Material.AlphaCutoff); wanted != cutoff {
			cutoff = wanted
			C.setAlphaCutoff(C.int(cutoff))
		}
		renderer.drawCommand(command, view)
	}
	if cutoff != 0 {
		C.setAlphaCutoff(0) // what is drawn next (the overlay, lights) is not cut
	}
}

func (renderer *SceneRenderer) drawCommand(command sceneplan.Command, view sceneplan.Viewpoint) {
	draw := renderer.drawBaked
	if command.Material.Kind == scene.WaterKind || command.Node.Moving {
		// Water's light depends on the camera, and a moving node's on how it turns: both are lit
		// on the GPU, from a copy of the mesh made once, instead of baked again and again.
		draw = renderer.drawShaded
		renderer.prepareShaded(command)
	} else {
		renderer.prepareBaked(command)
	}
	if command.Node.Instances != nil {
		forest := renderer.meshes.wholeForest(command.Node)
		draw(command, forest)
		renderer.planner.Count(sceneplan.MainPass, command.Node.Mesh, len(command.Node.Instances.Transforms))
		return
	}
	mesh, visible := renderer.planner.MeshToDraw(command, view)
	if !visible {
		return
	}
	draw(command, mesh)
	renderer.planner.Count(sceneplan.MainPass, mesh, 0)
}

// prepareBaked binds the baked shader a command needs, textured or not, and sets its placement,
// its texture and the colour stage that multiplies it.
func (renderer *SceneRenderer) prepareBaked(command sceneplan.Command) {
	if !sceneplan.IsTextured(command.Material) {
		renderer.textures.useNone()
		renderer.bind(renderer.baked)
		SetMatrix(renderer.bakedPlaces.model, command.World)
		return
	}
	renderer.textures.use(command.Material.Texture)
	renderer.bind(renderer.textured)
	SetMatrix(renderer.texturedPlaces.model, command.World)
	setVector(renderer.texturePlacement, graphics.Vector(sceneplan.TexturePlacement(command.Material)))
}

// prepareShaded binds the full shader and sets what one command it draws needs: water, or a
// moving node's lit, flat or glowing mesh.
func (renderer *SceneRenderer) prepareShaded(command sceneplan.Command) {
	renderer.textures.useNone() // shaded on the GPU: water and moving nodes draw without textures
	renderer.bind(renderer.water)
	places := renderer.waterPlaces
	setVector(places.baseColour, sceneplan.BaseColorOf(command.Material))
	setVector(places.weights, materialWeights(command.Material.Kind, renderer.light.brightness))
	setVector(places.minimumAlpha, graphics.Vector{minimumAlpha(command.Material.Kind), 0, 0, 0})
	SetMatrix(places.model, command.World)
	normal := sceneplan.NormalMatrix(command.World) // column by column
	for row := range 3 {
		setVector(places.normalMatrix+row, graphics.Vector{normal[row], normal[3+row], normal[6+row], 0})
	}
	lamps := lampUniformsOf(command.Lights, renderer.frame.Lights)
	for slot := range lamps.positions {
		setVector(places.lampPosition+slot, lamps.positions[slot])
		setVector(places.lampColour+slot, lamps.colours[slot])
	}
}

func (renderer *SceneRenderer) drawShaded(command sceneplan.Command, mesh *scene.Mesh) {
	for _, piece := range renderer.meshes.uploadShaded(mesh).pieces {
		C.drawSceneElements(piece.vertices, piece.indices, C.int(piece.count))
	}
}

func (renderer *SceneRenderer) drawBaked(command sceneplan.Command, mesh *scene.Mesh) {
	key := bakeKey{
		normalMatrix: sceneplan.NormalMatrix(command.World),
		baseColour:   sceneplan.BaseColorOf(command.Material),
		kind:         command.Material.Kind,
		light:        renderer.light,
		lamps:        lampKeyOf(command.Lights, renderer.frame.Lights, command.World),
		textured:     sceneplan.IsTextured(command.Material),
	}
	for _, piece := range renderer.meshes.bakedFor(mesh, key, command.Material).pieces {
		if key.textured {
			C.drawBakedTexturedElements(piece.vertices, piece.indices, C.int(piece.count))
			continue
		}
		C.drawBakedElements(piece.vertices, piece.indices, C.int(piece.count))
	}
}

// uploadPieces copies interleaved vertices and their triangles to linear memory, cut into pieces
// of 16-bit indices.
func uploadPieces(vertices []float32, indices []uint32, floatsPerVertex int, reusedIndices *[]uint16) *meshOnGPU {
	onGPU := &meshOnGPU{}
	if len(vertices) == 0 {
		return onGPU
	}
	for _, piece := range splitForShortIndices(vertices, indices, floatsPerVertex, reusedIndices) {
		pieceVertices := copyToLinearMemory(unsafe.Pointer(&piece.vertices[0]), len(piece.vertices)*4)
		pieceIndices := copyToLinearMemory(unsafe.Pointer(&piece.indices[0]), len(piece.indices)*2)
		if pieceVertices == nil || pieceIndices == nil {
			freeLinearMemory(pieceVertices)
			freeLinearMemory(pieceIndices)
			break // out of linear memory: draw what fits
		}
		onGPU.pieces = append(onGPU.pieces, pieceOnGPU{vertices: pieceVertices, indices: pieceIndices, count: len(piece.indices)})
	}
	return onGPU
}

func (onGPU *meshOnGPU) free() {
	for _, piece := range onGPU.pieces {
		freeLinearMemory(piece.vertices)
		freeLinearMemory(piece.indices)
	}
	onGPU.pieces = nil
}

func setVector(location int, value graphics.Vector) {
	if location < 0 {
		return
	}
	C.setVector(C.int(location), C.float(value[0]), C.float(value[1]), C.float(value[2]), C.float(value[3]))
}
