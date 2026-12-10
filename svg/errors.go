package svg

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors svg returns.
var (
	// NotAnSVG is a document that is not SVG: not XML, or not an <svg> at its root.
	NotAnSVG = failure.Define("svg.not-an-svg", "the document is not an SVG picture")
	// BadPath is a path's data (its d) that does not follow SVG's path grammar.
	BadPath = failure.Define("svg.bad-path", "the path's data cannot be read")
	// TooDeep is a document whose elements are nested deeper than are read.
	TooDeep = failure.Define("svg.too-deep", "the document's elements are nested deeper than are read")
	// TooManySteps is a document whose shapes hold more steps (lines, curves, moves) together
	// than are read: a long path used many times, or a file made to take the reader's memory.
	TooManySteps = failure.Define("svg.too-many-steps", "the document's shapes hold more steps than are read")
)
