package colourfont

import (
	"encoding/binary"
	"math"

	"github.com/akrck02/go-renderer/failure"
)

// characterMap finds a character's glyph: a font's cmap subtable of format 12 (every plane) or 4
// (the first plane).
type characterMap struct {
	groups   []byte // format 12: groups of 12 bytes, sorted
	segments []byte // format 4: the whole subtable
}

func parseCharacterMap(table []byte) (characterMap, error) {
	if len(table) < 4 {
		return characterMap{}, failure.Wrap(invalid, "no cmap", nil)
	}
	count := int(binary.BigEndian.Uint16(table[2:]))
	var found characterMap
	for index := range count {
		record := 4 + 8*index
		if record+8 > len(table) {
			break
		}
		platform, encoding := binary.BigEndian.Uint16(table[record:]), binary.BigEndian.Uint16(table[record+2:])
		offset := uint64(binary.BigEndian.Uint32(table[record+4:]))
		if !fits(table, offset, 4) || !(platform == 3 || platform == 0) {
			continue
		}
		subtable := table[offset:]
		switch binary.BigEndian.Uint16(subtable) {
		case 12:
			if len(subtable) < 16 {
				continue
			}
			const headerSize, groupSize = 16, 12
			groups := uint64(binary.BigEndian.Uint32(subtable[12:]))
			if fits(subtable, headerSize, groupSize*groups) {
				found.groups = subtable[headerSize : headerSize+groupSize*groups]
			}
		case 4:
			if encoding == 1 || platform == 0 {
				found.segments = subtable
			}
		}
	}
	if found.groups == nil && found.segments == nil {
		return characterMap{}, failure.Wrap(invalid, "no Unicode cmap of format 12 or 4", nil)
	}
	return found, nil
}

// glyph is a character's glyph, or 0 when the font has none.
func (characters characterMap) glyph(character rune) uint16 {
	if characters.groups != nil {
		return groupGlyph(characters.groups, uint32(character))
	}
	if character > 0xffff {
		return 0
	}
	return segmentGlyph(characters.segments, uint16(character))
}

// groupGlyph searches format 12's sorted groups: a run of characters and its first glyph.
func groupGlyph(groups []byte, character uint32) uint16 {
	low, high := 0, len(groups)/12-1
	for low <= high {
		middle := (low + high) / 2
		group := groups[12*middle:]
		start, end := binary.BigEndian.Uint32(group), binary.BigEndian.Uint32(group[4:])
		switch {
		case character < start:
			high = middle - 1
		case character > end:
			low = middle + 1
		default:
			return glyphInGroup(binary.BigEndian.Uint32(group[8:]), character-start)
		}
	}
	return 0
}

// glyphInGroup is the glyph a format 12 group gives the character at a place in its run, from its
// first glyph, or 0 past the last glyph there is (glyphs are 16-bit).
func glyphInGroup(first, place uint32) uint16 {
	glyph := uint64(first) + uint64(place)
	if glyph > math.MaxUint16 {
		return 0
	}
	return uint16(glyph)
}

// segmentGlyph reads format 4: segments of characters, each with a delta or a range of glyphs.
func segmentGlyph(subtable []byte, character uint16) uint16 {
	if len(subtable) < 14 {
		return 0
	}
	segments := int(binary.BigEndian.Uint16(subtable[6:])) / 2
	ends := 14
	starts := ends + 2*segments + 2
	deltas := starts + 2*segments
	ranges := deltas + 2*segments
	if ranges+2*segments > len(subtable) {
		return 0
	}
	for segment := range segments {
		end := binary.BigEndian.Uint16(subtable[ends+2*segment:])
		if character > end {
			continue
		}
		start := binary.BigEndian.Uint16(subtable[starts+2*segment:])
		if character < start {
			return 0
		}
		delta := binary.BigEndian.Uint16(subtable[deltas+2*segment:])
		rangeOffset := int(binary.BigEndian.Uint16(subtable[ranges+2*segment:]))
		if rangeOffset == 0 {
			return character + delta
		}
		at := ranges + 2*segment + rangeOffset + 2*int(character-start)
		if at+2 > len(subtable) {
			return 0
		}
		glyph := binary.BigEndian.Uint16(subtable[at:])
		if glyph == 0 {
			return 0
		}
		return glyph + delta
	}
	return 0
}
