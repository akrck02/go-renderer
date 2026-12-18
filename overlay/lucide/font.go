//go:build !smallfonts && !ownicons

package lucide

import _ "embed" // the font

//go:embed lucide.ttf
var font []byte
