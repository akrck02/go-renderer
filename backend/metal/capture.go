package metal

import (
	"image"
	"image/png"
	"os"

	"github.com/akrck02/go-renderer/failure"
)

// savePicture writes a captured frame as a PNG at path. Its errors carry FrameNotSaved, as the
// OpenGL backend's do, the file's own Close included: a disk that fills up may only say so then.
func savePicture(picture image.Image, path string) error {
	file, err := os.Create(path)
	if err != nil {
		return failure.Wrap(FrameNotSaved, path, err)
	}
	if err := png.Encode(file, picture); err != nil {
		file.Close() // the encoding error is the one to tell; the file is incomplete either way
		return failure.Wrap(FrameNotSaved, path, err)
	}
	if err := file.Close(); err != nil {
		return failure.Wrap(FrameNotSaved, path, err)
	}
	return nil
}
