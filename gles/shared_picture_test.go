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

// Two textures of one picture, sharp and smooth (what the glTF loader gives for one image under
// two samplers), are two textures on an OpenGL ES 2 GPU, which keeps sampling on the texture: the
// picture is shrunk once, sent once a sampling, and not again while it does not change.
func TestOnePictureUnderTwoSamplersIsShrunkOnceAndSentOnceASampling(test *testing.T) {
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
	for range 3 {
		renderer.Draw(world, lens, 640, 480)
	}
	if renderer.textures.shrinks != 1 || fake.pictures != 2 {
		test.Errorf("three frames shrank the shared picture %d times and sent it %d; want once, and once for each of 2 samplings",
			renderer.textures.shrinks, fake.pictures)
	}
}

// pixelRecorder keeps the first pixel of every colour picture sent to the GPU.
type pixelRecorder struct {
	*recorder
	firstPixels [][4]byte
}

func (fake *pixelRecorder) SetTextureImage(target Enum, level int, internal Enum, width, height int, format Enum, kind Enum, pixels []byte) {
	if format == RGBA && len(pixels) >= 4 {
		fake.firstPixels = append(fake.firstPixels, [4]byte(pixels[:4]))
	}
	fake.recorder.SetTextureImage(target, level, internal, width, height, format, kind, pixels)
}

// filledPicture is a blank picture of a side, every pixel one opaque colour.
func filledPicture(side int, red, green, blue byte) *draw2d.Image {
	picture := draw2d.NewBlankImage(side, side)
	fill(picture, red, green, blue)
	return picture
}

func fill(picture *draw2d.Image, red, green, blue byte) {
	for at := 0; at < len(picture.Pixels.Pix); at += 4 {
		copy(picture.Pixels.Pix[at:], []byte{red, green, blue, 255})
	}
}

// The shrunk copies are kept by picture and version: two pictures of the same size each upload
// their own colours, and a picture changed after it was shrunk uploads its new colours, once.
func TestEachShrunkPictureUploadsItsOwnLatestColours(test *testing.T) {
	fake := &pixelRecorder{recorder: newRecorder()}
	fake.limits = smallDevice
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.quads.painter.Warn = func(string) {}
	_, _, lens := newTexturedScene(test)
	red, blue := filledPicture(256, 255, 0, 0), filledPicture(256, 0, 0, 255)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: red}}, []float32{0, 0, 1, 0, 0, 1}),
		triangle(&scene.Material{Texture: &scene.Texture{Picture: blue, Sharp: true}}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	fill(red, 0, 255, 0)
	red.Changed()
	renderer.Draw(world, lens, 640, 480)
	renderer.Draw(world, lens, 640, 480)
	want := [][4]byte{{255, 0, 0, 255}, {0, 0, 255, 255}, {0, 255, 0, 255}}
	if len(fake.firstPixels) != len(want) {
		test.Fatalf("sent %d pictures with first pixels %v, want %v", len(fake.firstPixels), fake.firstPixels, want)
	}
	for index := range want {
		if fake.firstPixels[index] != want[index] {
			test.Errorf("picture %d sent starting with %v, want %v", index, fake.firstPixels[index], want[index])
		}
	}
}

// A picture drawn two ways and then changed is shrunk once more and sent once more for each
// sampling, then not again while it stays as it is.
func TestAPictureChangedAfterBeingDrawnTwoWaysIsSentOnceMoreASampling(test *testing.T) {
	fake := &pictureUploadRecorder{recorder: newRecorder()}
	fake.limits = smallDevice
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.quads.painter.Warn = func(string) {}
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: picture, Sharp: true}}, []float32{0, 0, 1, 0, 0, 1}),
		triangle(&scene.Material{Texture: &scene.Texture{Picture: picture, Wrap: scene.Clamp}}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	picture.Changed()
	for range 3 {
		renderer.Draw(world, lens, 640, 480)
	}
	if renderer.textures.shrinks != 2 || fake.pictures != 4 {
		test.Errorf("a change after two samplings shrank %d times and sent %d in all; want 2 and 4", renderer.textures.shrinks, fake.pictures)
	}
}
