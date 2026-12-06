package frameloop

import "github.com/akrck02/go-renderer/window"

// PaintWanted tells whether a frame is painted. A new surface (fresh: back from the background) is
// empty, and a surface behind its window's new size (a rotation) takes that size only once a frame
// is shown: both are painted even if the frame looks the same as the one shown before. Otherwise a
// frame that ran no step shows nothing new, and one whose picture repeats the last
// (Application.Unchanged) is not painted either.
func PaintWanted(app *window.Application, fresh, behind, stepped bool) bool {
	return fresh || behind || stepped && (app.Unchanged == nil || !app.Unchanged(app))
}

// FollowedAtOnce tells whether a frame is followed by another at once, whatever the program asked
// for: every frame of a program that draws continuously, and a frame that had input in one that
// draws on demand, so what depends on where things were just laid out (the look of the control
// under the pointer) catches up. Any other frame of a program on demand is followed when the
// program asks for one (input.State.RequestFrame) or when something happens.
func FollowedAtOnce(drawsOnDemand, hadInput bool) bool {
	return !drawsOnDemand || hadInput
}
