package overlay

import (
	"sync"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 93: measurers on several goroutines share the system's fonts.

// TestMeasurersOnSeveralGoroutinesShareTheSystemFontsSafely measures, from four goroutines at once,
// each with its own Measurer, characters the Go fonts lack, so every one looks in the system's
// fonts and colour emoji, which all measurers share: an interface library may lay out its windows
// on goroutines of their own. Run under -race it proves the sharing is locked; without it, it
// proves every goroutine measures the same widths.
func TestMeasurersOnSeveralGoroutinesShareTheSystemFontsSafely(test *testing.T) {
	const goroutines, rounds = 4, 20
	const text = "Harbour Ωμέγα жар 港口 😀🚲 ok"
	widths := make([]float32, goroutines)
	var measuring sync.WaitGroup
	for index := range goroutines {
		measurer, err := NewMeasurer(Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		measuring.Go(func() {
			for round := range rounds {
				size := float32(10 + round%4)
				widths[index] = measurer.MeasureText(text, size, draw2d.Medium, 1).Width
			}
		})
	}
	measuring.Wait()
	for index, width := range widths {
		if width != widths[0] || width <= 0 {
			test.Errorf("goroutine %d measured %v, goroutine 0 %v", index, width, widths[0])
		}
	}
}
