package gles

import (
	"math"
	"weak"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
)

// The texture units of a shading's data textures (scene.Shading.DataTextures), which its source
// reads as shadingDataFirst and shadingDataSecond. OpenGL ES 2 promises eight units to a fragment
// shader; the surface's texture has the fifth.
const (
	shadingDataFirstUnit  = 5
	shadingDataSecondUnit = 6
)

// shadingParameterNames are the scene shader's shading parameters as OpenGL ES 2 names each
// element of an array, in the fragment stage and in the vertex stage.
var shadingParameterNames = [2][scene.MaximumShadingParameters]string{
	{"shadingParameters[0]", "shadingParameters[1]", "shadingParameters[2]", "shadingParameters[3]",
		"shadingParameters[4]", "shadingParameters[5]", "shadingParameters[6]", "shadingParameters[7]"},
	{"vertexShadingParameters[0]", "vertexShadingParameters[1]", "vertexShadingParameters[2]", "vertexShadingParameters[3]",
		"vertexShadingParameters[4]", "vertexShadingParameters[5]", "vertexShadingParameters[6]", "vertexShadingParameters[7]"},
}

// shadingProgram is the scene program built from a scene.Shading's OpenGL ES source in one
// renderer's context, kept in the shading's GPU field (see package handles), or the error that
// stopped it: a source that does not compile is tried once, and its material drawn by the core.
type shadingProgram struct {
	program *program // nil when it did not build
	err     error
}

// programFor is the program a material is drawn with: its shading's, built the first time it is
// met, or the core's when it has none, none for OpenGL ES, or one that failed.
func (renderer *SceneRenderer) programFor(material *scene.Material) *program {
	shading := material.Shading
	if shading == nil || shading.Sources.OpenGLES == "" {
		return renderer.program
	}
	if built := renderer.shadingProgramOf(shading); built.program != nil {
		return built.program
	}
	return renderer.program
}

// shadingProgramOf is the renderer's program for a shading, built when it has none yet.
func (renderer *SceneRenderer) shadingProgramOf(shading *scene.Shading) *shadingProgram {
	contexts := handles.In[SceneRenderer, *shadingProgram](&shading.GPU)
	if built, _, found := contexts.Of(renderer.self); found {
		return built
	}
	built := &shadingProgram{}
	source := shading.Sources.OpenGLES
	built.program, built.err = newProgram(renderer.functions, shadingVertexSource(source, shading.MovesVertices),
		shadingFragmentSource(source), sceneAttributes)
	if built.err != nil {
		built.err = failure.Wrap(failure.CodeOf(built.err), "shading "+shading.Name, built.err)
	} else {
		renderer.shadings[built.program] = struct{}{}
		handles.ReleaseWhenCollected(shading, weak.Make(renderer.releasedShadings), built.program)
	}
	contexts.Set(renderer.self, built, 0)
	return built
}

// deleteReleasedShadings deletes the programs of the shadings the program let go of since the
// last frame (and the collector freed), as the mesh store does for meshes: a program that makes
// shadings again and again would otherwise fill the GPU with programs it no longer draws.
func (renderer *SceneRenderer) deleteReleasedShadings() {
	renderer.shadingsLetGo = renderer.releasedShadings.Take(renderer.shadingsLetGo)
	for _, shading := range renderer.shadingsLetGo {
		renderer.deleteShadingProgram(shading)
	}
	clear(renderer.shadingsLetGo)
}

// deleteShadingProgram deletes a shading's program, once: Release may have deleted it.
func (renderer *SceneRenderer) deleteShadingProgram(shading *program) {
	if _, made := renderer.shadings[shading]; !made {
		return
	}
	delete(renderer.shadings, shading)
	shading.deleteProgram()
}

// ShadingError is why a shading's OpenGL ES source could not be built into a program in this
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

// setShading gives a shading's program its parameters, in both stages, and binds its data
// textures.
func (renderer *SceneRenderer) setShading(program *program, shading *scene.Shading) {
	for index, parameter := range shading.Parameters {
		program.setVector4(shadingParameterNames[0][index], parameter)
		program.setVector4(shadingParameterNames[1][index], parameter)
	}
	renderer.dataTextures.bind(shadingDataFirstUnit, shading.DataTextures[0])
	renderer.dataTextures.bind(shadingDataSecondUnit, shading.DataTextures[1])
}

// setShadingSamplers tells a program which units its shading's data textures are bound to.
func setShadingSamplers(program *program) {
	program.setInteger("shadingDataFirst", shadingDataFirstUnit)
	program.setInteger("shadingDataSecond", shadingDataSecondUnit)
}

// dataTextureStore uploads shadings' data textures in one renderer's context, as half floats in
// four channels, which OpenGL ES 3 and WebGL2 filter; a device without them
// (Limits.ReadsHalfFloatTextures), and a shading without a texture, read a texture of zeros. A
// data texture the program let go of has its texture deleted at the next frame (deleteReleased).
type dataTextureStore struct {
	functions   Functions
	limits      Limits
	placeholder Texture                        // the texture of zeros, 0 until made
	self        weak.Pointer[dataTextureStore] // the owner of its textures, in their GPU field
	made        map[Texture]struct{}           // the textures it uploaded, for Release
	staging     []byte                         // a texture's half floats on their way to the GPU
	// released holds the textures of data textures the collector freed; letGo is the slice they
	// are taken into, reused.
	released *handles.Released[Texture]
	letGo    []Texture
}

func newDataTextureStore(functions Functions, limits Limits) *dataTextureStore {
	store := &dataTextureStore{functions: functions, limits: limits, made: map[Texture]struct{}{},
		released: &handles.Released[Texture]{}}
	store.self = weak.Make(store)
	return store
}

// deleteReleased deletes the textures of the data textures the program let go of, once each:
// Release may have deleted them.
func (store *dataTextureStore) deleteReleased() {
	store.letGo = store.released.Take(store.letGo)
	for _, handle := range store.letGo {
		if _, made := store.made[handle]; made {
			delete(store.made, handle)
			store.functions.DeleteTexture(handle)
		}
	}
	clear(store.letGo)
}

// zeros is the texture of zeros, made the first time a shading is drawn without a data texture.
// It leaves the texture bound.
func (store *dataTextureStore) zeros() Texture {
	if store.placeholder != 0 {
		return store.placeholder
	}
	store.placeholder = store.functions.CreateTexture()
	store.made[store.placeholder] = struct{}{}
	store.functions.BindTexture(Texture2D, store.placeholder)
	store.functions.SetTextureImage(Texture2D, 0, RGBA, 1, 1, RGBA, UnsignedByte, make([]byte, 4))
	setDataSampling(store.functions)
	return store.placeholder
}

// bind binds a data texture to a unit, uploading it when new or changed, or the texture of zeros.
func (store *dataTextureStore) bind(unit Enum, texture *scene.DataTexture) {
	functions := store.functions
	functions.SelectTextureUnit(TextureUnit0 + unit)
	defer functions.SelectTextureUnit(TextureUnit0)
	if texture == nil || !texture.Readable() || !store.limits.ReadsHalfFloatTextures {
		functions.BindTexture(Texture2D, store.zeros())
		return
	}
	functions.BindTexture(Texture2D, store.upload(texture))
}

// upload is a data texture's texture in the store's context, uploaded again when it changed. It
// leaves the texture bound.
func (store *dataTextureStore) upload(texture *scene.DataTexture) Texture {
	current := texture.TakeChanges()
	contexts := handles.In[dataTextureStore, Texture](&texture.GPU)
	handle, version, uploaded := contexts.Of(store.self)
	if uploaded && version == current {
		return handle
	}
	if !uploaded {
		handle = store.functions.CreateTexture()
		store.made[handle] = struct{}{}
		handles.ReleaseWhenCollected(texture, weak.Make(store.released), handle)
	}
	contexts.Set(store.self, handle, current)
	cells := texture.Columns * texture.Rows * texture.Channels
	// fitted to the device, as every picture uploaded is: a wider grid would be refused
	data, columns, rows := fitting.ShrinkGrid(texture.Values[:cells], texture.Channels, texture.Columns, texture.Rows, store.limits.LargestTextureSide)
	store.staging = appendHalfFloatTexels(store.staging[:0], data, texture.Channels)
	store.functions.BindTexture(Texture2D, handle)
	store.functions.SetPixelStorage(UnpackAlignment, 4)
	store.functions.SetTextureImage(Texture2D, 0, RGBA16F, columns, rows, RGBA, HalfFloat, store.staging)
	setDataSampling(store.functions)
	return handle
}

// deleteAll deletes every texture the store made, the texture of zeros too.
func (store *dataTextureStore) deleteAll() {
	for handle := range store.made {
		store.functions.DeleteTexture(handle)
	}
	clear(store.made)
	store.placeholder = 0
}

// setDataSampling makes the bound texture read between its cells, clamped at its edges.
func setDataSampling(functions Functions) {
	functions.SetTextureParameter(Texture2D, TextureMinFilter, int32(Linear))
	functions.SetTextureParameter(Texture2D, TextureMagFilter, int32(Linear))
	functions.SetTextureParameter(Texture2D, TextureWrapS, int32(ClampToEdge))
	functions.SetTextureParameter(Texture2D, TextureWrapT, int32(ClampToEdge))
}

// halfFloatChannels is how many half floats a texel of a data texture holds: red, green, blue
// and alpha, the channels a cell lacks left at zero.
const halfFloatChannels = 4

// appendHalfFloatTexels appends cells of channels values each as texels of four half floats, in
// the GPU's byte order (little-endian, as floatBytes says).
func appendHalfFloatTexels(texels []byte, values []float32, channels int) []byte {
	for cell := 0; cell+channels <= len(values); cell += channels {
		for channel := range halfFloatChannels {
			var half uint16
			if channel < channels {
				half = halfFloatBits(values[cell+channel])
			}
			texels = append(texels, byte(half), byte(half>>8))
		}
	}
	return texels
}

// The parts of a float32 and of a half float (IEEE 754 binary16), by their bits.
const (
	floatExponentBias    = 127
	halfExponentBias     = 15
	floatMantissaBits    = 23
	halfMantissaBits     = 10
	halfLargestExponent  = 0x1f
	halfSignBit          = 0x8000
	halfInfinity         = 0x7c00
	halfQuietNaN         = 0x7e00
	floatMantissaMask    = 0x7fffff
	floatImplicitOne     = 0x800000
	floatInfinityBits    = 0x7f800000
	floatMagnitudeMask   = 0x7fffffff
	droppedMantissaBits  = floatMantissaBits - halfMantissaBits
	smallestHalfExponent = -halfMantissaBits // below it, a number rounds to zero
)

// halfFloatBits is a float32 as the nearest half float: infinity past the largest, zero below
// the smallest, subnormal between.
func halfFloatBits(value float32) uint16 {
	bits := math.Float32bits(value)
	sign := uint16(bits>>16) & halfSignBit
	if bits&floatMagnitudeMask > floatInfinityBits {
		return sign | halfQuietNaN
	}
	exponent := int32(bits>>floatMantissaBits&0xff) - floatExponentBias + halfExponentBias
	mantissa := bits & floatMantissaMask
	if exponent >= halfLargestExponent {
		return sign | halfInfinity
	}
	if exponent <= 0 {
		return sign | subnormalHalf(mantissa|floatImplicitOne, exponent)
	}
	half := sign | uint16(exponent)<<halfMantissaBits | uint16(mantissa>>droppedMantissaBits)
	// rounding up carries into the exponent where it must, and from the largest into infinity
	return half + uint16(mantissa>>(droppedMantissaBits-1)&1)
}

// subnormalHalf is the mantissa of a half float too small for its exponent, rounded to nearest:
// the whole float mantissa, its implicit one included, shifted by how far the exponent falls short.
func subnormalHalf(mantissa uint32, exponent int32) uint16 {
	if exponent < smallestHalfExponent {
		return 0
	}
	shift := uint32(droppedMantissaBits + 1 - exponent)
	return uint16(mantissa>>shift) + uint16(mantissa>>(shift-1)&1)
}
