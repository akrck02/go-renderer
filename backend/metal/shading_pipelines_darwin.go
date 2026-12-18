package metal

/*
#include <stdlib.h>
#include "scene_darwin.h"
*/
import "C"

import (
	"unsafe"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// Where the scene's stages read a shading's parameters and data textures (scene_shaders.go). The
// core binds placeholders there (bindCoreShading).
const (
	shadingVertexBuffer          = 5
	shadingFragmentBuffer        = 2
	shadingDataFirstVertexIndex  = 0
	shadingDataSecondVertexIndex = 1
	shadingDataFirstIndex        = 3
	shadingDataSecondIndex       = 4
)

// useShadingOf puts in use the pipelines a material is drawn by, when they are not the ones in use,
// and binds what they read of their shading.
func (drawer *commandDrawer) useShadingOf(material *scene.Material) {
	renderer := drawer.renderer
	pipelines := renderer.pipelinesFor(material)
	drawer.uniforms.fogMakesOpaque = boolean(sceneplan.OpaqueInFog(material, pipelines != &renderer.pipelines.scene))
	if pipelines == drawer.pipelines {
		return
	}
	drawer.pipelines = pipelines
	C.sceneEncoderSetPipeline(drawer.encoder, pipelines.pipeline(drawer.blended, drawer.additive))
	if pipelines == &renderer.pipelines.scene {
		renderer.bindCoreShading(drawer.encoder)
		return
	}
	renderer.bindShading(drawer.encoder, material.Shading)
}

// pipelinesFor is the pipelines a material is drawn by: its shading's, built the first time it is
// met, or the core's when it has none, none for Metal, or one that failed.
func (renderer *SceneRenderer) pipelinesFor(material *scene.Material) *scenePipelines {
	if !hasMetalShading(material) {
		return &renderer.pipelines.scene
	}
	built := renderer.shadingOf(material.Shading)
	if built.err != nil {
		return &renderer.pipelines.scene
	}
	return &built.pipelines
}

// shadingOf is the renderer's pipelines for a shading, built when it has none yet: one library of
// its source with the scene's stages, and its three pipelines. Building a library takes a while,
// so the frame that first meets a shading may be late.
func (renderer *SceneRenderer) shadingOf(shading *scene.Shading) *metalShading {
	if built := copyIn[*metalShading](renderer.collected, &shading.GPU); built != nil {
		return built
	}
	built := &metalShading{}
	keepCopy(renderer.collected, shading, &shading.GPU, built)
	source := C.CString(shadingLibrarySource(shading.Sources.Metal, shading.MovesVertices))
	defer C.free(unsafe.Pointer(source))
	var problem *C.char
	library := C.sceneLibraryCreate(renderer.device, source, &problem)
	if library == nil {
		built.err = failure.Wrap(ShaderNotCompiled, "shading "+shading.Name, takeFailure(problem))
		return built
	}
	defer C.sceneRelease(library)
	for _, wanted := range []struct {
		into     *unsafe.Pointer
		blending C.int
	}{
		{&built.pipelines.opaque, C.sceneBlendNone},
		{&built.pipelines.blended, C.sceneBlendAlpha},
		{&built.pipelines.additive, C.sceneBlendAdditive},
	} {
		pipeline, err := renderer.makePipeline(library, "sceneVertex", "sceneFragment", wanted.blending)
		if err != nil {
			built.err = failure.Wrap(ShaderNotCompiled, "shading "+shading.Name, err)
			return built
		}
		*wanted.into = pipeline
	}
	return built
}

// ShadingError is why a shading's Metal source could not be built into pipelines in this renderer
// (ShaderNotCompiled, with Metal's message), or nil when it was built or has not been drawn yet. A
// shading that failed is drawn by the core's shading.
func (renderer *SceneRenderer) ShadingError(shading *scene.Shading) error {
	if built := copyIn[*metalShading](renderer.collected, &shading.GPU); built != nil {
		return built.err
	}
	return nil
}

// bindCoreShading binds what the core's pipelines read where a shading's go: no parameters and
// no data textures.
func (renderer *SceneRenderer) bindCoreShading(encoder unsafe.Pointer) {
	placeholder := renderer.placeholders.shadingData
	renderer.bindShadingInputs(encoder, &renderer.noShading, placeholder, placeholder,
		placeholder, placeholder)
}

// bindShading binds a shading's parameters and data textures, uploaded when new or changed.
func (renderer *SceneRenderer) bindShading(encoder unsafe.Pointer, shading *scene.Shading) {
	first, second := renderer.dataTexture(shading.DataTextures[0]), renderer.dataTexture(shading.DataTextures[1])
	parameters := (*shadingUniforms)(unsafe.Pointer(&shading.Parameters))
	renderer.bindShadingInputs(encoder, parameters, first, second, first, second)
}

// bindShadingInputs binds parameters and the data textures of each stage.
func (renderer *SceneRenderer) bindShadingInputs(encoder unsafe.Pointer, parameters *shadingUniforms, vertexFirst, vertexSecond, fragmentFirst, fragmentSecond unsafe.Pointer) {
	size := C.long(unsafe.Sizeof(*parameters))
	C.sceneEncoderSetVertexBytes(encoder, unsafe.Pointer(parameters), size, shadingVertexBuffer)
	C.sceneEncoderSetFragmentBytes(encoder, unsafe.Pointer(parameters), size, shadingFragmentBuffer)
	C.sceneEncoderSetVertexTexture(encoder, vertexFirst, shadingDataFirstVertexIndex)
	C.sceneEncoderSetVertexTexture(encoder, vertexSecond, shadingDataSecondVertexIndex)
	C.sceneEncoderSetFragmentTexture(encoder, fragmentFirst, shadingDataFirstIndex)
	C.sceneEncoderSetFragmentTexture(encoder, fragmentSecond, shadingDataSecondIndex)
}

// dataTexture is a data texture on the GPU, uploaded when new or changed, or zeros when there is
// none or it cannot be read.
func (renderer *SceneRenderer) dataTexture(texture *scene.DataTexture) unsafe.Pointer {
	if texture == nil || !texture.Readable() {
		return renderer.placeholders.shadingData
	}
	current := texture.TakeChanges()
	uploaded := copyIn[*metalDataTexture](renderer.collected, &texture.GPU)
	if !uploaded.outdated(current) {
		return uploaded.handle
	}
	if uploaded == nil {
		uploaded = &metalDataTexture{}
		keepCopy(renderer.collected, texture, &texture.GPU, uploaded)
	}
	C.sceneRelease(uploaded.handle)
	texels, columns, rows := packDataTexels(renderer.texels[:0], texture)
	renderer.texels = texels
	*uploaded = metalDataTexture{handle: renderer.newTexture(C.sceneFormatRGBA32Float, columns, rows, false, false), version: current}
	C.sceneTextureWrite(uploaded.handle, 0, C.int(columns), C.int(rows), unsafe.Pointer(&texels[0]), C.long(columns*texelChannels*4))
	return uploaded.handle
}
