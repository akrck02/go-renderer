package overlay

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/internal/shading"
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
