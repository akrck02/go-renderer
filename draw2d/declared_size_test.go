package draw2d

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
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

// A picture declaring more pixels than DecodeImage reads is refused with its own code, which
// programs check. It is a GIF, whose screen of 20,000 × 20,000 image/gif tells as it is; on a
// 32-bit machine image/png refuses as many pixels itself, as not decoded.
func TestAPictureDeclaringTooManyPixelsIsPictureTooLarge(test *testing.T) {
	var encoded bytes.Buffer
	if err := gif.Encode(&encoded, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black}), nil); err != nil {
		test.Fatal(err)
	}
	content := encoded.Bytes()
	const side = 20000
	binary.LittleEndian.PutUint16(content[6:], side) // the logical screen's width, then its height
	binary.LittleEndian.PutUint16(content[8:], side)
	if _, err := DecodeImage(bytes.NewReader(content)); !errors.Is(err, PictureTooLarge) {
		test.Errorf("%v, not %s", err, PictureTooLarge.Name())
	}
}
