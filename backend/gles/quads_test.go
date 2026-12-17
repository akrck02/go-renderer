package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// atlasBytesRecorder counts the bytes of the grey atlas sent to the GPU, whole or in parts.
type atlasBytesRecorder struct {
	*recorder
	bytes int
}

func (fake *atlasBytesRecorder) SetTextureImage(target Enum, level int, internal Enum, width, height int, format Enum, kind Enum, pixels []byte) {
	if format == Luminance {
		fake.bytes += len(pixels)
	}
	fake.recorder.SetTextureImage(target, level, internal, width, height, format, kind, pixels)
}

func (fake *atlasBytesRecorder) ReplaceTexturePart(target Enum, level, x, y, width, height int, format, kind Enum, pixels []byte) {
	if format == Luminance {
		fake.bytes += len(pixels)
	}
	fake.recorder.ReplaceTexturePart(target, level, x, y, width, height, format, kind, pixels)
}

// Typing sends the GPU the letters typed, not the atlas again for each: 47 frames that each add a
// letter none drew ahead of need sent the whole 512-pixel atlas every frame (12.3 MB), and now
// send a few kilobytes, less than a tenth of one atlas in all, but not nothing.
func TestTypingSendsTheNewLettersNotTheWholeAtlas(test *testing.T) {
	fake := &atlasBytesRecorder{recorder: newRecorder()}
	renderer := sceneRendererOn(test, fake)
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	var typed []rune
	for index := range 48 {
		typed = append(typed, rune(0x3B1+index%24)+rune(index/24)*0x20) // Greek letters: none drawn ahead
		list := &draw2d.List{}
		list.Text(string(typed), 10, 40, 16, draw2d.Regular, draw2d.Color{0, 0, 0, 1})
		world.Overlay.Drawing = list
		renderer.Draw(world, lens, 640, 480)
		if index == 0 {
			fake.bytes = 0 // the first frame with text sends the atlas whole, as it must
		}
	}
	side := renderer.quads.painter.Atlas().Size()
	if fake.bytes == 0 {
		test.Error("the letters typed after the first frame never reached the GPU")
	}
	if fake.bytes >= side*side/10 {
		test.Errorf("47 frames of typing sent %d bytes of a %d-pixel atlas, want less than a tenth of one (%d)", fake.bytes, side, side*side/10)
	}
}

// The atlas the text is drawn from never grows past the device's largest texture.
func TestTheAtlasStaysWithinTheDevicesLargestTexture(test *testing.T) {
	const side = 128
	_, renderer, _ := newSmallFlatRenderer(test, side)
	list := &draw2d.List{}
	for size := float32(8); size < 200; size += 4 {
		list.Text("The quick brown fox jumps over the lazy dog", 10, size, size, draw2d.Regular, draw2d.MustHex("#ffffff"))
	}
	renderer.Draw(list, black, 800, 600, 1)
	if atlas := renderer.quads.painter.Atlas().Size(); atlas > side {
		test.Errorf("the atlas is %d texels a side on a device of %d", atlas, side)
	}
}
