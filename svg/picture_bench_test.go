package svg

import (
	"fmt"
	"testing"
)

// strokedIcon is an icon drawn as most sets draw them, 24 units a side, stroked 2 wide with round
// caps and joins: a circle, an arc, a rounded square and a few lines.
const strokedIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black"
 stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
 <circle cx="12" cy="12" r="10"/><path d="M8 14s1.5 2 4 2 4-2 4-2"/><rect x="7" y="7" width="3" height="3" rx="1"/>
 <path d="M15 8h2M9 18l6-12"/><circle cx="16" cy="9" r="1"/></svg>`

// filledIcon is the same icon filled: discs and a crescent.
const filledIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
 <path d="M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20zm0 2a8 8 0 1 1 0 16a8 8 0 1 1 0-16z"/>
 <circle cx="9" cy="10" r="1.5"/><circle cx="15" cy="10" r="1.5"/><path d="M7 14c2 4 8 4 10 0z"/></svg>`

// BenchmarkDrawingAnIcon draws each icon at the sizes an interface shows them.
func BenchmarkDrawingAnIcon(benchmark *testing.B) {
	for _, icon := range []struct{ name, source string }{{"stroked", strokedIcon}, {"filled", filledIcon}} {
		drawing, err := Read([]byte(icon.source))
		if err != nil {
			benchmark.Fatal(err)
		}
		for _, side := range []int{24, 48, 96} {
			benchmark.Run(fmt.Sprintf("%s/%d", icon.name, side), func(benchmark *testing.B) {
				for benchmark.Loop() {
					drawing.Picture(side, side)
				}
			})
		}
	}
}
