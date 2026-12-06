package grapheme

import "testing"

// Hunter q, round 226: Composed's table was widened "to every combining mark", but the generator
// keeps only non-spacing marks (Mn). NFC also composes a letter or vowel sign with a spacing mark
// (Mc): the two-part vowel signs of Bengali, Oriya, Tamil, Kannada, Malayalam, Sinhala, Balinese
// and others, 36 pairs in Unicode 15.1, which Composed leaves apart.

// Two-part vowel signs written as their two halves compose as NFC writes them: Bengali's ো is
// ে and া, Tamil's ொ is ெ and ா, Malayalam's ൊ is െ and ാ (UnicodeData.txt's canonical
// decompositions, none of them excluded from composition).
func TestASpacingVowelSignComposesAsNFCWritesIt(test *testing.T) {
	test.Skip("hunter: the composition table leaves out the 36 pairs whose second half is a spacing mark, as Bengali's ো (round 226)")
	cases := []struct{ first, second, composed rune }{
		{0x09C7, 0x09BE, 0x09CB}, // Bengali e + aa = o
		{0x0B47, 0x0B3E, 0x0B4B}, // Oriya e + aa = o
		{0x0BC6, 0x0BBE, 0x0BCA}, // Tamil e + aa = o
		{0x0B92, 0x0BD7, 0x0B94}, // Tamil letter o + au length mark = letter au
		{0x0CC6, 0x0CC2, 0x0CCA}, // Kannada e + uu = o
		{0x0D46, 0x0D3E, 0x0D4A}, // Malayalam e + aa = o
		{0x0DD9, 0x0DCF, 0x0DDC}, // Sinhala kombuva + aela-pilla = kombuva haa aela-pilla
		{0x1B05, 0x1B35, 0x1B06}, // Balinese a + tedung = aa
	}
	for _, pair := range cases {
		if composed, found := Composed(pair.first, pair.second); !found || composed != pair.composed {
			test.Errorf("%U and %U compose to %U in NFC; Composed gives %U, %v", pair.first, pair.second, pair.composed, composed, found)
		}
	}
}
