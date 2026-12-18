package metal

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/akrck02/go-renderer/overlay"
)

func TestLightsHaveTheSizesTheObjectiveCSideReads(test *testing.T) {
	if size := unsafe.Sizeof(light{}); size != 80 {
		test.Errorf("a light is %d bytes; flat_darwin.h reads 80", size)
	}
	if size := unsafe.Sizeof(lighting{}); size != 48 {
		test.Errorf("a lighting is %d bytes; flat_darwin.h reads 48", size)
	}
}

func TestAPointLightReadsNoPictureAndALightingItsAmbientAtHalf(test *testing.T) {
	lights := packLights([]overlay.LightQuad{
		{Screen: [4]float32{0, 0, 10, 10}, Color: [4]float32{1, 1, 1, 2}, Inner: 0.5},
		{Screen: [4]float32{0, 0, 10, 10}, Picture: [4]float32{4, 4, 8, 8}, Pictured: true},
	}, nil)
	if lights[0].picture != noPicture || lights[0].inner != 0.5 || lights[1].picture[2] != 8 {
		test.Fatalf("the lights are %+v", lights)
	}
	lightings := packLightings([]overlay.Lighting{{At: 3, First: 0, Last: 2, Ambient: [4]float32{1, 1, 1, 1}, Area: [4]float32{0, 0, 64, 32}}}, nil)
	if lighting := lightings[0]; lighting.ambient != [4]float32{0.5, 0.5, 0.5, 1} || lighting.at != 3 || lighting.area[2] != 64 {
		test.Fatalf("the lighting is %+v", lighting)
	}
}

// A lamp inside a clip (a scrolled panel) shines only within it, as on OpenGL: Metal draws the
// part of its square within the clip, with the part of the disc and of the picture that lies
// there, so what is left keeps its place instead of being squeezed.
func TestAClippedLightIsDrawnOnlyWithinItsClip(test *testing.T) {
	lights := packLights([]overlay.LightQuad{{Screen: [4]float32{0, 0, 100, 100}, Pictured: true,
		Picture: [4]float32{200, 300, 240, 340}, Clip: [4]float32{50, 0, 100, 25}, Clipped: true}}, nil)
	shown := lights[0]
	if shown.screen != [4]float32{50, 0, 100, 25} {
		test.Errorf("the light is drawn over %v, want only its part within the clip", shown.screen)
	}
	if shown.disc != [4]float32{0, -1, 1, -0.5} {
		test.Errorf("the part drawn lies on the disc at %v, want (0, -1) to (1, -0.5)", shown.disc)
	}
	if shown.picture != [4]float32{220, 300, 240, 310} {
		test.Errorf("the light reads its picture from %v, want (220, 300) to (240, 310)", shown.picture)
	}
}

// The shader places each corner on the disc from the light's disc, not from the whole square,
// or a clipped lamp would draw its whole disc squeezed into the part left.
func TestTheLightShaderPlacesItsDiscFromTheLightsDisc(test *testing.T) {
	source, err := os.ReadFile("flat_darwin.m")
	if err != nil {
		test.Fatal(err)
	}
	const placed = "out.offset = mix(float2(light.disc[0], light.disc[1]), float2(light.disc[2], light.disc[3]), along);"
	if !strings.Contains(string(source), placed) || !strings.Contains(string(source), "packed_float4 picture; packed_float4 disc; float inner;") {
		test.Error("flat_darwin.m's light shader does not read the disc lights.go writes")
	}
}

// flat_darwin.h and the shader's Light read screen, colour, picture and disc as four 16-byte
// vectors in that order, then inner: a field moved on the Go side would shift every one after it.
func TestALightsFieldsSitWhereTheShaderReadsThem(test *testing.T) {
	var each light
	offsets := map[string][2]uintptr{
		"screen":  {unsafe.Offsetof(each.screen), 0},
		"color":   {unsafe.Offsetof(each.color), 16},
		"picture": {unsafe.Offsetof(each.picture), 32},
		"disc":    {unsafe.Offsetof(each.disc), 48},
		"inner":   {unsafe.Offsetof(each.inner), 64},
	}
	for name, offset := range offsets {
		if offset[0] != offset[1] {
			test.Errorf("a light's %s is at byte %d; the shader reads it at %d", name, offset[0], offset[1])
		}
	}
}
