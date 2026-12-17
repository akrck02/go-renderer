package gles

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the renderers return when they are made. Their details carry the driver's
// own log.
var (
	// ShaderNotCompiled is a shader the driver would not compile.
	ShaderNotCompiled = failure.Define("gles.shader-not-compiled", "the driver could not compile a shader")
	// ProgramNotLinked is a pair of shaders the driver would not link into a program.
	ProgramNotLinked = failure.Define("gles.program-not-linked", "the driver could not link a program")
)

// Codes of what a renderer changes to fit its device. It reports each once, as a warning on
// log/slog's default logger (the program picks it with slog.SetDefault), and draws on.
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
