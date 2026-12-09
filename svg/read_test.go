package svg

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// document wraps shapes in an SVG of 24 units a side, as icon sets draw them.
func document(inside string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24">` + inside + `</svg>`
}

func mustRead(test *testing.T, source string) *Drawing {
	test.Helper()
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	return drawing
}

func TestADocumentThatIsNotSVGHasItsCode(test *testing.T) {
	for _, source := range []string{"not xml at all <", `<html><body/></html>`, "",
		`<svg><g></svg>`, `<svg><g/>`, `<svg></g></svg>`} {
		if _, err := Read([]byte(source)); !errors.Is(err, NotAnSVG) {
			test.Errorf("%q: %v, not %s", source, err, NotAnSVG.Name())
		}
	}
}

// A path that cannot be read is told by its code, and the rest of the drawing is kept, as a
// browser draws what it could read.
func TestABadPathIsToldAndTheRestIsKept(test *testing.T) {
	drawing, err := Read([]byte(document(`<path d="M0 0 L1 1 X"/><path d="M0 0 L2 2"/>`)))
	if !errors.Is(err, BadPath) {
		test.Errorf("the bad path gives %v, not %s", err, BadPath.Name())
	}
	if drawing == nil || len(drawing.shapes) != 2 {
		test.Errorf("the drawing keeps %v, want both paths, the first up to its error", drawing)
	}
}

func TestADocumentWithWhatIsNotDrawnStillGivesItsShapes(test *testing.T) {
	drawing := mustRead(test, document(
		`<defs><clipPath id="clip"><rect width="1" height="1"/></clipPath></defs>`+
			`<mask id="hole"><rect width="24" height="24" fill="#fff"/></mask>`+
			`<text x="1" y="1">words</text>`+
			`<g clip-path="url(#clip)" mask="url(#hole)"><path d="M0 0 L1 1"/></g>`))
	if len(drawing.shapes) != 1 {
		test.Errorf("the document gives %d shapes, want only its one path", len(drawing.shapes))
	}
}

// Every use of one shape shares the steps read for it: read again and kept for each use, a long
// path used many times takes memory in proportion to both.
func TestTheUsesOfAShapeShareItsSteps(test *testing.T) {
	drawing, err := Read([]byte(usedPath(100, 3)))
	if err != nil {
		test.Fatal(err)
	}
	if len(drawing.shapes) != 3 {
		test.Fatalf("%d shapes, want 3", len(drawing.shapes))
	}
	for _, used := range drawing.shapes[1:] {
		if &used.steps[0] != &drawing.shapes[0].steps[0] {
			test.Errorf("a use holds its own copy of the shape's steps")
		}
	}
}

// A document whose shapes hold more steps together than are read is refused with its code, even
// when each shape is small: 1,025 uses of a path of 1,024 lines are over a million steps.
func TestShapesHoldingTooManyStepsAreRefused(test *testing.T) {
	if _, err := Read([]byte(usedPath(1024, 1025))); !errors.Is(err, TooManySteps) {
		test.Errorf("%v, not %s", err, TooManySteps.Name())
	}
	if _, err := Read([]byte(usedPath(1024, 1000))); err != nil {
		test.Errorf("1,000 uses of a path of 1,024 lines were refused: %v", err)
	}
}

// A document nested deeper than is read is refused with its code; one as deep as is read is drawn.
func TestElementsNestedTooDeepAreRefused(test *testing.T) {
	nested := func(depth int) []byte {
		return []byte(`<svg viewBox="0 0 10 10">` + strings.Repeat("<g>", depth) + `<rect width="5" height="5"/>` + strings.Repeat("</g>", depth) + `</svg>`)
	}
	if _, err := Read(nested(largestNesting)); !errors.Is(err, TooDeep) {
		test.Errorf("%d groups in the root: %v, not %s", largestNesting, err, TooDeep.Name())
	}
	if _, err := Read(nested(largestNesting - 2)); err != nil {
		test.Errorf("%d groups in the root were refused: %v", largestNesting-2, err)
	}
}

// usedPath is an SVG whose one path of points lines is used uses times.
func usedPath(points, uses int) string {
	var text strings.Builder
	text.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><defs><path id="long" d="M0 0`)
	for index := range points {
		fmt.Fprintf(&text, " L%d %d", index%10, index%7)
	}
	text.WriteString(`"/></defs>`)
	for range uses {
		text.WriteString(`<use href="#long"/>`)
	}
	text.WriteString(`</svg>`)
	return text.String()
}

// patience is how long a picture of a few pixels may take before a test calls it stuck
const patience = 5 * time.Second

// Icon themes come from anyone, so a file with numbers no icon needs must still give a picture,
// quickly, and never stop the program that draws it.
func TestNumbersOutOfRangeNeitherStopNorHangTheDrawing(test *testing.T) {
	sources := map[string]string{
		"an arc of a huge radius":                  document(`<path d="M0 0 A1e200 1e200 0 0 1 10 0"/>`),
		"an arc of a tiny radius":                  document(`<path d="M0 0 A1e-200 1e-200 0 0 1 10 0"/>`),
		"a stroke of infinite width":               stroked("M2 2 L8 8", `stroke-width="Inf"`),
		"a view box that is no number":             `<svg viewBox="NaN 0 24 24"><rect width="4" height="4"/></svg>`,
		"dashes too small to see":                  stroked("M0 0 L10 10", `stroke-dasharray="1e-300"`),
		"dashes along a line far past the picture": stroked("M0 0 L1e12 0", `stroke-dasharray="1"`),
	}
	for name, source := range sources {
		drawn := make(chan error, 1)
		go func() {
			defer func() {
				if stop := recover(); stop != nil {
					drawn <- nil
					test.Errorf("%s stops the drawing: %v", name, stop)
				}
			}()
			drawing, err := Read([]byte(source))
			if err == nil {
				drawing.Picture(16, 16)
			}
			drawn <- err
		}()
		select {
		case <-drawn:
		case <-time.After(patience):
			test.Fatalf("%s is still drawing after %v", name, patience)
		}
	}
}

// fuzzPictureSide is the side of the picture a fuzzed drawing is drawn at: an icon's.
const fuzzPictureSide = 24

// mostBytesPerFuzzedDrawing is how much reading and drawing a fuzzed document may allocate. A
// 24-pixel picture needs a few kilobytes; an outline cut into its largest pieces, a few
// megabytes. More is a document that grows its outline without bound.
const mostBytesPerFuzzedDrawing = 64 << 20

// fuzzedBytesPerSourceByte is how much more reading and drawing a fuzzed document may allocate
// for each byte of it: a document of megabytes may hold a million steps, which its shapes keep.
const fuzzedBytesPerSourceByte = 64

// fuzzersShare is the memory FuzzReadingAndDrawingAnSVG allows a document to read and draw.
func fuzzersShare(sourceBytes int) uint64 {
	return mostBytesPerFuzzedDrawing + fuzzedBytesPerSourceByte*uint64(sourceBytes)
}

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
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > fuzzersShare(len(source)) {
			test.Errorf("a document of %d bytes made %d MiB", len(source), allocated>>20)
		}
	})
}

// readersShare is the most reading a document may allocate, and the most its drawing may keep:
// half the fuzzer's share, which pays for reading and drawing together, so the drawing has the
// other half.
func readersShare(sourceBytes int) uint64 { return fuzzersShare(sourceBytes) / 2 }

// readingLimitBytes is the size of the documents of many elements: that of a million paths of
// one move, the most a document may draw.
const readingLimitBytes = 16 << 20

// repeatedTo is element repeated until it fills about size bytes.
func repeatedTo(element string, size int) string {
	return strings.Repeat(element, size/len(element))
}

// mostCompactDocuments are the documents of the reading limit that hold the most elements, steps
// or attributes for their size: the costliest to read per byte.
func mostCompactDocuments() map[string]string {
	nested := strings.Repeat("<g>", largestNesting-1) + strings.Repeat("</g>", largestNesting-1)
	return map[string]string{
		"one path of closes":       `<path d="M0 0` + strings.Repeat("z", largestStepCount-1) + `"/>`,
		"one path of lines":        `<path d="M0 0` + strings.Repeat("h1v1", largestStepCount/2-1) + `"/>`,
		"paths of one move":        strings.Repeat(`<path d="M0 0"/>`, largestStepCount),
		"rectangles of five steps": strings.Repeat(`<rect width="1" height="1"/>`, largestStepCount/5),
		"groups nested deep":       repeatedTo(nested, readingLimitBytes),
		"empty groups":             repeatedTo(`<g/>`, readingLimitBytes),
		"rectangles of many attributes": strings.Repeat(`<rect x="1" y="1" width="1" height="1" fill="#000" stroke="#fff" `+
			`stroke-width="1" opacity="1" transform="scale(1)" class="a" data-a="1" data-b="2"/>`, largestStepCount/5),
		"paths with a style": strings.Repeat(`<path d="M0 0" style="fill:#000;stroke:#fff;opacity:1"/>`, largestStepCount),
	}
}

// Hunter b, round 153, and producer c, round 135: reading alone, with no drawing, of the most
// compact documents at the reading limit stays within half the fuzzer's share, and so does what
// the drawing keeps. A million paths of one move took 2.2 GiB of a share of 1.1, and then 978 MiB
// as each element's attributes were kept in a map of their own.
func TestReadingTheMostCompactDocumentsTakesAtMostHalfTheFuzzersShare(test *testing.T) {
	for name, inside := range mostCompactDocuments() {
		source := []byte(`<svg viewBox="0 0 9 9">` + inside + `</svg>`)
		runtime.GC()
		var before, after, kept runtime.MemStats
		runtime.ReadMemStats(&before)
		drawing, err := Read(source)
		runtime.ReadMemStats(&after)
		runtime.GC()
		runtime.ReadMemStats(&kept)
		if err != nil {
			test.Fatalf("%s: %v", name, err)
		}
		share := readersShare(len(source))
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > share {
			test.Errorf("%s: reading %d KB made %d MiB, past the share of %d", name, len(source)>>10, allocated>>20, share>>20)
		}
		if held := kept.HeapAlloc - min(kept.HeapAlloc, before.HeapAlloc); held > share {
			test.Errorf("%s: the drawing of %d KB keeps %d MiB, past the share of %d", name, len(source)>>10, held>>20, share>>20)
		}
		runtime.KeepAlive(drawing)
	}
}

// useBombChild names, in the environment of this test binary run again, the SVG file a child
// process reads and draws; its answer goes to its standard output.
const useBombChild = "GO_RENDERER_SVG_CHILD"

// childSideVariable names, in the child's environment, the side in pixels it draws the file at;
// without it the child draws it as an icon, childIconSide pixels a side.
const (
	childSideVariable = "GO_RENDERER_SVG_CHILD_SIDE"
	childIconSide     = 32
)

// svgChildMemoryKilobytes is the address space the child may use, so a reader that allocates
// without bound fails in the child, not on the machine; svgChildLongest is how long it may take.
const (
	svgChildMemoryKilobytes = 2_000_000
	svgChildLongest         = 20 * time.Second
)

// TestSVGChild is the child's side: it reads the file and draws it, small unless told a side.
func TestSVGChild(test *testing.T) {
	path := os.Getenv(useBombChild)
	if path == "" {
		test.Skip("run only as the child of readsAndDrawsInAChild")
	}
	source, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	side, sideErr := strconv.Atoi(os.Getenv(childSideVariable))
	if sideErr != nil {
		side = childIconSide // no side given: the child draws an icon
	}
	drawing, err := Read(source)
	if err == nil {
		drawing.Picture(side, side)
	}
	fmt.Printf("read: %v\n", err)
}

// A file of 420 KB, one path of 20,000 lines used 20,000 times, is refused or drawn within a
// bounded share of memory: each use reads the path's data again and keeps its own copy of its
// 20,000 steps, 400 million in all, so the reader asks for gigabytes.
func TestAPathUsedManyTimesIsReadWithinBoundedMemory(test *testing.T) {
	readsAndDrawsInAChild(test, usedPath(20000, 20000))
}

// readsAndDrawsInAChild reads and draws a document in a child process, and fails the test unless
// the child ends within svgChildLongest and svgChildMemoryKilobytes, so a document that takes
// without bound cannot take the machine's memory or time.
func readsAndDrawsInAChild(test *testing.T, document string) {
	test.Helper()
	readsAndDrawsInAChildAtSide(test, document, childIconSide)
}

// readsAndDrawsInAChildAtSide is readsAndDrawsInAChild drawing the document side pixels a side.
func readsAndDrawsInAChildAtSide(test *testing.T, document string, side int) {
	test.Helper()
	if runtime.GOOS == "js" {
		test.Skip("a web page cannot start the child process that draws the file within bounded memory")
	}
	path := test.TempDir() + "/document.svg"
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		test.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), svgChildLongest)
	defer cancel()
	command := exec.CommandContext(deadline, "sh", "-c", fmt.Sprintf("ulimit -v %d; exec \"$0\" -test.run '^TestSVGChild$'", svgChildMemoryKilobytes), os.Args[0])
	command.Env = append(os.Environ(), useBombChild+"="+path, childSideVariable+"="+strconv.Itoa(side))
	printed, err := command.CombinedOutput()
	if deadline.Err() != nil || err != nil || !strings.Contains(string(printed), "read: ") {
		test.Errorf("the child ended with %v (deadline: %v) and printed:\n%.300s", err, deadline.Err(), printed)
	}
}

// The probe reads real icon sets, which CI does not have, so its tests skip without them: run it with
//
//	SVG_SETS=/folder/with/sets SVG_PROBE_OUT=/folder/for/pictures go test -run Probe -v ./svg
//
// Its comparison with librsvg is in picture_test.go.

// setFiles are the SVG files under the folder SVG_SETS names; the test is skipped without it.
func setFiles(test *testing.T) []string {
	folder := os.Getenv("SVG_SETS")
	if folder == "" {
		test.Skip("SVG_SETS names no folder of icon sets")
	}
	var files []string
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".svg" {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	return files
}

func TestProbeEveryIconOfTheSetsReads(test *testing.T) {
	files, failed := setFiles(test), 0
	for _, path := range files {
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		if _, err := Read(source); err != nil {
			failed++
			if failed <= 20 {
				test.Errorf("%s: %v", path, err)
			}
		}
	}
	test.Logf("%d icons read, %d failed", len(files), failed)
}
