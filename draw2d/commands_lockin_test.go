package draw2d

import "testing"

// These lock in what a backend reads from a List's commands, before the List's insides change.

var ink = Color{0.1, 0.2, 0.3, 1}

func TestEachShapeIsOneCommandWithWhatItWasGiven(test *testing.T) {
	var list List
	area := Rectangle{X: 10, Y: 20, Width: 100, Height: 40}
	list.Rectangle(area, 6, ink, Color{1, 0, 0, 1}, 2)
	list.Text("Harbour", 15, 50, 14, Bold, ink)
	list.Icon("anchor", 120, 20, 16, ink)
	want := []Command{
		{Kind: RectangleKind, Area: area, Radius: 6, Fill: ink, Border: Color{1, 0, 0, 1}, BorderWidth: 2},
		{Kind: TextKind, Text: "Harbour", Area: Rectangle{X: 15, Y: 36, Height: 14}, Baseline: 50, Size: 14, Weight: Bold, Fill: ink},
		{Kind: IconKind, Text: "anchor", Area: Rectangle{X: 120, Y: 20, Width: 16, Height: 16}, Size: 16, Fill: ink},
	}
	if len(list.Commands) != len(want) {
		test.Fatalf("got %d commands", len(list.Commands))
	}
	for index := range want {
		if list.Commands[index] != want[index] {
			test.Errorf("command %d is %+v, want %+v", index, list.Commands[index], want[index])
		}
	}
}

func TestAShadowCoversItsCasterGrownByItsBlurAndMovedDown(test *testing.T) {
	var list List
	list.Shadow(Rectangle{X: 10, Y: 10, Width: 100, Height: 50}, 8, 6, 4, ink)
	command := list.Commands[0]
	if command.Kind != ShadowKind || command.Area != (Rectangle{X: 4, Y: 8, Width: 112, Height: 62}) || command.Blur != 6 {
		test.Fatalf("got %+v", command)
	}
}

func TestResetEmptiesTheListAndForgetsItsLayerAndClip(test *testing.T) {
	var list List
	list.SetLayer(2)
	list.PushClip(Rectangle{Width: 10, Height: 10})
	list.Rectangle(Rectangle{Width: 5, Height: 5}, 0, ink, Transparent, 0)
	list.Reset()
	if !list.IsEmpty() {
		test.Fatal("a reset list still has commands")
	}
	list.Rectangle(Rectangle{X: 50, Y: 50, Width: 5, Height: 5}, 0, ink, Transparent, 0)
	if len(list.Commands) != 1 || list.Commands[0].Layer != 0 || list.Commands[0].HasClip {
		test.Fatalf("after a reset a shape got %+v; want layer 0 and no clip", list.Commands)
	}
}

func TestANilListIsEmpty(test *testing.T) {
	var list *List
	if !list.IsEmpty() {
		test.Fatal("a nil list is not empty")
	}
}
