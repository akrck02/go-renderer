package etc1

import "testing"

// decodeBlock decodes a block's 64 bits as the specification says, pixel (x, y) at [y*4+x]: what
// a GPU shows for it, so the tests see what the encoder made.
func decodeBlock(block uint64) [16][3]int {
	bits := func(from, count uint) int { return int(block>>from) & (1<<count - 1) }
	var bases [2][3]int
	if bits(33, 1) == 1 {
		for channel := range 3 {
			first := bits(uint(59-8*channel), 5)
			delta := bits(uint(56-8*channel), 3)
			if delta >= 4 {
				delta -= 8
			}
			bases[0][channel], bases[1][channel] = first<<3|first>>2, (first+delta)<<3|(first+delta)>>2
		}
	} else {
		for channel := range 3 {
			bases[0][channel], bases[1][channel] = bits(uint(60-8*channel), 4)*17, bits(uint(56-8*channel), 4)*17
		}
	}
	tables := [2]int{bits(37, 3), bits(34, 3)}
	var pixels [16][3]int
	for y := range 4 {
		for x := range 4 {
			half := x / 2
			if bits(32, 1) == 1 {
				half = y / 2
			}
			position := uint(x*4 + y)
			index := bits(16+position, 1)<<1 | bits(position, 1)
			modifier := modifierTables[tables[half]][index%2]
			if index >= 2 {
				modifier = -modifier
			}
			for channel := range 3 {
				pixels[y*4+x][channel] = min(max(bases[half][channel]+modifier, 0), 255)
			}
		}
	}
	return pixels
}

// TestTheDecoderReadsTwoBlocksWorkedOutByHand checks the decoder on two blocks whose
// pixels were worked out by hand from the specification, so the encoder's tests, and the 3DS's, can trust it.
func TestTheDecoderReadsTwoBlocksWorkedOutByHand(test *testing.T) {
	// individual colours 8,8,8 (136) and 0,0,0; tables 0 (±2, ±8) and 7 (±47, ±183); left and
	// right halves; every pixel the small positive step
	individual := uint64(8)<<60 | uint64(8)<<52 | uint64(8)<<44 | uint64(7)<<34
	pixels := decodeBlock(individual)
	if pixels[0] != [3]int{138, 138, 138} || pixels[3] != [3]int{47, 47, 47} {
		test.Errorf("individual block: %v and %v, wanted 138 grey on the left, 47 on the right", pixels[0], pixels[3])
	}
	// differential 16,16,16 (132) and deltas +3, 0, -4 (156, 132, 99); tables 1 (±5) and 2 (±9,
	// ±29); top and bottom halves; the last pixel the large negative step
	differential := uint64(16)<<59 | uint64(3)<<56 | uint64(16)<<51 | uint64(16)<<43 | uint64(4)<<40 |
		uint64(1)<<37 | uint64(2)<<34 | 1<<33 | 1<<32 | 1<<31 | 1<<15
	pixels = decodeBlock(differential)
	if pixels[0] != [3]int{137, 137, 137} || pixels[8] != [3]int{165, 141, 108} || pixels[15] != [3]int{127, 103, 70} {
		test.Errorf("differential block: %v, %v, %v; wanted 137 grey, (165, 141, 108), (127, 103, 70)", pixels[0], pixels[8], pixels[15])
	}
}

// TestEncodedBlocksDecodeCloseToTheirPixels checks that what the GPU shows for an encoded block is
// close to the pixels it was made from, for flat colours and for two halves far apart.
func TestEncodedBlocksDecodeCloseToTheirPixels(test *testing.T) {
	cases := map[string]struct {
		left, right [3]uint8
		tolerance   int
	}{
		"mid grey":        {[3]uint8{128, 128, 128}, [3]uint8{128, 128, 128}, 4},
		"a dark green":    {[3]uint8{30, 90, 40}, [3]uint8{30, 90, 40}, 4},
		"white":           {[3]uint8{255, 255, 255}, [3]uint8{255, 255, 255}, 2},
		"red beside blue": {[3]uint8{220, 20, 20}, [3]uint8{20, 20, 220}, 12},
	}
	for name, sample := range cases {
		var block [16][3]uint8
		for index := range block {
			block[index] = sample.left
			if index%4 >= 2 {
				block[index] = sample.right
			}
		}
		decoded := decodeBlock(EncodeBlock(&block))
		for index := range block {
			for channel := range 3 {
				if difference := decoded[index][channel] - int(block[index][channel]); difference > sample.tolerance || difference < -sample.tolerance {
					test.Errorf("%s: pixel %d decodes as %v from %v", name, index, decoded[index], block[index])
					break
				}
			}
		}
	}
}

// The specification names a block's pixels a to p down each column (a is x 0, y 0; b is x 0, y 1;
// e is x 1, y 0), and pixel letter n keeps its step in bits n and n+16. Pixels in rows, b at bit 4,
// would pass a test of pixels on the diagonal, so this one reads the bits of b and e by the table
// of OES_compressed_ETC1_RGB8_texture, not by the encoder's code.
func TestEachPixelsStepIsStoredInTheBitsTheSpecificationGivesIt(test *testing.T) {
	const pixelB, pixelE = 1, 4 // bit positions of b (x 0, y 1) and e (x 1, y 0)
	var block [16][3]uint8
	for index := range block {
		block[index] = [3]uint8{128, 128, 128}
	}
	block[1*4+0] = [3]uint8{40, 40, 40} // x 0, y 1: pixel b, alone in the left half's darker shade
	word := EncodeBlock(&block)
	step := func(position uint) uint64 { return word>>(16+position)&1<<1 | word>>position&1 }
	common := step(0) // a, x 0, y 0, grey like every pixel but b
	if step(pixelB) == common {
		test.Errorf("pixel b's step %d is the grey pixels' %d: it is not stored at bit %d", step(pixelB), common, pixelB)
	}
	if step(pixelE) != common {
		test.Errorf("pixel e's step %d is not the grey pixels' %d: b's step went to bit %d", step(pixelE), common, pixelE)
	}
}
