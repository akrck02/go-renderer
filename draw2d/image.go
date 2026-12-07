package draw2d

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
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
	// number is 0 until ID first gives the image a number. atomic.Uint64 is 64-bit aligned wherever
	// the image is kept, even held by value inside another structure on a 32-bit machine, where
	// a plain uint64 may not be and sync/atomic's functions would panic on it.
	number atomic.Uint64
	// Pixels are the picture's colours, not premultiplied by their opacity.
	Pixels *image.NRGBA
	// Sharp draws the picture scaled to the nearest pixel, as pixel art wants, instead of blended
	// between pixels. On the 3DS it holds for every picture of a frame that shows a sharp one.
	Sharp   bool
	version uint64
}

var nextImage atomic.Uint64

// NewImage makes an Image of a decoded picture (image.Decode's PNG, JPEG or GIF), turning its
// colours into straight RGBA.
func NewImage(picture image.Image) *Image {
	made := &Image{Pixels: straightPixels(picture)}
	made.number.Store(nextImage.Add(1))
	return made
}

// straightPixels are a picture's pixels as straight RGBA from the origin. image/draw converts
// any picture, but into NRGBA only one pixel at a time through its colour model, which took a
// third of decoding an opaque PNG (decoded as premultiplied RGBA) or a JPEG (YCbCr): those two,
// the pictures a scene's textures mostly are, are converted here a whole row of bytes at once.
func straightPixels(picture image.Image) *image.NRGBA {
	bounds := picture.Bounds()
	if bounds.Min != (image.Point{}) {
		return drawnStraight(picture)
	}
	switch pixels := picture.(type) {
	case *image.NRGBA:
		return pixels
	case *image.RGBA:
		if !isWholeFromOrigin(pixels) { // a part of a larger picture: its rows are not one after another
			return drawnStraight(picture)
		}
		return unpremultiplied(pixels)
	case *image.YCbCr:
		// a JPEG is opaque, and an opaque premultiplied pixel is its straight one: image/draw
		// converts YCbCr into RGBA on a fast path, whose bytes are kept as they are
		opaque := image.NewRGBA(bounds)
		draw.Draw(opaque, bounds, pixels, bounds.Min, draw.Src)
		return &image.NRGBA{Pix: opaque.Pix, Stride: opaque.Stride, Rect: opaque.Rect}
	}
	return drawnStraight(picture)
}

// drawnStraight converts any picture into straight RGBA from the origin, pixel by pixel.
func drawnStraight(picture image.Image) *image.NRGBA {
	bounds := picture.Bounds()
	pixels := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Rect, picture, bounds.Min, draw.Src)
	return pixels
}

// unpremultiplied are premultiplied RGBA pixels from the origin as straight ones, in pixels of
// their own: the picture given stays as it was, for the program that still draws it.
func unpremultiplied(premultiplied *image.RGBA) *image.NRGBA {
	pixels := image.NewNRGBA(premultiplied.Rect)
	copy(pixels.Pix, premultiplied.Pix)
	unpremultiplyInPlace(pixels.Pix)
	return pixels
}

// unpremultiplyInPlace turns premultiplied RGBA bytes into straight ones where they are, each
// colour divided by its opacity as image/color's NRGBAModel does, to the same byte. The two
// layouts are the same four bytes a pixel, so a picture nobody else holds (one just decoded)
// needs no second copy of its pixels.
func unpremultiplyInPlace(pix []uint8) {
	for start := 0; start+3 < len(pix); start += 4 {
		opacity := uint32(pix[start+3])
		if opacity == 0xff { // opaque: the premultiplied colour is the straight one
			continue
		}
		if opacity == 0 { // transparent: no colour, as the colour model gives it
			clear(pix[start : start+3])
			continue
		}
		for channel := start; channel < start+3; channel++ {
			// in 16 bits, as the colour model divides, so each byte comes out the same as its own
			pix[channel] = uint8(uint32(pix[channel]) * 0xffff / opacity >> 8)
		}
	}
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
	// the decoded picture is nobody else's: an opaque PNG, decoded as premultiplied RGBA, is made
	// straight where it lies instead of into a second copy of its pixels
	if premultiplied, isPremultiplied := picture.(*image.RGBA); isPremultiplied && isWholeFromOrigin(premultiplied) {
		unpremultiplyInPlace(premultiplied.Pix)
		return NewImage(&image.NRGBA{Pix: premultiplied.Pix, Stride: premultiplied.Stride, Rect: premultiplied.Rect}), nil
	}
	return NewImage(picture), nil
}

// isWholeFromOrigin tells whether a picture's pixels start at the origin, each row right after the
// one before: not a part of a larger picture.
func isWholeFromOrigin(picture *image.RGBA) bool {
	return picture.Rect.Min == (image.Point{}) && picture.Stride == 4*picture.Rect.Dx()
}

// DecodePicture reads a PNG, JPEG or GIF picture as it is stored, for a program that reads its
// pixels itself (a sky's panorama). It reads the header first, and refuses a picture declaring
// more than 16,384 × 16,384 pixels (PictureTooLarge) before allocating them.
func DecodePicture(reader io.Reader) (image.Image, error) {
	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "its content", err)
	}
	if _, _, err := PictureSize(content); err != nil {
		return nil, err
	}
	picture, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "", err)
	}
	return picture, nil
}

// PictureSize reads the width and height, in pixels, a PNG, JPEG or GIF picture's header declares,
// without decoding its pixels, so a program can count what decoding will take first. A picture
// declaring more than 16,384 × 16,384 pixels is refused (PictureTooLarge), as DecodePicture
// refuses it.
func PictureSize(content []byte) (width, height int, err error) {
	header, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return 0, 0, failure.Wrap(ImageNotDecoded, "its header", err)
	}
	// counted in 64 bits: two sides of 65,535 overflow a 32-bit int
	if int64(header.Width)*int64(header.Height) > largestDecodedPixels {
		return 0, 0, failure.Wrap(PictureTooLarge, fmt.Sprintf("%d × %d pixels", header.Width, header.Height), nil)
	}
	return header.Width, header.Height, nil
}

// straightBytesPerPixel is a pixel of the straight RGBA copy NewImage keeps: a byte a channel.
const straightBytesPerPixel = 4

// DecodingBytes is the most bytes decoding a PNG, JPEG or GIF picture into an Image takes, from
// what its header declares: its pixels as decoded (8 bytes each for 16-bit colour, 3 for a JPEG's
// YCbCr, 1 for a palette) and, unless they are 8-bit RGBA (straight already, or premultiplied and
// made straight where they lie), the straight RGBA copy kept, and for a progressive JPEG the
// coefficients kept until its last scan (4 bytes a pixel of each component), and for an
// interlaced PNG its passes, which together hold its pixels once more. A program counting
// what a picture will take counts this, not 4 bytes a pixel: a 16-bit PNG takes three times that
// while it is turned. It refuses what PictureSize refuses.
func DecodingBytes(content []byte) (int64, error) {
	width, height, err := PictureSize(content)
	if err != nil {
		return 0, err
	}
	header, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return 0, failure.Wrap(ImageNotDecoded, "its header", err)
	}
	decoded := decodedBytesPerPixel(header.ColorModel)
	perPixel := decoded
	if isInterlacedPNG(content) {
		perPixel += decoded // its passes, each decoded into a picture of its own, then laid together
	}
	if header.ColorModel != color.NRGBAModel && header.ColorModel != color.RGBAModel {
		perPixel += straightBytesPerPixel
	}
	return int64(width)*int64(height)*int64(perPixel) + progressiveCoefficientBytes(content), nil
}

// pngSignature starts every PNG file, and its header chunk (IHDR) follows it.
const pngSignature = "\x89PNG\r\n\x1a\n"

// pngInterlaceOffset is where a PNG's header chunk says how its rows are laid out: after the
// signature, the chunk's length and kind, and its width, height, depth, colour type, compression
// and filter. 1 is Adam7, seven passes over the picture.
const pngInterlaceOffset = len(pngSignature) + 8 + 12

// isInterlacedPNG says whether content is a PNG whose header says it is interlaced (Adam7).
func isInterlacedPNG(content []byte) bool {
	return len(content) > pngInterlaceOffset && string(content[:len(pngSignature)]) == pngSignature &&
		string(content[len(pngSignature)+4:len(pngSignature)+8]) == "IHDR" && content[pngInterlaceOffset] == 1
}

// decodedBytesPerPixel is how many bytes image.Decode keeps a pixel of a colour model in.
func decodedBytesPerPixel(model color.Model) int {
	switch model {
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	case color.Gray16Model:
		return 2
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.YCbCrModel:
		return 3 // at most: 4:4:4, where each pixel keeps its own two colour bytes
	}
	if _, paletted := model.(color.Palette); paletted {
		return 1
	}
	return 4 // RGBA, NRGBA, CMYK
}

// NewBlankImage makes an Image of a size, transparent, for pixels the program writes itself (a
// video's frames).
func NewBlankImage(width, height int) *Image {
	made := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, width, height))}
	made.number.Store(nextImage.Add(1))
	return made
}

// Changed tells the backend that Pixels hold another picture of the same size, to upload again.
func (picture *Image) Changed() { picture.version++ }

// ID tells images apart for the life of the program, however the image was made: one made as a
// literal, without NewImage, takes its number the first time it is asked. Reading a number
// already given is one atomic load, as the backends ask it of every picture at every frame.
func (picture *Image) ID() uint64 {
	if number := picture.number.Load(); number != 0 {
		return number
	}
	picture.number.CompareAndSwap(0, nextImage.Add(1)) // losing a race wastes a number, nothing else
	return picture.number.Load()
}

// Version counts the times the picture changed (Changed).
func (picture *Image) Version() uint64 { return picture.version }

// Size is the picture's width and height in pixels.
func (picture *Image) Size() (width, height int) {
	return picture.Pixels.Rect.Dx(), picture.Pixels.Rect.Dy()
}
