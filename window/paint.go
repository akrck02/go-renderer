package window

// Surface is what a platform knows of the surface a frame is painted on.
type Surface struct {
	Resized bool // its size changed since the last frame: a step runs now, so the frame fits it
	Fresh   bool // new (back from the background) and empty: painted even if the frame repeats
	Behind  bool // behind its window's new size (a rotation), which it takes once a frame is shown
	// Exposed: the system asked to see it again (a desktop window's refresh while it is resized),
	// so it is painted even when no step ran, unless the picture repeats the last
	Exposed bool
}

// Frame runs one frame of a loop by the clock: the update steps due, then paint when the frame is
// wanted, and a look at what the drawing asked for, so a frame asked for from Draw counts as one
// asked for from Update. It tells whether a step ran and whether the frame was painted.
func (clock *Clock) Frame(app *Application, surface Surface, paint func() error) (stepped, painted bool, err error) {
	stepped, err = clock.stepFrame(app, surface.Resized)
	if err != nil || !paintWanted(app, surface, stepped) {
		return stepped, false, err
	}
	if err := paint(); err != nil {
		return stepped, false, err
	}
	clock.noteFrameRequest(app)
	return stepped, true, nil
}

// paintWanted tells whether a frame is painted. A fresh surface is empty, and one behind its
// window's size takes it only once a frame is shown: both are painted even if the frame looks the
// same as the one shown before. Otherwise a frame that ran no step shows nothing new (unless the
// surface was exposed), and one whose picture repeats the last (Application.Unchanged) is not
// painted either.
func paintWanted(app *Application, surface Surface, stepped bool) bool {
	if surface.Fresh || surface.Behind {
		return true
	}
	return (stepped || surface.Exposed) && (app.Unchanged == nil || !app.Unchanged(app))
}

// FollowedAtOnce tells whether a frame is followed by another at once, whatever the program asked
// for: every frame of a program that draws continuously, and a frame that had input in one that
// draws on demand, so what depends on where things were just laid out (the look of the control
// under the pointer) catches up. Any other frame of a program on demand is followed when the
// program asks for one (input.State.RequestFrame) or when something happens.
func FollowedAtOnce(drawsOnDemand, hadInput bool) bool {
	return !drawsOnDemand || hadInput
}
