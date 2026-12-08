//go:build nintendo3ds

package nintendo3ds

/*
#cgo CFLAGS: -Wno-ignored-attributes
#include <3ds.h>
#include <citro3d.h>
#include <stdlib.h>

// setPicturesFilter reads the pictures at the nearest pixel (pixel art) or blended between pixels;
// the texture's binding carries it to the GPU.
static void setPicturesFilter(C3D_Tex* texture, int nearest) {
	GPU_TEXTURE_FILTER_PARAM filter = nearest ? GPU_NEAREST : GPU_LINEAR;
	C3D_TexSetFilter(texture, filter, filter);
}

// prepareOverlay sets what the overlay's rectangles share: the atlas on texture unit 0, the
// pictures (when there are any) on unit 1, blended over what is behind, with no depth test.
static void prepareOverlay(C3D_Tex* atlas, C3D_Tex* pictures) {
	C3D_TexBind(0, atlas);
	if (pictures != NULL) C3D_TexBind(1, pictures);
	C3D_CullFace(GPU_CULL_NONE);
	C3D_DepthTest(false, GPU_ALWAYS, GPU_WRITE_COLOR);
	C3D_AlphaBlend(GPU_BLEND_ADD, GPU_BLEND_ADD, GPU_SRC_ALPHA, GPU_ONE_MINUS_SRC_ALPHA, GPU_ONE, GPU_ONE_MINUS_SRC_ALPHA);
}

// setPlainStages: the colour as it comes, its alpha times the atlas's coverage.
static void setPlainStages(void) {
	C3D_TexEnv* first = C3D_GetTexEnv(0);
	C3D_TexEnvInit(first);
	C3D_TexEnvSrc(first, C3D_RGB, GPU_PRIMARY_COLOR, 0, 0);
	C3D_TexEnvFunc(first, C3D_RGB, GPU_REPLACE);
	C3D_TexEnvSrc(first, C3D_Alpha, GPU_PRIMARY_COLOR, GPU_TEXTURE0, 0);
	C3D_TexEnvFunc(first, C3D_Alpha, GPU_MODULATE);
	C3D_TexEnvInit(C3D_GetTexEnv(1)); // passes the first stage on
}

// setPictureStages: the picture's colours times the colour (a tint), then the alpha times the
// atlas's coverage too, which rounds the picture's corners.
static void setPictureStages(void) {
	C3D_TexEnv* first = C3D_GetTexEnv(0);
	C3D_TexEnvInit(first);
	C3D_TexEnvSrc(first, C3D_Both, GPU_PRIMARY_COLOR, GPU_TEXTURE1, 0);
	C3D_TexEnvFunc(first, C3D_Both, GPU_MODULATE);
	C3D_TexEnv* second = C3D_GetTexEnv(1);
	C3D_TexEnvInit(second);
	C3D_TexEnvSrc(second, C3D_RGB, GPU_PREVIOUS, 0, 0);
	C3D_TexEnvFunc(second, C3D_RGB, GPU_REPLACE);
	C3D_TexEnvSrc(second, C3D_Alpha, GPU_PREVIOUS, GPU_TEXTURE0, 0);
	C3D_TexEnvFunc(second, C3D_Alpha, GPU_MODULATE);
}

// describeQuads tells where overlay corners are: position (2 floats), atlas position (2), colour
// (4) and picture position (2).
static void describeQuads(void* vertices) {
	C3D_AttrInfo* attributeInfo = C3D_GetAttrInfo();
	AttrInfo_Init(attributeInfo);
	AttrInfo_AddLoader(attributeInfo, 0, GPU_FLOAT, 2);
	AttrInfo_AddLoader(attributeInfo, 1, GPU_FLOAT, 2);
	AttrInfo_AddLoader(attributeInfo, 2, GPU_FLOAT, 4);
	AttrInfo_AddLoader(attributeInfo, 3, GPU_FLOAT, 2);
	C3D_BufInfo* bufferInfo = C3D_GetBufInfo();
	BufInfo_Init(bufferInfo);
	BufInfo_Add(bufferInfo, vertices, 10 * sizeof(float), 4, 0x3210);
}

// quadIndices make each rectangle's four corners two triangles: 0 1 2 and 0 2 3, for as many
// rectangles as 16-bit corner numbers reach. Made once, in linear memory.
static u16* quadIndices;

static int makeQuadIndices(int quads) {
	if (quadIndices != NULL) return 1;
	quadIndices = linearAlloc(quads * 6 * sizeof(u16));
	if (quadIndices == NULL) return 0;
	for (int quad = 0; quad < quads; quad++) {
		u16 corner = quad * 4;
		u16* indices = quadIndices + quad * 6;
		indices[0] = corner; indices[1] = corner + 1; indices[2] = corner + 2;
		indices[3] = corner; indices[4] = corner + 2; indices[5] = corner + 3;
	}
	GSPGPU_FlushDataCache(quadIndices, quads * 6 * sizeof(u16));
	return 1;
}

// indicesFrom is where the indices of rectangle first start, for a pass that draws from another
// buffer with the same indices (lights.go).
static u16* indicesFrom(int first) {
	return quadIndices + first * 6;
}

static void drawRun(int first, int count, int pictured) {
	if (pictured) setPictureStages(); else setPlainStages();
	C3D_DrawElements(GPU_TRIANGLES, count * 6, C3D_UNSIGNED_SHORT, quadIndices + first * 6);
}
*/
import "C"

import (
	_ "embed"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

//go:embed shaders/quad.shbin
var quadShaderBinary []byte

// FlatRenderer paints a 2D draw list (an interface: go-ui's, or a program's own) on the bottom
// screen, as gles.FlatRenderer does: opengl/overlay lays it out as rectangles of one atlas of
// glyphs, icons and rounded corners, drawn in runs, and its 2D lights light them (lights.go).
type FlatRenderer struct {
	screen     *SecondScreen
	shader     *Shader
	projection int
	painter    *overlay.Painter
	layer      scene.Overlay

	texture      *C.C3D_Tex
	textureSize  int
	atlasVersion int
	tiled        []byte

	pictures      *C.C3D_Tex
	picturesSize  int
	tiledPictures []byte

	lights lightPass // made the first time a list has lights
	// retiredTextures are the atlas's and the pictures' textures outgrown in the middle of a frame,
	// which a list painted earlier in it may still read
	retiredTextures retiredMemory[*C.C3D_Tex]

	// lists are the lists painted in a frame, in the order they are painted (a frame may paint
	// several: the scene's drawing in each eye, then the interface), each with its corners kept:
	// a list that draws the same as the frame before is drawn again from them, without laying it
	// out, which is most of what an interface costs the console's processor
	lists      []paintedList
	listsFrame uint32 // the frame nextList counts in
	nextList   int

	unpainted toldOnce // FlatUnpainted, told the first time a list or its pictures do not fit
	release   releaseOnce
}

// paintedList is a list's corners in linear memory, and what they were made for.
type paintedList struct {
	made      listLayout // what the corners were made for
	memory    linearBuffer
	vertices  linearBuffer // memory, once it holds the corners; empty when it does not
	runs      []quadRun
	quadCount int
	sharp     bool // a picture of the list is read at the nearest pixel
	// the list's lights (lights.go): their corners, then a rectangle for each lighting's area, in
	// their own memory; how they run; and where the list is lit
	lightMemory   linearBuffer
	lightVertices linearBuffer // lightMemory, once it holds the corners
	lightRuns     []quadRun
	lightCorners  []float32 // room for one light's corners as the overlay writes them (writeLightVertices)
	lightCount    int
	lightings     []overlay.Lighting
}

// anySharp tells whether a quad reads its picture at the nearest pixel.
func anySharp(quads []overlay.Quad) bool {
	for _, quad := range quads {
		if quad.Pictured && quad.Sharp {
			return true
		}
	}
	return false
}

// NewFlatRenderer loads the overlay shader and the fonts (overlay.Fonts{} for the default ones),
// for painting on the bottom screen.
func NewFlatRenderer(screen *SecondScreen, fonts overlay.Fonts) (*FlatRenderer, error) {
	shader, err := LoadShader(quadShaderBinary)
	if err != nil {
		return nil, err
	}
	painter, err := newFlatPainter(fonts)
	if err != nil {
		shader.Free()
		return nil, err
	}
	return &FlatRenderer{screen: screen, shader: shader, projection: shader.Uniform("projection"),
		painter: painter, atlasVersion: -1, retiredTextures: retiredMemory[*C.C3D_Tex]{free: freeFlatTexture}}, nil
}

// Paint clears the bottom screen to the background and paints the list on it, in a frame begun
// with BeginFrame. Coordinates are the screen's pixels, from its top-left corner.
func (renderer *FlatRenderer) Paint(list *draw2d.List, background draw2d.Color) {
	renderer.PaintOn(renderer.screen, list, background)
}

// PaintOn is Paint on either screen: an interface can also be shown on the top one (in one picture,
// not in 3D).
func (renderer *FlatRenderer) PaintOn(surface Surface, list *draw2d.List, background draw2d.Color) {
	surface.clear(packedColour(background))
	renderer.PaintOver(surface, list)
}

// PaintOver paints the list over what the screen shows already (a scene), without clearing it, on
// the picture drawn now (for 3D, call it after DrawOn for each eye).
func (renderer *FlatRenderer) PaintOver(surface Surface, list *draw2d.List) {
	width, height := surface.size()
	renderer.layer.Drawing = list
	if renderer.layer.IsEmpty() {
		return
	}
	painted := renderer.nextPaintedList()
	fingerprint := quickFingerprint(list)
	same := painted.vertices.data != nil && painted.made == layoutOf(fingerprint, width, height, renderer.painter, renderer.picturesSize)
	if !same {
		if !renderer.paintList(painted, width, height) {
			return
		}
		painted.made = layoutOf(fingerprint, width, height, renderer.painter, renderer.picturesSize) // after the glyphs it added
	}
	if same && renderer.pictures == nil {
		// a pictures' texture that found no room is tried again, though the list did not change:
		// its corners were made for the pictures' size, and are drawn with them once it is made
		renderer.uploadPictures()
	}
	renderer.shader.Use()
	if renderer.pictures != nil {
		// one filter for the whole texture: a list with a sharp picture reads all of them sharp
		C.setPicturesFilter(renderer.pictures, C.int(boolToInt(painted.sharp)))
	}
	// without lights this is one pass over the runs; each lighting cuts it in two
	drawn := 0
	for index, lighting := range painted.lightings {
		renderer.drawQuads(painted, drawn, lighting.At, width, height)
		renderer.light(surface, painted, index, width, height)
		drawn = lighting.At
	}
	renderer.drawQuads(painted, drawn, painted.quadCount, width, height)
}

// nextPaintedList is where the next list painted this frame keeps its corners: the one painted
// in the same place in the frame before, or a new one. The first list of a frame also frees the
// atlas's and pictures' textures earlier frames outgrew.
func (renderer *FlatRenderer) nextPaintedList() *paintedList {
	if renderer.listsFrame != frameNumber {
		renderer.listsFrame, renderer.nextList = frameNumber, 0
		renderer.retiredTextures.freeBefore(frameNumber)
	}
	if renderer.nextList == len(renderer.lists) {
		renderer.lists = append(renderer.lists, paintedList{})
	}
	renderer.nextList++
	return &renderer.lists[renderer.nextList-1]
}

// drawQuads draws a painted list's rectangles from first up to (not including) last, run by run.
func (renderer *FlatRenderer) drawQuads(painted *paintedList, first, last, width, height int) {
	if first >= last {
		return
	}
	// Pixels from the top-left corner: y grows downwards, so top and bottom are swapped.
	SetMatrix(renderer.projection, OrthographicTilt(0, float32(width), float32(height), 0, 0, 1))
	C.prepareOverlay(renderer.texture, renderer.pictures)
	C.describeQuads(painted.vertices.data)
	for _, run := range painted.runs {
		from, to := max(run.first, first), min(run.first+run.count, last)
		if from >= to || run.pictured && renderer.pictures == nil {
			continue // outside the range, or pictures that could not be uploaded
		}
		C.drawRun(C.int(from), C.int(to-from), C.int(boolToInt(run.pictured)))
	}
}

// indicesFrom is where the indices of rectangle first start, for a pass that draws from another
// buffer with the same indices.
func indicesFrom(first int) unsafe.Pointer { return unsafe.Pointer(C.indicesFrom(C.int(first))) }

// paintList lays the list out as rectangles and writes their corners into the painted list's
// own linear memory, which the GPU has finished reading: a frame begins once it is done with the
// one before. False when there is nothing to paint, or no room in the GPU's memory for it, which
// is told once (FlatUnpainted).
func (renderer *FlatRenderer) paintList(painted *paintedList, width, height int) bool {
	painted.vertices.data, painted.runs, painted.quadCount = nil, painted.runs[:0], 0
	quads := renderer.painter.Paint(&renderer.layer, nil, overlay.Frame{Width: width, Height: height, Scale: 1})
	if !renderer.uploadAtlas() {
		return renderer.noRoom()
	}
	renderer.uploadPictures()
	quads = quads[:min(len(quads), maxQuadsPerList)]
	if len(quads) == 0 && len(renderer.painter.Lightings()) == 0 {
		return false
	}
	floats := len(quads) * 4 * floatsPerQuadVertex
	if C.makeQuadIndices(maxQuadsPerList) == 0 || !growLinear(&painted.memory, max(floats, 1)*4) {
		return renderer.noRoom()
	}
	if len(quads) > 0 {
		painted.runs = writeQuadVertices(unsafe.Slice((*float32)(painted.memory.data), floats), painted.runs, quads, renderer.textureSize, renderer.picturesSize)
		flushLinear(painted.memory.data, floats*4)
	}
	painted.quadCount, painted.sharp = len(quads), anySharp(quads)
	if !renderer.writeLights(painted) {
		return renderer.noRoom()
	}
	painted.vertices = painted.memory
	return true
}

// noRoom tells the program, the first time, that a list or its pictures did not fit the GPU's
// memory; it is false, for paintList to give back.
func (renderer *FlatRenderer) noRoom() bool {
	renderer.unpainted.tell(renderer.painter, FlatUnpainted)
	return false
}

// packedColour packs a draw2d colour (in the screen's gamma already) as 0xRRGGBBAA.
func packedColour(colour draw2d.Color) uint32 {
	channel := func(value float32) uint32 { return uint32(min(max(value, 0), 1)*255 + 0.5) }
	return channel(colour[0])<<24 | channel(colour[1])<<16 | channel(colour[2])<<8 | channel(colour[3])
}
