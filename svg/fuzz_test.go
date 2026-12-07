package svg

import (
	"runtime"
	"testing"
)

// fuzzPictureSide is the side of the picture a fuzzed drawing is drawn at: an icon's.
const fuzzPictureSide = 24

// mostBytesPerFuzzedDrawing is how much reading and drawing a fuzzed document may allocate. A
// 24-pixel picture needs a few kilobytes; an outline cut into its largest pieces, a few
// megabytes. More is a document that grows its outline without bound.
const mostBytesPerFuzzedDrawing = 64 << 20

// FuzzReadingAndDrawingAnSVG reads any document and draws it as an icon: neither may panic, hang,
// or allocate far past the document's size.
func FuzzReadingAndDrawingAnSVG(f *testing.F) {
	for _, seed := range []string{strokedIcon, filledIcon,
		sixteenUnits(`<path d="M8 1 L12 15 L1 6 H15 L4 15 Z" stroke="#f008" stroke-width="10%" stroke-dasharray="1 2"/>`),
		sixteenUnits(`<svg x="2" viewBox="0 0 160 160" width="8"><rect width="160" height="160" rx="5%"/></svg>`),
		sixteenUnits(`<defs><circle id="dot" r="10%"/></defs><use href="#dot" x="50%" y="50%" transform="skewX(30) rotate(45 8 8)"/>`),
		sixteenUnits(`<path d="M2 2 A6 3 30 1 0 14 14 Q2 14 8 8 T 1 1 z" stroke="#000" stroke-linejoin="miter" stroke-miterlimit="100"/>`),
		// a gradient taking its stops from another in a ring, and a shape of several attributes
		// used again and again inside nested pictures: the reader's chains and its uses' copies
		sixteenUnits(`<linearGradient id="a" href="#b"/><linearGradient id="b" href="#a"><stop stop-color="#0f0"/></linearGradient>` +
			`<defs><rect id="r" width="4" height="4" rx="1" fill="url(#a)" opacity="0.5"/></defs>` +
			`<svg viewBox="0 0 8 8" width="16"><g transform="scale(2)"><use href="#r"/><use href="#r" x="4"/><use href="#r" y="4"/></g></svg>`),
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(test *testing.T, source []byte) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		drawing, err := Read(source)
		if err == nil || drawing != nil {
			drawing.Picture(fuzzPictureSide, fuzzPictureSide)
		}
		runtime.ReadMemStats(&after)
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > mostBytesPerFuzzedDrawing+64*uint64(len(source)) {
			test.Errorf("a document of %d bytes made %d MiB", len(source), allocated>>20)
		}
	})
}
