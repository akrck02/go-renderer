package scene

import (
	"sync"
	"testing"
)

// Hunter q, round 93: built-in textures asked for from several goroutines at once, as loaders
// reading several files in parallel do.

// TestABuiltInTextureAskedForFromSeveralGoroutinesIsMadeOnce asks for every built-in texture from
// eight goroutines at once: each name must give one shared texture, as it does from one goroutine.
func TestABuiltInTextureAskedForFromSeveralGoroutinesIsMadeOnce(test *testing.T) {
	const goroutines = 8
	names := BuiltInTextureNames()
	got := make([][]*Texture, goroutines)
	var asking sync.WaitGroup
	for index := range goroutines {
		got[index] = make([]*Texture, len(names))
		asking.Go(func() {
			for position, name := range names {
				got[index][position], _ = BuiltInTexture(name) // every listed name is found
			}
		})
	}
	asking.Wait()
	for index := range goroutines {
		for position, name := range names {
			if got[index][position] == nil || got[index][position] != got[0][position] {
				test.Errorf("goroutine %d got another %q texture than goroutine 0", index, name)
			}
		}
	}
}
