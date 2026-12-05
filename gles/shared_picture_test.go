package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 44: one picture under two samplers, on a small device.

// pictureUploadRecorder counts the colour pictures sent to the GPU (the atlas is not one).
type pictureUploadRecorder struct {
	*recorder
	pictures int
}

func (fake *pictureUploadRecorder) SetTextureImage(target Enum, level int, internal Enum, width, height int, format Enum, kind Enum, pixels []byte) {
	if format == RGBA && width*height > 0 && len(pixels) > 0 {
		fake.pictures++
	}
	fake.recorder.SetTextureImage(target, level, internal, width, height, format, kind, pixels)
}

// Two textures of one picture, sharp and smooth (what the glTF loader now gives for one image
// under two samplers, so that "a renderer keeps, and shrinks for a small device, one picture"),
// send the picture to the GPU once, shrunk once: each upload shrinks it again, a second or two for
// a large picture, and holds a second copy in GPU memory.
func TestOnePictureUnderTwoSamplersIsShrunkAndSentOnce(test *testing.T) {
	test.Skip("hunter: gles keys textures by picture and sampling, so one picture under two samplers is shrunk and uploaded twice, as before fed944d (severity 2)")
	fake := &pictureUploadRecorder{recorder: newRecorder()}
	fake.limits = smallDevice
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.quads.painter.Warn = func(string) {}
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	sharp := &scene.Texture{Picture: picture, Sharp: true}
	smooth := &scene.Texture{Picture: picture}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: sharp}, []float32{0, 0, 1, 0, 0, 1}),
		triangle(&scene.Material{Texture: smooth}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	if fake.pictures != 1 {
		test.Errorf("the shared picture was sent to the GPU %d times", fake.pictures)
	}
}
