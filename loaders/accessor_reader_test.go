package loaders

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Hunter q, round 87: the faster accessor reader against reading one component at a time.

// readElementOneByOne is how elements were read before floats got a path of their own: each
// component through readComponent, at its own place.
func readElementOneByOne(values *accessorBytes, element int, into []float32) {
	for component := range values.components {
		into[component] = readComponent(values.at(element, component), values.ComponentType, values.Normalized)
	}
}

// Every component type, normalized or not, from one to sixteen components, packed or strided
// (odd strides too), from any offset, reads the same bits as one component at a time.
func TestReadingAnElementGivesTheBitsOfReadingEachComponent(test *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	const elements = 7
	for componentType, valueSize := range bytesPerComponent {
		for _, components := range []int{1, 2, 3, 4, 9, 16} {
			for _, normalized := range []bool{false, true} {
				for _, extraStride := range []int{0, 1, 3, 8} {
					stride := components*valueSize + extraStride
					start := random.IntN(5)
					data := make([]byte, start+elements*stride+components*valueSize)
					for index := range data {
						data[index] = byte(random.UintN(256))
					}
					values := accessorBytes{data: data, start: start, stride: stride, components: components, valueSize: valueSize}
					values.ComponentType, values.Normalized = componentType, normalized
					fast, slow := make([]float32, components), make([]float32, components)
					for element := range elements {
						values.readElement(element, fast)
						readElementOneByOne(&values, element, slow)
						for component := range components {
							if math.Float32bits(fast[component]) != math.Float32bits(slow[component]) {
								test.Fatalf("type %d, %d components, normalized %v, stride %d: element %d component %d reads %v, one by one %v",
									componentType, components, normalized, stride, element, component, fast[component], slow[component])
							}
						}
					}
				}
			}
		}
	}
}
