package svg_test

import (
	"errors"
	"fmt"

	"github.com/akrck02/go-renderer/svg"
)

// An icon read and drawn at 32 pixels: a filled circle, its centre painted, its corner not.
func ExampleDrawing_Picture() {
	icon := []byte(`<svg viewBox="0 0 16 16"><circle cx="8" cy="8" r="6" fill="#3366cc"/></svg>`)
	drawing, err := svg.Read(icon)
	if err != nil {
		fmt.Println(err)
		return
	}
	picture := drawing.Picture(32, 32)
	fmt.Println(picture.Pixels.NRGBAAt(16, 16), picture.Pixels.NRGBAAt(1, 1).A)
	// Output: {51 102 204 255} 0
}

// ExampleRead reads icons from anywhere: one that is not SVG at all gives no drawing, and one
// whose path breaks off midway is still drawn as far as it could be read, as a browser draws it.
// The program tells the two apart by their codes.
func ExampleRead() {
	for _, source := range []string{
		`<html><body>not an icon</body></html>`,
		`<svg viewBox="0 0 16 16"><path d="M 2 2 H 14 V 14 H 2 Z L oops" fill="#3366cc"/></svg>`,
	} {
		drawing, err := svg.Read([]byte(source))
		switch {
		case errors.Is(err, svg.NotAnSVG):
			fmt.Println("not an icon")
		case errors.Is(err, svg.BadPath):
			picture := drawing.Picture(16, 16)
			fmt.Println("drawn as far as it reads:", picture.Pixels.NRGBAAt(8, 8))
		}
	}
	// Output:
	// not an icon
	// drawn as far as it reads: {51 102 204 255}
}
