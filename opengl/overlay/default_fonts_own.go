//go:build ownfonts

package overlay

// defaultFonts are none: built with the ownfonts tag, the program brings its fonts in Fonts (an
// Android phone's Roboto, say), and the 457 KB of the Go fonts stay out of it. A face it leaves
// empty is drawn with its Regular. Lucide is built in still, unless the ownicons tag leaves it out.
var defaultFonts = fontFiles{}
