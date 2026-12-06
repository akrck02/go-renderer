package keyreading

import "testing"

// Android takes more dead-key accents than the grave-to-ogonek run (its sAccentToCombining, here
// androidAccents), and its own text fields compose any of them with NFC (getDeadChar): a dead
// macron below then b is ḇ, a Greek smooth or rough breathing then α is ἀ or ἁ. A layout that
// declares one of those dead keys should type the same letter here.
func TestEveryAccentAndroidTakesComposesAsAndroidsOwnFieldsDo(test *testing.T) {
	for _, each := range []struct {
		name string
		keys []int32
		want string
	}{
		{"a dead macron below then b", []int32{deadKey(0x2cd), 'b'}, "ḇ"},
		{"a dead smooth breathing then alpha", []int32{deadKey(0x1fbd), 'α'}, "ἀ"},
		{"a dead rough breathing then alpha", []int32{deadKey(0x2bd), 'α'}, "ἁ"},
	} {
		if got := typedAll(each.keys...); got != each.want {
			test.Errorf("%s typed %q, want %q", each.name, got, each.want)
		}
	}
}
