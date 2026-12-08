package gles

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// lightTextureUnit is where the picture of light is bound while it multiplies the screen.
const lightTextureUnit = 3

// The lights' attributes past the three every program reads: on only while the lights draw.
const (
	lightPictureAttribute = 3
	lightInnerAttribute   = 4
)

// lightLayer draws the overlay's 2D lights (see overlay.Lighting): it adds the lights into a picture of light at half the screen's resolution, cleared to the
// ambient colour, and multiplies the screen by it. Its texture is made once, and again only when
// the screen changes size.
type lightLayer struct {
	functions       Functions
	addProgram      *program
	multiplyProgram *program
	vertexBuffer    Buffer
	corners         Buffer // two triangles from 0 to 1, stretched over the area lit
	target          target
	vertices        []float32
}

func newLightLayer(functions Functions) (*lightLayer, error) {
	addProgram, err := newProgram(functions, lightVertexShader, lightFragmentShader, lightAttributes)
	if err != nil {
		return nil, err
	}
	multiplyProgram, err := newProgram(functions, lightAreaVertexShader, lightMultiplyShader, backdropAttributes)
	if err != nil {
		addProgram.deleteProgram() // made, and no layer will hold it for Release
		return nil, err
	}
	layer := &lightLayer{functions: functions, addProgram: addProgram, multiplyProgram: multiplyProgram,
		vertexBuffer: functions.CreateBuffer(), corners: functions.CreateBuffer()}
	functions.BindBuffer(ArrayBuffer, layer.corners)
	functions.SetBufferData(ArrayBuffer, floatBytes(cornerFloats), StaticDraw)
	return layer, nil
}

// fillVertices turns every light of the frame into two triangles, for the lightings to draw in turn.
func (layer *lightLayer) fillVertices(lights []overlay.LightQuad) {
	layer.vertices = overlay.AppendLightVertices(layer.vertices[:0], lights)
	layer.functions.BindBuffer(ArrayBuffer, layer.vertexBuffer)
	layer.functions.SetBufferData(ArrayBuffer, floatBytes(layer.vertices), StreamDraw)
}

// light lights what the target framebuffer (width × height pixels) shows with one lighting. The
// target is bound again when it returns, with blending off; the caller sets its own program and
// buffer up.
func (layer *lightLayer) light(lighting overlay.Lighting, target Framebuffer, width, height, picturesSize, largestSide int) {
	functions := layer.functions
	layer.prepare(width, height, largestSide)
	functions.Disable(DepthTest)
	layer.addLights(lighting, width, height, picturesSize)

	functions.BindFramebuffer(FramebufferTarget, target)
	functions.SetViewport(0, 0, width, height)
	layer.multiplyProgram.use()
	functions.SelectTextureUnit(TextureUnit0 + lightTextureUnit)
	functions.BindTexture(Texture2D, layer.target.texture)
	layer.multiplyProgram.setInteger("light", lightTextureUnit)
	layer.multiplyProgram.setVector4("area", graphics.Vector(lighting.Area))
	layer.multiplyProgram.setVector2("screenSize", float32(width), float32(height))
	functions.Enable(Blend)
	// screen × light + light × screen: twice the light, so half is neutral; the screen's alpha stays
	functions.SetBlendFactors(DestinationColor, SourceColor, Zero, One)
	functions.BindBuffer(ArrayBuffer, layer.corners)
	functions.DescribeVertexAttribute(0, 2, Float, false, 2*4, 0)
	functions.DrawArrays(Triangles, 0, len(cornerFloats)/2)
	functions.Disable(Blend)
}

// addLights clears the picture of light to the ambient colour and adds the lighting's lights to it.
func (layer *lightLayer) addLights(lighting overlay.Lighting, width, height, picturesSize int) {
	functions := layer.functions
	functions.BindFramebuffer(FramebufferTarget, layer.target.framebuffer)
	functions.SetViewport(0, 0, layer.target.width, layer.target.height)
	ambient := shading.AmbientLight(lighting.Ambient)
	functions.SetClearColor(ambient[0], ambient[1], ambient[2], 1)
	functions.Clear(ColorBufferBit)
	if lighting.Last <= lighting.First {
		return
	}
	program := layer.addProgram
	program.use()
	program.setVector2("screenSize", float32(width), float32(height))
	program.setVector2("picturesSize", float32(picturesSize), float32(picturesSize))
	program.setInteger("pictures", picturesTextureUnit)
	functions.Enable(Blend)
	functions.SetBlendFactors(One, One, One, One)
	functions.BindBuffer(ArrayBuffer, layer.vertexBuffer)
	layer.describeVertexLayout()
	functions.DrawArrays(Triangles, lighting.First*overlay.CornersPerQuad, (lighting.Last-lighting.First)*overlay.CornersPerQuad)
	functions.DisableVertexAttribute(lightPictureAttribute)
	functions.DisableVertexAttribute(lightInnerAttribute)
	functions.Disable(Blend)
}

// describeVertexLayout tells where each attribute is in the bound light vertices.
func (layer *lightLayer) describeVertexLayout() {
	functions := layer.functions
	const bytesPerFloat = 4
	stride := overlay.FloatsPerVertex * bytesPerFloat
	functions.DescribeVertexAttribute(0, 2, Float, false, stride, overlay.LightCornerScreen*bytesPerFloat)
	functions.DescribeVertexAttribute(1, 2, Float, false, stride, overlay.LightCornerDisc*bytesPerFloat)
	functions.DescribeVertexAttribute(2, 4, Float, false, stride, overlay.LightCornerColor*bytesPerFloat)
	functions.EnableVertexAttribute(lightPictureAttribute)
	functions.DescribeVertexAttribute(lightPictureAttribute, 2, Float, false, stride, overlay.LightCornerPicture*bytesPerFloat)
	functions.EnableVertexAttribute(lightInnerAttribute)
	functions.DescribeVertexAttribute(lightInnerAttribute, 1, Float, false, stride, overlay.LightCornerInner*bytesPerFloat)
}

// prepare makes the picture of light for a screen of this size, when it changed: at half the
// screen's resolution, or coarser when that is still larger than the device's largest texture
// (light is soft, so a coarser picture of it hardly shows).
func (layer *lightLayer) prepare(width, height, largestSide int) {
	lightResolution := 2 // screen pixels a side to one of the light's
	for largestSide > 0 && max(width, height)/lightResolution > largestSide {
		lightResolution *= 2 // dividing the screen, not multiplying the side, which may be 1<<30
	}
	lightWidth, lightHeight := max(width/lightResolution, 1), max(height/lightResolution, 1)
	if layer.target.width == lightWidth && layer.target.height == lightHeight {
		return
	}
	deleteTarget(layer.functions, layer.target)
	layer.target = newTarget(layer.functions, lightWidth, lightHeight, RGBA)
}
