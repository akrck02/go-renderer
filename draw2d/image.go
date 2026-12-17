package draw2d

import (
	"image"
	"image/draw"
	"sync/atomic"
)

// Image is a picture a list draws: a photo, a map tile, a video's frame. A program makes one for
// each picture it shows and keeps it between frames, so the backend uploads its pixels once. To
// show other pixels in it (the next frame of a video), the program writes them into Pixels and
// calls Changed.
type Image struct {
	// number is 0 until Number first gives the image a number. atomic.Uint64 is 64-bit aligned wherever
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

// NewBlankImage makes an Image of a size, transparent, for pixels the program writes itself (a
// video's frames).
func NewBlankImage(width, height int) *Image {
	made := &Image{Pixels: image.NewNRGBA(image.Rect(0, 0, width, height))}
	made.number.Store(nextImage.Add(1))
	return made
}

// Changed tells the backend that Pixels hold another picture of the same size, to upload again.
func (picture *Image) Changed() { picture.version++ }

// Number tells images apart for the life of the program, however the image was made: one made as a
// literal, without NewImage, takes its number the first time it is asked. Reading a number
// already given is one atomic load, as the backends ask it of every picture at every frame.
func (picture *Image) Number() uint64 {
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
