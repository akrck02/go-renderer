package opengl

import (
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
)

// The texture units of a shading's data textures (scene.Shading.DataTextures), which its source
// reads as shadingDataFirst and shadingDataSecond.
const (
	shadingDataFirstUnit  = 8
	shadingDataSecondUnit = 9
)

// shadingProgram is the scene program built from a scene.Shading's OpenGL source in one renderer's
// context, kept in the shading's GPU field (see package handles), or the error that stopped it:
// a source that does not compile is tried once, and its material drawn by the core's shading.
type shadingProgram struct {
	program *shaderProgram // nil when it did not build
	err     error
}

// programFor is the program a material is drawn with in the main pass: its shading's, built the
// first time it is met, or the core's when it has none, none for OpenGL, or one that failed.
func (renderer *SceneRenderer) programFor(material *scene.Material) *shaderProgram {
	shading := material.Shading
	if shading == nil || shading.Sources.OpenGL == "" {
		return renderer.sceneProgram
	}
	if built := renderer.shadingProgramOf(shading); built.program != nil {
		return built.program
	}
	return renderer.sceneProgram
}

// shadingProgramOf is the renderer's program for a shading, built when it has none yet.
func (renderer *SceneRenderer) shadingProgramOf(shading *scene.Shading) *shadingProgram {
	contexts := handles.In[SceneRenderer, *shadingProgram](&shading.GPU)
	if built, _, found := contexts.Of(renderer.self); found {
		return built
	}
	built := buildShadingProgram(shading)
	contexts.Set(renderer.self, built, 0)
	if built.program != nil {
		renderer.made.shadings[built.program] = struct{}{}
		handles.ReleaseWhenCollected(shading, weak.Make(renderer.releasedShadings), built.program)
	}
	return built
}

// deleteReleasedShadings deletes the programs of the shadings the program let go of since the
// last frame (and the collector freed), as deleteReleasedMeshes does for meshes: a program that
// makes shadings again and again would otherwise fill the GPU with programs it no longer draws.
func (renderer *SceneRenderer) deleteReleasedShadings() {
	renderer.shadingsLetGo = renderer.releasedShadings.Take(renderer.shadingsLetGo)
	for _, program := range renderer.shadingsLetGo {
		renderer.deleteShadingProgram(program)
	}
	clear(renderer.shadingsLetGo)
}

// deleteShadingProgram deletes a shading's program, once: Release may have deleted it.
func (renderer *SceneRenderer) deleteShadingProgram(program *shaderProgram) {
	if _, made := renderer.made.shadings[program]; !made {
		return
	}
	delete(renderer.made.shadings, program)
	gl.DeleteProgram(program.handle)
}

// buildShadingProgram compiles and links a shading's source with the scene shader's prelude and
// main.
func buildShadingProgram(shading *scene.Shading) *shadingProgram {
	source := shading.Sources.OpenGL
	program, err := newShaderProgram(shadingVertexSource(source, shading.MovesVertices), shadingFragmentSource(source))
	if err != nil {
		return &shadingProgram{err: failure.Wrap(failure.CodeOf(err), "shading "+shading.Name, err)}
	}
	return &shadingProgram{program: program}
}

// ShadingError is why a shading's OpenGL source could not be built into a program in this
// renderer's context (ShaderNotCompiled or ProgramNotLinked, with the driver's log), or nil when
// it was built or has not been drawn yet. A shading that failed is drawn by the core's shading.
func (renderer *SceneRenderer) ShadingError(shading *scene.Shading) error {
	contexts := handles.Kept[SceneRenderer, *shadingProgram](&shading.GPU)
	if contexts == nil {
		return nil
	}
	built, _, found := contexts.Of(renderer.self)
	if !found {
		return nil
	}
	return built.err
}

// setShading gives a shading's program its parameters and binds its data textures, uploaded when
// new or changed.
func (renderer *SceneRenderer) setShading(program *shaderProgram, shading *scene.Shading) {
	for index, parameter := range shading.Parameters {
		copy(renderer.parameterValues[index*4:], parameter[:])
	}
	gl.Uniform4fv(program.location("shadingParameters"), scene.MaximumShadingParameters, &renderer.parameterValues[0])
	renderer.dataTextures.bind(shadingDataFirstUnit, shading.DataTextures[0])
	renderer.dataTextures.bind(shadingDataSecondUnit, shading.DataTextures[1])
}

// setShadingSamplers tells a program which units its shading's data textures are bound to.
func setShadingSamplers(program *shaderProgram) {
	program.setInteger("shadingDataFirst", shadingDataFirstUnit)
	program.setInteger("shadingDataSecond", shadingDataSecondUnit)
}

// dataTextureStore uploads shadings' data textures in one renderer's context, and keeps a texture
// of zeros for a shading without one (some drivers check every sampler on every draw). A data
// texture the program let go of has its texture deleted at the next frame (deleteReleased).
type dataTextureStore struct {
	placeholder uint32
	owner       contextOwner
	made        map[uint32]struct{} // the textures it uploaded, for Release
	// released holds the textures of data textures the collector freed; letGo is the slice they
	// are taken into, reused.
	released *handles.Released[uint32]
	letGo    []uint32
}

func newDataTextureStore(owner contextOwner) *dataTextureStore {
	return &dataTextureStore{placeholder: uploadFloatTexture(1, 1, 1, []float32{0}), owner: owner, made: map[uint32]struct{}{},
		released: &handles.Released[uint32]{}}
}

// deleteReleased deletes the textures of the data textures the program let go of.
func (store *dataTextureStore) deleteReleased() {
	store.letGo = store.released.Take(store.letGo)
	for _, handle := range store.letGo {
		store.delete(handle)
	}
	clear(store.letGo)
}

// bind binds a data texture to a unit, uploading it when new or changed, or the texture of zeros
// when there is none or it cannot be read.
func (store *dataTextureStore) bind(unit uint32, texture *scene.DataTexture) {
	gl.ActiveTexture(gl.TEXTURE0 + unit)
	defer gl.ActiveTexture(gl.TEXTURE0)
	if texture == nil || !texture.Readable() {
		gl.BindTexture(gl.TEXTURE_2D, store.placeholder)
		return
	}
	gl.BindTexture(gl.TEXTURE_2D, store.upload(texture))
}

// upload is a data texture's texture in the store's context, filled again when it changed. A
// changed data texture keeps its texture's name: the name its collection will release.
func (store *dataTextureStore) upload(texture *scene.DataTexture) uint32 {
	current := texture.TakeChanges()
	contexts := handles.In[SceneRenderer, uint32](&texture.GPU)
	handle, version, uploaded := contexts.Of(store.owner)
	if uploaded && version == current {
		return handle
	}
	if !uploaded {
		handle = newTextureName()
		store.made[handle] = struct{}{}
		handles.ReleaseWhenCollected(texture, weak.Make(store.released), handle)
	}
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	cells := texture.Columns * texture.Rows * texture.Channels
	// fitted to the device, as every picture uploaded is: a wider grid would be refused
	data, columns, rows := fitting.ShrinkGrid(texture.Values[:cells], texture.Channels, texture.Columns, texture.Rows, int(largestSide))
	fillFloatTexture(handle, columns, rows, texture.Channels, data)
	contexts.Set(store.owner, handle, current)
	return handle
}

// delete deletes one texture the store uploaded, once: Release may have deleted it.
func (store *dataTextureStore) delete(handle uint32) {
	if _, made := store.made[handle]; !made {
		return
	}
	delete(store.made, handle)
	gl.DeleteTextures(1, &handle)
}

// deleteAll deletes every texture the store made, the texture of zeros too.
func (store *dataTextureStore) deleteAll() {
	for handle := range store.made {
		store.delete(handle)
	}
	gl.DeleteTextures(1, &store.placeholder)
}

// floatFormats are the internal and pixel formats of a float texture of one to four channels.
var floatFormats = [scene.MaximumDataChannels + 1][2]int32{
	1: {gl.R32F, gl.RED}, 2: {gl.RG32F, gl.RG}, 3: {gl.RGB32F, gl.RGB}, 4: {gl.RGBA32F, gl.RGBA},
}

// newTextureName makes a texture name. It is apart from upload so that the name's address, which
// cgo takes, moves only this variable to the heap, not upload's on every frame.
func newTextureName() uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	return texture
}

// uploadFloatTexture creates a float texture of one to four channels, linearly filtered and
// clamped.
func uploadFloatTexture(columns, rows, channels int, data []float32) uint32 {
	texture := newTextureName()
	fillFloatTexture(texture, columns, rows, channels, data)
	return texture
}

// fillFloatTexture gives a texture float data of one to four channels, linearly filtered and
// clamped, at any size.
func fillFloatTexture(texture uint32, columns, rows, channels int, data []float32) {
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 4)
	formats := floatFormats[channels]
	gl.TexImage2D(gl.TEXTURE_2D, 0, formats[0], int32(columns), int32(rows), 0, uint32(formats[1]), gl.FLOAT, gl.Ptr(data))
	setSmoothSampling()
}
