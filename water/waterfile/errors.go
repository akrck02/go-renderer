package waterfile

import "github.com/akrck02/go-renderer/failure"

// The codes of the errors the waterfile package returns.
var (
	// InvalidTide is a file whose tide cannot be read: its grid's sides are not whole numbers
	// from 1 on, or a grid does not hold one height per cell.
	InvalidTide = failure.Define("waterfile.invalid-tide", "the tide in the file cannot be read")
)
