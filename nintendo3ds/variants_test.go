package nintendo3ds

import "testing"

func TestTheLeastRecentlyDrawnVariantIsTheOneReplaced(test *testing.T) {
	variants := []bakedVariant{{lastUsed: 9}, {lastUsed: 3}, {lastUsed: 7}, {lastUsed: 5}}
	if got := placeFor(variants, false); got != 1 {
		test.Fatalf("got %d, want 1", got)
	}
	if got := placeFor(variants[:3], false); got != -1 {
		test.Fatalf("with room, got %d, want -1: a new one is added", got)
	}
}

func TestBakesUnderLampsKeepAPlaceForEachNode(test *testing.T) {
	variants := []bakedVariant{{lastUsed: 9}, {lastUsed: 3}, {lastUsed: 7}, {lastUsed: 5}}
	for range 10 {
		variants = append(variants, bakedVariant{key: bakeKey{lamps: lampKey{count: 1}}, lastUsed: 1})
	}
	if got := placeFor(variants, true); got != -1 {
		test.Fatalf("the eleventh crate under a lamp replaces bake %d; wanted a place of its own", got)
	}
	if got := placeFor(variants, false); got != 1 {
		test.Fatalf("a new turn replaces bake %d; wanted the oldest without lamps, 1", got)
	}
}
