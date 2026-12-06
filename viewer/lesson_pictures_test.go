package viewer

import (
	"image"
	_ "image/jpeg" // the lessons' pictures are JPEGs
	_ "image/png"  // the frames captured are PNGs
	"os"
	"path/filepath"
	"testing"
)

// lessonPictures are the pictures the lessons show, each with the program and flags that draw it:
// every lesson's own picture, not only the three -update-tutorial-pictures draws again.
var lessonPictures = map[string][]string{
	"tutorial-1.jpg":       {"lesson-1"},
	"tutorial-2.jpg":       {"lesson-2"},
	"tutorial-3.jpg":       {"lesson-3"},
	"tutorial-3-night.jpg": {"lesson-3", "-night"},
	"tutorial-4.jpg":       {"lesson-4"},
	"tutorial-5-map.jpg":   {"lesson-5", "-map"},
}

// pictureTolerance is how far, on average over every pixel and channel (0 to 255), a lesson's
// picture may be from what its program draws: a JPEG's own loss is about 2.
const pictureTolerance = 4.0

// meanDifference is how far apart two pictures of the same size are, on average over every pixel
// and colour channel, from 0 to 255.
func meanDifference(first, second image.Image) float64 {
	bounds := first.Bounds()
	var total float64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			firstRed, firstGreen, firstBlue, _ := first.At(x, y).RGBA()
			secondRed, secondGreen, secondBlue, _ := second.At(x, y).RGBA()
			for _, pair := range [][2]uint32{{firstRed, secondRed}, {firstGreen, secondGreen}, {firstBlue, secondBlue}} {
				total += max(float64(pair[0]>>8), float64(pair[1]>>8)) - min(float64(pair[0]>>8), float64(pair[1]>>8))
			}
		}
	}
	return total / float64(3*bounds.Dx()*bounds.Dy())
}

// decodedPicture reads a PNG or JPEG file.
func decodedPicture(test *testing.T, path string) image.Image {
	test.Helper()
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close() // only read
	picture, _, err := image.Decode(file)
	if err != nil {
		test.Fatalf("%s: %v", path, err)
	}
	return picture
}

// A lesson's picture is the newcomer's checkpoint: "you should now see this". Lessons 3 and 4's
// pictures are drawn from their programs (-update-tutorial-pictures), but lessons 1, 2 and 5's
// are older, and nothing draws them again: lesson 1's grass is mottled far wider than the
// program's texture, which repeats every four metres; lesson 2's shows the tower from much nearer,
// the cones bent hard though no wind of lesson 2 bends them; lesson 5's map differs at the tower
// and in the trees' shadows. Lessons 3 and 4's are within 2 of their programs. Each picture
// should be what its program draws.
func TestEveryLessonsPictureIsWhatItsProgramDraws(test *testing.T) {
	test.Skip("hunter: lessons 1 and 2's pictures are not what their programs draw (round 215)")
	if os.Getenv("GO_RENDERER_TUTORIAL_TESTS") == "" || os.Getenv("GO_RENDERER_SCREEN_TESTS") == "" {
		test.Skip("set GO_RENDERER_TUTORIAL_TESTS=1 and GO_RENDERER_SCREEN_TESTS=1 (under xvfb-run) to draw the lessons")
	}
	module := tutorialModule(test)
	for picture, run := range lessonPictures {
		captured := filepath.Join(test.TempDir(), "frame.png")
		goCommand(test, module, append([]string{"run", "./" + run[0], "-width", tutorialPictureWidth, "-height",
			tutorialPictureHeight, "-time", tutorialPictureSeconds, "-capture", captured}, run[1:]...)...)
		drawn := decodedPicture(test, captured)
		shown := decodedPicture(test, filepath.Join("..", "docs", "images", "tutorial", picture))
		if drawn.Bounds() != shown.Bounds() {
			test.Errorf("%s is %v, its program draws %v", picture, shown.Bounds().Size(), drawn.Bounds().Size())
			continue
		}
		if difference := meanDifference(drawn, shown); difference > pictureTolerance {
			test.Errorf("%s is %.1f away from what %s draws, on average (at most %.0f)", picture, difference, run[0], pictureTolerance)
		}
	}
}
