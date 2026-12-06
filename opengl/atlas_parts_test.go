package opengl

import (
	"slices"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// typingSide is the side of the window the typing test draws in, in pixels.
const typingSide = 160

// typedLine is a line of Greek letters, none drawn ahead of need, so each new one is added to the
// atlas on the frame it is typed.
const typedLine = "αβγδεζηθικλμ"

// The atlas sends the GPU only the area new characters were drawn into: text typed a letter a
// frame looks on screen exactly as the same text drawn at once, which sends the atlas whole.
func TestTextTypedALetterAFrameLooksAsTextDrawnAtOnce(test *testing.T) {
	openTestContext(test, typingSide, typingSide)
	typed := drawnTyping(test, len([]rune(typedLine)))
	atOnce := drawnTyping(test, 1)
	if !slices.Equal(typed, atOnce) {
		test.Error("text typed a letter a frame looks different from the same text drawn at once")
	}
}

// drawnTyping draws typedLine on a fresh renderer in the given number of frames, a letter more
// each frame and the whole line on the last, and reads the last frame.
func drawnTyping(test *testing.T, frames int) []byte {
	test.Helper()
	renderer, err := NewFlatRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	letters := []rune(typedLine)
	for frame := 1; frame <= frames; frame++ {
		shown := letters[:len(letters)-frames+frame]
		list := &draw2d.List{}
		list.Text(string(shown), 4, 40, 18, draw2d.Regular, draw2d.Color{0, 0, 0, 1})
		renderer.Draw(list, draw2d.Color{1, 1, 1, 1}, typingSide, typingSide, 1)
	}
	pixels := make([]byte, typingSide*typingSide*4)
	gl.ReadPixels(0, 0, typingSide, typingSide, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixels[0]))
	return pixels
}
