package handles

import (
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/scene"
)

// A frame that only draws binds nothing again: a texture uploaded and bound has nothing to do
// until another is bound, or its picture changes and must be uploaded again.
func TestATextureIsBoundAgainOnlyAfterAnotherOrAChange(test *testing.T) {
	textures := NewTextures(func(int) {})
	texture := &scene.Texture{Picture: draw2d.NewBlankImage(4, 4)}
	if uploaded, _, _ := textures.Find(texture); uploaded != nil {
		test.Fatal("a texture never drawn was found")
	}
	uploaded := textures.Add(texture, 1)
	uploaded.Version = texture.Picture.Version()
	textures.SetBound(texture)
	if _, current, bound := textures.Find(texture); !current || !bound {
		test.Errorf("a texture just uploaded and bound: current %v, bound %v", current, bound)
	}
	textures.ForgetBound()
	if _, current, bound := textures.Find(texture); !current || bound {
		test.Errorf("after a new frame began: current %v, bound %v; want current and not bound", current, bound)
	}
	textures.SetBound(texture)
	texture.Picture.Changed()
	if _, current, bound := textures.Find(texture); current || bound {
		test.Errorf("a changed picture: current %v, bound %v; want neither", current, bound)
	}
}

// A texture holds its sampling (how it is wrapped and filtered), so one picture drawn smooth and
// sharp is two textures, each found by its own sampling.
func TestAPictureSampledTwoWaysIsTwoTextures(test *testing.T) {
	textures := NewTextures(func(int) {})
	picture := draw2d.NewBlankImage(4, 4)
	smooth, sharp := &scene.Texture{Picture: picture}, &scene.Texture{Picture: picture, Sharp: true}
	textures.Add(smooth, 1)
	textures.Add(sharp, 2)
	first, _, _ := textures.Find(smooth)
	second, _, _ := textures.Find(sharp)
	if textures.Len() != 2 || first.Handle != 1 || second.Handle != 2 {
		test.Errorf("kept %d textures, found %v and %v; want 2, handles 1 and 2", textures.Len(), first, second)
	}
}

// A material given a new picture every second would fill the GPU with the old ones: the textures
// of a picture the program let go of are deleted, every sampling of it, and the picture is told.
func TestThePicturesLetGoOfHaveTheirTexturesDeleted(test *testing.T) {
	collectortest.Settle(test)
	var deleted []int
	textures := NewTextures(func(handle int) { deleted = append(deleted, handle) })
	kept := &scene.Texture{Picture: draw2d.NewBlankImage(4, 4)}
	textures.Add(kept, 1)
	addTwoSamplingsOfAPictureLetGo(textures)
	var letGo []uint64
	collectortest.WaitFor(func() bool { return len(letGo) > 0 }, func() { letGo = append(letGo, textures.DeleteReleased()...) })
	slices.Sort(deleted)
	if !slices.Equal(deleted, []int{2, 3}) || len(letGo) != 1 || textures.Len() != 1 {
		test.Errorf("deleted %v, told %v, kept %d; want 2 and 3, one picture, one kept", deleted, letGo, textures.Len())
	}
	textures.DeleteAll()
	if !slices.Contains(deleted, 1) || textures.Len() != 0 {
		test.Errorf("DeleteAll left %d textures; deleted %v", textures.Len(), deleted)
	}
	runtime.KeepAlive(kept)
}

// addTwoSamplingsOfAPictureLetGo adds textures 2 and 3, a picture drawn two ways, and lets go of
// the picture.
func addTwoSamplingsOfAPictureLetGo(textures *Textures[int]) {
	picture := draw2d.NewBlankImage(4, 4)
	textures.Add(&scene.Texture{Picture: picture}, 2)
	textures.Add(&scene.Texture{Picture: picture, Sharp: true}, 3)
}

// A released renderer the program still holds never takes from its queue again, so DeleteAll lets
// the queue go, as Made's does: the IDs of pictures collected later must not pile up in it.
func TestDeleteAllLetsGoOfThePicturesQueue(test *testing.T) {
	textures := NewTextures(func(int) {})
	addTwoSamplingsOfAPictureLetGo(textures)
	queue := weak.Make(textures.released)
	textures.DeleteAll()
	if !collectortest.WaitFor(func() bool { return queue.Value() == nil }, func() {}) {
		test.Fatal("DeleteAll kept the queue that pictures collected later would fill")
	}
	if len(textures.released.handles) != 0 || len(textures.watched) != 0 {
		test.Errorf("after DeleteAll, %v are queued and %d pictures watched", textures.released.handles, len(textures.watched))
	}
}
