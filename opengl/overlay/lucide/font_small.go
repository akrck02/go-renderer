//go:build smallfonts && !ownicons

package lucide

import _ "embed" // the cut font

// font is lucide.ttf cut to SmallIcons by ../smallfonts/cut.go.
//
//go:embed lucide-small.ttf
var font []byte

// smallIcons holds SmallIcons, to look a name up in.
var smallIcons = func() map[string]bool {
	kept := make(map[string]bool, len(SmallIcons))
	for _, name := range SmallIcons {
		kept[name] = true
	}
	return kept
}()

// built tells whether the cut font holds an icon.
func built(name string) bool { return smallIcons[name] }
