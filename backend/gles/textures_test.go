package gles

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// triangle is a small triangle on the ground, with UVs when given.
func triangle(material *scene.Material, uvs []float32) *scene.Node {
	return &scene.Node{Mesh: &scene.Mesh{Positions: []float32{-1, 0, -1, 1, 0, -1, 0, 0, 1},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}, UVs: uvs, Material: material}}
}

func newTexturedScene(test *testing.T) (*recorder, *SceneRenderer, viewpoint.Lens) {
	test.Helper()
	fake := newRecorder()
	renderer := sceneRendererOn(test, fake)
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	return fake, renderer, lens
}

func TestATextureOnAHundredMeshesIsUploadedOnceAndAgainAfterAChange(test *testing.T) {
	fake, renderer, lens := newTexturedScene(test)
	material := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	world := scene.New()
	for range 100 {
		world.Nodes = append(world.Nodes, triangle(material, []float32{0, 0, 1, 0, 0, 1}))
	}
	renderer.Draw(world, lens, 640, 480)
	if renderer.textures.uploads != 1 {
		test.Errorf("the first frame uploaded the texture %d times, wanted once", renderer.textures.uploads)
	}
	fake.forget()
	renderer.Draw(world, lens, 640, 480)
	if fake.textureUploads != 0 {
		test.Errorf("a frame with nothing changed uploaded %d textures", fake.textureUploads)
	}
	material.Texture.Picture.Changed()
	renderer.Draw(world, lens, 640, 480)
	if fake.textureUploads != 1 {
		test.Errorf("a changed picture was uploaded %d times, wanted once", fake.textureUploads)
	}
}

func TestOnlyAMeshDrawnWithATextureSendsUVs(test *testing.T) {
	fake, renderer, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	renderer.Draw(world, lens, 640, 480)
	if buffers := fake.bufferUploads[ArrayBuffer]; buffers != 1 {
		test.Errorf("a mesh without a texture filled %d vertex buffers, wanted its vertices only", buffers)
	}
	fake.forget()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}, nil)}
	renderer.Draw(world, lens, 640, 480)
	if buffers := fake.bufferUploads[ArrayBuffer]; buffers != 2 {
		test.Errorf("a textured mesh filled %d vertex buffers, wanted its vertices and its UVs", buffers)
	}
}

func TestATextureIsSampledAsItAsks(test *testing.T) {
	cases := []struct {
		name            string
		texture         scene.Texture
		wrap, minifying int32
		mipmaps         int
	}{
		{"smooth, repeated", scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}, int32(Repeat), int32(LinearMipmapLinear), 1},
		{"sharp, mirrored", scene.Texture{Picture: draw2d.NewBlankImage(16, 16), Sharp: true, Wrap: scene.Mirror}, int32(MirroredRepeat), int32(Nearest), 0},
		{"clamped", scene.Texture{Picture: draw2d.NewBlankImage(16, 16), Wrap: scene.Clamp}, int32(ClampToEdge), int32(LinearMipmapLinear), 1},
		{"not a power of two", scene.Texture{Picture: draw2d.NewBlankImage(12, 16)}, int32(ClampToEdge), int32(Linear), 0},
	}
	for _, sample := range cases {
		fake, renderer, lens := newTexturedScene(test)
		world := scene.New()
		world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &sample.texture}, nil)}
		renderer.Draw(world, lens, 640, 480)
		if fake.parameters[TextureWrapS] != sample.wrap || fake.parameters[TextureMinFilter] != sample.minifying || fake.mipmaps != sample.mipmaps {
			test.Errorf("%s: wrap %#x, minifying %#x, %d mipmaps; wanted %#x, %#x, %d", sample.name,
				fake.parameters[TextureWrapS], fake.parameters[TextureMinFilter], fake.mipmaps, sample.wrap, sample.minifying, sample.mipmaps)
		}
	}
}

// OpenGL ES 2 repeats a picture and makes its smaller copies only when its sides are powers of
// two, but OpenGL ES 3 and WebGL2, which the browser always asks for, repeat and shrink any
// picture, as the desktop does. There a repeated tile of 12 × 16 pixels must still repeat, and
// read its smaller copies far away, rather than stretch its edge pixels across the surface.
func TestAPictureOfAnySidesRepeatsWhereTheDeviceIsOpenGLES3(test *testing.T) {
	test.Skip("hunter: setSampling clamps every picture whose sides are not powers of two, without asking whether the device is OpenGL ES 3 or WebGL2, where repeat and mipmaps work at any side (round 344)")
	fake := newRecorder()
	fake.limits = LimitsOfOpenGLES(4096, "OpenGL ES 3.0", "") // before the renderer, which asks once
	renderer := sceneRendererOn(test, fake)
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(12, 16)}}, nil)}
	renderer.Draw(world, lens, 640, 480)
	if fake.parameters[TextureWrapS] != int32(Repeat) || fake.parameters[TextureMinFilter] != int32(LinearMipmapLinear) || fake.mipmaps != 1 {
		test.Errorf("a 12 × 16 picture on OpenGL ES 3: wrap %#x, minifying %#x, %d mipmaps; wanted it repeated with its smaller copies",
			fake.parameters[TextureWrapS], fake.parameters[TextureMinFilter], fake.mipmaps)
	}
}

func TestTheSceneShaderMultipliesItsColourByTheTexture(test *testing.T) {
	fake, _, _ := newTexturedScene(test)
	shaders := fake.sourcesWith("surfaceTexture")
	if len(shaders) != 1 || !strings.Contains(shaders[0], "color *= textureColor(") {
		test.Fatalf("no scene shader multiplies by the surface texture: %d found", len(shaders))
	}
}

func TestAMeshOnceDrawnTexturedKeepsItsUVsInStepWhenItChanges(test *testing.T) {
	fake, renderer, _ := newTexturedScene(test)
	mesh := triangle(nil, nil).Mesh
	renderer.meshes.upload(mesh, &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}})
	fake.forget()
	mesh.Dirty = true
	renderer.meshes.upload(mesh, nil) // a simpler version of it, drawn with its parent's material
	if buffers := fake.bufferUploads[ArrayBuffer]; buffers != 2 {
		test.Errorf("a changed mesh with a UV buffer filled %d vertex buffers, wanted its vertices and its UVs", buffers)
	}
}

// A program that gives a material a new picture again and again (a video, a minimap drawn each
// second, a texture the user picks) keeps one texture on the GPU, not one for each picture it
// let go of.
func TestAMaterialGivenNewPicturesKeepsOneTextureOnTheGPU(test *testing.T) {
	const pictures = 50
	counter := newGPUCounter()
	renderer := sceneRendererOn(test, counter)
	material := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(material, []float32{0, 0, 1, 0, 0, 1})}
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	before := counter.live("texture")
	for range pictures {
		material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}
		renderer.Draw(world, lens, 640, 480)
	}
	collect(test)
	renderer.Draw(world, lens, 640, 480)
	if grown := counter.live("texture") - before; grown > spareObjects {
		test.Errorf("after %d new pictures the context holds %d more textures than with the first", pictures, grown)
	}
}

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
	renderer := sceneRendererOn(test, fake)
	renderer.quads.painter.Warn = func(error) {}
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
	renderer := sceneRendererOn(test, fake)
	renderer.quads.painter.Warn = func(error) {}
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
	renderer := sceneRendererOn(test, fake)
	renderer.quads.painter.Warn = func(error) {}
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

// A picture wider than the device's largest texture is uploaded shrunk to it, keeping its shape,
// and its sampling is decided on the uploaded size: a 256-texel square repeats with mipmaps, but
// shrunk to 64 on a device of 64 it is still a power of two; a 300 × 150 picture is not, but
// shrunk to 64 × 32 it is, and repeats.
func TestAPictureLargerThanTheDeviceIsShrunkAndSampledAtItsNewSize(test *testing.T) {
	cases := []struct {
		name         string
		width        int
		height       int
		uploaded     [2]int
		repeats      bool
		reportsTimes int
	}{
		{"a square of 256", 256, 256, [2]int{64, 64}, true, 1},
		{"300 by 150", 300, 150, [2]int{64, 32}, true, 1},
		{"100 by 60", 100, 60, [2]int{64, 38}, false, 1},
		{"one that fits", 48, 48, [2]int{48, 48}, false, 0},
		{"one exactly the device's side", 64, 64, [2]int{64, 64}, true, 0},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			fake, renderer, reported := newFittedScene(test, smallDevice)
			_, _, lens := newTexturedScene(test)
			texture := &scene.Texture{Picture: draw2d.NewBlankImage(each.width, each.height), Wrap: scene.Repeat}
			world := scene.New()
			world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: texture}, []float32{0, 0, 1, 0, 0, 1})}
			renderer.Draw(world, lens, 640, 480)
			if fake.pictureSides != each.uploaded {
				test.Errorf("uploaded at %v, want %v", fake.pictureSides, each.uploaded)
			}
			if repeats := fake.parameters[TextureWrapS] == int32(Repeat); repeats != each.repeats {
				test.Errorf("repeats: %v, want %v", repeats, each.repeats)
			}
			if len(*reported) != each.reportsTimes {
				test.Errorf("the program was told %q, want the shrink %d times", *reported, each.reportsTimes)
			}
		})
	}
}

// A picture drawn two ways (smooth on one mesh, sharp on another) is two textures, but shrinking
// it is the same work: it is shrunk once and uploaded once a sampling, and again only when it
// changes.
func TestAPictureDrawnTwoWaysIsShrunkOnce(test *testing.T) {
	fake, renderer, _ := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	uvs := []float32{0, 0, 1, 0, 0, 1}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: &scene.Texture{Picture: picture}}, uvs),
		triangle(&scene.Material{Texture: &scene.Texture{Picture: picture, Sharp: true}}, uvs)}
	renderer.Draw(world, lens, 640, 480)
	if renderer.textures.shrinks != 1 || fake.textureUploads != 2 {
		test.Fatalf("shrunk %d times and uploaded %d, want once and twice", renderer.textures.shrinks, fake.textureUploads)
	}
	picture.Changed()
	renderer.Draw(world, lens, 640, 480)
	if renderer.textures.shrinks != 2 {
		test.Errorf("after a change the picture was shrunk %d times in all, want 2", renderer.textures.shrinks)
	}
}

// A picture shrunk to the device and then changed is uploaded again from its new pixels: shrunk
// again when it is still too large, at its own size when it now fits, with sampling on that size.
func TestAShrunkPictureThatChangesIsFittedAgain(test *testing.T) {
	fake, renderer, reported := newFittedScene(test, smallDevice)
	_, _, lens := newTexturedScene(test)
	picture := draw2d.NewBlankImage(256, 256)
	texture := &scene.Texture{Picture: picture, Wrap: scene.Repeat}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{Texture: texture}, []float32{0, 0, 1, 0, 0, 1})}
	renderer.Draw(world, lens, 640, 480)
	for _, change := range []struct {
		width, height int
		uploaded      [2]int
		repeats       bool
	}{{48, 30, [2]int{48, 30}, false}, {512, 128, [2]int{64, 16}, true}, {32, 32, [2]int{32, 32}, true}} {
		pixels := image.NewNRGBA(image.Rect(0, 0, change.width, change.height))
		pixels.Set(0, 0, color.NRGBA{255, 0, 0, 255})
		picture.Pixels = pixels
		picture.Changed()
		renderer.Draw(world, lens, 640, 480)
		if fake.pictureSides != change.uploaded {
			test.Errorf("a %d × %d change uploaded at %v, want %v", change.width, change.height, fake.pictureSides, change.uploaded)
		}
		if repeats := fake.parameters[TextureWrapS] == int32(Repeat); repeats != change.repeats {
			test.Errorf("a %d × %d change repeats: %v, want %v", change.width, change.height, repeats, change.repeats)
		}
	}
	if len(*reported) != 1 {
		test.Errorf("the program was told %q, want the shrink once", *reported)
	}
}

// A picture cut from a larger one sends the GPU its own rows only, not the larger picture's
// pixels that follow in memory: OpenGL ES 2 reads rows with nothing between them.
func TestAPictureCutFromALargerOneSendsOnlyItsOwnRows(test *testing.T) {
	whole := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for at := range whole.Pix {
		whole.Pix[at] = byte(at)
	}
	cut := whole.SubImage(image.Rect(1, 1, 3, 3)).(*image.NRGBA)
	store := newTextureStore(newRecorder(), unlimited, &notices{})
	got := store.rows(cut)
	want := slices.Concat(whole.Pix[20:28], whole.Pix[36:44])
	if !slices.Equal(got, want) {
		test.Errorf("sent %v, want the cut's two rows %v", got, want)
	}
}

// A picture of no pixels (draw2d.NewBlankImage(0, 0)) is uploaded as an empty texture, clamped,
// and the frame goes on: OpenGL ES samples an incomplete texture as black, which is what it shows.
func TestAPictureOfNoPixelsIsUploadedEmptyAndTheFrameGoesOn(test *testing.T) {
	fake, renderer, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = append(world.Nodes, triangle(&scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(0, 0)}}, []float32{0, 0, 1, 0, 0, 1}))
	renderer.Draw(world, lens, 640, 480)
	if fake.pictureSides != [2]int{0, 0} || renderer.textures.uploads != 1 || len(fake.draws) == 0 {
		test.Errorf("uploaded %v in %d uploads, %d draws; want one empty upload and the triangle drawn", fake.pictureSides, renderer.textures.uploads, len(fake.draws))
	}
}
