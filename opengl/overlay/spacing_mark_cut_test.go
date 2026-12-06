package overlay

import "testing"

// A vowel sign that takes room of its own (a spacing mark, as Devanagari's ा) belongs to the
// consonant before it: "का" is one syllable, and cutting between the two changes the word ("का"
// becomes "क"). fitText promises to cut only between grapheme clusters, and Unicode keeps a
// spacing mark in its letter's cluster as it keeps an accent. With Noto Sans Devanagari among
// the system's fonts, as on Android, "काका" fitted into 23 pixels at size 13 comes out "क…".
func TestATextIsNeverCutBeforeAVowelSignThatTakesRoom(test *testing.T) {
	test.Skip("hunter: fitText cuts a Devanagari syllable before its spacing vowel sign, startsCluster only keeps Mn and Me marks (severity 2, pre-existing)")
	syllable := []rune("का") // the consonant ka, then the vowel sign aa (U+093E, a spacing mark)
	if startsCluster(syllable, 1, 0) {
		test.Fatalf("a text may be cut between %U and its vowel sign %U", syllable[0], syllable[1])
	}
}
