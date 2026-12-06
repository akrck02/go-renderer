//go:build ownfonts

package overlay

// defaultFonts are none: built with the ownfonts tag, the program brings its fonts in Fonts (an
// Android phone's Roboto, say), and the 1.4 MB of the Go fonts and Lucide stay out of it. A face
// it leaves empty is drawn with its Regular.
var defaultFonts = fontFiles{}
