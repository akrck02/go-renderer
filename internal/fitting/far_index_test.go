package fitting

import (
	"strconv"
	"testing"
)

// Hunter q, round 128: Split's lookup, one entry per vertex up to the largest index.

// farIndex is an index past what a 32-bit int holds: int(farIndex) is negative there.
const farIndex = 1 << 31

// Split numbers vertices by the largest index plus one. On 32 bits an index of 2^31 or more is a
// negative int, the lookup cannot be made, and Split panics: a backend that splits meshes on such
// a device (gles without 32-bit indices, the 3DS) stops the program on one stray index.
func TestAStrayIndexPast32BitsDoesNotStopSplit(test *testing.T) {
	test.Skip("hunter: Split sizes its lookup as int(largest index)+1, which is negative on 32 bits for an index of 2^31, and slices.Repeat panics (severity 1, pre-existing)")
	if strconv.IntSize != 32 {
		test.Skip("int(2^31) is negative only where int has 32 bits (GOARCH=386); on 64 bits the lookup is 8 GiB")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Split panicked: %v", recovered)
		}
	}()
	Split([]uint32{0, 1, 2, 2, 1, farIndex}, 4, true)
}
