//go:build ownicons

package lucide

// font is none: built with the ownicons tag, a program that draws icons gives lucide.ttf, or a
// part of it, in the overlay's Fonts.Icons.
var font []byte

// built tells whether the font holds an icon: the one the program gives may hold any of them.
func built(string) bool { return true }
