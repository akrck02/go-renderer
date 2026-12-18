package viewer

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors the viewer's flags return.
var (
	// InvalidPoint is a point flag (-look-at) not written as two numbers, "x,z".
	InvalidPoint = failure.Define("viewer.invalid-point", "a point is written as two numbers, x,z")
	// NotPositive is a -width, -height or -benchmark of 0 or less.
	NotPositive = failure.Define("viewer.not-positive", "a window side or a count of frames is a whole number above 0")
	// NotWholeNumber is a -width, -height or -benchmark not written in digits: a word, a fraction
	// (800.5), a decimal point (800.0) or an exponent (8e2).
	NotWholeNumber = failure.Define("viewer.not-a-whole-number", "a window side or a count of frames is written in digits, as 800")
	// TooLarge is a -width or -height wider than the visor asks a window system for (16384
	// pixels), or a -benchmark too large to count.
	TooLarge = failure.Define("viewer.too-large", "a window side is at most 16384 pixels, and a count of frames fits an int")
	// NotFinite is a number flag (-sun-elevation, -pitch, -zoom, -time…) that is not a number, or
	// is infinite.
	NotFinite = failure.Define("viewer.not-finite", "a number flag is a finite number")
	// UnknownBackend is a -backend that is not automatic, metal or opengl.
	UnknownBackend = failure.Define("viewer.unknown-backend", "the backend is automatic, metal or opengl")
)
