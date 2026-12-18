package sceneplan

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

func TestTheMergingStoreRewritesAnInstanceInPlace(test *testing.T) {
	store := MergingStore{}
	packed := make([]float32, 2*20)
	packed[20] = 7
	handle := store.FillBatch(nil, nil, packed)
	replacement := make([]float32, 20)
	replacement[0] = 9
	store.RewriteInstances(handle, 1, replacement)
	batch := handle.(*MergedBatch)
	if batch.packed[20] != 9 || len(batch.packed) != 40 {
		test.Fatalf("second instance starts with %v (length %d), want 9 (40)", batch.packed[20], len(batch.packed))
	}
}

func TestInstancesAreMergedIntoOneMesh(test *testing.T) {
	triangle := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Normals: []float32{0, 0, 1, 0, 0, 1, 0, 0, 1},
		Indices: []uint32{0, 1, 2}}
	packed := make([]float32, 2*FloatsPerInstance)
	first, second := graphics.Identity(), graphics.Translate(graphics.Vector{10, 0, 0, 0})
	copy(packed[0:16], first[:])
	copy(packed[16:20], []float32{1, 0, 0, 1}) // red
	copy(packed[20:36], second[:])
	copy(packed[36:40], []float32{0, 1, 0, 1}) // green
	merged := &scene.Mesh{}
	MergeInstances(merged, triangle, packed, 2)
	if merged.VertexCount() != 6 || len(merged.Indices) != 6 || merged.Indices[3] != 3 {
		test.Fatalf("vertices %d, indices %v: want two triangles, the second numbered after the first", merged.VertexCount(), merged.Indices)
	}
	if merged.Positions[9] != 10 || merged.Colors[0] != 1 || merged.Colors[13] != 1 {
		test.Fatalf("second copy starts at x %v; colours %v: want it moved by 10, red then green", merged.Positions[9], merged.Colors)
	}
}

func TestAMergedBatchIsMadeAgainOnlyWhenItChanges(test *testing.T) {
	triangle := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}}
	identity := graphics.Identity()
	packed := append(append([]float32{}, identity[:]...), 1, 1, 1, 1)
	store := MergingStore{}
	batch := store.FillBatch(nil, triangle, packed).(*MergedBatch)
	merged := batch.MergedFor(triangle, 1)[0]
	merged.Dirty = false // as if uploaded
	if batch.MergedFor(triangle, 1)[0].Dirty {
		test.Fatal("an unchanged batch was made again")
	}
	store.RewriteInstances(batch, 0, packed)
	if !batch.MergedFor(triangle, 1)[0].Dirty {
		test.Fatal("a rewritten batch should be made and uploaded again")
	}
}

// batchOf is a batch of count copies of mesh, each placed one unit further along x.
func batchOf(count int) *MergedBatch {
	packed := make([]float32, count*FloatsPerInstance)
	for copyIndex := range count {
		placed := graphics.Translate(graphics.Vector{float32(copyIndex), 0, 0, 0})
		copy(packed[copyIndex*FloatsPerInstance:], placed[:])
		copy(packed[copyIndex*FloatsPerInstance+16:], []float32{1, 1, 1, 1})
	}
	return &MergedBatch{packed: packed}
}

// meshOfVertices is a mesh of count vertices in triangles, the last one closed on vertex 0.
func meshOfVertices(count int) *scene.Mesh {
	mesh := &scene.Mesh{}
	for vertex := range count {
		mesh.Positions = append(mesh.Positions, float32(vertex), 0, 0)
		mesh.Normals = append(mesh.Normals, 0, 1, 0)
	}
	for vertex := 0; vertex+2 < count; vertex += 3 {
		mesh.Indices = append(mesh.Indices, uint32(vertex), uint32(vertex+1), uint32(vertex+2))
	}
	if count%3 != 0 {
		mesh.Indices = append(mesh.Indices, 0, uint32(count-2), uint32(count-1))
	}
	return mesh
}

// mergedShapes is the vertices of each merged mesh, and its largest index.
func mergedShapes(meshes []*scene.Mesh) (vertices []int, largest []uint32) {
	for _, merged := range meshes {
		vertices = append(vertices, merged.VertexCount())
		largest = append(largest, slices.Max(merged.Indices))
	}
	return vertices, largest
}

// Whole copies fill each merged mesh up to 65,535 vertices, so its indices end at 65,534, below
// the strip-ending 65,535: one copy more starts a second mesh, and a copy larger than the cap is
// a mesh of its own.
func TestMergedMeshesHoldWholeCopiesUpToTheCap(test *testing.T) {
	cases := []struct {
		name     string
		vertices int
		count    int
		want     []int
	}{
		{"21,845 triangles fill one mesh", 3, 21845, []int{65535}},
		{"one triangle more starts another", 3, 21846, []int{65535, 3}},
		{"two copies of 32,768 never share", 32768, 2, []int{32768, 32768}},
		{"a copy of 65,535 is a mesh alone", 65535, 2, []int{65535, 65535}},
		{"a copy past the cap is a mesh alone", 70000, 2, []int{70000, 70000}},
		{"copies of 4,000 fill 16 a mesh", 4000, 17, []int{64000, 4000}},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			mesh := meshOfVertices(each.vertices)
			vertices, largest := mergedShapes(batchOf(each.count).MergedFor(mesh, each.count))
			if !slices.Equal(vertices, each.want) {
				test.Fatalf("merged meshes of %v vertices, want %v", vertices, each.want)
			}
			for index, top := range largest {
				if int(top) != vertices[index]-1 {
					test.Errorf("merged mesh %d of %d vertices has its largest index %d", index, vertices[index], top)
				}
			}
		})
	}
}

// A batch that shrinks to fewer meshes and grows again reuses the meshes it had, with the GPU
// buffers they carry, and each holds the copies it should: the dropped copies come back.
func TestAMergedBatchThatShrinksAndGrowsKeepsItsMeshes(test *testing.T) {
	mesh := meshOfVertices(30000)
	batch := batchOf(5)
	first := slices.Clone(batch.MergedFor(mesh, 5))
	if vertices, _ := mergedShapes(first); !slices.Equal(vertices, []int{60000, 60000, 30000}) {
		test.Fatalf("five copies of 30,000 merged into %v", vertices)
	}
	for _, merged := range first {
		merged.Dirty = false
	}
	if shrunk, _ := mergedShapes(batch.MergedFor(mesh, 2)); !slices.Equal(shrunk, []int{60000}) {
		test.Fatalf("two copies merged into %v", shrunk)
	}
	again := batch.MergedFor(mesh, 5)
	for index := range again {
		if again[index] != first[index] || !again[index].Dirty {
			test.Errorf("mesh %d is new or not marked for upload after growing back", index)
		}
	}
	lastCopy := again[2].Positions[0]
	if lastCopy != 4 { // the fifth copy is placed four units along, its first vertex at x = 0
		test.Errorf("the fifth copy starts at x = %v, want 4", lastCopy)
	}
}

// A batch growing past any length it had, or shrinking and growing in turn, never hands out a
// missing mesh, and a mesh it had keeps its place, with its buffers: growing from three meshes to
// four reaches a slot that append reserved but never filled.
func TestAMergedBatchHandsOutEveryMeshAndKeepsTheOnesItHad(test *testing.T) {
	for name, counts := range map[string][]int{
		"growing past its meshes":       {5, 7, 9},
		"growing and shrinking in turn": {2, 6, 1, 12, 4, 18, 3},
	} {
		mesh := meshOfVertices(30000)
		batch := batchOf(slices.Max(counts))
		var seen []*scene.Mesh
		for _, count := range counts {
			merged := batch.MergedFor(mesh, count)
			if len(merged) != (count+1)/2 || slices.Contains(merged, nil) {
				test.Fatalf("%s: %d copies merged into %d meshes, some missing", name, count, len(merged))
			}
			for index, each := range merged {
				if index < len(seen) && seen[index] != each {
					test.Fatalf("%s: %d copies: mesh %d is new, though the batch had one there", name, count, index)
				}
			}
			seen = append(seen, merged[min(len(seen), len(merged)):]...)
		}
	}
}

// windingAgreesWithNormal tells whether a merged triangle, wound counter-clockwise, faces the way
// its first corner's normal points.
func windingAgreesWithNormal(merged *scene.Mesh, corners [3]uint32) bool {
	first, second, third := merged.Vertex(corners[0]), merged.Vertex(corners[1]), merged.Vertex(corners[2])
	along := graphics.Vector{second[0] - first[0], second[1] - first[1], second[2] - first[2], 0}
	across := graphics.Vector{third[0] - first[0], third[1] - first[1], third[2] - first[2], 0}
	facing := along.Cross(across)
	normal := merged.Normals[3*corners[0] : 3*corners[0]+3]
	return facing[0]*normal[0]+facing[1]*normal[1]+facing[2]*normal[2] > 0
}

// Merged copies are drawn with the node's matrix, which does not know a copy was mirrored, and
// the shaders turn a normal round on a triangle seen from its back: a mirrored copy's triangles
// must stay wound the way their normals face, or it is lit from behind on gles. With indices or
// without.
func TestAMirroredMergedCopyKeepsItsFrontToItsNormal(test *testing.T) {
	floor := func(indexed bool) *scene.Mesh {
		mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 0, 0, 1, 1, 0, 0}, Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}}
		if indexed {
			mesh.Indices = []uint32{0, 1, 2}
		}
		return mesh
	}
	packed := make([]float32, 2*FloatsPerInstance)
	plain, mirrored := graphics.Identity(), graphics.Scale(graphics.Vector{-1, 1, 1, 1})
	copy(packed[0:16], plain[:])
	copy(packed[FloatsPerInstance:FloatsPerInstance+16], mirrored[:])
	for _, indexed := range []bool{true, false} {
		merged := &scene.Mesh{}
		MergeInstances(merged, floor(indexed), packed, 2)
		if len(merged.Indices) != 6 {
			test.Fatalf("indexed %v: %d merged indices, want 6", indexed, len(merged.Indices))
		}
		for triangle := range 2 {
			if !windingAgreesWithNormal(merged, [3]uint32(merged.Indices[3*triangle:3*triangle+3])) {
				test.Errorf("indexed %v: copy %d faces away from its normal", indexed, triangle)
			}
		}
	}
}

// Merging copies of a mesh with a stray index computes its normals without panicking and leaves
// that triangle out of every copy: moved past the copies before it, its index would name a vertex
// of the next copy, or one past them all. The index is the first past the mesh's vertices, the one
// nearest to being kept.
func TestMergedCopiesOfAMeshWithAStrayIndexLeaveItsTriangleOut(test *testing.T) {
	mesh := &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 5, 0, 5},
		Indices:   []uint32{0, 2, 1, 1, 2, 4},
	}
	identity := graphics.Identity()
	instance := append(identity[:], 1, 1, 1, 1)
	packed := append(slices.Clone(instance), instance...)
	var merged scene.Mesh
	MergeInstances(&merged, mesh, packed, 2)
	if want := []uint32{0, 2, 1, 4, 6, 5}; !slices.Equal(merged.Indices, want) {
		test.Errorf("merged indices %v, want %v", merged.Indices, want)
	}
}

// mergedCopies plans a frame and returns the meshes the node's batches are merged into, as gles
// draws them.
func mergedCopies(planner *Planner, world *scene.Scene, node *scene.Node) []*scene.Mesh {
	var merged []*scene.Mesh
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		for _, batch := range planner.InstanceBatches(command, frame.View, MainPass) {
			if batch.Count > 0 {
				merged = append(merged, batch.Handle.(*MergedBatch).MergedFor(batch.Mesh, batch.Count)...)
			}
		}
	}
	return merged
}

// paintMesh gives every vertex of a mesh the same colour.
func paintMesh(mesh *scene.Mesh, red, green, blue float32) {
	mesh.Colors = make([]float32, 4*mesh.VertexCount())
	for vertex := range mesh.VertexCount() {
		copy(mesh.Colors[4*vertex:], []float32{red, green, blue, 1})
	}
}

// mergedCopyEdit is an edit a program makes to an instanced node's mesh, or to the simpler version
// drawn at every distance, marked as the docs ask, between two frames.
type mergedCopyEdit func(node *scene.Node)

// grow moves every vertex of the node's mesh twice as far out and marks it Dirty, and another
// renderer takes the mark (TakeChanges) before this planner sees it: only the version tells.
func grow(node *scene.Node) {
	for index := range node.Mesh.Positions {
		node.Mesh.Positions[index] *= 2
	}
	node.Mesh.Dirty = true
	node.Mesh.TakeChanges()
}

// repaint recolours the mesh drawn (the simpler version, when there is one) and marks it Dirty.
func repaint(red, green, blue float32) mergedCopyEdit {
	return func(node *scene.Node) {
		drawn := drawnVersion(node)
		paintMesh(drawn, red, green, blue)
		drawn.Dirty = true
	}
}

// drawnVersion is the mesh the node's copies are made of: its simpler version, when it has one.
func drawnVersion(node *scene.Node) *scene.Mesh {
	if len(node.Mesh.Details) > 0 {
		return node.Mesh.Details[0].Mesh
	}
	return node.Mesh
}

// The merged copies gles draws are the only way it draws an instanced mesh, and nothing else uploads
// the mesh or takes its mark: after every edit (a tree that grows, a field turning green to gold
// to red, a far field's simpler version recoloured or swapped for a new mesh never marked), the
// first copy's first vertex is the drawn version's, placed by its instance.
func TestMergedCopiesFollowEveryEditOfTheMeshTheyCopy(test *testing.T) {
	swap := func(node *scene.Node) {
		node.Mesh.Details[0].Mesh = cube(2)
		paintMesh(node.Mesh.Details[0].Mesh, 1, 0, 0)
	}
	cases := []struct {
		name    string
		simpler bool
		edits   []mergedCopyEdit
	}{
		{"grown, its mark taken by another renderer", false, []mergedCopyEdit{grow}},
		{"recoloured twice", false, []mergedCopyEdit{repaint(1, 0.8, 0), repaint(1, 0, 0)}},
		{"its simpler version recoloured", true, []mergedCopyEdit{repaint(1, 0, 0)}},
		{"its simpler version swapped for another", true, []mergedCopyEdit{swap}},
	}
	for _, each := range cases {
		node, world := editedNode(each.simpler)
		planner := NewPlanner(MergingStore{})
		mergedCopies(planner, world, node)
		for step, edit := range each.edits {
			edit(node)
			if problem := firstCopyDiffers(mergedCopies(planner, world, node), node); problem != "" {
				test.Errorf("%s, edit %d: %s", each.name, step+1, problem)
			}
		}
	}
}

// editedNode is a node of two green cubes in front of the camera, with a simpler version drawn at
// any distance when simpler is true.
func editedNode(simpler bool) (*scene.Node, *scene.Scene) {
	mesh := cube(2)
	paintMesh(mesh, 0, 1, 0)
	if simpler {
		version := cube(2)
		paintMesh(version, 0, 1, 0)
		mesh.Details = []scene.DetailLevel{{Mesh: version, ScreenSize: 1000}}
	}
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	return node, world
}

// A material given a texture between two frames, its mesh unchanged (materials carry no mark:
// the backends read them every frame, and gles and opengl send a mesh's UVs once its material
// is textured), lays the texture on each merged copy as on the mesh itself: the copies take
// their mesh's UVs, a set for each copy, as copies merged when it was already textured do.
// Without them a backend projects UVs from the copies' placed vertices, and the texture runs
// across the forest instead of over each tree.
func TestMergedCopiesTakeUVsWhenTheirMaterialIsGivenATextureLater(test *testing.T) {
	node, world := editedNode(false)
	node.Mesh.Material = &scene.Material{}
	planner := NewPlanner(MergingStore{})
	mergedCopies(planner, world, node) // the first frame, untextured
	node.Mesh.Material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 {
		test.Fatal("no merged copies were drawn")
	}
	if uvs, vertices := len(merged[0].UVs), merged[0].VertexCount(); uvs != 2*vertices {
		test.Errorf("the first merged mesh holds %d UVs for %d vertices; want two for each", uvs, vertices)
	}
}

// firstCopyDiffers says how the first merged copy's first vertex differs from the drawn version's,
// placed by the first instance, or nothing when it does not.
func firstCopyDiffers(merged []*scene.Mesh, node *scene.Node) string {
	if len(merged) == 0 {
		return "no merged copies were drawn"
	}
	drawn := drawnVersion(node)
	if x := merged[0].Positions[0] - node.Instances.Transforms[0][12]; x != drawn.Positions[0] {
		return fmt.Sprintf("the first vertex is at x = %v from its place, want %v", x, drawn.Positions[0])
	}
	if colour := merged[0].Colors[0:4]; !slices.Equal(colour, drawn.Colors[0:4]) {
		return fmt.Sprintf("the first vertex is coloured %v, want %v", colour, drawn.Colors[0:4])
	}
	return ""
}

// An instance a program adds and marks with MarkChanged alone, not Dirty, is drawn: the
// instances' record takes a new number of them as Dirty, so the planner sorts them again.
func TestAnInstanceAddedAndOnlyMarkedIsDrawn(test *testing.T) {
	node, world := editedNode(false)
	planner := NewPlanner(MergingStore{})
	mergedCopies(planner, world, node) // two copies
	node.Instances.Transforms = inFront(3)
	node.Instances.MarkChanged(2)
	drawn := 0
	for _, merged := range mergedCopies(planner, world, node) {
		drawn += merged.VertexCount() / node.Mesh.VertexCount()
	}
	if drawn != 3 {
		test.Errorf("after a third instance was added and marked, %d copies are drawn; want 3", drawn)
	}
}
