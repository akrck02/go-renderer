package gles

import (
	"slices"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// notices tells the program, once each, of what a renderer changed to fit its device, through
// the painter's Report. The renderers' painters are their own, with no Warn set, so that is
// log/slog's default logger.
type notices struct {
	painter  *overlay.Painter
	reported []*failure.Code
}

// reportOnce reports a code the first time only: a mesh split at every upload would repeat it.
func (told *notices) reportOnce(code *failure.Code) {
	if slices.Contains(told.reported, code) {
		return
	}
	told.reported = append(told.reported, code)
	told.painter.Report(code.Error())
}
