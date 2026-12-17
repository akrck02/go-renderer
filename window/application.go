// Package window describes a program that draws in a window. Options is what the window is,
// Callbacks what the program does every frame, and Application what the two share while it runs.
// A backend (opengl.Window, metal.FlatWindow and metal.SceneWindow, the Android and browser loops)
// opens the window and drives the application.
//
// It also holds the parts of every window's main loop that do not depend on a window system:
//
//   - Clock, the fixed-step update clock, and the update step itself;
//   - SettleForCapture, the frames drawn before a capture until the picture stops moving;
//   - Clock.Frame, which runs a frame: its steps, then its painting when one is wanted.
//
// The desktop's loop (window/desktop, over GLFW), the browser's (over a canvas) and Android's
// share them. So an application advances the same way everywhere.
package window

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/immediate"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Kind says whether a window is shown.
type Kind int

const (
	// OnScreen is a window shown on the screen, the default.
	OnScreen Kind = iota
	// Headless draws one frame in a hidden window and saves it to Options.CapturePath.
	Headless
)

// DefaultCapturePath is where a Headless application saves its frame when CapturePath is empty.
const DefaultCapturePath = "frame.png"

// Options are what the window is: chosen before it opens.
type Options struct {
	Kind Kind
	// Title and Version are shown in the window's title bar.
	Title   string
	Version string
	// Width and Height are the window's size in screen coordinates.
	Width  int
	Height int
	// MinWidth and MinHeight, when above 0, stop the window from being made smaller.
	MinWidth, MinHeight int
	// Background is the colour (red, green, blue, alpha from 0 to 1) a frame is cleared to.
	Background graphics.Vector
	// FixedStepSeconds is the time step of Callbacks.Update; 0 is 1/60 of a second.
	FixedStepSeconds float64
	// CapturePath is where a Headless application saves its frame (PNG); DefaultCapturePath
	// when empty.
	CapturePath string
	// DrawOnDemand draws only when something happens (input, a resize, a frame asked for with
	// Input.RequestFrame, or opengl.Wake from another goroutine) instead of every frame: the
	// program sleeps in between, which an interface that is mostly still needs for the battery.
	// A frame the program asked for soon (from Update or Draw: the next of an animation) runs
	// the steps its time holds, so the animation keeps its pace; a frame that answers input, or
	// one asked for a wait ahead (a caret's blink, 100 ms or more), runs one step, however often
	// it repeats: a caret blinks every half second too. An animation slower than ten frames a
	// second asks for its frames sooner and draws the same picture until it moves, or moves by
	// the time (Input.Time), not by the steps. Needs Application.Input.
	DrawOnDemand bool
	// FlatOnly asks for a window with no depth or stencil buffer: a program that only draws flat
	// shapes (an interface, see opengl.FlatRenderer) saves a buffer the size of the window, about
	// 14 MB for a 1280 × 720 window on a high-density screen. It also skips the 3D renderer's
	// shaders and its part of each frame (the flat renderer clears and draws the whole window), and
	// on a Mac with two GPUs lets the system keep the window on the integrated, low-power one.
	FlatOnly bool
	// DisableVsync draws frames as fast as possible instead of waiting for the display (benchmarks).
	DisableVsync bool
	// ShowFramesPerSecond writes the frames drawn each second in the title, for a window that
	// draws every frame (not on demand).
	ShowFramesPerSecond bool
}

// Callbacks are what the program does every frame. Each may be nil.
type Callbacks struct {
	// Update runs at a fixed time step (Options.FixedStepSeconds) before drawing: where
	// simulations and camera controllers advance. stepSeconds is always that step.
	Update func(app *Application, stepSeconds float64) error
	// Draw draws a frame.
	Draw func(app *Application) error
	// Unchanged, when set, is asked before each frame is drawn: true means the frame would look
	// exactly like the last one shown, and the backend skips drawing and presenting it. An
	// interface answers by comparing its draw list's fingerprint (draw2d.List.Fingerprint), so a
	// pointer moving over still parts of a window costs an update step and nothing more.
	Unchanged func(app *Application) bool
}

// Application is a program running in a window: its Options and Callbacks, and what the backend
// and the program share while it runs.
type Application struct {
	Options
	Callbacks
	// Input, when not nil, is filled by the backend every frame (keyboard, mouse, touches, pads).
	Input *input.State
	// Renderer draws immediate-mode shapes; the backend fills it.
	Renderer immediate.Renderer
	// Camera is where the immediate-mode shapes are seen from.
	Camera viewpoint.Lens
	// Stop, when set by Update or Draw, ends the application after the current frame.
	Stop bool
	// ModelMatrix, ViewMatrix and ProjectionMatrix are the immediate-mode matrices: the backend
	// sets the view and projection from Camera each frame, and the model matrix starts as the
	// identity.
	ModelMatrix      graphics.Matrix
	ViewMatrix       graphics.Matrix
	ProjectionMatrix graphics.Matrix
}

// CapturePathOrDefault returns where a Headless application saves its frame.
func (options Options) CapturePathOrDefault() string {
	if options.CapturePath == "" {
		return DefaultCapturePath
	}
	return options.CapturePath
}
