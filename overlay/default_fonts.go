//go:build !smallfonts && !ownfonts

package overlay

import (
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
)

// defaultFonts are the whole Go fonts, every character they draw. Building with the smallfonts tag
// swaps them for their Latin-1 part (default_fonts_small.go), for a download that must be small.
var defaultFonts = fontFiles{regular: goregular.TTF, medium: gomedium.TTF, bold: gobold.TTF, mono: gomonobold.TTF}
