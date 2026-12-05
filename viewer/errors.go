package viewer

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the viewer's flags return.
var (
	// InvalidPoint is a point flag (-look-at) not written as two numbers, "x,z".
	InvalidPoint = failure.Define("viewer.invalid-point", "a point is written as two numbers, x,z")
	// NotPositive is a -width, -height or -benchmark that is not a whole number above 0, or a
	// side larger than GLFW takes.
	NotPositive = failure.Define("viewer.not-positive", "a window side or a count of frames is a whole number above 0, and a side at most 2147483647")
	// UnknownBackend is a -backend that is not automatic, metal or opengl.
	UnknownBackend = failure.Define("viewer.unknown-backend", "the backend is automatic, metal or opengl")
)
