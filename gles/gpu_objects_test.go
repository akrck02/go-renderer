package gles

import (
	"runtime"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 95: textures, framebuffers, programs and buffers a renderer makes, and whether
// it lets them go once nothing uses them.

// spareObjects is how many more objects a context may hold at the end than at the start of a
// test: what a frame made in between may still hold, not one per change.
const spareObjects = 4

// gpuCounter is a fake context that counts the objects made and deleted, of each kind.
type gpuCounter struct {
	*recorder
	made, deleted map[string]int
}

func newGPUCounter() *gpuCounter {
	return &gpuCounter{recorder: newRecorder(), made: map[string]int{}, deleted: map[string]int{}}
}

func (counter *gpuCounter) CreateTexture() Texture {
	counter.made["texture"]++
	return counter.recorder.CreateTexture()
}

func (counter *gpuCounter) DeleteTexture(Texture) { counter.deleted["texture"]++ }

func (counter *gpuCounter) CreateFramebuffer() Framebuffer {
	counter.made["framebuffer"]++
	return counter.recorder.CreateFramebuffer()
}

func (counter *gpuCounter) DeleteFramebuffer(Framebuffer) { counter.deleted["framebuffer"]++ }

func (counter *gpuCounter) CreateProgram() Program {
	counter.made["program"]++
	return counter.recorder.CreateProgram()
}

func (counter *gpuCounter) DeleteProgram(Program) { counter.deleted["program"]++ }

func (counter *gpuCounter) CreateBuffer() Buffer {
	counter.made["buffer"]++
	return counter.recorder.CreateBuffer()
}

func (counter *gpuCounter) DeleteBuffer(Buffer) { counter.deleted["buffer"]++ }

// live is how many objects of a kind the context holds.
func (counter *gpuCounter) live(kind string) int { return counter.made[kind] - counter.deleted[kind] }

// liveObjects is how many programs, textures and buffers the context holds.
func liveObjects(counter *gpuCounter) int {
	return counter.live("program") + counter.live("texture") + counter.live("buffer")
}

// cleanupWait is the longest collect waits for the collector's cleanups to run.
const cleanupWait = 5 * time.Second

// collect runs the collector until what nothing refers to is gone, as a long-running program's
// would have, and waits for the cleanups it queued (which run on a goroutine of their own): a
// marker let go of with the rest tells when they have run.
func collect() {
	ran := make(chan struct{})
	marker := new([16]byte)
	runtime.AddCleanup(marker, func(ran chan struct{}) { close(ran) }, ran)
	marker = nil
	runtime.GC()
	runtime.GC()
	select {
	case <-ran:
	case <-time.After(cleanupWait):
	}
	runtime.Gosched() // cleanups queued alongside the marker's may run on another goroutine
	_ = marker
}

// A program that gives a material a new picture again and again (a video, a minimap drawn each
// second, a texture the user picks) keeps one texture on the GPU, not one for each picture it
// let go of.
func TestAMaterialGivenNewPicturesKeepsOneTextureOnTheGPU(test *testing.T) {
	const pictures = 50
	counter := newGPUCounter()
	renderer, err := NewSceneRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	material := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(material, []float32{0, 0, 1, 0, 0, 1})}
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	before := counter.live("texture")
	for range pictures {
		material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}
		renderer.Draw(world, lens, 640, 480)
	}
	collect()
	renderer.Draw(world, lens, 640, 480)
	if grown := counter.live("texture") - before; grown > spareObjects {
		test.Errorf("after %d new pictures the context holds %d more textures than with the first", pictures, grown)
	}
}

// A window resized again and again, its panels blurring what is behind them, keeps one set of
// the blur's textures and framebuffers: each size's are deleted when the next is made.
func TestAWindowResizedManyTimesKeepsOneSetOfBlurTargets(test *testing.T) {
	const sizes = 20
	counter := newGPUCounter()
	renderer, err := NewFlatRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var list draw2d.List
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	renderer.Draw(&list, draw2d.MustHex("#202020"), 800, 600, 1)
	textures, framebuffers := counter.live("texture"), counter.live("framebuffer")
	if counter.made["framebuffer"] == 0 {
		test.Fatal("the backdrop made no framebuffer: the frame did not blur")
	}
	for size := range sizes {
		renderer.Draw(&list, draw2d.MustHex("#202020"), 400+30*size, 300+20*size, 1)
	}
	renderer.Draw(&list, draw2d.MustHex("#202020"), 800, 600, 1)
	if counter.live("texture") > textures || counter.live("framebuffer") > framebuffers {
		test.Errorf("after %d sizes the context holds %d textures and %d framebuffers, %d and %d at first",
			sizes, counter.live("texture"), counter.live("framebuffer"), textures, framebuffers)
	}
}

// A renderer made and let go of on a context that lives on (a page that swaps its scene for a
// flat view, a program that makes its renderer again with other fonts) leaves nothing on the
// context once released (Release): its programs, atlas textures, buffers and blur targets are
// deleted. Before, neither renderer had a way to let them go.
func TestARendererLetGoOfLeavesNothingOnTheContext(test *testing.T) {
	const renderers = 10
	counter := newGPUCounter()
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(&scene.Material{}, nil)}
	_, _, lens := newTexturedScene(test)
	drawOnce := func() {
		renderer, err := NewSceneRenderer(counter, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Draw(world, lens, 640, 480)
		renderer.Release()
	}
	drawOnce()
	collect()
	before := liveObjects(counter)
	for range renderers {
		drawOnce()
	}
	collect()
	drawOnce()
	// the last renderer may still be held: at most one renderer's objects more than at first
	if after := liveObjects(counter); after > 2*before+spareObjects {
		test.Errorf("after %d renderers were let go of the context holds %d objects, %d with one", renderers, after, before)
	}
}
