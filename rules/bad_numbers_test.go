package rules

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
	"github.com/akrck02/go-renderer/water"
	"github.com/akrck02/go-renderer/window"
)

// badNumbers are the times, sizes and factors a program may hand in by mistake: a sum of 0/0,
// an overflow either way, nothing, and a value turned round.
var badNumbers = []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -1}

// badNumberCase is a public function that takes a time, a size or a factor. check hands it the
// bad value, then goes on as a program would, and says what went wrong ("" for nothing): a
// result that is not a number, or a state that stays broken after good values follow.
type badNumberCase struct {
	name  string
	check func(value float64) string
	// broken are the bad values the function is known to mishandle, each with a hunter's skip
	// message; the case passes over them until they are fixed.
	broken map[string]string
}

// everyNonFinite marks NaN and both infinities as one known bug.
func everyNonFinite(bug string) map[string]string {
	return map[string]string{"NaN": bug, "+Inf": bug, "-Inf": bug}
}

// isFinite tells whether every number is a number and not infinite.
func isFinite(values ...float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}

// lensIsFinite tells whether a camera's place and aim are numbers, after a step.
func lensIsFinite(lens viewpoint.Lens) bool {
	for axis := range 3 {
		if !isFinite(float64(lens.Position[axis]), float64(lens.Target[axis])) {
			return false
		}
	}
	return true
}

// cameraStep is a step of a camera: the bad time first, then a good one, as the next frame gives.
func cameraStep(update func(state *input.State, seconds float64, lens *viewpoint.Lens), value float64) string {
	var lens viewpoint.Lens
	state := input.NewState()
	update(state, value, &lens)
	update(state, 1.0/60, &lens)
	if !lensIsFinite(lens) {
		return fmt.Sprintf("the camera stands at %v looking at %v", lens.Position, lens.Target)
	}
	return ""
}

// quadsAreFinite paints a list and tells what of its vertices is not a number.
func quadsAreFinite(painter *overlay.Painter, list *draw2d.List, scale float32) string {
	vertices := overlay.AppendQuadVertices(nil, painter.PaintList(list, 640, 480, scale))
	for _, value := range vertices {
		if !isFinite(float64(value)) {
			return "a painted vertex is not a number"
		}
	}
	return ""
}

// lightsAreFinite paints a list and tells what of its 2D lights is not a number: the lights'
// squares, or a lighting's ambient.
func lightsAreFinite(painter *overlay.Painter, list *draw2d.List) string {
	painter.PaintList(list, 640, 480, 1)
	for _, value := range overlay.AppendLightVertices(nil, painter.Lights()) {
		if !isFinite(float64(value)) {
			return "a light's vertex is not a number"
		}
	}
	for _, lighting := range painter.Lightings() {
		for _, channel := range lighting.Ambient {
			if !isFinite(float64(channel)) {
				return fmt.Sprintf("a lighting's ambient is %v", lighting.Ambient)
			}
		}
	}
	return ""
}

// badNumberCases are the functions the table below feeds bad values; the drawing ones share a
// painter.
func badNumberCases(test *testing.T) []badNumberCase {
	painter, err := overlay.NewPainter(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return slices.Concat(timeCases(), stepAndFadeCases(), sizeCases(), settingCases(), drawingCases(painter), lightCases(painter))
}

// timeCases take the seconds a step lasts.
func timeCases() []badNumberCase {
	return []badNumberCase{
		{name: "scene.Overlay.Advance (seconds)", check: func(value float64) string {
			notices := &scene.Overlay{NoticeDuration: 4}
			notices.Advance(value)
			notices.AddNotice("anchor", "boat in", graphics.Vector{})
			notices.Advance(5)
			if len(notices.Notices) != 0 {
				return "a notice older than its duration is kept forever"
			}
			return ""
		}, broken: map[string]string{
			"NaN":  "hunter: Advance(NaN) leaves Clock NaN for good (round 349)",
			"+Inf": "hunter: Advance(+Inf) leaves Clock infinite for good (round 349)",
			"-Inf": "hunter: a clock of -Inf ages every later notice NaN, as NaN and +Inf do (round 350)"}},
		{name: "camera.Orbit.Update (seconds)", check: func(value float64) string {
			return cameraStep(camera.NewOrbit(graphics.Vector{0, 0, 0, 1}, 100).Update, value)
		}, broken: everyNonFinite("hunter: the arrows' and the stick's steps multiply the time, so a NaN or infinite one leaves the orbit's angles NaN for good (round 350)")},
		{name: "camera.Map.Update (seconds)", check: func(value float64) string {
			return cameraStep(camera.NewMap(graphics.Vector{0, 0, 0, 1}, 100).Update, value)
		}},
		{name: "camera.Walk.Update (seconds)", check: func(value float64) string {
			return cameraStep(camera.NewWalk(0, 0, 1.7, 1.4).Update, value)
		}, broken: everyNonFinite("hunter: the walker's turn multiplies the time, so a NaN or infinite one leaves its heading NaN for good (round 350)")},
		{name: "camera.Walk.Steer (seconds)", check: func(value float64) string {
			walk := camera.NewWalk(0, 0, 1.7, 1.4)
			walk.Steer(1, 0, value)
			walk.Steer(1, 0, 1.0/60)
			if !isFinite(float64(walk.X), float64(walk.Z)) {
				return fmt.Sprintf("the walker stands at (%v, %v)", walk.X, walk.Z)
			}
			return ""
		}, broken: everyNonFinite("hunter: Steer walks Speed × seconds, so a NaN or infinite time puts the walker at NaN for good (round 350)")},
	}
}

// sizeCases take a size on the ground or on screen, or a frame's shape.
func sizeCases() []badNumberCase {
	return []badNumberCase{
		{name: "camera.Map.SetSpan (span)", check: func(value float64) string {
			view := camera.NewMap(graphics.Vector{0, 0, 0, 1}, 100)
			view.SetSpan(value)
			if !(view.Span >= view.MinimumSpan && view.Span <= view.MaximumSpan) {
				return fmt.Sprintf("the span is %v, outside %v to %v", view.Span, view.MinimumSpan, view.MaximumSpan)
			}
			return ""
		}, broken: map[string]string{"NaN": "hunter: clamp passes NaN through, so SetSpan(NaN) leaves a span that no later Update brings back (round 350)"}},
		{name: "scene.Mesh.LevelForScreenSize (size)", check: func(value float64) string {
			mesh := &scene.Mesh{Details: []scene.DetailLevel{{ScreenSize: 0.5}, {ScreenSize: 0.1}}}
			if level := mesh.LevelForScreenSize(float32(value)); level < 0 || level > len(mesh.Details) {
				return fmt.Sprintf("level %d of %d", level, len(mesh.Details))
			}
			return ""
		}},
		{name: "viewpoint.Lens.ProjectionMatrix (aspect)", check: func(value float64) string {
			lens := viewpoint.Lens{FieldOfViewRadians: 1, Near: 0.1, Far: 100}
			projection := lens.ProjectionMatrix(value)
			if !isFinite(value) {
				return "" // a pure function: what is not a number in may be not a number out
			}
			for _, entry := range projection {
				if !isFinite(float64(entry)) {
					return "a projection entry is not a number"
				}
			}
			return ""
		}, broken: map[string]string{"0": "hunter: ProjectionMatrix(0) divides by the aspect, where viewpoint.Aspect gives 1 for a frame of no size (round 350)"}},
	}
}

// settingCases take a setting made once: a clock's step, the tide's angle.
func settingCases() []badNumberCase {
	return []badNumberCase{
		{name: "window.NewClock (step)", check: func(value float64) string {
			if step := window.NewClock(value).Step(); !(step > 0) || !isFinite(step) {
				return fmt.Sprintf("the clock's step is %v", step)
			}
			return ""
		}},
		{name: "water.Sea.SetTideAngle (radians)", check: func(value float64) string {
			sea := water.NewSea(water.SeaSettings{Size: 100, GridDivisions: 4})
			sea.SetTideAngle(float32(value))
			sea.SetTideAngle(1)
			if level := sea.LevelAt(0, 0); !isFinite(float64(level)) {
				return fmt.Sprintf("the sea's level is %v", level)
			}
			return ""
		}},
	}
}

// drawingCases take a radius, a blur, a text's size or the screen's scale, painted with painter.
func drawingCases(painter *overlay.Painter) []badNumberCase {
	area := draw2d.Rectangle{X: 10, Y: 10, Width: 100, Height: 50}
	white := draw2d.Color{1, 1, 1, 1}
	return []badNumberCase{
		{name: "draw2d.List.Rectangle (radius, border width)", check: func(value float64) string {
			var list draw2d.List
			list.Rectangle(area, float32(value), white, white, float32(value))
			return quadsAreFinite(painter, &list, 1)
		}},
		{name: "draw2d.List.Shadow (radius, blur)", check: func(value float64) string {
			var list draw2d.List
			list.Shadow(area, float32(value), float32(value), 0, white)
			return quadsAreFinite(painter, &list, 1)
		}},
		{name: "draw2d.List.Backdrop (radius, blur)", check: func(value float64) string {
			var list draw2d.List
			list.Backdrop(area, float32(value), float32(value))
			list.Rectangle(area, 4, white, white, 0)
			return quadsAreFinite(painter, &list, 1)
		}},
		{name: "draw2d.List.Text (size)", check: func(value float64) string {
			var list draw2d.List
			list.Text("harbour", 10, 40, float32(value), draw2d.Regular, white)
			return quadsAreFinite(painter, &list, 1)
		}},
		{name: "draw2d.List.Icon (size)", check: func(value float64) string {
			var list draw2d.List
			list.Icon("house", 10, 10, float32(value), white)
			return quadsAreFinite(painter, &list, 1)
		}},
		{name: "overlay.Painter.PaintList (scale)", check: func(value float64) string {
			var list draw2d.List
			list.Rectangle(area, 4, white, white, 1)
			list.Text("harbour", 10, 40, 14, draw2d.Regular, white)
			return quadsAreFinite(painter, &list, float32(value))
		}},
	}
}

// stepAndFadeCases take an update's step, how long a notice lasts, or the tide's angle.
func stepAndFadeCases() []badNumberCase {
	return []badNumberCase{
		{name: "window.RunUpdateStep (step)", check: func(value float64) string {
			app := &window.Application{Input: input.NewState()}
			app.Update = func(*window.Application, float64) error { return nil }
			app.Input.CursorDeltaX = 5
			if err := window.RunUpdateStep(app, value); err != nil || app.Input.CursorDeltaX != 0 {
				return fmt.Sprintf("the step gave %v and left the cursor's movement at %v", err, app.Input.CursorDeltaX)
			}
			return ""
		}},
		{name: "scene.Overlay.NoticeDuration (seconds)", check: func(value float64) string {
			notices := &scene.Overlay{NoticeDuration: value}
			notices.AddNotice("anchor", "boat in", graphics.Vector{})
			notices.Advance(1)
			for _, notice := range notices.VisibleNotices() {
				if !(notice.Opacity >= 0 && notice.Opacity <= 1) {
					return fmt.Sprintf("a notice is drawn at opacity %v", notice.Opacity)
				}
			}
			return ""
		}},
		{name: "water.Tide.OffsetAt (angle)", check: func(value float64) string {
			tide := &water.Tide{MaximumX: 10, MaximumZ: 10, Columns: 1, Rows: 1, InPhase: []float32{1}, InQuadrature: []float32{1}}
			offset := tide.OffsetAt(5, 5, float32(value))
			if isFinite(value) && !isFinite(float64(offset)) {
				return fmt.Sprintf("the tide lifts the sea by %v", offset)
			}
			return "" // a pure function: an angle that is not a number may give none
		}},
	}
}

// lightCases take a 2D light's radii, or a lighting's intensity, painted with painter.
func lightCases(painter *overlay.Painter) []badNumberCase {
	return []badNumberCase{
		{name: "draw2d.List.PointLight (inner, outer)", check: func(value float64) string {
			var list draw2d.List
			list.PointLight(100, 100, float32(value), float32(value), draw2d.Color{1, 1, 1, 1})
			list.Lighting(draw2d.Color{0.5, 0.5, 0.5, 1})
			return lightsAreFinite(painter, &list)
		}, broken: map[string]string{
			"NaN":  "hunter: PointLight's outer <= 0 lets NaN through, and its square is not a number (round 351)",
			"+Inf": "hunter: PointLight takes an infinite outer radius, whose square is not a number (round 351)"}},
		{name: "draw2d.List.Lighting (the ambient's intensity)", check: func(value float64) string {
			var list draw2d.List
			list.PointLight(100, 100, 10, 40, draw2d.Color{1, 1, 1, 1})
			list.Lighting(draw2d.Color{0.5, 0.5, 0.5, float32(value)})
			return lightsAreFinite(painter, &list)
		}, broken: everyNonFinite("hunter: Lighting checks nothing of its ambient, so an intensity that is not a number reaches the GPU's multiply, where the other commands drop a NaN or negative alpha (IsVisible) (round 351)")},
	}
}

// The module's public functions that take a time, a size or a factor all meet the same bad
// values alike: none panics, none hands back what is not a number for a finite input, and none
// keeps a state that good values after it cannot mend. A function that does any of these breaks
// the program far from the mistake that caused it, as a notice kept forever did.
// A pure function may give back what is not a number for an input that is not one.
func TestEveryTimeSizeOrFactorTakesTheSameBadValuesAlike(test *testing.T) {
	for _, each := range badNumberCases(test) {
		for _, value := range badNumbers {
			label := fmt.Sprint(value)
			if value > 0 && math.IsInf(value, 1) {
				label = "+Inf"
			}
			if bug, known := each.broken[label]; known {
				test.Logf("%s with %s skipped: %s", each.name, label, bug)
				continue
			}
			if trouble := checkCatchingPanics(each.check, value); trouble != "" {
				test.Errorf("%s with %s: %s", each.name, label, trouble)
			}
		}
	}
}

// checkCatchingPanics runs a check, turning a panic into what went wrong.
func checkCatchingPanics(check func(float64) string, value float64) (trouble string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			trouble = fmt.Sprintf("panic: %v", recovered)
		}
	}()
	return check(value)
}
