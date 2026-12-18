package sample

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/water"
)

// The island's colours ease between heights with smoothStep; ends that are the same give a step
// there, 0 before and 1 from it on, never 0/0's NaN.
func TestTheIslandsSmoothStepOfNoRangeIsAStep(test *testing.T) {
	for value, want := range map[float64]float64{0.4: 0, 0.5: 1, 0.6: 1} {
		if got := smoothStep(0.5, 0.5, value); got != want {
			test.Errorf("smoothStep(0.5, 0.5, %v) = %v, want %v", value, got, want)
		}
	}
}

// sampleMeshes are the meshes of the sample scenes, with their coarser levels.
func sampleMeshes() []*scene.Mesh {
	var meshes []*scene.Mesh
	for _, world := range []*scene.Scene{Island(), Night()} {
		world.Walk(func(node *scene.Node, _ graphics.Matrix) {
			if node.Mesh == nil {
				return
			}
			meshes = append(meshes, node.Mesh)
			for _, detail := range node.Mesh.Details {
				meshes = append(meshes, detail.Mesh)
			}
		})
	}
	return meshes
}

// faceNormal is a triangle's normal by its winding (counter-clockwise faces the viewer), with
// its middle, for the triangle'th of a mesh.
func faceNormal(mesh *scene.Mesh, triangle int) (normal, middle graphics.Vector) {
	corners := [3]graphics.Vector{}
	for which := range corners {
		index := uint32(3*triangle + which)
		if len(mesh.Indices) > 0 {
			index = mesh.Indices[index]
		}
		corners[which] = mesh.Vertex(index)
		for axis := range 3 {
			middle[axis] += corners[which][axis] / 3
		}
	}
	return between(corners[0], corners[1]).Cross(between(corners[0], corners[2])), middle
}

// between is the step from one point to another.
func between(from, to graphics.Vector) graphics.Vector {
	return graphics.Vector{to[0] - from[0], to[1] - from[1], to[2] - from[2], 0}
}

// meshMiddle is the average of a mesh's positions.
func meshMiddle(mesh *scene.Mesh) graphics.Vector {
	var middle graphics.Vector
	for vertex := range mesh.VertexCount() {
		for axis := range 3 {
			middle[axis] += mesh.Positions[3*vertex+axis] / float32(mesh.VertexCount())
		}
	}
	return middle
}

// Every one-sided face of the sample scenes faces out of its mesh, or up for a sheet of ground:
// the 3DS lights a vertex by its normal alone, which ComputeNormals takes from the winding, so a
// face wound the wrong way is lit from behind there (the trees were, until their cones turned).
func TestEveryFaceOfTheSampleScenesPointsOut(test *testing.T) {
	for _, mesh := range sampleMeshes() {
		if mesh.Material != nil && mesh.Material.DoubleSided {
			continue // drawn from both sides, as the shaders turn the normal to the viewer
		}
		middle := meshMiddle(mesh)
		triangles := mesh.VertexCount() / 3
		if len(mesh.Indices) > 0 {
			triangles = len(mesh.Indices) / 3
		}
		for triangle := range triangles {
			normal, faceMiddle := faceNormal(mesh, triangle)
			if normal.Dot(between(middle, faceMiddle)) < 0 && normal[1] <= 0 {
				test.Errorf("%s: triangle %d faces into the mesh (normal %v)", mesh.Name, triangle, normal)
				break
			}
		}
	}
}

// TestEveryFaceOfTheSampleScenesPointsOut lets a face pass that points up, for the ground, but
// asks it of every mesh: a box whose bottom faced into it, upward, would pass. Here a sheet of
// ground faces up and every other one-sided face faces out of its mesh, the bottoms of boxes
// included, which the 3DS lights by their normals as it does the rest.
func TestEveryClosedMeshOfTheSampleScenesFacesOutOnEverySide(test *testing.T) {
	for _, mesh := range sampleMeshes() {
		if mesh.Material != nil && mesh.Material.DoubleSided {
			continue // drawn from both sides
		}
		middle := meshMiddle(mesh)
		triangles := mesh.VertexCount() / 3
		if len(mesh.Indices) > 0 {
			triangles = len(mesh.Indices) / 3
		}
		for triangle := range triangles {
			normal, faceMiddle := faceNormal(mesh, triangle)
			facesOut := normal.Dot(between(middle, faceMiddle)) > 0
			if mesh.Ground {
				facesOut = normal[1] > 0
			}
			if !facesOut {
				test.Errorf("%s: triangle %d faces the wrong way (normal %v)", mesh.Name, triangle, normal)
				break
			}
		}
	}
}

// The island's trees are cones whose triangles go clockwise seen from outside, so the normals
// ComputeNormals gives them point into the tree. The desktop, browser and Metal shaders turn a
// normal round on a face seen from behind (gl_FrontFacing), which hides it; the 3DS bakes the
// light into each vertex from its normal alone (platform/nintendo3ds/bake.go), so there the side of a tree
// facing the sun is dark and the side away from it lit. island3ds draws this island.
func TestATreesNormalsPointOutOfIt(test *testing.T) {
	fine := treeMesh()
	for _, mesh := range []struct {
		name      string
		positions []float32
		normals   []float32
	}{{"near", fine.Positions, fine.Normals}, {"far", fine.Details[0].Mesh.Positions, fine.Details[0].Mesh.Normals}} {
		for vertex := 0; 3*vertex+2 < len(mesh.positions); vertex++ {
			x, y, z := mesh.positions[3*vertex], mesh.positions[3*vertex+1], mesh.positions[3*vertex+2]
			if y != 0 {
				continue // the tip, where every side meets
			}
			outward := x*mesh.normals[3*vertex] + z*mesh.normals[3*vertex+2]
			if outward <= 0 {
				test.Fatalf("the %s tree's normal at (%v, %v, %v) is %v, pointing into it", mesh.name, x, y, z,
					mesh.normals[3*vertex:3*vertex+3])
			}
		}
	}
}

// A slow device asks for a coarser sea when the island is made, so the finer grid is never
// built: making the island with a sea of 32 cells a side saves all that the finer grid's arrays
// weigh, less the coarse grid's own. Built and then thrown away, the finer grid would cost more.
func TestAnIslandAskedForACoarserSeaNeverBuildsTheFinerGrid(test *testing.T) {
	coarseSettings := SmallDeviceSettings()
	gridBytes := seaGridBytes(Island()) - seaGridBytes(IslandWith(coarseSettings))
	whole := testing.Benchmark(func(benchmark *testing.B) {
		for benchmark.Loop() {
			Island()
		}
	}).AllocedBytesPerOp()
	coarse := testing.Benchmark(func(benchmark *testing.B) {
		for benchmark.Loop() {
			IslandWith(coarseSettings)
		}
	}).AllocedBytesPerOp()
	if saved := whole - coarse; saved < int64(gridBytes) {
		test.Errorf("the coarser island saved %d bytes, less than the %d the finer grid weighs more", saved, gridBytes)
	}
}

// A slow device's settings give the island a sea of 32 cells a side: 33 × 33 vertices.
func TestASmallDevicesIslandHasASeaOfThirtyTwoCellsASide(test *testing.T) {
	surface, _ := water.SeaIn(IslandWith(SmallDeviceSettings())).Nodes()
	if vertices := surface.Mesh.VertexCount(); vertices != 33*33 {
		test.Errorf("the small device's sea has %d vertices, want %d", vertices, 33*33)
	}
}

// seaGridBytes is what the arrays of an island's sea surface weigh.
func seaGridBytes(world *scene.Scene) uint64 {
	surface, _ := water.SeaIn(world).Nodes()
	const bytesPerNumber = 4 // float32 and uint32 alike
	return uint64(bytesPerNumber * (len(surface.Mesh.Positions) + len(surface.Mesh.Normals) + len(surface.Mesh.Indices)))
}

// snowCover is how white the renderers make a lit vertex (opengl's and metal's seasonal): fading
// in from Level - Blend to Level + Blend, on what faces up.
func snowCover(snow *scene.Snow, height, normalUp float32) float64 {
	return smoothStep(float64(snow.Level-snow.Blend), float64(snow.Level+snow.Blend), float64(height)) *
		smoothStep(0.45, 0.8, float64(normalUp))
}

// The package promises "a snowy peak": the island's peak is white. The snow line must lie below
// the top of the terrain, not above it where only the village's roofs reach, and above the
// village's terrace, which stays green.
func TestTheIslandsReliefHasSnowOnItsPeak(test *testing.T) {
	world := Island()
	terrain := world.Nodes[0].Mesh
	whitest := 0.0
	for vertex := range terrain.VertexCount() {
		height, normalUp := terrain.Positions[3*vertex+1], terrain.Normals[3*vertex+1]
		whitest = max(whitest, snowCover(world.Environment.Snow, height, normalUp))
	}
	if whitest < 0.5 {
		test.Errorf("the terrain is at most %.0f %% white under the snow", whitest*100)
	}
	if terrace := snowCover(world.Environment.Snow, float32(terraceHeight), 1); terrace > 0 {
		test.Errorf("the village's terrace, at %.1f, is %.0f %% white under the snow", terraceHeight, terrace*100)
	}
}

// A backend drawn against the night island is checked on point lights (scene.Lights), as the
// package says: its lamp lights the square, from the lantern, while the afternoon's has none.
func TestTheNightIslandsLampLightsTheSquare(test *testing.T) {
	if lights := Island().Lights; len(lights) != 0 {
		test.Errorf("the afternoon island has %d point lights; the sun is enough", len(lights))
	}
	lights := Night().Lights
	if len(lights) != 1 {
		test.Fatalf("the night island has %d point lights, want the lamp's", len(lights))
	}
	light, square := lights[0], graphics.Vector{villageX, villageGround(), 20, 1}
	toSquare := light.Position.Add(graphics.Vector{-square[0], -square[1], -square[2], -1})
	if reach := float32(math.Sqrt(float64(toSquare.Dot(toSquare)))); reach > light.Outer {
		test.Errorf("the lamp's light, %v from the square, reaches only %v", reach, light.Outer)
	}
	if lantern := villageGround() + lanternMiddle; light.Position[1] != lantern {
		test.Errorf("the lamp's light shines from %v up, not from its lantern at %v", light.Position[1], lantern)
	}
}

// The package says cut-out cards and additive light are not in the island, so a backend
// comparison drawn against it must not be taken for a check of them.
func TestTheSampleScenesHaveNoCutOutOrAdditiveMaterial(test *testing.T) {
	for name, world := range map[string]*scene.Scene{"Island": Island(), "Night": Night()} {
		world.Walk(func(node *scene.Node, _ graphics.Matrix) {
			if node.Mesh != nil && (node.Mesh.Material.AlphaCutoff > 0 || node.Mesh.Material.Additive) {
				test.Errorf("%s: %s is cut out or additive, which the package says it has none of", name, node.Name)
			}
		})
	}
}
