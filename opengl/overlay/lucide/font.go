//go:build !smallfonts && !ownicons

package lucide

import _ "embed" // the font

//go:embed lucide.ttf
var font []byte

// built tells whether the font holds an icon: the whole font holds every one in the table.
func built(string) bool { return true }
