package scene

import "testing"

// A program makes a variant by copying a mesh already drawn and giving it a shape of its own. The
// copy carries the original's GPU handles, which hold the original's shape; ClearDirty, which a
// backend calls before it reads them, drops them from the copy and keeps them on the original.
func TestACopiedMeshStartsWithoutTheOriginalsHandles(test *testing.T) {
	original := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}}
	original.ClearDirty()
	handles := new(int)
	original.GPU = handles
	variant := *original
	variant.Positions = []float32{0, 0, 0, 2, 0, 0, 0, 2, 0}
	variant.ClearDirty()
	original.ClearDirty()
	if variant.GPU != nil {
		test.Errorf("the variant kept the original's handles: %v", variant.GPU)
	}
	if original.GPU != handles {
		test.Errorf("the original lost its handles: %v", original.GPU)
	}
	variant.GPU = new(int)
	kept := variant.GPU
	variant.ClearDirty()
	if variant.GPU != kept {
		test.Error("the variant lost the handles made for it")
	}
}
