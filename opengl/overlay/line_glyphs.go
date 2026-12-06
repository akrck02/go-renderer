package overlay

// asciiCharacters is how many characters lineGlyphs keeps for a face and size: the ASCII ones, in
// which most of an interface's text is written.
const asciiCharacters = 128

// keptLineFaces is how many faces and sizes the cache keeps at once. An interface writes in a few;
// a zoom passing through many sizes takes the slots in turn, so the cache never grows.
const keptLineFaces = 8

// lineGlyphs are the atlas entries of a face's ASCII characters at one size, kept in an array, so
// a line of text finds each of its glyphs with an index rather than by hashing a key into the
// atlas's map, which was a quarter of painting a frame of text.
type lineGlyphs struct {
	face    faceKey
	emptied int // the atlas's count of times it was emptied, when these were kept
	known   [asciiCharacters]bool
	entries [asciiCharacters]Entry
}

// lineGlyphCache holds the lineGlyphs of the faces and sizes lines were last written in.
type lineGlyphCache struct {
	slots [keptLineFaces]*lineGlyphs
	next  int // the slot a face and size not kept takes, the oldest taken
}

// glyphsFor returns the kept glyphs of a face at a size, taking a slot for them when they are not
// kept. A slot is allocated once; later faces reuse it.
func (cache *lineGlyphCache) glyphsFor(name faceName, size int) *lineGlyphs {
	key := faceKey{name, size}
	for _, glyphs := range cache.slots {
		if glyphs != nil && glyphs.face == key {
			return glyphs
		}
	}
	glyphs := cache.slots[cache.next]
	if glyphs == nil {
		glyphs = &lineGlyphs{}
		cache.slots[cache.next] = glyphs
	}
	glyphs.face, glyphs.known = key, [asciiCharacters]bool{}
	cache.next = (cache.next + 1) % keptLineFaces
	return glyphs
}

// entry is the atlas entry of a character in these glyphs' face and size, drawing it into the
// atlas the first time, as Atlas.glyph does. What was kept is let go when the atlas has been
// emptied since; a character outside ASCII is looked up in the atlas itself.
func (glyphs *lineGlyphs) entry(atlas *Atlas, loaded *fonts, character rune) Entry {
	if character < 0 || character >= asciiCharacters {
		return atlas.glyph(loaded, glyphs.face.name, glyphs.face.size, character)
	}
	if glyphs.emptied != atlas.emptied {
		glyphs.known, glyphs.emptied = [asciiCharacters]bool{}, atlas.emptied
	}
	if !glyphs.known[character] {
		glyphs.entries[character] = atlas.glyph(loaded, glyphs.face.name, glyphs.face.size, character)
		glyphs.known[character] = true
	}
	return glyphs.entries[character]
}
