package draw2d

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"runtime"
	"testing"
)

// Hunter q, round 51: pictures a stranger hands in (a glTF texture, a sky panorama).

// largestAllocationForATinyPicture is what reading a picture file of under a hundred bytes may
// allocate, in bytes, before it is refused.
const largestAllocationForATinyPicture = 64 << 20

// A PNG of 71 bytes whose header declares 50,000 × 50,000 pixels is refused before its pixels are
// allocated: image.Decode makes the whole picture first and only then finds the data short, 2.4
// GB for one grey channel, 32 GB for 65,535² pixels of 16-bit RGBA.
func TestAPictureDeclaringBillionsOfPixelsIsRefusedBeforeAllocating(test *testing.T) {
	test.Skip("hunter: a 71-byte PNG declaring 50000×50000 pixels allocates 2.4 GB before it is refused (severity 2, pre-existing)")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		test.Fatal(err)
	}
	content := encoded.Bytes()
	const side = 50000
	binary.BigEndian.PutUint32(content[16:], side) // the header's width, then its height
	binary.BigEndian.PutUint32(content[20:], side)
	binary.BigEndian.PutUint32(content[29:], crc32.ChecksumIEEE(content[12:29]))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := DecodeImage(bytes.NewReader(content))
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestAllocationForATinyPicture {
		test.Errorf("a %d-byte picture allocated %d MB before it was refused (%v)", len(content), allocated>>20, err)
	}
}
