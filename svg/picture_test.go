package svg

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// opacityAt is how covered a pixel of a drawing's picture is, from 0 to 1.
func opacityAt(test *testing.T, source string, width, height, x, y int) float64 {
	test.Helper()
	picture := mustRead(test, source).Picture(width, height)
	return float64(picture.Pixels.NRGBAAt(x, y).A) / 255
}

func pictureOf(test *testing.T, source string, side int) *draw2d.Image {
	test.Helper()
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	return drawing.Picture(side, side)
}

func alphaAt(picture *draw2d.Image, x, y int) uint8 { return picture.Pixels.NRGBAAt(x, y).A }

// coveredArea is how many pixels a document's picture of side × side covers, its opacities added
// up, and the colour at its middle.
func coveredArea(test *testing.T, source string, side int) (float64, [4]uint8) {
	test.Helper()
	picture := pictureOf(test, source, side).Pixels
	total := 0.0
	for index := 3; index < len(picture.Pix); index += 4 {
		total += float64(picture.Pix[index]) / 255
	}
	middle := picture.NRGBAAt(side/2, side/2)
	return total, [4]uint8{middle.R, middle.G, middle.B, middle.A}
}

// tenUnits is a document of 10 units a side, drawn at a pixel a unit in a picture of 10.
func tenUnits(inside string) string {
	return `<svg viewBox="0 0 10 10">` + inside + `</svg>`
}

// sixteenUnits is a document 16 units a side holding body.
func sixteenUnits(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">` + body + `</svg>`
}

func TestAPictureIsAsLargeAsAsked(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`, 48)
	if bounds := picture.Pixels.Bounds(); bounds.Dx() != 48 || bounds.Dy() != 48 {
		test.Fatalf("got %v", bounds)
	}
}

// A size worked out by a layout (an icon's box less its padding, in a window made very small) can
// come out negative. Picture then gives a picture, as draw2d.NewBlankImage takes the same size,
// instead of stopping the program.
func TestAPictureOfANegativeSideIsEmpty(test *testing.T) {
	drawing, err := Read([]byte(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="red"/></svg>`))
	if err != nil {
		test.Fatal(err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Picture(-1, 10) panicked: %v", recovered)
		}
	}()
	drawing.Picture(-1, 10)
}

// The view box fills the picture as SVG's default says: scaled to fit, its middle in the middle.
func TestTheViewBoxIsScaledToFitAndCentred(test *testing.T) {
	quarter := `<svg viewBox="0 0 24 24"><rect width="12" height="12"/></svg>`
	if opacityAt(test, quarter, 48, 48, 23, 23) < 0.99 || opacityAt(test, quarter, 48, 48, 24, 24) > 0.01 {
		test.Error("a quarter of the view box does not cover a quarter of a picture twice its size")
	}
	whole := `<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`
	if opacityAt(test, whole, 40, 20, 5, 10) > 0.01 || opacityAt(test, whole, 40, 20, 20, 10) < 0.99 {
		test.Error("a square drawing in a wide picture is not drawn in its middle")
	}
}

// A view box that starts away from the origin shows what lies there: its corner is the
// picture's corner, so a square at (10,20) in a view box "10 20 10 10" fills the top left.
func TestAViewBoxAwayFromTheOriginShowsWhatLiesThere(test *testing.T) {
	source := `<svg viewBox="10 20 10 10"><rect x="10" y="20" width="5" height="5"/></svg>`
	if opacityAt(test, source, 10, 10, 2, 2) < 0.99 || opacityAt(test, source, 10, 10, 7, 7) > 0.01 {
		test.Error("a square at the view box's corner is not drawn at the picture's corner")
	}
}

// Shapes are painted in order, each over the ones before, in their own colours.
func TestShapesArePaintedInOrderInTheirColours(test *testing.T) {
	source := `<svg viewBox="0 0 2 2"><rect width="2" height="2" fill="#ff0000"/>` +
		`<rect width="1" height="2" fill="#0000ff" fill-opacity="0.5"/></svg>`
	picture := mustRead(test, source).Picture(2, 2)
	red, mixed := picture.Pixels.NRGBAAt(1, 0), picture.Pixels.NRGBAAt(0, 0)
	if red.R != 255 || red.B != 0 || red.A != 255 {
		test.Errorf("the red square alone is %v", red)
	}
	if mixed.A != 255 || math.Abs(float64(mixed.R)-127.5) > 2 || math.Abs(float64(mixed.B)-127.5) > 2 {
		test.Errorf("half blue over red is %v, want an even mix", mixed)
	}
}

// strokedIcon is an icon drawn as most sets draw them, 24 units a side, stroked 2 wide with round
// caps and joins: a circle, an arc, a rounded square and a few lines.
const strokedIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black"
 stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
 <circle cx="12" cy="12" r="10"/><path d="M8 14s1.5 2 4 2 4-2 4-2"/><rect x="7" y="7" width="3" height="3" rx="1"/>
 <path d="M15 8h2M9 18l6-12"/><circle cx="16" cy="9" r="1"/></svg>`

// filledIcon is the same icon filled: discs and a crescent.
const filledIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
 <path d="M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20zm0 2a8 8 0 1 1 0 16a8 8 0 1 1 0-16z"/>
 <circle cx="9" cy="10" r="1.5"/><circle cx="15" cy="10" r="1.5"/><path d="M7 14c2 4 8 4 10 0z"/></svg>`

// BenchmarkDrawingAnIcon draws each icon at the sizes an interface shows them.
func BenchmarkDrawingAnIcon(benchmark *testing.B) {
	for _, icon := range []struct{ name, source string }{{"stroked", strokedIcon}, {"filled", filledIcon}} {
		drawing, err := Read([]byte(icon.source))
		if err != nil {
			benchmark.Fatal(err)
		}
		for _, side := range []int{24, 48, 96} {
			benchmark.Run(fmt.Sprintf("%s/%d", icon.name, side), func(benchmark *testing.B) {
				for benchmark.Loop() {
					drawing.Picture(side, side)
				}
			})
		}
	}
}

// The probe's comparison, run as read_test.go says, needs ImageMagick (magick) with librsvg, the
// renderer GNOME draws SVG with.

// probeSize is the size icons are compared at, in pixels: twice the sidebar's 16, as a dense
// screen draws them.
const probeSize = 32

// difference is how far an icon's picture is from the reference one.
type difference struct {
	path   string
	amount float64
	ours   *image.NRGBA
	theirs image.Image
}

// TestProbeIconsLookAsLibrsvgDrawsThem compares every fifth icon with librsvg's picture, and
// writes the 20 most different, ours beside theirs, for a person to look at.
func TestProbeIconsLookAsLibrsvgDrawsThem(test *testing.T) {
	files, out := setFiles(test), os.Getenv("SVG_PROBE_OUT")
	var differences []difference
	for index := 0; index < len(files); index += 5 {
		source, _ := os.ReadFile(files[index])
		drawing, err := Read(source)
		if err != nil {
			continue
		}
		theirs, err := librsvgPicture(files[index])
		if err != nil {
			test.Fatal(err)
		}
		ours := drawing.Picture(probeSize, probeSize).Pixels
		differences = append(differences, difference{files[index], meanDifference(ours, theirs), ours, theirs})
	}
	slices.SortFunc(differences, func(one, other difference) int { return int(math.Copysign(1, other.amount-one.amount)) })
	total := 0.0
	for _, each := range differences {
		total += each.amount
	}
	test.Logf("%d icons compared, mean difference %.4f", len(differences), total/float64(len(differences)))
	for rank, each := range differences[:min(20, len(differences))] {
		test.Logf("%2d. %.4f %s", rank+1, each.amount, each.path)
		if out != "" {
			writeSideBySide(test, filepath.Join(out, fmt.Sprintf("%02d.png", rank+1)), each)
		}
	}
}

// librsvgPicture is librsvg's picture of an SVG file, drawn straight at the size: one drawn larger
// and shrunk would be blurred by the shrinking, not by librsvg.
func librsvgPicture(path string) (image.Image, error) {
	size := fmt.Sprintf("%dx%d", probeSize, probeSize)
	command := exec.Command("magick", "-background", "none", "-size", size, path, "-gravity", "center", "-extent", size, "png:-")
	output, err := command.Output()
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(output))
}

// meanDifference is the mean of each pixel's difference in colour and opacity, from 0 to 1, the
// colours weighed by their opacity so that an invisible colour counts for nothing.
func meanDifference(ours *image.NRGBA, theirs image.Image) float64 {
	total := 0.0
	for y := range probeSize {
		for x := range probeSize {
			red, green, blue, alpha := ours.At(x, y).RGBA()
			otherRed, otherGreen, otherBlue, otherAlpha := theirs.At(x, y).RGBA()
			for _, pair := range [][2]uint32{{red, otherRed}, {green, otherGreen}, {blue, otherBlue}, {alpha, otherAlpha}} {
				total += math.Abs(float64(pair[0])-float64(pair[1])) / 65535
			}
		}
	}
	return total / (probeSize * probeSize * 4)
}

// writeSideBySide writes ours and theirs, four times larger, side by side on grey.
func writeSideBySide(test *testing.T, path string, each difference) {
	const zoom = 4
	sheet := image.NewNRGBA(image.Rect(0, 0, probeSize*zoom*2+8, probeSize*zoom))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.Gray{Y: 128}), image.Point{}, draw.Src)
	for half, picture := range []image.Image{each.ours, each.theirs} {
		for y := range probeSize * zoom {
			for x := range probeSize * zoom {
				sheet.Set(half*(probeSize*zoom+8)+x, y, mixOverGrey(picture.At(x/zoom, y/zoom)))
			}
		}
	}
	file, err := os.Create(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, sheet); err != nil {
		test.Fatal(err)
	}
}

// mixOverGrey is a colour laid over the sheet's grey, so that see-through parts show.
func mixOverGrey(colour color.Color) color.Color {
	red, green, blue, alpha := colour.RGBA()
	grey := uint32(128 * 257)
	over := func(channel uint32) uint8 { return uint8((channel + grey*(65535-alpha)/65535) >> 8) }
	return color.RGBA{over(red), over(green), over(blue), 255}
}

// A shape is filled with sixteen rows of samples to each row of pixels while the picture's budget
// of work pays for them, with one while it pays for that, and is left out past it: so no
// document takes longer than a fixed time for each pixel, while an icon, which takes a fraction
// of the budget, is smoothed. The square's top edge falls a quarter down a row of pixels,
// which sixteen samples cover by three quarters and one sample, at the row's middle, wholly.
func TestAShapeIsFilledAsFinelyAsTheBudgetsWorkStillPaysFor(test *testing.T) {
	square := []edge{{point{1, 1.25}, point{3, 1.25}}, {point{3, 1.25}, point{3, 3}}, {point{3, 3}, point{1, 3}}, {point{1, 3}, point{1, 1.25}}}
	box := reach(square, 4, 4)
	across := acrossEachRow(square, box, nil)
	smooth, plain := work(across, box, subRows, math.MaxInt32), work(across, box, 1, math.MaxInt32)
	for _, each := range []struct{ left, want int }{{smooth, 191}, {plain, 255}, {plain - 1, 0}} {
		painted := newCanvas(4, 4)
		painted.paint(slices.Clone(square), false, draw2d.Color{0, 0, 0, 1}, &budget{work: each.left})
		if got := painted.straight().NRGBAAt(2, 1).A; int(got) != each.want {
			test.Errorf("with %d of work left (%d smooth, %d plain), the top row has opacity %d, want %d", each.left, smooth, plain, got, each.want)
		}
	}
}

func TestDrawingAllocatesAtMostAboutFourTimesTheEdgesItMakes(test *testing.T) {
	// Each makes about mostEdges edges: a fill of 4,000 curves, the first thousand cut into
	// the most pieces, and one stroke of 38,000 mitred pieces. Guide 13 promises that drawing either
	// one allocates at most about four times that, beyond the picture's pixels, so the edges a
	// document makes bound what it costs.
	documents := map[string]string{
		"deep curves": `<svg viewBox="0 0 1000 1000"><path d="M0 0` +
			strings.Repeat("c900 0 -900 900 0 900c900 0 -900 -900 0 -900", 2000) + `"/></svg>`,
		"a zigzag": `<svg viewBox="0 0 1000 1000"><path fill="none" stroke="#000" stroke-width="4" ` +
			`stroke-linejoin="miter" stroke-miterlimit="100" d="M0 0` + strings.Repeat("l1 9l1 -9", 19_000) + `"/></svg>`,
	}
	for name, source := range documents {
		drawing := mustRead(test, source)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		drawing.Picture(fuzzPictureSide, fuzzPictureSide)
		runtime.ReadMemStats(&after)
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > uint64(4*mostEdges*edgeBytes) {
			test.Errorf("drawing %s allocated %d MiB for %d MiB of edges", name, allocated>>20, mostEdges*edgeBytes>>20)
		}
	}
}

// Guide 13 promises that, beyond the picture's pixels, drawing allocates at most about four times
// the edges it makes, so the edges a document makes bound what it costs. A fill of a million
// short upright edges, every one across the same row of pixels, makes 32 MiB of edges; finding
// where they cross that row must not cost more than the edges themselves.
func TestAFillWhoseEdgesAllCrossOneRowAllocatesAtMostAboutFourTimesItsEdges(test *testing.T) {
	const (
		upAndDown      = 1<<19 - 1 // each a pair of steps, so the shape holds about a million
		side           = 512
		mostPixelBytes = 64 * side * side // the canvas, its coverage and the image drawn, generously
	)
	source := `<svg viewBox="0 0 512 512"><path d="M0 0` + strings.Repeat("v1v-1", upAndDown) + `"/></svg>`
	drawing := mustRead(test, source)
	edgeCount := 2 * upAndDown // one for each step but the move; the run ends where it started
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	drawing.Picture(side, side)
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > uint64(4*edgeCount*edgeBytes+mostPixelBytes) {
		test.Errorf("drawing a fill of %d MiB of edges across one row allocated %d MiB", edgeCount*edgeBytes>>20, allocated>>20)
	}
}
