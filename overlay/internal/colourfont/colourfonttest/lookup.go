package colourfonttest

import "encoding/binary"

// bitmapLookup is a CBLC table: its version and one strike of 8 pixels per em for glyphs 1 to
// glyphs, then the strike's index array and its one subtable.
func bitmapLookup(subtable []byte, glyphs int) []byte {
	big := binary.BigEndian
	lookup := make([]byte, 8+48+8)
	big.PutUint16(lookup, 3)
	big.PutUint32(lookup[4:], 1)
	strike := lookup[8:]
	big.PutUint32(strike, 56)
	big.PutUint32(strike[4:], uint32(8+len(subtable)))
	big.PutUint32(strike[8:], 1)
	big.PutUint16(strike[40:], 1)
	big.PutUint16(strike[42:], uint16(glyphs))
	strike[44], strike[45], strike[46] = 8, 8, 32
	array := lookup[56:]
	big.PutUint16(array, 1)
	big.PutUint16(array[2:], uint16(glyphs))
	big.PutUint32(array[4:], 8)
	return append(lookup, subtable...)
}

// indexSubtable is an index subtable of indexFormat over records, whose pictures are of
// imageFormat and start right after CBDT's version: its header, then its body.
func indexSubtable(indexFormat, imageFormat uint16, records [][]byte) []byte {
	big := binary.BigEndian
	subtable := big.AppendUint16(nil, indexFormat)
	subtable = big.AppendUint16(subtable, imageFormat)
	subtable = big.AppendUint32(subtable, 4)
	return append(subtable, indexBody(indexFormat, records)...)
}

// indexBody is the part of an index subtable that finds each glyph's picture, glyph 1 first:
//   - format 1: an offset of 4 bytes for each glyph and one for the end;
//   - format 2: the pictures' one size and their metrics;
//   - format 3: as format 1, offsets of 2 bytes;
//   - format 4: their count, then pairs of a glyph and its offset, and one for the end;
//   - format 5: the size and metrics, then the count of glyphs and each glyph.
func indexBody(indexFormat uint16, records [][]byte) []byte {
	big := binary.BigEndian
	starts := startsOf(records)
	var body []byte
	switch indexFormat {
	case 1:
		for _, start := range starts {
			body = big.AppendUint32(body, uint32(start))
		}
	case 3:
		for _, start := range starts {
			body = big.AppendUint16(body, uint16(start))
		}
	case 4:
		body = big.AppendUint32(body, uint32(len(records)))
		for index, start := range starts {
			body = big.AppendUint16(body, uint16((index+1)%(len(records)+1))) // the end's glyph is 0
			body = big.AppendUint16(body, uint16(start))
		}
	case 2, 5:
		body = append(big.AppendUint32(body, uint32(len(records[0]))), sharedMetrics...)
		if indexFormat == 5 {
			body = big.AppendUint32(body, uint32(len(records)))
			for index := range records {
				body = big.AppendUint16(body, uint16(index+1))
			}
		}
	}
	return body
}

// startsOf are where each record starts, after those before it, and where the last one ends.
func startsOf(records [][]byte) []int {
	starts := []int{0}
	for _, record := range records {
		starts = append(starts, starts[len(starts)-1]+len(record))
	}
	return starts
}
