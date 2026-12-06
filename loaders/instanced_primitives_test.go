package loaders

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
)

// instancedTreesFile is a forest of instanced trees whose mesh has a primitive for each material
// (a trunk and a crown), as Blender writes a mesh of two materials with EXT_mesh_gpu_instancing.
func instancedTreesFile(test *testing.T, primitives int) string {
	test.Helper()
	const trees = 100
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 1, 0)
	var placements []float32
	for tree := range trees {
		placements = append(placements, float32(tree%10)*3, 0, -10-float32(tree/10)*3)
	}
	translations := littleEndianFloats(placements...)
	binaryData := append(append([]byte{}, positions...), translations...)
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0}}
	meshPrimitives := []any{}
	for range primitives {
		meshPrimitives = append(meshPrimitives, primitive)
	}
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{map[string]any{"name": "forest", "mesh": 0,
			"extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{"attributes": map[string]int{"TRANSLATION": 1}}}}},
		"meshes": []any{map[string]any{"primitives": meshPrimitives}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": trees, "type": "VEC3"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(translations)},
		},
		"buffers": []any{map[string]any{"byteLength": len(binaryData)}},
	}
	return writeGLB(test, document, binaryData)
}

// A still forest is planned without work once its instances are sorted into cells: a frame that
// changes nothing allocates nothing. The node a glTF mesh of two primitives makes (one child for
// the second) must be so too, not sorted again at every frame for each primitive.
func TestAStillForestOfTwoPrimitivesIsPlannedWithoutAllocating(test *testing.T) {
	test.Skip("hunter: attachPrimitives gives the node and its second primitive's child one *scene.Instances, and the planner keeps one grid per Instances for one mesh, so each frame sorts the forest again for each primitive and gles merges every copy again (severity 2, pre-existing)")
	world, err := LoadScene(instancedTreesFile(test, 2))
	if err != nil {
		test.Fatal(err)
	}
	lens := camera.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}
	planner := sceneplan.NewPlanner(sceneplan.MergingStore{})
	frame := func() {
		plan := planner.Plan(world, lens, 800, 600, sceneplan.ShadowSettings{})
		for _, command := range plan.Commands {
			if command.Node.Instances == nil {
				continue
			}
			for _, batch := range planner.InstanceBatches(command, plan.View, sceneplan.MainPass) {
				if batch.Count > 0 {
					batch.Handle.(*sceneplan.MergedBatch).MergedFor(batch.Mesh, batch.Count)
				}
			}
		}
	}
	frame()
	frame()
	if allocations := testing.AllocsPerRun(5, frame); allocations != 0 {
		test.Errorf("a still forest of two primitives allocates %v times a frame, sorted again each time", allocations)
	}
}
