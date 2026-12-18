package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestTheMapLooksStraightDownWithNorthUp(test *testing.T) {
	view := NewMap(graphics.Vector{2, 0, 3, 1}, 10)
	var seen viewpoint.Lens
	view.Update(nil, 0, &seen)
	if !near(seen.Position[0], 2) || !near(seen.Position[2], 3) || seen.Position[1] <= 0 {
		test.Errorf("camera at %v, want straight above the target (2, ·, 3)", seen.Position)
	}
	if !near(seen.Up[0], 0) || !near(seen.Up[1], 0) || !near(seen.Up[2], -1) {
		test.Errorf("screen up %v, want north (−z)", seen.Up)
	}
	if !seen.IsOrthographic() || seen.OrthographicHeight != 10 {
		test.Errorf("orthographic height %v, want the span 10", seen.OrthographicHeight)
	}
	if seen.Far <= float32(view.Distance) || seen.Near <= 0 {
		test.Errorf("near %v and far %v must hold the target, %v away", seen.Near, seen.Far, view.Distance)
	}
}

func TestTheIsometricViewIsAt35DegreesAnd45ToTheAxes(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 10)
	view.Isometric = true
	var seen viewpoint.Lens
	view.Update(nil, 0, &seen)
	horizontal := math.Hypot(float64(seen.Position[0]), float64(seen.Position[2]))
	elevation := math.Atan2(float64(seen.Position[1]), horizontal) * 180 / math.Pi
	if math.Abs(elevation-35.264) > 0.01 {
		test.Errorf("elevation %.3f°, want 35.264°", elevation)
	}
	if !near(float32(math.Abs(float64(seen.Position[0]))), float32(math.Abs(float64(seen.Position[2])))) {
		test.Errorf("camera at %v, want it at 45° to the axes", seen.Position)
	}
	forward := graphics.Vector{-seen.Position[0], -seen.Position[1], -seen.Position[2], 0}
	if dot := forward[0]*seen.Up[0] + forward[1]*seen.Up[1] + forward[2]*seen.Up[2]; !near(dot, 0) {
		test.Errorf("screen up %v is not square to the line of sight", seen.Up)
	}
}

func TestDraggingMovesTheMapWithTheCursor(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 10)
	state := input.NewState()
	state.WindowHeight = 100
	state.Feed().SetButton(input.MouseLeft, true)
	state.CursorDeltaX = 10 // a tenth of the window to the right: the map follows, so the centre moves west
	var seen viewpoint.Lens
	view.Update(state, 0, &seen)
	if !near(view.Target[0], -1) || !near(view.Target[2], 0) {
		test.Errorf("target %v, want 1 unit west", view.Target)
	}
	state.CursorDeltaX, state.CursorDeltaY = 0, 10 // down the window: the centre moves north
	view.Update(state, 0, &seen)
	if !near(view.Target[0], -1) || !near(view.Target[2], -1) {
		test.Errorf("target %v, want 1 unit north as well", view.Target)
	}
}

func TestTheMapsKeysMoveAndZoomIt(test *testing.T) {
	cases := []struct {
		keys []input.Key
		want func(view *Map) bool
	}{
		{[]input.Key{input.KeyRight}, func(view *Map) bool { return view.Target[0] > 0 && view.Target[2] == 0 }},
		{[]input.Key{input.KeyLeft}, func(view *Map) bool { return view.Target[0] < 0 && view.Target[2] == 0 }},
		{[]input.Key{input.KeyUp}, func(view *Map) bool { return view.Target[2] < 0 && near(view.Target[0], 0) }}, // north is −z
		{[]input.Key{input.KeyDown}, func(view *Map) bool { return view.Target[2] > 0 && near(view.Target[0], 0) }},
		{[]input.Key{input.KeyPlus}, func(view *Map) bool { return view.Span < 100 }},
		{[]input.Key{input.KeyMinus}, func(view *Map) bool { return view.Span > 100 }},
		{[]input.Key{input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown, input.KeyPlus, input.KeyMinus},
			func(view *Map) bool {
				return near(view.Target[0], 0) && near(view.Target[2], 0) && same(view.Span, 100)
			}},
	}
	for _, each := range cases {
		view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
		afterHolding(view, each.keys...)
		if !each.want(view) {
			test.Errorf("after %v: target %v, span %v", each.keys, view.Target, view.Span)
		}
	}
}

func TestTheStickToTheRightMovesTheMapEast(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	var camera viewpoint.Lens
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 240
	view.Update(state, 0.1, &camera)
	before := view.Target
	state.Feed().SetStick(1, 0)
	view.Update(state, 0.5, &camera)
	if view.Target[0] <= before[0] || !near(view.Target[2], before[2]) {
		test.Fatalf("the stick to the right moved the map from %v to %v; want east, with north up", before, view.Target)
	}
}

// Scrolling in narrows what the map shows; scrolling far out stops at its widest, which the lens
// shows too.
func TestScrollingZoomsTheMapWithinItsSpan(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 10)
	state := input.NewState()
	state.Feed().AddScroll(1)
	var seen viewpoint.Lens
	view.Update(state, 0, &seen)
	if view.Span >= 10 {
		test.Errorf("span %v after scrolling in, want less than 10", view.Span)
	}
	state.Feed().EndFrame()
	state.Feed().AddScroll(-1000)
	view.Update(state, 0, &seen)
	if view.Span != view.MaximumSpan || seen.OrthographicHeight != float32(view.MaximumSpan) {
		test.Errorf("the map's span is %v, shown %v, after zooming far out; want its widest, %v", view.Span, seen.OrthographicHeight, view.MaximumSpan)
	}
}

func TestTheEKeyTurnsTheMapAQuarterSoEastIsUp(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 10)
	state := input.NewState()
	state.Feed().SetKey(input.KeyE, true)
	var seen viewpoint.Lens
	view.Update(state, 0, &seen)
	if view.Turns != 1 || !near(seen.Up[0], 1) || !near(seen.Up[2], 0) {
		test.Errorf("after E: %d turns, screen up %v; want east up", view.Turns, seen.Up)
	}
}

// A span set from outside (a starting zoom, a program's zoom) is held to what the map can show at
// once, not at the next Update: whatever reads Span in between reads a span the map shows.
func TestASpanSetIsHeldToTheMapsLimitsAtOnce(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 10)
	for _, span := range []float64{view.MaximumSpan * 10, view.MinimumSpan / 10, (view.MinimumSpan + view.MaximumSpan) / 2} {
		view.SetSpan(span)
		if want := min(max(span, view.MinimumSpan), view.MaximumSpan); view.Span != want {
			test.Errorf("a span set to %v is %v; want %v", span, view.Span, want)
		}
	}
}
