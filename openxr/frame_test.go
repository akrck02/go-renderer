package openxr

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
)

func TestAPoseKeepsOpenXRsOrderAndIsAPoint(test *testing.T) {
	pose := poseFrom([4]float32{0.5, -0.5, 0.25, 0.75}, [3]float32{1, 2, -3})
	if pose.Orientation != (graphics.Quaternion{X: 0.5, Y: -0.5, Z: 0.25, W: 0.75}) {
		test.Fatalf("orientation %v", pose.Orientation)
	}
	if pose.Position != (graphics.Vector{1, 2, -3, 1}) {
		test.Fatalf("position %v", pose.Position)
	}
}

func TestAFieldOfViewKeepsItsSigns(test *testing.T) {
	field := fieldFrom(-0.75, 0.5, 0.5, -0.75)
	if field.LeftRadians != -0.75 || field.RightRadians != 0.5 || field.UpRadians != 0.5 || field.DownRadians != -0.75 {
		test.Fatalf("field %+v", field)
	}
}

func TestTheApplicationIsNamedWhenTheProgramDoesNotSay(test *testing.T) {
	if (Options{}).applicationName() != defaultApplicationName {
		test.Fatal("no default name")
	}
	if (Options{ApplicationName: "Example"}).applicationName() != "Example" {
		test.Fatal("the program's name was not kept")
	}
}

func TestAnEmptyFrameLooksAheadFromTheOrigin(test *testing.T) {
	frame := emptyFrame(5)
	if frame.Head.Orientation != graphics.IdentityQuaternion() {
		test.Fatalf("an empty frame's head turns by %v, want the identity", frame.Head.Orientation)
	}
	if frame.Head.Position != (graphics.Vector{0, 0, 0, 1}) {
		test.Fatalf("an empty frame's head is at %v", frame.Head.Position)
	}
	if frame.HeadTracked || frame.ShouldRender || frame.DisplayTime != 5 {
		test.Fatalf("empty frame %+v", frame)
	}
}

// A frame is given back only once begun, and its panels may be drawn only once its eyes were
// taken: a panel drawn before (or in a frame the runtime will not show) would hand out an image the
// runtime never gave.
func TestAFramesPanelsAreDrawableOnlyOnceItsEyesWereTaken(test *testing.T) {
	var stage frameStage
	if stage.end() {
		test.Fatal("a frame never begun was given back")
	}
	stage.begin()
	if stage.panelsDrawable() {
		test.Fatal("panels are drawable in a frame whose eyes were not taken (ShouldRender false)")
	}
	stage.draw()
	if !stage.panelsDrawable() {
		test.Fatal("panels are not drawable in a drawn frame")
	}
	if !stage.end() || stage.panelsDrawable() || stage.end() {
		test.Error("a drawn frame was not given back exactly once, or its panels stay drawable after it")
	}
}

// A headset draws 72 frames a second or more and a pause of the collector is a stutter the person
// feels: what a frame does in plain Go (the runtime's news, the frame's stages, the head and eyes
// it hands out, the controllers put into the input) allocates nothing. Each part runs once first.
func TestWhatAFrameDoesAllocatesNothing(test *testing.T) {
	state := input.NewState()
	controls := Controls{Left: Hand{StickX: 0.5, Lower: true}, Right: Hand{StickY: -0.25, Upper: true}, Menu: true}
	life := &lifecycle{}
	var stage frameStage
	parts := []struct {
		name string
		run  func()
	}{
		{"taking the runtime's news", func() {
			_ = life.change(stateReady)
			life.began()
			_ = life.change(stateFocused)
			_ = life.focused() && life.finished()
		}},
		{"going through a frame's stages", func() { stage.begin(); stage.draw(); _ = stage.panelsDrawable() && stage.end() }},
		{"handing out the head and the eyes", func() {
			frame := emptyFrame(5)
			frame.Head = poseFrom([4]float32{0, 0, 0, 1}, [3]float32{1, 2, 3})
			_ = fieldFrom(-1, 1, 1, -1)
		}},
		{"putting the controllers into the input", func() { controls.Apply(state) }},
	}
	for _, part := range parts {
		part.run()
		if allocations := testing.AllocsPerRun(50, part.run); allocations != 0 {
			test.Errorf("%s allocates %v times a frame", part.name, allocations)
		}
	}
}
