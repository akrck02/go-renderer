package gles

import (
	"image"
	"strings"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// atlasTextureUnit and picturesTextureUnit are where the overlay's two atlases are bound; the
// scene's textures have a unit of their own (surfaceTextureUnit).
const (
	atlasTextureUnit    = 0
	picturesTextureUnit = 1
)

// pictureAttribute and backdropAttribute are the attributes past the three every program reads:
// on only while the quads draw (the scene's program switches index 3 on for its own UVs).
const (
	pictureAttribute  = 3
	backdropAttribute = 4
)

// quadPass paints the overlay (labels, header, notices and a draw2d list) as rectangles read from
// its atlases, in one draw call unless backdrops or 2D lights cut it: the overlay's last steps for
// OpenGL ES, and for the desktop's OpenGL, which draws them through this package. The painter
// that lays out the rectangles and rasterises the atlases is shared with every backend.
//
// OpenGL ES 2 cannot draw instances, so each rectangle is two triangles of six corners.
type quadPass struct {
	functions Functions
	painter   *overlay.Painter
	// limits are what the device takes, asked when the pass is made; notices tells the program,
	// once each, what was fitted to them
	limits  Limits
	notices *notices
	// program draws for a screen; linearProgram for a target that encodes sRGB itself
	program, linearProgram *program
	vertexBuffer           Buffer
	// attributesOn is whether the vertex attributes were switched on: they stay on in the
	// context, and both programs read the same three
	attributesOn bool
	atlasTexture Texture
	atlasSize    int // the side of the atlas on the GPU; 0 before the first upload
	// picturesTexture holds the images' colours; picturesSize is its side on the GPU
	picturesTexture Texture
	picturesSize    int
	areaPixels      []byte // a changed area's rows, one after another, for uploading
	vertices        []float32
	// blur takes the backdrops' snapshots; made the first time a frame has one, and left with
	// no program when its shaders cannot be made, so it is not tried again
	blur *backdropBlur
	// lights draws the 2D lights; made, as the blur, the first time a frame has them
	lights *lightLayer
	// blurShown is whether the backdrops of the frame read a blurred snapshot: false while none
	// was taken, or when the blur cannot run, so a backdrop leaves the pixels under it unchanged
	// and only its panel's tint is drawn over them
	blurShown bool
	// target is the framebuffer the frame is drawn into, which the blur and the lights bind
	// again after drawing into their own
	target Framebuffer
	// linearOutput: the target encodes sRGB itself (FlatRenderer.LinearOutput), so the colours,
	// which are the screen's, are written linear
	linearOutput bool
	// deleted says Release deleted what the pass, and the renderer it belongs to, made
	deleted bool
}

func newQuadPass(functions Functions, fonts overlay.Fonts) (*quadPass, error) {
	painter, err := overlay.NewPainter(fonts)
	if err != nil {
		return nil, err
	}
	shaders, err := newProgram(functions, quadVertexShader, quadFragmentShader, quadAttributes)
	if err != nil {
		return nil, err
	}
	linearFragmentShader := strings.Replace(quadFragmentShader, glslVersion, glslVersion+linearOutputDefinition, 1)
	linearShaders, err := newProgram(functions, quadVertexShader, linearFragmentShader, quadAttributes)
	if err != nil {
		shaders.deleteProgram() // a program that tries again keeps nothing it cannot reach
		return nil, err
	}
	limits := functions.Limits()
	painter.SetLargestTextureSide(limits.LargestTextureSide)
	pass := &quadPass{functions: functions, painter: painter, limits: limits, notices: &notices{painter: painter},
		program: shaders, linearProgram: linearShaders}
	pass.vertexBuffer = functions.CreateBuffer()
	pass.atlasTexture = functions.CreateTexture()
	pass.picturesTexture = functions.CreateTexture()
	return pass, nil
}

// describeVertexLayout tells where each attribute is in the bound vertex buffer. With no vertex
// array objects in OpenGL ES 2, it is done before every draw.
func (pass *quadPass) describeVertexLayout() {
	functions := pass.functions
	stride := overlay.FloatsPerVertex * 4
	functions.DescribeVertexAttribute(0, 2, Float, false, stride, 0)
	functions.DescribeVertexAttribute(1, 2, Float, false, stride, 2*4)
	functions.DescribeVertexAttribute(2, 4, Float, false, stride, 4*4)
	functions.EnableVertexAttribute(pictureAttribute)
	functions.DescribeVertexAttribute(pictureAttribute, 2, Float, false, stride, 8*4)
	functions.EnableVertexAttribute(backdropAttribute)
	functions.DescribeVertexAttribute(backdropAttribute, 1, Float, false, stride, 10*4)
}

// switchAttributesOn turns on the three vertex attributes both programs read; they stay on.
func switchAttributesOn(functions Functions) {
	for index := range uint32(3) {
		functions.EnableVertexAttribute(index)
	}
}

// paintFlat paints a draw list with nothing in the world to anchor labels to: a flat interface.
func (pass *quadPass) paintFlat(list *draw2d.List, width, height int, scale float32) {
	if list.IsEmpty() {
		return
	}
	pass.drawQuads(pass.painter.PaintList(list, width, height, scale), width, height)
}

// paintScene paints a scene's overlay, its labels following their nodes.
func (pass *quadPass) paintScene(world *scene.Scene, viewProjection graphics.Matrix, width, height int, scale float32) {
	if world.Overlay.IsEmpty() {
		return
	}
	quads := pass.painter.PaintScene(world, viewProjection, width, height, scale)
	pass.drawQuads(quads, width, height)
}

func (pass *quadPass) drawQuads(quads []overlay.Quad, width, height int) {
	snapshots, lightings := pass.painter.Snapshots(), pass.painter.Lightings()
	if len(quads) == 0 && len(lightings) == 0 {
		return
	}
	if !pass.attributesOn { // before anything draws: the lights may come before any rectangle
		pass.program.use() // a context that keeps attributes with the program's (opengl's) needs one chosen
		switchAttributesOn(pass.functions)
		pass.attributesOn = true
	}
	pass.uploadAtlas()
	pass.uploadPictures()
	pass.fillVertices(quads)
	if len(lightings) > 0 && !pass.prepareLights() {
		lightings = nil // no lights here: the frame is drawn unlit
	}
	// without backdrops nor lights this is one draw call; each snapshot or lighting cuts it in two
	pass.blurShown = false
	drawn := 0
	for len(snapshots) > 0 || len(lightings) > 0 {
		if len(lightings) > 0 && (len(snapshots) == 0 || lightings[0].At <= snapshots[0].At) {
			pass.drawVertices(drawn, lightings[0].At, width, height)
			pass.lights.light(lightings[0], pass.target, width, height, pass.picturesSize, pass.limits.LargestTextureSide)
			drawn, lightings = lightings[0].At, lightings[1:]
			continue
		}
		pass.drawVertices(drawn, snapshots[0].At, width, height)
		drawn = snapshots[0].At
		blurred := pass.takeSnapshot(width, height, snapshots[0].Blur)
		pass.blurShown = blurred
		snapshots = snapshots[1:]
		if !blurred {
			snapshots = nil // no blur here: the backdrops leave their pixels as they are, the panels tint them
		}
	}
	pass.drawVertices(drawn, len(quads), width, height)
}

// prepareLights makes the light layer the first time a frame has lights and sends its vertices;
// false when its shaders could not be made, which is then said once and not tried again.
func (pass *quadPass) prepareLights() bool {
	if pass.lights == nil {
		lights, err := newLightLayer(pass.functions)
		if err != nil {
			pass.painter.Report(failure.Wrap(LightsUnavailable, "", err))
			lights = &lightLayer{}
		}
		pass.lights = lights
	}
	if pass.lights.addProgram == nil {
		return false
	}
	pass.lights.fillVertices(pass.painter.Lights())
	return true
}

// takeSnapshot blurs the frame so far for the backdrops that follow; false when the blur's shaders
// could not be made, or the frame is wider or taller than the device's largest texture, which
// the copy of it must be (said once).
func (pass *quadPass) takeSnapshot(width, height int, deviation float32) bool {
	if largest := pass.limits.LargestTextureSide; width > largest || height > largest {
		pass.notices.reportOnce(BackdropUnblurred)
		return false
	}
	if pass.blur == nil {
		blur, err := newBackdropBlur(pass.functions)
		if err != nil {
			pass.painter.Report(failure.Wrap(BlurUnavailable, "", err))
			blur = &backdropBlur{}
		}
		pass.blur = blur
	}
	if pass.blur.program == nil {
		return false
	}
	pass.blur.snapshot(pass.target, width, height, deviation)
	return true
}

// uploadAtlas sends the atlas to the GPU when glyphs, icons or corners were added to it: the whole
// image when it is new, grew or was emptied, else only the area they were drawn into.
func (pass *quadPass) uploadAtlas() {
	functions := pass.functions
	atlas := pass.painter.Atlas()
	functions.SelectTextureUnit(TextureUnit0 + atlasTextureUnit)
	functions.BindTexture(Texture2D, pass.atlasTexture)
	whole, area := atlas.Pending()
	size := atlas.Size()
	if !whole && area.Empty() && size == pass.atlasSize {
		return
	}
	functions.SetPixelStorage(UnpackAlignment, 1) // rows of a one-byte-per-pixel image are not padded
	if whole || size != pass.atlasSize {
		functions.SetTextureImage(Texture2D, 0, Luminance, size, size, Luminance, UnsignedByte, atlas.Image.Pix)
		setSmoothSampling(functions)
		pass.atlasSize = size
	} else {
		pass.areaPixels = greyRows(pass.areaPixels[:0], atlas.Image, area)
		functions.ReplaceTexturePart(Texture2D, 0, area.Min.X, area.Min.Y, area.Dx(), area.Dy(), Luminance, UnsignedByte, pass.areaPixels)
	}
	functions.SetPixelStorage(UnpackAlignment, 4)
	atlas.Uploaded()
}

// greyRows copies an area of a grey image's pixels row after row, as OpenGL ES 2 reads them.
func greyRows(into []byte, picture *image.Alpha, area image.Rectangle) []byte {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		start := picture.PixOffset(area.Min.X, y)
		into = append(into, picture.Pix[start:start+area.Dx()]...)
	}
	return into
}

// uploadPictures sends the images' colours to the GPU: the whole picture atlas when it is new,
// grew or was emptied, else only the areas pictures were copied into since the last frame.
func (pass *quadPass) uploadPictures() {
	functions := pass.functions
	pictures := pass.painter.Pictures()
	if pictures.Size() == 0 {
		return // no picture drawn yet
	}
	functions.SelectTextureUnit(TextureUnit0 + picturesTextureUnit)
	functions.BindTexture(Texture2D, pass.picturesTexture)
	whole, areas := pictures.Pending()
	size := pictures.Size()
	if whole || size != pass.picturesSize {
		functions.SetTextureImage(Texture2D, 0, RGBA, size, size, RGBA, UnsignedByte, pictures.Image.Pix)
		setSmoothSampling(functions)
		pass.picturesSize = size
	} else {
		for _, area := range areas {
			pass.areaPixels = areaRows(pass.areaPixels[:0], pictures.Image, area)
			functions.ReplaceTexturePart(Texture2D, 0, area.Min.X, area.Min.Y, area.Dx(), area.Dy(), RGBA, UnsignedByte, pass.areaPixels)
		}
	}
	pictures.Uploaded()
	functions.SelectTextureUnit(TextureUnit0 + atlasTextureUnit)
}

// areaRows copies an area of an image's pixels row after row, as OpenGL ES 2 reads them (it
// cannot skip the rest of each row).
func areaRows(into []byte, picture *image.NRGBA, area image.Rectangle) []byte {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		start := picture.PixOffset(area.Min.X, y)
		into = append(into, picture.Pix[start:start+area.Dx()*4]...)
	}
	return into
}

// fillVertices turns every rectangle into two triangles and sends them to the GPU.
func (pass *quadPass) fillVertices(quads []overlay.Quad) {
	pass.vertices = overlay.AppendQuadVertices(pass.vertices[:0], quads)
	pass.functions.BindBuffer(ArrayBuffer, pass.vertexBuffer)
	pass.functions.SetBufferData(ArrayBuffer, floatBytes(pass.vertices), StreamDraw)
}

// outputProgram is the program for the frame's target: a screen's, or one that writes linear
// colours.
func (pass *quadPass) outputProgram() *program {
	if pass.linearOutput {
		return pass.linearProgram
	}
	return pass.program
}

// drawVertices draws the quads from first up to (not including) last.
func (pass *quadPass) drawVertices(first, last, width, height int) {
	if last <= first {
		return
	}
	functions := pass.functions
	functions.SelectTextureUnit(TextureUnit0 + atlasTextureUnit) // a blur in between used this unit
	functions.BindTexture(Texture2D, pass.atlasTexture)
	shaders := pass.outputProgram()
	shaders.use()
	shaders.setVector2("screenSize", float32(width), float32(height))
	size := float32(pass.painter.Atlas().Size())
	shaders.setVector2("atlasSize", size, size)
	shaders.setInteger("atlas", atlasTextureUnit)
	shaders.setVector2("picturesSize", float32(pass.picturesSize), float32(pass.picturesSize))
	shaders.setInteger("pictures", picturesTextureUnit)
	shaders.setInteger("blurred", blurredTextureUnit)
	shaders.setVector2("frameSize", float32(width), float32(height))
	if pass.linearOutput {
		shaders.setFloat("colorExponent", shading.ScreenGamma)
	}
	shaders.setFloat("blurShown", float32(boolToInteger(pass.blurShown)))
	functions.Disable(DepthTest)
	functions.SetDepthWrite(false)
	functions.Enable(Blend)
	functions.SetBlendFactors(SourceAlpha, OneMinusSourceAlpha, One, OneMinusSourceAlpha)
	functions.BindBuffer(ArrayBuffer, pass.vertexBuffer)
	pass.describeVertexLayout()
	functions.DrawArrays(Triangles, first*overlay.CornersPerQuad, (last-first)*overlay.CornersPerQuad)
	functions.DisableVertexAttribute(pictureAttribute)
	functions.DisableVertexAttribute(backdropAttribute)
	functions.Disable(Blend)
	functions.SetDepthWrite(true)
}
