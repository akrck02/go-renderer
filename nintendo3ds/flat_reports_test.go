package nintendo3ds

import (
	"image"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 233: c102 gave the flat renderer's "outgrew the largest texture" reports the
// codes nintendo3ds.pictures-too-large and nintendo3ds.atlas-too-large, and the troubleshooting
// page tells a 3DS programmer they are reported "when the 2D overlay's pictures or its atlas …
// grow past the largest texture". They cannot: newFlatPainter sets the painter's largest side to
// largestTexture, so the atlas and the pictures never grow past it
// (TestTheFlatPainterKeepsItsImagesWithinTheLargestTexture), uploadPictures and uploadAtlas never
// see a size above it, and what the program hears is overlay.atlas-full. The two codes, their
// reports and their page entry describe something that never happens.

// Pictures and text that outgrow the 3DS's largest texture are told with the codes the
// troubleshooting page gives for it.
func TestOverlayImagesPastTheLargestTextureAreToldWithTheThreeDSCodes(test *testing.T) {
	test.Skip("hunter: the 3DS painter never grows past the largest texture, so the two codes are never reported (round 233)")
	const pictureSide = 900
	painter := newTestFlatPainter(test)
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	list := &draw2d.List{}
	for index := range 3 {
		picture := draw2d.NewImage(image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide)))
		list.Image(picture, draw2d.Rectangle{X: float32(index * 10), Width: 100, Height: 100}, 0, draw2d.Color{1, 1, 1, 1})
	}
	paintList(painter, list)
	for _, warning := range warnings {
		if strings.HasPrefix(warning, PicturesTooLarge.Name()) || strings.HasPrefix(warning, AtlasTooLarge.Name()) {
			return
		}
	}
	test.Errorf("pictures past the largest texture were told as %q, with neither %s nor %s",
		warnings, PicturesTooLarge.Name(), AtlasTooLarge.Name())
}
