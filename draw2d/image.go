package draw2d

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // the formats DecodePicture reads
	_ "image/jpeg"
	_ "image/png"
	"io"
	"sync/atomic"

	"github.com/akrck02/go-renderer/failure"
)

// Image is a picture a list draws: a photo, a map tile, a video's frame. A program makes one for
// each picture it shows and keeps it between frames, so the backend uploads its pixels once. To
// show other pixels in it (the next frame of a video), the program writes them into Pixels and
// calls Changed.
type Image struct {
	// Pixels are the picture's colours, not premultiplied by their opacity.
	Pixels *image.NRGBA
	// Sharp draws the picture scaled to the nearest pixel, as pixel art wants, instead of blended
	// between pixels. On the 3DS it holds for every picture of a frame that shows a sharp one.
	Sharp   bool
	id      uint64
	version uint64
}

var nextImage atomic.Uint64

// NewImage makes an Image of a decoded picture (image.Decode's PNG, JPEG or GIF), turning its
// colours into straight RGBA.
func NewImage(picture image.Image) *Image {
	pixels, isStraight := picture.(*image.NRGBA)
	if !isStraight || pixels.Rect.Min != (image.Point{}) {
		bounds := picture.Bounds()
		pixels = image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(pixels, pixels.Rect, picture, bounds.Min, draw.Src)
	}
	return &Image{Pixels: pixels, id: nextImage.Add(1)}
}

// largestDecodedPixels is how many pixels a picture DecodePicture reads may declare: 16,384 on a
// side, the largest texture most devices the renderer draws on take (a larger one is shrunk to
// fit anyway), and 1 GiB as 8-bit RGBA. The header is read first: a file of a few bytes may
// declare billions of pixels, and decoding allocates them all before finding the data short.
const largestDecodedPixels = 16384 * 16384

// DecodeImage reads a PNG, JPEG or GIF picture (a file the program embeds, a download) into an
// Image. A picture declaring more than 16,384 × 16,384 pixels is refused (PictureTooLarge).
func DecodeImage(reader io.Reader) (*Image, error) {
	picture, err := DecodePicture(reader)
	if err != nil {
		return nil, err
	}
	return NewImage(picture), nil
}

// DecodePicture reads a PNG, JPEG or GIF picture as it is stored, for a program that reads its
// pixels itself (a sky's panorama). It reads the header first, and refuses a picture declaring
// more than 16,384 × 16,384 pixels (PictureTooLarge) before allocating them.
func DecodePicture(reader io.Reader) (image.Image, error) {
	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "its content", err)
	}
	header, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "its header", err)
	}
	// counted in 64 bits: two sides of 65,535 overflow a 32-bit int
	if int64(header.Width)*int64(header.Height) > largestDecodedPixels {
		return nil, failure.Wrap(PictureTooLarge, fmt.Sprintf("%d × %d pixels", header.Width, header.Height), nil)
	}
	picture, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "", err)
	}
	return picture, nil
}

// NewBlankImage makes an Image of a size, transparent, for pixels the program writes itself (a
// video's frames).
func NewBlankImage(width, height int) *Image {
	return &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, width, height)), id: nextImage.Add(1)}
}

// Changed tells the backend that Pixels hold another picture of the same size, to upload again.
func (picture *Image) Changed() { picture.version++ }

// ID tells images apart for the life of the program.
func (picture *Image) ID() uint64 { return picture.id }

// Version counts the times the picture changed (Changed).
func (picture *Image) Version() uint64 { return picture.version }

// Size is the picture's width and height in pixels.
func (picture *Image) Size() (width, height int) {
	return picture.Pixels.Rect.Dx(), picture.Pixels.Rect.Dy()
}
