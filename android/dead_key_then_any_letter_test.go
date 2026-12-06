package android

import "testing"

// On English (US), International, the apostrophe and Shift with it are dead keys, so every
// apostrophe and quote a person types waits for the next key. A letter Unicode has no accented
// form of keeps the accent Android named the key by in front of it, as Android's own fields write
// it (getDeadChar gives nothing, and the waiting apostrophe stays): "don't" and a quoted "Tea" are
// typed with an apostrophe and a quote, not with an acute and a diaeresis.
func TestADeadKeyBeforeALetterItDoesNotGoOnIsTheAccentAndroidNamedIt(test *testing.T) {
	test.Skip("hunter: a dead key before a letter it cannot go on types the spacing accent, not the accent Android named the key by: US International types n´t and ¨T (severity 2, pre-existing)")
	for _, each := range []struct {
		name string
		keys []int32
		want string
	}{
		{"an apostrophe then t", []int32{'n', deadKey('\''), 't'}, "n't"},
		{"Shift and apostrophe then T", []int32{deadKey('"'), 'T'}, "\"T"},
	} {
		if got := typedAll(each.keys...); got != each.want {
			test.Errorf("%s typed %q, want %q", each.name, got, each.want)
		}
	}
}
