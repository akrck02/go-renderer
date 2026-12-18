# backend/gles

```go
import "github.com/akrck02/go-renderer/backend/gles"
```

Package gles draws go-renderer's flat interfaces and a simple 3D scene through
OpenGL ES, the graphics interface both browsers (as WebGL2) and Android phones
offer. It makes no graphics calls of its own. It talks to a small interface,
Functions, that each platform implements: the browser package through
syscall/js, the android package through OpenGL ES's C functions. So the
renderers are written once, in plain Go with no cgo, and tested on any computer
with a fake.

It uses only what OpenGL ES 2.0 has, which every Android phone has and WebGL2
accepts. So the shaders are GLSL ES 1.00 and the atlas is a LUMINANCE texture.
What a newer context adds is taken where it is there, and done without where
it is not. Without vertex array objects (VertexArrays), each draw describes
its vertices. Without 32-bit indices (Limits), a large mesh is drawn in pieces.
Pictures larger than the device's largest texture are shrunk. So a program draws
something on the smallest GPU, rather than nothing.

On the desktop, the opengl package draws its overlay and its FlatRenderer
through this package, with an OpenGL 4.1 implementation of Functions. Its 3D
scene renderer is its own, as is metal's.

### Constants and variables

```go
var (
	// ShaderNotCompiled is a shader the driver would not compile.
	ShaderNotCompiled = failure.Define("gles.shader-not-compiled", "the driver could not compile a shader")
	// ProgramNotLinked is a pair of shaders the driver would not link into a program.
	ProgramNotLinked = failure.Define("gles.program-not-linked", "the driver could not link a program")
)
```

Codes of the errors the renderers return when they are made.

```go
var (
	// MeshSplit is a mesh with more vertices than the device's indices can number, drawn in pieces.
	MeshSplit = failure.Define("gles.mesh-split", "a mesh had more vertices than the device's indices can number, and is drawn in pieces")
	// PictureShrunk is a picture wider or taller than the device's largest texture, drawn smaller.
	PictureShrunk = failure.Define("gles.picture-shrunk", "a picture was larger than the device's largest texture, and is drawn shrunk to fit")
	// BackdropUnblurred is a frame wider or taller than the device's largest texture, whose
	// backdrops leave the pixels under them unblurred: the blur copies the whole frame.
	BackdropUnblurred = failure.Define("gles.backdrop-unblurred", "the frame was larger than the device's largest texture, so its backdrops are not blurred")
	// LightsUnavailable is the overlay's 2D lights, whose shaders the device would not make: the
	// overlay is drawn without them. The error underneath is the shader's.
	LightsUnavailable = failure.Define("gles.lights-unavailable", "the device could not make the 2D lights' shaders, so the overlay is drawn unlit")
	// BlurUnavailable is the backdrops' blur, whose shaders the device would not make: backdrops
	// leave the pixels under them unblurred. The error underneath is the shader's.
	BlurUnavailable = failure.Define("gles.blur-unavailable", "the device could not make the backdrop blur's shaders, so backdrops are not blurred")
)
```

Codes of what a renderer changes to fit its device.

### Buffer

Handles name objects the graphics driver keeps. 0 is never a valid one.

```go
type Buffer uint32
```

### Enum

Enum is an OpenGL ES constant. The values are the ones the OpenGL ES 3.0 and WebGL2 specifications give, so every implementation passes them through unchanged.

```go
type Enum uint32
```

```go
const (
	Triangles Enum = 0x0004

	ColorBufferBit Enum = 0x00004000
	DepthBufferBit Enum = 0x00000100

	Blend     Enum = 0x0BE2
	DepthTest Enum = 0x0B71

	Zero                Enum = 0
	One                 Enum = 1
	SourceColor         Enum = 0x0300
	DestinationColor    Enum = 0x0306
	SourceAlpha         Enum = 0x0302
	OneMinusSourceAlpha Enum = 0x0303
	LessOrEqual         Enum = 0x0203

	ArrayBuffer        Enum = 0x8892
	ElementArrayBuffer Enum = 0x8893
	StaticDraw         Enum = 0x88E4
	StreamDraw         Enum = 0x88E0

	Float          Enum = 0x1406
	HalfFloat      Enum = 0x140B // OpenGL ES 3 and WebGL2
	UnsignedByte   Enum = 0x1401
	UnsignedShort  Enum = 0x1403
	UnsignedInt    Enum = 0x1405
	VertexShader   Enum = 0x8B31
	FragmentShader Enum = 0x8B30

	Texture2D        Enum = 0x0DE1
	TextureUnit0     Enum = 0x84C0
	TextureMinFilter Enum = 0x2801
	TextureMagFilter Enum = 0x2800
	TextureWrapS     Enum = 0x2802
	TextureWrapT     Enum = 0x2803
	Linear           Enum = 0x2601
	ClampToEdge      Enum = 0x812F
	Luminance        Enum = 0x1909
	RGB              Enum = 0x1907
	RGBA             Enum = 0x1908
	RGBA16F          Enum = 0x881A // half floats in four channels: OpenGL ES 3 and WebGL2
	UnpackAlignment  Enum = 0x0CF5
	Nearest          Enum = 0x2600
	Repeat           Enum = 0x2901
	MirroredRepeat   Enum = 0x8370

	LinearMipmapLinear   Enum = 0x2703
	NearestMipmapNearest Enum = 0x2700

	FramebufferTarget Enum = 0x8D40
	ColorAttachment0  Enum = 0x8CE0
)
```

The constants the renderers use.

### FlatRenderer

FlatRenderer draws a 2D draw list on a plain background, with no scene, sky or camera. It is the window of an application that is only an interface, with one draw call per frame. It also paints a scene's overlay over a frame another renderer drew (DrawOverlay): opengl.SceneRenderer's. Create and use it where the graphics context lives.

```go
type FlatRenderer struct {
	// Target is the framebuffer Draw draws into: 0, the screen, unless the caller made one to
	// draw a picture offscreen.
	Target Framebuffer
	// LinearOutput makes the colours, which are the screen's (sRGB), be written linear: for a
	// target that encodes sRGB itself, as a headset's panel does, where they would otherwise come
	// out twice as light.
	LinearOutput bool

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewFlatRenderer(functions Functions, fonts overlay.Fonts) (*FlatRenderer, error)` | NewFlatRenderer compiles the shaders and prepares the atlas; text is drawn in fonts (overlay.Fonts{} for the default ones). |
| `func (renderer *FlatRenderer) Draw(list *draw2d.List, background draw2d.Color, width, height int, scale float32)` | Draw clears the target framebuffer (width × height pixels) to the background colour, its alpha premultiplied (0 leaves it see-through where nothing is painted), and paints the list. |
| `func (renderer *FlatRenderer) DrawOverlay(world *scene.Scene, viewProjection graphics.Matrix, width, height int, scale float32)` | DrawOverlay paints a scene's overlay (its labels, which follow their nodes through viewProjection, its header, notices and drawing) over what the target framebuffer (width × height pixels) holds, without clearing it. |
| `func (renderer *FlatRenderer) Release()` | Release deletes everything the renderer made in its context: its programs, the atlases and the buffers. |

### Framebuffer

Framebuffer 0 is the screen's own: it can be bound, though no call made it.

```go
type Framebuffer uint32
```

### Functions

Functions is the part of OpenGL ES 2.0 the renderers need. An implementation must be used from the goroutine (and thread) that owns the graphics context. Its methods are named in words (SetUniformInteger, SetTextureImage), so a reader new to OpenGL can follow the renderers. Each comment gives the OpenGL ES function it stands for (glUniform1i, glTexImage2D), for a reader who knows OpenGL or looks it up.

```go
type Functions interface {
	// CreateShader is glCreateShader.
	CreateShader(stage Enum) Shader
	// SetShaderSource is glShaderSource.
	SetShaderSource(shader Shader, source string)
	// CompileShader is glCompileShader.
	CompileShader(shader Shader)
	// ShaderCompiled reports whether the last compilation worked, and the compiler's log.
	// (OpenGL ES: glGetShaderiv(GL_COMPILE_STATUS) and glGetShaderInfoLog.)
	ShaderCompiled(shader Shader) (bool, string)
	// DeleteShader is glDeleteShader.
	DeleteShader(shader Shader)

	// CreateProgram is glCreateProgram.
	CreateProgram() Program
	// DeleteProgram is glDeleteProgram.
	DeleteProgram(program Program)
	// AttachShader is glAttachShader.
	AttachShader(program Program, shader Shader)
	// LinkProgram is glLinkProgram.
	LinkProgram(program Program)
	// ProgramLinked reports whether the last link worked, and the linker's log.
	// (OpenGL ES: glGetProgramiv(GL_LINK_STATUS) and glGetProgramInfoLog.)
	ProgramLinked(program Program) (bool, string)
	// BindAttributeLocation gives an attribute its index; it takes effect at the next link.
	// (OpenGL ES: glBindAttribLocation.)
	BindAttributeLocation(program Program, index uint32, name string)
	// UseProgram is glUseProgram.
	UseProgram(program Program)
	// UniformLocation is glGetUniformLocation.
	UniformLocation(program Program, name string) Uniform

	// SetUniformInteger is glUniform1i.
	SetUniformInteger(location Uniform, value int32)
	// SetUniformFloat is glUniform1f.
	SetUniformFloat(location Uniform, value float32)
	// SetUniformTwoFloats is glUniform2f.
	SetUniformTwoFloats(location Uniform, first, second float32)
	// SetUniformThreeFloats is glUniform3f.
	SetUniformThreeFloats(location Uniform, first, second, third float32)
	// SetUniformFourFloats is glUniform4f.
	SetUniformFourFloats(location Uniform, first, second, third, fourth float32)
	// SetUniformMatrix3By3 is glUniformMatrix3fv.
	SetUniformMatrix3By3(location Uniform, matrix [9]float32)
	// SetUniformMatrix4By4 is glUniformMatrix4fv.
	SetUniformMatrix4By4(location Uniform, matrix [16]float32)

	// CreateBuffer is glGenBuffers.
	CreateBuffer() Buffer
	// BindBuffer is glBindBuffer.
	BindBuffer(target Enum, buffer Buffer)
	// DeleteBuffer is glDeleteBuffers, for one buffer.
	DeleteBuffer(buffer Buffer)
	// SetBufferData replaces a buffer's contents with these bytes.
	// (OpenGL ES: glBufferData.)
	SetBufferData(target Enum, data []byte, usage Enum)

	// EnableVertexAttribute is glEnableVertexAttribArray.
	EnableVertexAttribute(index uint32)
	// DisableVertexAttribute is glDisableVertexAttribArray.
	DisableVertexAttribute(index uint32)
	// DescribeVertexAttribute describes attribute index in the bound array buffer: size values of
	// type kind each, stride bytes apart, the first offset bytes in.
	// (OpenGL ES: glVertexAttribPointer.)
	DescribeVertexAttribute(index uint32, size int, kind Enum, normalized bool, stride, offset int)

	// CreateTexture is glGenTextures.
	CreateTexture() Texture
	// SelectTextureUnit is glActiveTexture.
	SelectTextureUnit(unit Enum)
	// BindTexture is glBindTexture.
	BindTexture(target Enum, texture Texture)
	// SetTextureParameter is glTexParameteri.
	SetTextureParameter(target, name Enum, value int32)
	// SetPixelStorage is glPixelStorei.
	SetPixelStorage(name Enum, value int32)
	// SetTextureImage is glTexImage2D.
	SetTextureImage(target Enum, level int, internalFormat Enum, width, height int, format, kind Enum, pixels []byte)
	// GenerateMipmap makes the bound texture's smaller copies, which smooth sampling reads far away.
	// (OpenGL ES: glGenerateMipmap.)
	GenerateMipmap(target Enum)
	// ReplaceTexturePart replaces a rectangle of the bound texture's pixels, given row after row.
	// (OpenGL ES: glTexSubImage2D.)
	ReplaceTexturePart(target Enum, level, x, y, width, height int, format, kind Enum, pixels []byte)
	// CopyFramebufferToTexture copies a rectangle of the bound framebuffer (x, y from its bottom left)
	// into the bound texture at xOffset, yOffset.
	// (OpenGL ES: glCopyTexSubImage2D.)
	CopyFramebufferToTexture(target Enum, level, xOffset, yOffset, x, y, width, height int)
	// DeleteTexture is glDeleteTextures.
	DeleteTexture(texture Texture)

	// CreateFramebuffer makes a framebuffer, which lets a pass draw into a texture: the backdrops'
	// blur and the 2D lights' picture of light. SetTextureImage with no pixels makes the texture
	// it draws into.
	// (OpenGL ES: glGenFramebuffers.)
	CreateFramebuffer() Framebuffer
	// BindFramebuffer is glBindFramebuffer.
	BindFramebuffer(target Enum, framebuffer Framebuffer)
	// AttachTextureToFramebuffer is glFramebufferTexture2D.
	AttachTextureToFramebuffer(target, attachment, textureTarget Enum, texture Texture, level int)
	// DeleteFramebuffer is glDeleteFramebuffers.
	DeleteFramebuffer(framebuffer Framebuffer)

	// SetViewport is glViewport.
	SetViewport(x, y, width, height int)
	// SetClearColor is glClearColor.
	SetClearColor(red, green, blue, alpha float32)
	// Clear is glClear.
	Clear(mask Enum)
	// Enable is glEnable.
	Enable(capability Enum)
	// Disable is glDisable.
	Disable(capability Enum)
	// SetBlendFactors is glBlendFuncSeparate.
	SetBlendFactors(sourceColor, destinationColor, sourceAlpha, destinationAlpha Enum)
	// SetDepthWrite is glDepthMask.
	SetDepthWrite(write bool)
	// SetDepthFunction is glDepthFunc.
	SetDepthFunction(function Enum)

	// DrawArrays is glDrawArrays.
	DrawArrays(mode Enum, first, count int)
	// DrawElements is glDrawElements.
	DrawElements(mode Enum, count int, kind Enum, offset int)

	// Limits is what the device can take (OpenGL ES: glGetIntegerv(GL_MAX_TEXTURE_SIZE), the
	// version and the extensions). It is a method of its own, not an optional extra, so an
	// implementation that forgets it does not compile, rather than guessing wrong for its GPU.
	Limits() Limits
}
```

### Limits

Limits is what a graphics device can take: what the renderers fit their uploads to, so a program never draws blank on a smaller GPU. Each Functions reads it from its device; a renderer asks once, when it is made, so a context made again is asked again.

```go
type Limits struct {
	// LargestTextureSide is the widest texture the device accepts, in pixels a side
	// (GL_MAX_TEXTURE_SIZE).
	LargestTextureSide int
	// ReadsLargeIndices is whether indexed draws may use 32-bit indices: always on desktop
	// OpenGL, OpenGL ES 3 and WebGL2; on OpenGL ES 2 only with OES_element_index_uint.
	ReadsLargeIndices bool
	// ReadsHalfFloatTextures is whether the device takes and filters textures of half floats
	// (RGBA16F), which shadings' data textures are uploaded as: desktop OpenGL, OpenGL ES 3 and
	// WebGL2. Without them a shading reads its data textures as zeros.
	ReadsHalfFloatTextures bool
	// SamplesAnySides is whether the device repeats a picture, and makes its smaller copies
	// (mipmaps), whatever its sides: desktop OpenGL, OpenGL ES 3 and WebGL2. OpenGL ES 2 does
	// only for sides that are powers of two, and clamps any other picture at its edges.
	SamplesAnySides bool
}
```

| Function or method | |
|---|---|
| `func LimitsOfOpenGLES(largestSide int, version, extensions string) Limits` | LimitsOfOpenGLES works out what an OpenGL ES context takes from what it says of itself, for a Functions over one (Android's): its largest texture side (GL_MAX_TEXTURE_SIZE), its version (GL_VERSION, "OpenGL ES 3.2 …") and its extensions (GL_EXTENSIONS, names apart by spaces). |

### Program

Handles name objects the graphics driver keeps. 0 is never a valid one.

```go
type Program uint32
```

### SceneRenderer

SceneRenderer draws a scene.Scene in its simplest form. It draws lit meshes and instances, the light of the time of day, a few point lights a draw, fog and translucent surfaces. Over them it paints the overlay: labels, header, notices and the program's draw list. What a frame draws (culling, levels of detail, order) is planned by sceneplan, like on the desktop. It is a first step, not the desktop renderer: there are no shadows, sky dome, waves, wind or snow. Of a scene.Material it honours, as the desktop does, the kind, colour, texture, transparency, Additive, AlphaCutoff, DoubleSided and DepthBias. It does not read Sway (there is no wind to bend a plant) or Foliage (leaves keep their colour through the seasons). OpenGL ES 2 cannot draw instances. So each batch of instances is copied into meshes on the processor, each small enough for 16-bit indices, and copied again only when the batch changes.

```go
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
	// Seconds is the time since any fixed moment, such as the program's start, that shadings read
	// as time (scene.Shading): the program moves it on before each Draw. The core's own shading
	// stands still.
	Seconds float64

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewSceneRenderer(functions Functions, fonts overlay.Fonts) (*SceneRenderer, error)` | NewSceneRenderer compiles the shaders and prepares the overlay's atlas; the overlay's text is drawn in fonts (overlay.Fonts{} for the default ones). |
| `func (renderer *SceneRenderer) Draw(world *scene.Scene, camera viewpoint.Lens, width, height int)` | Draw draws a frame of the scene seen by the camera, in the target framebuffer of width × height pixels; nothing for a size of zero or less (a minimised window). |
| `func (renderer *SceneRenderer) DrawViews(world *scene.Scene, covering viewpoint.Lens, aspect float32, views []View)` | DrawViews plans the frame once, from covering (see viewpoint.CoveringLens) and its aspect (width over height), and draws it in every view with the view's own matrices and eye. |
| `func (renderer *SceneRenderer) Release()` | Release deletes everything the renderer made in its context: its programs, its meshes' buffers, its textures, the overlay's atlases and buffers. |
| `func (renderer *SceneRenderer) ShadingError(shading *scene.Shading) error` | ShadingError is why a shading's OpenGL ES source could not be built into a program in this renderer's context (ShaderNotCompiled or ProgramNotLinked, with the driver's log), or nil when it was built or has not been drawn yet. |

### Shader

Handles name objects the graphics driver keeps. 0 is never a valid one.

```go
type Shader uint32
```

### Texture

Handles name objects the graphics driver keeps. 0 is never a valid one.

```go
type Texture uint32
```

### Uniform

Uniform is where a program reads a uniform value; -1 when the program has none of that name (the compiler drops uniforms it does not use).

```go
type Uniform int32
```

### VertexArray

VertexArray names a vertex array object: a mesh's vertex layout, its buffers and its index buffer, kept by the driver and bound in one call. 0 is the context's own, which the overlay's passes describe before each draw.

```go
type VertexArray uint32
```

### VertexArrays

VertexArrays is what a context with vertex array objects (WebGL2, OpenGL ES 3) adds to Functions. With them, the scene renderer describes each mesh's vertices once, and binds them in one call a draw instead of four to six. A Functions without them (an OpenGL ES 2 phone) describes them before every draw.

```go
type VertexArrays interface {
	// CreateVertexArray is glGenVertexArrays.
	CreateVertexArray() VertexArray
	// BindVertexArray is glBindVertexArray; 0 binds the context's own.
	BindVertexArray(array VertexArray)
	// DeleteVertexArray is glDeleteVertexArrays, for one.
	DeleteVertexArray(array VertexArray)
}
```

### View

View is one picture DrawViews draws: an eye of a headset.

```go
type View struct {
	// Target is the framebuffer it is drawn into, with a depth buffer. Views may share one, each
	// in its own viewport.
	Target Framebuffer
	// X, Y, Width and Height are its viewport in the target, in pixels from the bottom-left.
	X, Y, Width, Height int
	// View and Projection are the eye's matrices (see viewpoint.Rig and
	// graphics.PerspectiveFromFieldOfView).
	View, Projection graphics.Matrix
	// Eye is the eye in the world: lighting, fog and a shading's reflections are worked out from it.
	Eye graphics.Vector
}
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
