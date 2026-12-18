package metal

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// A captured frame is written as a PNG that reads back as the same picture.
func TestACapturedFrameIsSavedAsAPicture(test *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.Set(1, 0, color.NRGBA{R: 255, A: 255})
	path := filepath.Join(test.TempDir(), "frame.png")
	if err := savePicture(picture, path); err != nil {
		test.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	saved, err := png.Decode(file)
	if err != nil {
		test.Fatal(err)
	}
	if red, _, _, _ := saved.At(1, 0).RGBA(); red != 0xffff {
		test.Errorf("the saved picture's red pixel reads %v", saved.At(1, 0))
	}
}

// A frame that cannot be written says so with FrameNotSaved, for a program to check by its code.
func TestAFrameThatCannotBeWrittenCarriesFrameNotSaved(test *testing.T) {
	path := filepath.Join(test.TempDir(), "missing", "frame.png")
	err := savePicture(image.NewNRGBA(image.Rect(0, 0, 1, 1)), path)
	if !failure.Is(err, FrameNotSaved) {
		test.Fatalf("got %v, want FrameNotSaved", err)
	}
}
