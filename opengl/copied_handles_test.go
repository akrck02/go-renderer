package opengl

import (
	"image"
	"image/color"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// handlesTestOwner opens a context and gives a renderer to own what the tests upload.
func handlesTestOwner(test *testing.T) contextOwner {
	test.Helper()
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = renderer }) // kept alive while its weak pointer is asked
	return weak.Make(renderer)
}

// Mesh.ClearDirty drops the handles a mesh copied by value carries from the original (q200, b112),
// but LevelVariation.GPU is the same kind of exported field and its ClearDirty keeps them: a tide
// copied from one already drawn (variant := *variation, with grids of its own) is drawn with the
// original's texture, which holds the original's grids.
func TestAVariationCopiedFromADrawnOneGetsATextureOfItsOwn(test *testing.T) {
	test.Skip("hunter: LevelVariation.ClearDirty keeps a copy's handles, as Mesh's no longer does (round 206)")
	owner := handlesTestOwner(test)
	original := &scene.LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: 2, Rows: 2,
		InPhase: []float32{0, 0, 0, 0}, InQuadrature: []float32{0, 0, 0, 0}}
	drawn := uploadVariation(owner, original)
	variant := *original
	variant.InPhase = []float32{1, 1, 1, 1}
	if texture := uploadVariation(owner, &variant); texture == drawn {
		test.Errorf("the variant was given the original's texture %d, which holds the original's grids", texture)
	}
}

// A sky image is uploaded once and kept in SkyImage.GPU. A program that makes a night sky by copying
// a day sky already drawn (night := *day, with a picture of its own) carries the day's handles, so
// the night is drawn with the day's picture: nothing tells a copy from the image it came from.
func TestASkyImageCopiedFromADrawnOneGetsATextureOfItsOwn(test *testing.T) {
	test.Skip("hunter: a sky image copied by value draws with the original's texture (round 206)")
	owner := handlesTestOwner(test)
	day := &scene.SkyImage{Equirectangular: filled(color.RGBA{R: 200, G: 220, B: 255, A: 255})}
	drawn := uploadSkyImage(owner, day)
	night := *day
	night.Equirectangular = filled(color.RGBA{B: 20, A: 255})
	if texture := uploadSkyImage(owner, &night); texture == drawn {
		test.Errorf("the night was given the day's texture %d, which holds the day's picture", texture)
	}
}

// filled is a small panorama of one colour.
func filled(colour color.RGBA) image.Image {
	const width, height = 8, 4
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for index := 0; index < len(picture.Pix); index += 4 {
		picture.Pix[index], picture.Pix[index+1], picture.Pix[index+2], picture.Pix[index+3] = colour.R, colour.G, colour.B, colour.A
	}
	return picture
}

// A program that builds a mesh again writes the new value over the old one (*terrain =
// *rebuilt), keeping the pointer its nodes hold. The value written carries no handles, or another
// mesh's, so the next draw makes new buffers for it; the ones made before stay on the GPU, owed
// only to the collection of a mesh that is still in use, and every rebuild adds a set.
func TestAMeshWrittenOverInPlaceLetsGoOfItsOldBuffers(test *testing.T) {
	test.Skip("hunter: a mesh written over in place keeps its old buffers on the GPU until it is collected (round 206)")
	owner := handlesTestOwner(test)
	terrain := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}, Indices: []uint32{0, 1, 2}}
	before := uploadMesh(owner, terrain)
	*terrain = scene.Mesh{Positions: []float32{0, 0, 0, 2, 0, 0, 0, 0, 2}, Indices: []uint32{0, 1, 2}, Dirty: true}
	after := uploadMesh(owner, terrain)
	if after != before && gl.IsBuffer(before.vertexBuffer) {
		test.Errorf("the old vertex buffer %d is still on the GPU beside the new %d", before.vertexBuffer, after.vertexBuffer)
	}
}
