//go:build smallfonts && !ownicons

package lucide

import _ "embed" // the cut font

// font is lucide.ttf cut to SmallIcons by ../smallfonts/cut.go.
//
//go:embed lucide-small.ttf
var font []byte
