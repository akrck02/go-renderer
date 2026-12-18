//go:build nintendo3ds

package nintendo3ds

/*
#include <3ds.h>
#include <citro3d.h>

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

static void setVector(int location, float x, float y, float z, float w) {
	C3D_FVUnifSet(GPU_VERTEX_SHADER, location, x, y, z, w);
}
*/
import "C"

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
)

// drawCommands draws the planned commands seen from view, in order, setting the blending and the
// alpha cutoff as they change from one command to the next.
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
	if shadedOnTheGPU(command.Material, command.Node.Moving) {
		// The sky sheen's light depends on the camera, and a moving node's on how it turns: both
		// are lit on the GPU, from a copy of the mesh made once, instead of baked again and again.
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
		renderer.place(renderer.bakedPlaces.model, renderer.bakedPlaces.viewProjection, command)
		setVector(renderer.bakedPlaces.opaqueInFog, graphics.Vector{opaqueInFog(command.Material), 0, 0, 0})
		return
	}
	renderer.textures.use(command.Material.Texture)
	renderer.bind(renderer.textured)
	renderer.place(renderer.texturedPlaces.model, renderer.texturedPlaces.viewProjection, command)
	setVector(renderer.texturedPlaces.opaqueInFog, graphics.Vector{opaqueInFog(command.Material), 0, 0, 0})
	setVector(renderer.texturePlacement, graphics.Vector(sceneplan.TexturePlacement(command.Material)))
}

// prepareShaded binds the full shader and sets what one command it draws needs: the sky sheen,
// or a moving node's lit, flat or glowing mesh.
func (renderer *SceneRenderer) prepareShaded(command sceneplan.Command) {
	renderer.textures.useNone() // shaded on the GPU: sheens and moving nodes draw without textures
	renderer.bind(renderer.shaded)
	places := renderer.shadedPlaces
	look := lookOf(command.Material)
	setVector(places.baseColour, sceneplan.BaseColorOf(command.Material))
	setVector(places.weights, materialWeights(look, renderer.light.brightness))
	setVector(places.minimumAlpha, graphics.Vector{minimumAlpha(look), 0, 0, 0})
	setVector(places.opaqueInFog, graphics.Vector{opaqueInFog(command.Material), 0, 0, 0})
	renderer.place(places.model, places.viewProjection, command)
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
		look:         lookOf(command.Material),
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

// place sets where the bound shader draws a command: its world matrix, and the view-projection,
// pulled towards the camera by the material's DepthBias (depthBiasPull). The pull goes into the
// view-projection, which the shader applies after the vertical scale, as the other renderers pull
// after it. The world position the shader lights and fogs with stays unpulled, as theirs does.
func (renderer *SceneRenderer) place(model, viewProjection int, command sceneplan.Command) {
	SetMatrix(model, command.World)
	bias := command.Material.DepthBias
	if bias <= 0 && !renderer.pulled {
		return
	}
	renderer.pulled = bias > 0
	matrices := &renderer.frame.Matrices
	pull := depthBiasPull(bias, renderer.shading.camera, sceneplan.DepthBiasAxis(matrices.View, matrices.Projection))
	SetMatrix(viewProjection, renderer.viewProjection.Multiply(pull))
}

func setVector(location int, value graphics.Vector) {
	if location < 0 {
		return
	}
	C.setVector(C.int(location), C.float(value[0]), C.float(value[1]), C.float(value[2]), C.float(value[3]))
}
