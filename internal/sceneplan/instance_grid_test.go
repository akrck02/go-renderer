package sceneplan

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

var unitBox = box{graphics.Vector{-0.5, 0, -0.5, 1}, graphics.Vector{0.5, 1, 0.5, 1}}

func forest(count int) *scene.Instances {
	random := rand.New(rand.NewSource(1))
	instances := &scene.Instances{}
	for range count {
		position := graphics.Vector{random.Float32() * 100, 0, random.Float32() * 100, 0}
		instances.Transforms = append(instances.Transforms, graphics.Translate(position))
	}
	return instances
}

func TestAnInstanceGridKeepsEveryInstanceOnce(test *testing.T) {
	instances := forest(5000)
	grid := buildInstanceGrid(instances, unitBox)
	total := 0
	for _, cell := range grid.cells {
		total += cell.count
	}
	if total != 5000 || len(grid.packed) != 5000*FloatsPerInstance {
		test.Fatalf("grid holds %d instances", total)
	}
	for instance, transform := range instances.Transforms {
		if unpackTransform(grid.packed, grid.slots[instance]) != transform {
			test.Fatalf("instance %d is not in its slot", instance)
		}
	}
}

func TestAnUpdatedInstanceMovesAndWidensItsCell(test *testing.T) {
	instances := forest(5000)
	grid := buildInstanceGrid(instances, unitBox)
	instances.Transforms[42] = graphics.Translate(graphics.Vector{500, 0, 500, 0})
	cell := grid.updateInstance(instances, 42, unitBox)
	if unpackTransform(grid.packed, grid.slots[42]) != instances.Transforms[42] {
		test.Fatalf("the packed instance was not updated")
	}
	if grid.cells[cell].bounds.maximum[0] < 500 {
		test.Fatalf("the cell box should grow to contain the moved instance")
	}
}

// Compares preparing 87,000 instances again with updating 1,000 of them.
func BenchmarkRebuildGrid(benchmark *testing.B) {
	instances := forest(87000)
	for benchmark.Loop() {
		buildInstanceGrid(instances, unitBox)
	}
}

func BenchmarkUpdateThousandInstances(benchmark *testing.B) {
	instances := forest(87000)
	grid := buildInstanceGrid(instances, unitBox)
	for benchmark.Loop() {
		for instance := range 1000 {
			grid.updateInstance(instances, instance*87, unitBox)
		}
	}
}

// isFiniteBox tells whether every corner of a box is a number and not infinite.
func isFiniteBox(bounds box) bool {
	for axis := range 3 {
		for _, value := range []float32{bounds.minimum[axis], bounds.maximum[axis]} {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return false
			}
		}
	}
	return true
}

// The lights leave out one whose place is not a number (45bed95) and the scene's bounds a point
// that is not one: a broken instance must not take the good ones with it. The grid measures each
// cell by its instances; with min and max, which carry a NaN on, one instance at NaN makes the
// area of every origin NaN, puts every instance in one cell, and gives that cell a NaN box and a
// NaN size. A NaN box passes every frustum test and a NaN size picks the finest level: the whole
// forest is drawn at full detail, culled never, for one broken tree, a frame a small GPU cannot
// afford.
func TestOneInstanceAtNaNLeavesTheOthersCellsMeasured(test *testing.T) {
	instances := forest(5000)
	notANumber := float32(math.NaN())
	instances.Transforms[0] = graphics.Translate(graphics.Vector{notANumber, 0, notANumber, 0})
	grid := buildInstanceGrid(instances, unitBox)
	for instance := 1; instance < len(instances.Transforms); instance++ {
		if cell := grid.cells[grid.cellOf[instance]]; !isFiniteBox(cell.bounds) {
			test.Fatalf("instance %d, a good one, is in a cell measured %v to %v (of %d cells)",
				instance, cell.bounds.minimum, cell.bounds.maximum, len(grid.cells))
		}
	}
}

// One instance at NaN does not change how the others are grouped: they are spread over the cells
// they would be in without it, so each can still be culled and given its own level of detail.
func TestOneInstanceAtNaNLeavesTheOthersInTheirCells(test *testing.T) {
	instances := forest(5000)
	whole := buildInstanceGrid(instances, unitBox)
	notANumber := float32(math.NaN())
	instances.Transforms[0] = graphics.Translate(graphics.Vector{notANumber, 0, notANumber, 0})
	broken := buildInstanceGrid(instances, unitBox)
	if len(broken.cells) < len(whole.cells)-1 {
		test.Fatalf("with one instance at NaN the forest is in %d cells, without it %d", len(broken.cells), len(whole.cells))
	}
}
