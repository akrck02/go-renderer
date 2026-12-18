package draw2d

import "encoding/binary"

// JPEG markers read to tell a progressive JPEG from a baseline one (ITU T.81, table B.1).
const (
	jpegMarkerPrefix     = 0xff
	jpegStartOfImage     = 0xd8
	jpegProgressiveFrame = 0xc2 // SOF2: Huffman-coded, progressive
	jpegFirstFrame       = 0xc0 // SOF0 to SOF15 are frames, but for these three:
	jpegHuffmanTables    = 0xc4
	jpegArithmeticTables = 0xcc
	jpegReservedFrame    = 0xc8 // JPG, kept for extensions
	jpegLastFrame        = 0xcf
	jpegStartOfScan      = 0xda
	jpegEndOfImage       = 0xd9
	jpegFirstRestart     = 0xd0 // RST0 to RST7 have no length
	jpegLastRestart      = 0xd7
	jpegEscapedPrefix    = 0x00 // "\xff\x00" is a 0xFF in data, not a marker
)

// coefficientBytesPerBlock is what image/jpeg keeps for one 8 × 8 block of a progressive JPEG
// until its last scan is read: 64 coefficients of 4 bytes, 4 bytes a pixel of the component.
const coefficientBytesPerBlock = 64 * 4

// blockSide is the side of a JPEG block, in samples.
const blockSide = 8

// progressiveCoefficientBytes is how many bytes image/jpeg keeps for a progressive JPEG's
// coefficients while it decodes it: one block of each component for every 8 × 8 samples of it,
// over whole units of the largest sampling, as the decoder lays them out. A baseline JPEG, which
// is drawn as it is read, or content that is not a JPEG, keeps none.
func progressiveCoefficientBytes(content []byte) int64 {
	frame, progressive := jpegFrame(content)
	if !progressive || len(frame) < 6 {
		return 0
	}
	height, width := int64(binary.BigEndian.Uint16(frame[1:3])), int64(binary.BigEndian.Uint16(frame[3:5]))
	components := frame[6:]
	if len(components) < 3*int(frame[5]) {
		return 0
	}
	components = components[:3*int(frame[5])]
	largestAcross, largestDown := int64(1), int64(1)
	for index := 0; index < len(components); index += 3 {
		across, down := sampling(components, index)
		largestAcross, largestDown = max(largestAcross, across), max(largestDown, down)
	}
	unitsAcross := (width + blockSide*largestAcross - 1) / (blockSide * largestAcross)
	unitsDown := (height + blockSide*largestDown - 1) / (blockSide * largestDown)
	total := int64(0)
	for index := 0; index < len(components); index += 3 {
		across, down := sampling(components, index)
		total += unitsAcross * across * unitsDown * down * coefficientBytesPerBlock
	}
	return total
}

// sampling is how many blocks across and down the component at index of a frame's list has in
// each unit; a picture of one component has one, whatever it says, as image/jpeg reads it.
func sampling(components []byte, index int) (across, down int64) {
	if len(components) == 3 {
		return 1, 1
	}
	return int64(components[index+1] >> 4), int64(components[index+1] & 0x0f)
}

// jpegFrame finds a JPEG's frame header (its SOF segment, after the length) by walking its
// segments from the start, as image/jpeg does, and tells whether it is a progressive one. It
// gives nothing for content that is not a JPEG, or whose frame comes after its first scan or
// past its end.
func jpegFrame(content []byte) (frame []byte, progressive bool) {
	if len(content) < 2 || content[0] != jpegMarkerPrefix || content[1] != jpegStartOfImage {
		return nil, false
	}
	at := 2
	for {
		marker, next, found := nextMarker(content, at)
		if !found || marker == jpegEndOfImage || marker == jpegStartOfScan || next+2 > len(content) {
			return nil, false
		}
		if marker >= jpegFirstRestart && marker <= jpegLastRestart {
			at = next // a restart marker out of place, which image/jpeg passes over
			continue
		}
		length := int(binary.BigEndian.Uint16(content[next : next+2]))
		if length < 2 || next+length > len(content) {
			return nil, false
		}
		if isFrameMarker(marker) {
			return content[next+2 : next+length], marker == jpegProgressiveFrame
		}
		at = next + length
	}
}

// nextMarker finds the first marker at or after at, passing over what image/jpeg passes over
// between segments: bytes that are not a marker, an escaped 0xFF, and the fill bytes (more 0xFF)
// a marker may start with. It gives the marker and where what follows it starts.
func nextMarker(content []byte, at int) (marker byte, next int, found bool) {
	for at+1 < len(content) {
		switch {
		case content[at] != jpegMarkerPrefix:
			at++
		case content[at+1] == jpegEscapedPrefix:
			at += 2
		case content[at+1] == jpegMarkerPrefix:
			at++ // a fill byte
		default:
			return content[at+1], at + 2, true
		}
	}
	return 0, 0, false
}

// isFrameMarker tells a start-of-frame marker from the Huffman and arithmetic table markers that
// share its range.
func isFrameMarker(marker byte) bool {
	return marker >= jpegFirstFrame && marker <= jpegLastFrame &&
		marker != jpegHuffmanTables && marker != jpegArithmeticTables && marker != jpegReservedFrame
}
