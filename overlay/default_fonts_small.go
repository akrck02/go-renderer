//go:build smallfonts && !ownfonts

package overlay

import _ "embed" // the cut fonts

// The Go fonts cut to Latin-1 and the few signs interfaces use (arrows, dashes, the ellipsis that
// ends a text cut short), by smallfonts/cut.go: about an eighth of their size. A character they lack is looked for in the
// system's fonts, as any other is; in a browser, it is drawn as a question mark.
var (
	//go:embed smallfonts/Go-Regular.ttf
	smallRegular []byte
	//go:embed smallfonts/Go-Medium.ttf
	smallMedium []byte
	//go:embed smallfonts/Go-Bold.ttf
	smallBold []byte
	//go:embed smallfonts/Go-Mono-Bold.ttf
	smallMono []byte
)

// defaultFonts, built with the smallfonts tag, are the Go fonts' Latin-1 part.
var defaultFonts = fontFiles{regular: smallRegular, medium: smallMedium, bold: smallBold, mono: smallMono}
