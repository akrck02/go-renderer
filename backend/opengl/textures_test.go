package opengl

import (
	"errors"
	"image/color"
	"math"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/fitting"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The frame the texture tests draw, in pixels.
const texturedWidth, texturedHeight = 256, 128

// checkerPicture is a 64-pixel picture of four squares, light and dark: a texture whose repeats
// can be counted on a frame.
func checkerPicture() *draw2d.Image {
	const side, square = 64, 32
	picture := draw2d.NewBlankImage(side, side)
	for y := range side {
		for x := range side {
			grey := uint8(255)
			if (x/square+y/square)%2 == 1 {
				grey = 64
			}
			picture.Pixels.SetNRGBA(x, y, color.NRGBA{grey, grey, grey, 255})
		}
	}
	return picture
}

// texturedQuad is a square two units a side facing the camera, at x, with UVs from 0 to 1.
func texturedQuad(x float32, material *scene.Material) *scene.Node {
	mesh := &scene.Mesh{Positions: []float32{-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0},
		Normals: []float32{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1}, UVs: []float32{0, 0, 1, 0, 1, 1, 0, 1},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Material: material}
	return &scene.Node{Mesh: mesh, Transform: graphics.Translate(graphics.Vector{x, 0, 0, 0})}
}

// twoTintedQuads shows one checker texture, repeated eight times a side, on two quads: red and
// smooth on the left, blue and sharp on the right.
func twoTintedQuads() (*scene.Scene, viewpoint.Lens) {
	smooth := &scene.Texture{Picture: checkerPicture()}
	sharp := &scene.Texture{Picture: smooth.Picture, Sharp: true}
	repeats := [2]float32{8, 8}
	world := scene.New()
	world.Environment.SunDirection = graphics.Vector{0, 0, 1, 0}
	world.Nodes = []*scene.Node{
		texturedQuad(-1.1, &scene.Material{BaseColor: graphics.Vector{1, 0.2, 0.2, 1}, Texture: smooth, TextureScale: repeats}),
		texturedQuad(1.1, &scene.Material{BaseColor: graphics.Vector{0.2, 0.3, 1, 1}, Texture: sharp, TextureScale: repeats}),
	}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 0, 4.2, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 0.6, Near: 0.1, Far: 100}
	return world, lens
}

// newTextureTestRenderer opens a context of the textured frame's size and makes a scene renderer
// in it, without shadows.
func newTextureTestRenderer(test testing.TB) *SceneRenderer {
	test.Helper()
	openTestContext(test, texturedWidth, texturedHeight)
	return newTestSceneRenderer(test)
}

// TestATintedTextureRepeatsAcrossItsSurface draws one picture eight times across each of two quads,
// tinted red and smooth, blue and sharp, and compares the frame with its reference picture.
func TestATintedTextureRepeatsAcrossItsSurface(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	checkReferencePicture(test, "two-tinted-textures", texturedWidth, texturedHeight)
}

// TestATextureOnAHundredMeshesIsUploadedOnce draws a hundred meshes that share a texture: it is
// uploaded once, and once more after it changes, however many frames are drawn.
func TestATextureOnAHundredMeshesIsUploadedOnce(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	renderer.textures.shrunk = fitting.NewPictures(8) // each picture is shrunk too, and its copy goes with it
	renderer.textures.warn = func(error) {}
	world, lens := twoTintedQuads()
	material := world.Nodes[0].Mesh.Material
	world.Nodes = nil
	for index := range 100 {
		world.Nodes = append(world.Nodes, texturedQuad(float32(index%10)*0.2-1, material))
	}
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if renderer.textures.uploads != 1 {
		test.Errorf("the texture was uploaded %d times, wanted once", renderer.textures.uploads)
	}
	material.Texture.Picture.Changed()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if renderer.textures.uploads != 2 {
		test.Errorf("after a change the texture was uploaded %d times in all, wanted twice", renderer.textures.uploads)
	}
}

// TestAFrameWithTexturesAllocatesNothing draws textured meshes, smooth and sharp, frame after
// frame: once the first frame has uploaded them, no frame makes garbage.
func TestAFrameWithTexturesAllocatesNothing(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.DrawIn(world, lens, Area{Width: texturedWidth, Height: texturedHeight}, 0)
	allocations := testing.AllocsPerRun(10, func() {
		renderer.DrawIn(world, lens, Area{Width: texturedWidth, Height: texturedHeight}, 0)
		gl.Finish()
	})
	if allocations != 0 {
		test.Fatalf("a frame allocates %v times", allocations)
	}
}

// A picture drawn smooth on one mesh and sharp on another is two textures, as in gles, each
// uploaded and sampled once on the first frame: not one texture whose sampling is reset at every
// switch, and the frames after the first upload and set nothing again.
func TestAPictureDrawnTwoWaysIsTwoTexturesEachSampledOnce(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads() // one picture, smooth on the left quad and sharp on the right
	for frame := range 3 {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		store := renderer.textures
		if store.textures.Len() != 2 || store.uploads != 2 || store.samplings != 2 {
			test.Errorf("after frame %d of one picture drawn two ways: %d textures, %d uploads, %d samplings; want 2 of each",
				frame+1, store.textures.Len(), store.uploads, store.samplings)
		}
	}
}

// plainPicture is a small picture of one grey.
func plainPicture(grey uint8) *draw2d.Image {
	picture := draw2d.NewBlankImage(4, 4)
	for y := range 4 {
		for x := range 4 {
			picture.Pixels.SetNRGBA(x, y, color.NRGBA{grey, grey, grey, 255})
		}
	}
	return picture
}

// A picture's grey shows as a material of that grey turned linear does, as gles shows it: both
// turn the screen's colours linear by the power 2.2 that the frame's end undoes (gles's
// textureColor). Pictures are not uploaded as sRGB, whose curve is not the power 2.2 the shader
// writes back with: a dark picture would come out about twice as light as the same colour given
// as a material, grey 10 as 16, beside 8.
func TestAPicturesGreyShowsAsTheSameGreyGivenAsAColour(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	pictured, plain := world.Nodes[0].Mesh.Material, world.Nodes[1].Mesh.Material
	pictured.Kind, plain.Kind = scene.UnlitKind, scene.UnlitKind
	pictured.BaseColor, plain.Texture = graphics.Vector{1, 1, 1, 1}, nil
	for _, grey := range []uint8{10, 64} {
		pictured.Texture = &scene.Texture{Picture: plainPicture(grey)}
		linear := float32(math.Pow(float64(grey)/255, 2.2))
		plain.BaseColor = graphics.Vector{linear, linear, linear, 1}
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		var left, right [4]byte
		gl.ReadPixels(texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&left[0]))
		gl.ReadPixels(3*texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&right[0]))
		if difference := int(left[0]) - int(right[0]); difference > 1 || difference < -1 {
			test.Errorf("grey %d shows as %d in a picture and %d as a colour", grey, left[0], right[0])
		}
	}
}

// A program that gives a material a new picture again and again keeps one texture on the GPU:
// the texture of each picture it let go of, and its shrunk copy, are deleted once the picture is
// collected, rather than kept by its picture's ID for as long as the renderer lives.
func TestAMaterialGivenNewPicturesDeletesTheTexturesAndCopiesItLetGoOf(test *testing.T) {
	const pictures, spare = 50, 2
	collectortest.Settle(test)
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	material := world.Nodes[0].Mesh.Material
	var textureHandles []uint32
	for range pictures {
		material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
		textureHandles = append(textureHandles, findTexture(renderer, material.Texture).Handle)
	}
	// a picture's texture goes once the collector frees the picture
	collectortest.WaitFor(func() bool { return liveTextures(textureHandles) <= spare },
		func() { renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) })
	if live := liveTextures(textureHandles); live > spare {
		test.Errorf("%d of the %d pictures' textures are still on the GPU", live, pictures)
	}
	if kept := renderer.textures.shrunk.Kept(); kept > spare+1 { // and the checker picture's
		test.Errorf("%d of the %d pictures' shrunk copies are still kept", kept, pictures)
	}
}

// liveTextures counts the textures among handles the driver still holds.
func liveTextures(handles []uint32) int {
	live := 0
	for _, handle := range handles {
		if gl.IsTexture(handle) {
			live++
		}
	}
	return live
}

// findTexture is the texture a renderer drew a scene texture with.
func findTexture(renderer *SceneRenderer, texture *scene.Texture) *handles.Uploaded[uint32] {
	uploaded, _, _ := renderer.textures.textures.Find(texture)
	return uploaded
}

// A picture of no pixels (draw2d.NewBlankImage(0, 0), a picture still to be filled) laid over a
// material is uploaded as an empty texture, as GLES does, and the frame draws on: gl.Ptr would
// index its empty slice and panic.
func TestAMaterialWithAPictureOfNoPixelsDoesNotStopTheFrame(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Nodes[0].Mesh.Material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(0, 0)}
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
}

// A picture longer than the device's largest texture is uploaded shrunk to fit, as gles does,
// instead of being refused and drawn white. The device's limit is read once, at start; here it
// is set small, so a 64-pixel picture stands for a 16k one. One picture drawn two ways is shrunk
// once, however many frames draw it; a picture only too wide is shrunk too, keeping its shape;
// and the program is told once, with a code.
func TestAPictureLargerThanTheDeviceAllowsIsShrunkOnceAndToldOnce(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	store := renderer.textures
	if store.shrunk.LargestSide() != largestTextureSide() {
		test.Fatalf("the store's largest side is %d, the driver's %d", store.shrunk.LargestSide(), largestTextureSide())
	}
	const smallLargestSide = 16
	store.shrunk = fitting.NewPictures(smallLargestSide)
	var warnings []error
	store.warn = func(problem error) { warnings = append(warnings, problem) }
	world, lens := twoTintedQuads() // one 64-pixel picture, smooth and sharp
	for range 3 {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	if store.shrunk.Shrinks() != 1 {
		test.Errorf("after three frames of one picture drawn two ways: %d shrinks; want 1", store.shrunk.Shrinks())
	}
	checkTextureSize(test, findTexture(renderer, world.Nodes[0].Mesh.Material.Texture), smallLargestSide, smallLargestSide)
	wide := &scene.Texture{Picture: draw2d.NewBlankImage(64, 8)}
	world.Nodes[1].Mesh.Material.Texture = wide
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	checkTextureSize(test, findTexture(renderer, wide), smallLargestSide, 2)
	if len(warnings) != 1 || !errors.Is(warnings[0], PictureShrunk) {
		test.Errorf("after two pictures shrunk the program was told %v; want one PictureShrunk", warnings)
	}
}

// checkTextureSize checks the size of an uploaded texture's picture, as the driver keeps it.
func checkTextureSize(test *testing.T, uploaded *handles.Uploaded[uint32], wantWidth, wantHeight int32) {
	test.Helper()
	var width, height int32
	gl.BindTexture(gl.TEXTURE_2D, uploaded.Handle)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_WIDTH, &width)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_HEIGHT, &height)
	if width != wantWidth || height != wantHeight {
		test.Errorf("the texture is %d × %d; want %d × %d", width, height, wantWidth, wantHeight)
	}
}

// A picture that changes is shrunk again, its new copy kept in place of the old.
func TestAChangedPictureIsShrunkAgainInPlaceOfItsOldCopy(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	store := renderer.textures
	store.shrunk = fitting.NewPictures(16)
	store.warn = func(error) {} // told once, which the test above checks
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	picture := world.Nodes[0].Mesh.Material.Texture.Picture
	picture.Pixels.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	picture.Changed()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if store.shrunk.Shrinks() != 2 || store.shrunk.Kept() != 1 {
		test.Errorf("after the picture changed: %d shrinks, %d copies kept; want 2 and 1", store.shrunk.Shrinks(), store.shrunk.Kept())
	}
}
