package metal

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the Metal renderers return. Their details carry what Metal said.
var (
	// Unavailable is Metal unable to start on this computer: no Metal device, shaders that do not
	// compile, or a system other than macOS. A program can fall back to OpenGL.
	Unavailable = failure.Define("metal.unavailable", "Metal cannot start on this computer")
	// ShaderNotCompiled is a Metal shader the device would not compile.
	ShaderNotCompiled = failure.Define("metal.shader-not-compiled", "Metal could not compile a shader")
	// WindowNotOpened is a window GLFW could not open: no display, or GLFW would not start.
	WindowNotOpened = failure.Define("metal.window-not-opened", "the window could not be opened")
	// FrameNotSaved is a captured frame that could not be written to its file.
	FrameNotSaved = failure.Define("metal.frame-not-saved", "the frame could not be saved")
	// NothingCaptured is a capture to a picture that drew nothing.
	NothingCaptured = failure.Define("metal.nothing-captured", "the capture drew nothing")
	// PictureShrunk is a picture wider or taller than the GPU's largest texture, drawn smaller.
	PictureShrunk = failure.Define("metal.picture-shrunk", "a picture was larger than the device's largest texture, and is drawn shrunk to fit")
	// NotImplemented is what the immediate-mode Window and Renderer return until they are built.
	NotImplemented = failure.Define("metal.not-implemented", "the Metal immediate-mode renderer is not implemented yet")
)
