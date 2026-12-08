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

// A renderer's Release lets go of everything it holds, once: a second Release frees nothing again,
// since the memory may have gone to another renderer's textures or meshes since.
func TestReleasingTwiceLetsGoOfEverythingHeldOnce(test *testing.T) {
	held := map[string]*int{"harbour": new(int), "lighthouse": new(int), "pier": new(int)}
	var once releaseOnce
	freed := map[*int]int{}
	for range 2 {
		if once.first() {
			letGoOfAll(held, func(kept *int) { freed[kept]++ })
		}
	}
	if len(freed) != 3 || len(held) != 0 {
		test.Errorf("%d of 3 things were freed, and %d are still held", len(freed), len(held))
	}
	for _, times := range freed {
		if times != 1 {
			test.Errorf("a thing was freed %d times, want once", times)
		}
	}
}
