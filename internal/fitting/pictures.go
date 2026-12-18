package fitting

import "image"

// Pictures keeps the copies of pictures shrunk to fit a device's largest texture, one by picture
// and one shrink a version: a picture drawn with several samplings, or uploaded again unchanged,
// is not shrunk again. Pictures are named by a draw2d.Image's Number and Version, taken as plain
// numbers so that fitting leans on no package above it. Backends ask only when they upload, so a
// frame that changes nothing never reaches it.
type Pictures struct {
	largestSide int
	copies      map[uint64]shrunkPicture // by the picture's number
	shrinks     int
}

// shrunkPicture is a picture's pixels shrunk to fit, and which version of it.
type shrunkPicture struct {
	pixels  *image.NRGBA
	version uint64
}

// NewPictures makes a keeper of pictures shrunk so neither side is longer than largestSide.
func NewPictures(largestSide int) *Pictures {
	return &Pictures{largestSide: largestSide, copies: map[uint64]shrunkPicture{}}
}

// Fit returns the pixels to upload for a picture, given by its number and version: its own when
// they fit, otherwise its copy shrunk to fit, made when the picture is new or changed. shrunk
// says a copy was made now, so a backend can tell the program.
func (pictures *Pictures) Fit(picture, version uint64, pixels *image.NRGBA) (fitted *image.NRGBA, shrunk bool) {
	largest := pictures.largestSide
	if pixels.Rect.Dx() <= largest && pixels.Rect.Dy() <= largest {
		return pixels, false
	}
	if kept, found := pictures.copies[picture]; found && kept.version == version {
		return kept.pixels, false
	}
	fitted = shrink(pixels, largest)
	pictures.copies[picture] = shrunkPicture{pixels: fitted, version: version}
	pictures.shrinks++
	return fitted, true
}

// Forget lets go of the copy of a picture (by its number) the program let go of.
func (pictures *Pictures) Forget(picture uint64) { delete(pictures.copies, picture) }

// Clear lets go of every copy, for a renderer's Release.
func (pictures *Pictures) Clear() { clear(pictures.copies) }

// LargestSide is the longest side a picture keeps unshrunk, in pixels.
func (pictures *Pictures) LargestSide() int { return pictures.largestSide }

// Kept is how many copies are kept now.
func (pictures *Pictures) Kept() int { return len(pictures.copies) }

// Shrinks is how many copies were made so far, kept or not.
func (pictures *Pictures) Shrinks() int { return pictures.shrinks }
