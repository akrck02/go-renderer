package overlay

import "golang.org/x/image/font"

// asciiCharacters is how many characters a lineFace keeps: the ASCII ones, in which most of an
// interface's text is written.
const asciiCharacters = 128

// lineFace is what a face at a size keeps for the lines written in it, looked up once a line
// rather than once a character: the face itself, and for each ASCII character asked about its
// own glyph's advance (and whether the face has one) and its atlas entry. Painting text was
// mostly map lookups and font searches per character before these were kept.
type lineFace struct {
	name faceName
	size int
	face font.Face // nil for the icon font, when there is none

	measured [asciiCharacters]bool // whether own and advance were asked of the font
	own      [asciiCharacters]bool
	advance  [asciiCharacters]float32 // pixels

	// placed are the atlas entries, made when the face is first drawn in: a Measurer, which
	// never draws, keeps none
	placed *placedGlyphs
}

// placedGlyphs are a face's ASCII glyphs' atlas entries, for the characters drawn.
type placedGlyphs struct {
	// emptied is the atlas's count of times it was emptied when the entries were kept: they
	// are stale once it changes. A painter's fonts draw into its one atlas.
	emptied int
	known   [asciiCharacters]bool
	entries [asciiCharacters]Entry
}

// lineFace returns what a face at a size keeps, for a line of text written in it.
func (loaded *fonts) lineFace(name faceName, size int) *lineFace {
	key := faceKey{name, size}
	if line, found := loaded.lines[key]; found {
		return line
	}
	line := &lineFace{name: name, size: size, face: loaded.face(name, size)}
	loaded.lines[key] = line
	return line
}

// ownAdvance is ownAdvance in the line's face, kept for an ASCII character.
func (line *lineFace) ownAdvance(character rune) (float32, bool) {
	if character < 0 || character >= asciiCharacters {
		return ownAdvance(line.face, character)
	}
	if !line.measured[character] {
		line.advance[character], line.own[character] = ownAdvance(line.face, character)
		line.measured[character] = true
	}
	return line.advance[character], line.own[character]
}

// glyph is the atlas entry of a character in the line's face, drawing it into the atlas the
// first time, as Atlas.glyph does. What was kept is let go when the atlas has been emptied since;
// a character outside ASCII is looked up in the atlas itself.
func (line *lineFace) glyph(atlas *Atlas, loaded *fonts, character rune) Entry {
	if character < 0 || character >= asciiCharacters {
		return atlas.glyph(loaded, line.name, line.size, character)
	}
	if line.placed == nil {
		line.placed = &placedGlyphs{emptied: atlas.emptied}
	}
	placed := line.placed
	if placed.emptied != atlas.emptied {
		placed.known, placed.emptied = [asciiCharacters]bool{}, atlas.emptied
	}
	if !placed.known[character] {
		placed.entries[character] = atlas.glyph(loaded, line.name, line.size, character)
		placed.known[character] = true
	}
	return placed.entries[character]
}
