package opengl

import "testing"

// Hunter q, round 48: what a picture drawn two ways costs, counted, not only that later frames
// cost nothing.

// A picture smooth on one quad and sharp on another is two textures, each uploaded and sampled once
// on the first frame: a store that kept one texture for both, or never counted, would also set
// nothing on later frames.
func TestAPictureDrawnTwoWaysIsTwoTexturesEachSampledOnce(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	for range 3 {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	store := renderer.textures
	if len(store.bySampling) != 2 || store.uploads != 2 || store.samplings != 2 {
		test.Errorf("three frames of one picture drawn two ways: %d textures, %d uploads, %d samplings; want 2 of each",
			len(store.bySampling), store.uploads, store.samplings)
	}
}
