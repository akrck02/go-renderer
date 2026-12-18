package overlay

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/scene"
)

// corner is the floats of one corner of the vertices, numbered from 0.
func corner(vertices []float32, number int) []float32 {
	return vertices[number*FloatsPerVertex : (number+1)*FloatsPerVertex]
}

func TestQuadVerticesKeepTheirCornersColourAndPicture(test *testing.T) {
	quad := Quad{Screen: [4]float32{10, 20, 30, 40}, Atlas: [4]float32{1, 2, 3, 4}, Color: [4]float32{0.5, 0.25, 1, 1},
		Pictured: true, Picture: [4]float32{5, 6, 7, 8}, Backdrop: true}
	vertices := AppendQuadVertices(nil, []Quad{quad})
	if len(vertices) != CornersPerQuad*FloatsPerVertex {
		test.Fatalf("floats = %d, want %d", len(vertices), CornersPerQuad*FloatsPerVertex)
	}
	topLeft := []float32{10, 20, 1, 2, 0.5, 0.25, 1, 1, 5, 6, 1}
	if got := corner(vertices, 0); !slices.Equal(got, topLeft) {
		test.Errorf("first corner = %v, want the top-left one %v", got, topLeft)
	}
	bottomRight := []float32{30, 40, 3, 4, 0.5, 0.25, 1, 1, 7, 8, 1}
	if got := corner(vertices, 2); !slices.Equal(got, bottomRight) {
		test.Errorf("third corner = %v, want the bottom-right one %v", got, bottomRight)
	}
	if got := corner(vertices, 5)[:4]; !slices.Equal(got, []float32{30, 20, 3, 2}) {
		test.Errorf("last corner = %v, want the top-right one", got)
	}
}

func TestAQuadWithoutAPictureReadsNone(test *testing.T) {
	quad := Quad{Picture: [4]float32{5, 6, 7, 8}} // not Pictured: the position must not reach the shader
	for number := range CornersPerQuad {
		picture := corner(AppendQuadVertices(nil, []Quad{quad}), number)[8:11]
		if !slices.Equal(picture, []float32{-1, -1, 0}) {
			test.Fatalf("corner %d reads picture and backdrop %v, want -1, -1 and no backdrop", number, picture)
		}
	}
}

func TestASharpPictureIsMarkedOnItsHorizontalEdges(test *testing.T) {
	quad := Quad{Pictured: true, Sharp: true, Picture: [4]float32{5, 6, 7, 8}}
	vertices := AppendQuadVertices(nil, []Quad{quad})
	if left := corner(vertices, 0)[8]; left != 5+shading.SharpPictureOffset {
		test.Errorf("left picture edge = %v, want 5 marked sharp", left)
	}
	if right := corner(vertices, 2)[8]; right != 7+shading.SharpPictureOffset {
		test.Errorf("right picture edge = %v, want 7 marked sharp", right)
	}
	if top := corner(vertices, 0)[9]; top != 6 {
		test.Errorf("top picture edge = %v, want 6 unmarked", top)
	}
}

func TestLightVerticesCarryTheirCornerAndInnerRadius(test *testing.T) {
	light := LightQuad{Screen: [4]float32{10, 20, 30, 40}, Color: [4]float32{1, 0.5, 0.25, 1}, Inner: 0.5}
	vertices := AppendLightVertices(nil, []LightQuad{light})
	if len(vertices) != CornersPerQuad*FloatsPerVertex {
		test.Fatalf("floats = %d, want %d", len(vertices), CornersPerQuad*FloatsPerVertex)
	}
	topLeft := []float32{10, 20, -1, -1, 1, 0.5, 0.25, 1, -1, -1, 0.5}
	if got := corner(vertices, 0); !slices.Equal(got, topLeft) {
		test.Errorf("first corner = %v, want the top-left one %v", got, topLeft)
	}
	if got := corner(vertices, 5)[:4]; !slices.Equal(got, []float32{30, 20, 1, -1}) {
		test.Errorf("last corner = %v, want the top-right one", got)
	}
	light.Pictured, light.Picture = true, [4]float32{5, 6, 7, 8}
	if got := corner(AppendLightVertices(nil, []LightQuad{light}), 2)[LightCornerPicture : LightCornerPicture+2]; !slices.Equal(got, []float32{7, 8}) {
		test.Errorf("bottom-right picture = %v, want 7, 8", got)
	}
}

// The Nintendo 3DS and gles read a light's corner by the LightCorner names, not by numbers of
// their own, so each name must lead to its value.
func TestEachLightCornerNameLeadsToItsValue(test *testing.T) {
	light := LightQuad{Screen: [4]float32{10, 20, 30, 40}, Color: [4]float32{1, 0.5, 0.25, 1}, Inner: 0.5,
		Pictured: true, Picture: [4]float32{5, 6, 7, 8}}
	topLeft := corner(AppendLightVertices(nil, []LightQuad{light}), 0)
	values := map[string][]float32{
		"screen":  topLeft[LightCornerScreen : LightCornerScreen+2],
		"disc":    topLeft[LightCornerDisc : LightCornerDisc+2],
		"colour":  topLeft[LightCornerColor : LightCornerColor+4],
		"picture": topLeft[LightCornerPicture : LightCornerPicture+2],
		"inner":   topLeft[LightCornerInner : LightCornerInner+1],
	}
	want := map[string][]float32{"screen": {10, 20}, "disc": {-1, -1}, "colour": light.Color[:],
		"picture": {5, 6}, "inner": {0.5}}
	for name, value := range values {
		if !slices.Equal(value, want[name]) {
			test.Errorf("the corner's %s reads %v, want %v", name, value, want[name])
		}
	}
}

// A light that shines through a picture, cut by its clip, reads only the part of its picture that
// lies within the clip: the picture is cut with the square, not squeezed into what is left of it.
func TestAClippedPictureLightReadsTheMatchingPartOfItsPicture(test *testing.T) {
	light := LightQuad{Screen: [4]float32{0, 0, 100, 100}, Picture: [4]float32{200, 300, 240, 340}, Pictured: true,
		Clip: [4]float32{50, 0, 100, 25}, Clipped: true}
	vertices := AppendLightVertices(nil, []LightQuad{light})
	const picture = 8 // where a corner's picture position starts among its floats
	first, opposite := vertices[picture:picture+2], vertices[2*FloatsPerVertex+picture:2*FloatsPerVertex+picture+2]
	if first[0] != 220 || first[1] != 300 || opposite[0] != 240 || opposite[1] != 310 {
		test.Errorf("the clipped light reads its picture from %v to %v, want (220, 300) to (240, 310)", first, opposite)
	}
}

// packedInstance is a candidate compact format: one instance per quad (drawn with
// glDrawArraysInstanced, 4 vertices generated in the vertex shader), 24 bytes instead of 264.
type packedInstance struct {
	screen [4]int16  // pixels (fits 2560x1440 and up to 32767)
	atlas  [4]uint16 // atlas pixels (atlas <= 8192)
	colour [4]uint8  // RGBA8
	_      [4]byte   // pad to 24 for alignment
}

// fillPacked turns quads into packed instances, reusing the slice it is given.
func fillPacked(instances []packedInstance, quads []Quad) []packedInstance {
	instances = instances[:0]
	for _, quad := range quads {
		var instance packedInstance
		for index := range 4 {
			instance.screen[index] = int16(quad.Screen[index])
			instance.atlas[index] = uint16(quad.Atlas[index])
			instance.colour[index] = uint8(quad.Color[index]*255 + 0.5)
		}
		instances = append(instances, instance)
	}
	return instances
}

// BenchmarkFillingTheVerticesOfAFrame is the GL-side expansion of the quads into 6 vertices x 11 floats.
func BenchmarkFillingTheVerticesOfAFrame(benchmark *testing.B) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(benchmark)
	quads := painter.paint(&scene.Overlay{Drawing: &list}, nil, busyFrame())
	vertices := AppendQuadVertices(nil, quads)
	benchmark.SetBytes(int64(len(vertices) * 4))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		vertices = AppendQuadVertices(vertices[:0], quads)
	}
}

// BenchmarkFillingPackedInstances is the same quads as 24-byte instances.
func BenchmarkFillingPackedInstances(benchmark *testing.B) {
	var list draw2d.List
	busyEditorList(&list, 8, 100)
	painter := newTestPainter(benchmark)
	quads := painter.paint(&scene.Overlay{Drawing: &list}, nil, busyFrame())
	instances := fillPacked(nil, quads)
	benchmark.SetBytes(int64(len(instances)) * int64(unsafe.Sizeof(packedInstance{})))
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		instances = fillPacked(instances, quads)
	}
}

// A light whose clip misses it (a lamp scrolled out of its panel) draws nothing: its square is
// cut to an empty one, not turned inside out into a square outside the clip, which a backend
// that draws both sides of a triangle would light.
func TestALightWhoseClipMissesItDrawsNothing(test *testing.T) {
	light := LightQuad{Screen: [4]float32{0, 0, 10, 10}, Clip: [4]float32{20, 30, 40, 50}, Clipped: true}
	screen, _, _ := light.Shown()
	width, height := screen[2]-screen[0], screen[3]-screen[1]
	if width < 0 || height < 0 || width*height != 0 {
		test.Errorf("a light clipped away is drawn over %v, want an empty square", screen)
	}
}
