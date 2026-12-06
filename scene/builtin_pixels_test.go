// Only where Go never fuses a multiply and an add into one rounding: on arm64 and the others that
// do, the patterns' last bits may differ, and with them a few pixels' checksums.

//go:build amd64 || 386 || wasm

package scene

import (
	"hash/crc32"
	"testing"
)

// paintedChecksums are the checksums of the built-in textures' pixels, as math.Mod and
// math.Hypot painted them. Painting them faster must not change a pixel: materials, captures
// and the screen tests rely on them.
var paintedChecksums = map[string]uint32{
	"cobbles":    0x67ffae43,
	"masonry":    0xa2fef548,
	"plaster":    0x9b5bd612,
	"shingles":   0xac2972ff,
	"planks":     0x4f5165a0,
	"grass":      0xa271e149,
	"panels":     0xd4279d47,
	"grid":       0xab2d79be,
	"stripes":    0x3ba46430,
	"carbon":     0xe1906947,
	"hexagons":   0xf84fcea1,
	"worn":       0xa6b52bd0,
	"camouflage": 0x1db558e0,
	"windows":    0x906224aa,
}

// TestTheBuiltInTexturesPaintTheSamePixels checks every built-in texture against its checksum.
func TestTheBuiltInTexturesPaintTheSamePixels(test *testing.T) {
	for _, recipe := range builtInTextures {
		checksum := crc32.ChecksumIEEE(recipe.paint().Pix)
		if want, found := paintedChecksums[recipe.name]; !found || checksum != want {
			test.Errorf("%s paints %#08x, want %#08x", recipe.name, checksum, want)
		}
	}
}
