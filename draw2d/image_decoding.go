package draw2d

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // the formats DecodePicture reads
	_ "image/jpeg"
	_ "image/png"
	"io"

	"github.com/akrck02/go-renderer/failure"
)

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
// without decoding its pixels, so a program can count what decoding will take first. A GIF's is
// its first frame's, the picture DecodeImage reads, not its screen's (the canvas an animation
// plays on, which may be far larger). A picture declaring more than 16,384 × 16,384 pixels is
// refused (PictureTooLarge), as DecodePicture refuses it, and one declaring no pixels, a side of
// 0, is refused as damaged (ImageNotDecoded): no format allows it, and image/jpeg decodes it as
// a picture of another size.
func PictureSize(content []byte) (width, height int, err error) {
	header, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return 0, 0, failure.Wrap(ImageNotDecoded, "its header", err)
	}
	width, height = header.Width, header.Height
	if format == "gif" {
		width, height, err = gifFrameSize(content)
		if err != nil {
			return 0, 0, err
		}
	}
	if width == 0 || height == 0 {
		return 0, 0, failure.Wrap(ImageNotDecoded, fmt.Sprintf("%d × %d pixels: no pixels", width, height), nil)
	}
	// counted in 64 bits: two sides of 65,535 overflow a 32-bit int
	if int64(width)*int64(height) > largestDecodedPixels {
		return 0, 0, failure.Wrap(PictureTooLarge, fmt.Sprintf("%d × %d pixels", width, height), nil)
	}
	return width, height, nil
}

// GIF's layout, as its specification (GIF89a) gives it: a signature and a logical screen
// descriptor, an optional colour table, then blocks, each starting with a byte saying its kind.
const (
	gifScreenEnd            = 13   // the 6-byte signature and the 7-byte screen descriptor
	gifScreenFlags          = 10   // where the screen descriptor's flags lie
	gifHasColourTable       = 0x80 // the flag of a global colour table
	gifColourTableSizeBits  = 0x07 // the flags' bits giving the table's size: 2^(bits+1) colours
	gifBytesPerColour       = 3
	gifExtensionIntroducer  = 0x21 // an extension: its label, then what that kind holds
	gifPlainTextLabel       = 0x01 // 13 bytes, then sub-blocks
	gifPlainTextHeaderBytes = 13
	gifGraphicControlLabel  = 0xf9 // 6 bytes, and nothing after them
	gifGraphicControlBytes  = 6
	gifCommentLabel         = 0xfe // sub-blocks only
	gifApplicationLabel     = 0xff // a byte giving its header's size, that header, then sub-blocks
	gifImageSeparator       = 0x2c // a frame's descriptor
	gifFrameDescriptorBytes = 10   // the separator, the frame's left, top, width, height and flags
	gifFrameWidthOffset     = 5    // where the frame's width lies in its descriptor, its height after
)

// gifFrameSize reads the width and height of a GIF's first frame from its descriptor, skipping
// the colour table and the extensions before it, without decoding a pixel. It skips each
// extension as image/gif reads it (gifExtensionEnd), so both find the same frame. image/gif
// itself cannot be asked: it allocates a frame's pixels as soon as it has read its descriptor.
func gifFrameSize(content []byte) (width, height int, err error) {
	position := gifScreenEnd
	if flags := content[gifScreenFlags]; flags&gifHasColourTable != 0 {
		position += gifBytesPerColour << (flags&gifColourTableSizeBits + 1)
	}
	for position+1 < len(content) && content[position] == gifExtensionIntroducer {
		end, known := gifExtensionEnd(content, position+1)
		if !known {
			return 0, 0, failure.Wrap(ImageNotDecoded, fmt.Sprintf("a GIF extension of kind 0x%02x", content[position+1]), nil)
		}
		position = end
	}
	if position+gifFrameDescriptorBytes > len(content) || content[position] != gifImageSeparator {
		return 0, 0, failure.Wrap(ImageNotDecoded, "a GIF with no frame", nil)
	}
	frameSize := content[position+gifFrameWidthOffset:]
	return int(binary.LittleEndian.Uint16(frameSize)), int(binary.LittleEndian.Uint16(frameSize[2:])), nil
}

// gifExtensionEnd is where a GIF's extension whose label lies at position ends, read as
// image/gif reads it, whatever its bytes say; known is false for a kind
// image/gif refuses.
func gifExtensionEnd(content []byte, position int) (end int, known bool) {
	label := content[position]
	position++
	switch label {
	case gifGraphicControlLabel:
		return position + gifGraphicControlBytes, true
	case gifPlainTextLabel:
		position += gifPlainTextHeaderBytes
	case gifCommentLabel:
	case gifApplicationLabel:
		if position < len(content) {
			position += 1 + int(content[position])
		}
	default:
		return 0, false
	}
	return afterSubBlocks(content, position), true
}

// afterSubBlocks is where a GIF's run of sub-blocks starting at position ends: each is a byte
// giving its length and that many bytes, and an empty one ends the run.
func afterSubBlocks(content []byte, position int) int {
	for position < len(content) {
		length := int(content[position])
		position++
		if length == 0 {
			return position
		}
		position += length
	}
	return position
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
