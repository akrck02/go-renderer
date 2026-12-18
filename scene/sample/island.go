// Package sample builds a small made-up island that uses most features the renderers draw. It has
// relief with a snowy peak, the sea with a tide, a river and instanced trees with levels of detail
// that sway. A house has stone, shingle and plank textures, beside a paved square and a glowing
// lamp, which lights the square at night. There are a waterfall, an unlit flag and a glass box.
// Over them are the sky with clouds, moon and a constellation, and a label. Cut-out cards
// (Material.AlphaCutoff) and additive light (Material.Additive) are not in it: nothing on a quiet
// island calls for them. It needs no files, so tests and backend comparisons can draw the same
// scene anywhere.
package sample

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/water"
)

// islandRadius is the island's radius in world units; the sea around it is larger.
const islandRadius = 100

// Settings make the island lighter for a device that wants less of it; the zero value is the
// whole island.
type Settings struct {
	// SeaGridDivisions is how many cells each side of the sea's surface has; 0 is the water
	// package's own (water.SeaSettings.GridDivisions). A slow device (the 3DS) wants fewer.
	SeaGridDivisions int
}

// SmallDeviceSettings are the settings of a slow device (the 3DS): a sea of 32 × 32 cells, where
// the water package's 256 × 256 are most of the island's triangles.
func SmallDeviceSettings() Settings { return Settings{SeaGridDivisions: 32} }

// Island returns the scene, with the sun in the afternoon. Night returns it after dark.
func Island() *scene.Scene { return IslandWith(Settings{}) }

// IslandWith returns the island made lighter as the settings say, with the sun in the afternoon.
func IslandWith(settings Settings) *scene.Scene {
	world := &scene.Scene{Environment: scene.DefaultEnvironment()}
	environment := &world.Environment
	environment.FogNear, environment.FogFar = 250, 900
	environment.Snow = &scene.Snow{Level: snowLevel, Blend: snowBlend, Color: graphics.Vector{0.92, 0.94, 0.98, 1}}
	environment.FoliageTint = graphics.Vector{0.75, 0.55, 0.2, 0.25}
	environment.Sky.Clouds.Coverage = 0.45
	environment.Sky.Constellations = []scene.Constellation{plough()}

	sea := water.NewSea(water.SeaSettings{Level: 0, Size: 2000, Tide: tide(), GridDivisions: settings.SeaGridDivisions})
	terrain := terrainMesh()
	world.Nodes = append(world.Nodes,
		&scene.Node{Name: "terrain", Transform: graphics.Identity(), Mesh: terrain},
		&scene.Node{Name: "river", Transform: graphics.Translate(graphics.Vector{-30, 0, 0, 0}), Mesh: riverMesh(sea.WaveLength())},
		&scene.Node{Name: "trees", Transform: graphics.Identity(), Mesh: treeMesh(), Instances: forest(terrain)},
	)
	house := houseNode()
	world.Nodes = append(world.Nodes, house, squareNode(), lampNode(), waterfallNode(), flagNode(), glassNode())
	world.Overlay.Labels = append(world.Overlay.Labels,
		&scene.Label{Node: house, Height: 9, Text: "Harbour house", Icon: "house", Badge: "open"})
	sea.AddTo(world) // water.SeaIn finds it
	return world
}

// Night returns the island an hour before midnight, under the moon and the stars, its lamp
// lighting the square.
func Night() *scene.Scene {
	world := Island()
	world.Environment.SunDirection = graphics.Vector{0.3, -0.45, -0.8, 0}.Normalize()
	world.Lights = append(world.Lights, lampLight())
	return world
}

// The snow line, in scene units: snow fades in from snowLevel - snowBlend to snowLevel + snowBlend.
// The peak reaches about 30.7 and the village's terrace about 25, so the peak is white and the
// terrace is not.
const snowLevel, snowBlend = 28.5, 1.5

// The village stands on a flat terrace around this point.
const villageX, villageZ, villageRadius = 20, 15, 20

// terraceHeight is the height of the village's terrace: the natural relief at its middle, worked
// out once rather than at each of the terrain's ten thousand points.
var terraceHeight = naturalHeightAt(villageX, villageZ)

// heightAt is the island's relief: a cone with a few ridges, below the sea far from the centre,
// flattened into a terrace where the village stands.
func heightAt(x, z float64) float64 {
	blend := smoothStep(villageRadius, villageRadius+10, math.Hypot(x-villageX, z-villageZ))
	return terraceHeight + (naturalHeightAt(x, z)-terraceHeight)*blend
}

func naturalHeightAt(x, z float64) float64 {
	distance := math.Hypot(x, z)
	cone := 38 * (1 - distance/islandRadius)
	ridges := 3*math.Sin(x*0.08)*math.Cos(z*0.06) + 1.5*math.Sin((x+z)*0.15)
	return cone + ridges - 4
}

// smoothStep goes smoothly from 0 at low to 1 at high, and steps from 0 to 1 at high when the two
// are the same.
func smoothStep(low, high, value float64) float64 {
	if high == low { // no range to ease across: a step at high, not 0/0
		if value >= high {
			return 1
		}
		return 0
	}
	share := math.Max(0, math.Min(1, (value-low)/(high-low)))
	return share * share * (3 - 2*share)
}

// terrainMesh is a grid over the island, coloured by height: sand, grass, rock.
func terrainMesh() *scene.Mesh {
	const divisions, size = 96, 2.4 * islandRadius
	const points = (divisions + 1) * (divisions + 1)
	mesh := &scene.Mesh{Name: "terrain", Ground: true,
		Material:  &scene.Material{Name: "ground", BaseColor: graphics.Vector{1, 1, 1, 1}, Texture: builtIn("grass"), TextureScale: repeatsPerUnit(6)},
		Positions: make([]float32, 0, 3*points), Colors: make([]float32, 0, 4*points),
		Indices: make([]uint32, 0, 6*divisions*divisions)}
	for row := 0; row <= divisions; row++ {
		for column := 0; column <= divisions; column++ {
			x := (float64(column)/divisions - 0.5) * size
			z := (float64(row)/divisions - 0.5) * size
			height := heightAt(x, z)
			mesh.Positions = append(mesh.Positions, float32(x), float32(height), float32(z))
			colour := groundColour(height)
			mesh.Colors = append(mesh.Colors, colour[0], colour[1], colour[2], 1)
		}
	}
	for row := range divisions {
		for column := range divisions {
			corner := uint32(row*(divisions+1) + column)
			below := corner + divisions + 1
			mesh.Indices = append(mesh.Indices, corner, below, corner+1, corner+1, below, below+1)
		}
	}
	mesh.ComputeNormals()
	return mesh
}

func groundColour(height float64) [3]float32 {
	switch {
	case height < 1.5:
		return [3]float32{0.76, 0.69, 0.5} // sand
	case height < 20:
		return [3]float32{0.3, 0.5, 0.22} // grass
	default:
		return [3]float32{0.45, 0.43, 0.4} // rock
	}
}

// tide raises the sea on one side of the island and lowers it on the other.
func tide() *water.Tide {
	const cells = 4
	harmonics := &water.Tide{MinimumX: -300, MinimumZ: -300, MaximumX: 300, MaximumZ: 300,
		Columns: cells, Rows: cells, Angle: 0.6}
	for row := range cells {
		for column := range cells {
			harmonics.InPhase = append(harmonics.InPhase, float32(column)*0.4-0.6)
			harmonics.InQuadrature = append(harmonics.InQuadrature, float32(row)*0.3-0.45)
		}
	}
	return harmonics
}

// riverMesh is a thin strip of water running down to the sea, drawn a little closer than the
// ground, its waves as long as the sea's.
func riverMesh(waveLength float32) *scene.Mesh {
	mesh := &scene.Mesh{Name: "river", Material: &scene.Material{Name: "river", Shading: water.River(waveLength),
		BaseColor: graphics.Vector{0.12, 0.35, 0.42, 0.8}, Transparent: true, DoubleSided: true, DepthBias: 0.002}}
	for step := 0; step <= 12; step++ {
		x := float64(step) * 5
		height := float32(heightAt(x-30, 0) + 0.3)
		mesh.Positions = append(mesh.Positions, float32(x), height, -2, float32(x), height, 2)
	}
	for step := uint32(0); step < 12; step++ {
		first := step * 2
		mesh.Indices = append(mesh.Indices, first, first+1, first+2, first+2, first+1, first+3)
	}
	mesh.ComputeNormals()
	return mesh
}

// treeMesh is a tree one unit high with its base at the origin, with a coarser version for distance.
func treeMesh() *scene.Mesh {
	material := &scene.Material{Name: "leaves", BaseColor: graphics.Vector{0.22, 0.45, 0.2, 1}, Sway: 0.25, Foliage: true}
	fine := coneMesh("tree", 12, material)
	coarse := coneMesh("tree far", 4, material)
	fine.Details = []scene.DetailLevel{{Mesh: coarse, ScreenSize: 0.02}}
	return fine
}

// coneMesh is a cone of the given number of sides, unindexed.
func coneMesh(name string, sides int, material *scene.Material) *scene.Mesh {
	mesh := &scene.Mesh{Name: name, Material: material}
	for side := range sides {
		first := 2 * math.Pi * float64(side) / float64(sides)
		second := 2 * math.Pi * float64(side+1) / float64(sides)
		// counter-clockwise seen from outside, so ComputeNormals points the sides out of the cone
		mesh.Positions = append(mesh.Positions,
			0, 1, 0,
			float32(0.35*math.Cos(second)), 0, float32(0.35*math.Sin(second)),
			float32(0.35*math.Cos(first)), 0, float32(0.35*math.Sin(first)))
	}
	mesh.ComputeNormals()
	return mesh
}

// forest scatters trees over the grass, on a regular pattern disturbed by a hash, each a little
// different in size and colour.
func forest(terrain *scene.Mesh) *scene.Instances {
	instances := &scene.Instances{}
	for row := -20; row <= 20; row++ {
		for column := -20; column <= 20; column++ {
			x := float64(column)*4.5 + 2*math.Sin(float64(row*31+column*17))
			z := float64(row)*4.5 + 2*math.Cos(float64(row*13+column*29))
			height := heightAt(x, z)
			if height < 2 || height > 22 || math.Hypot(x-villageX, z-villageZ) < villageRadius {
				continue // beach, rock, and the village
			}
			size := float32(4 + 2*math.Abs(math.Sin(x*z)))
			transform := graphics.Translate(graphics.Vector{float32(x), float32(height), float32(z), 0}).
				Multiply(graphics.Scale(graphics.Vector{size, size * 1.6, size, 1}))
			shade := float32(0.85 + 0.3*math.Abs(math.Cos(x+z)))
			instances.Transforms = append(instances.Transforms, transform)
			instances.Colors = append(instances.Colors, graphics.Vector{shade, shade, shade * 0.9, 1})
		}
	}
	return instances
}

// boxMesh is an axis-aligned box from minimum to maximum, unindexed, with flat faces.
func boxMesh(name string, minimum, maximum [3]float32, material *scene.Material) *scene.Mesh {
	low, high := minimum, maximum
	corner := func(x, y, z int) [3]float32 {
		pick := func(axis, side int) float32 {
			if side == 0 {
				return low[axis]
			}
			return high[axis]
		}
		return [3]float32{pick(0, x), pick(1, y), pick(2, z)}
	}
	faces := [][4][3]int{
		{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}, // front
		{{1, 0, 0}, {0, 0, 0}, {0, 1, 0}, {1, 1, 0}}, // back
		{{0, 0, 0}, {0, 0, 1}, {0, 1, 1}, {0, 1, 0}}, // left
		{{1, 0, 1}, {1, 0, 0}, {1, 1, 0}, {1, 1, 1}}, // right
		{{0, 1, 1}, {1, 1, 1}, {1, 1, 0}, {0, 1, 0}}, // top
		{{0, 0, 0}, {1, 0, 0}, {1, 0, 1}, {0, 0, 1}}, // bottom
	}
	mesh := &scene.Mesh{Name: name, Material: material}
	for _, face := range faces {
		for _, index := range []int{0, 1, 2, 0, 2, 3} {
			point := corner(face[index][0], face[index][1], face[index][2])
			mesh.Positions = append(mesh.Positions, point[0], point[1], point[2])
		}
	}
	mesh.ComputeNormals()
	return mesh
}

// builtIn is one of the built-in textures, which the island's surfaces wear.
func builtIn(name string) *scene.Texture {
	texture, _ := scene.BuiltInTexture(name) // every name used here is built in
	return texture
}

// repeatsPerUnit is the texture scale that lays one repeat of a texture over a length of the model,
// in its units, along both sides: the island's meshes have no UVs, so theirs come from their
// positions, one unit a repeat.
func repeatsPerUnit(length float32) [2]float32 { return [2]float32{1 / length, 1 / length} }

// villageGround is the height of the village's square.
func villageGround() float32 { return float32(heightAt(villageX, villageZ)) }

// houseNode is a stone house with a shingle roof and a wooden door, as children of one node.
func houseNode() *scene.Node {
	walls := boxMesh("walls", [3]float32{-4, 0, -3}, [3]float32{4, 5, 3},
		&scene.Material{Name: "stone", BaseColor: graphics.Vector{0.7, 0.66, 0.6, 1}, Texture: builtIn("masonry"), TextureScale: repeatsPerUnit(2)})
	roof := &scene.Mesh{Name: "roof", Material: &scene.Material{Name: "slate",
		BaseColor: graphics.Vector{0.35, 0.3, 0.32, 1}, Texture: builtIn("shingles"), TextureScale: repeatsPerUnit(2.4), DoubleSided: true}}
	roof.Positions = []float32{
		-4.4, 5, 3.4, 4.4, 5, 3.4, 4.4, 8, 0, -4.4, 5, 3.4, 4.4, 8, 0, -4.4, 8, 0,
		4.4, 5, -3.4, -4.4, 5, -3.4, -4.4, 8, 0, 4.4, 5, -3.4, -4.4, 8, 0, 4.4, 8, 0,
	}
	roof.ComputeNormals()
	door := boxMesh("door", [3]float32{-0.8, 0, 3}, [3]float32{0.8, 2.4, 3.1},
		&scene.Material{Name: "wood", BaseColor: graphics.Vector{0.45, 0.3, 0.18, 1}, Texture: builtIn("planks"), TextureScale: repeatsPerUnit(0.8)})
	house := &scene.Node{Name: "house", Transform: graphics.Translate(graphics.Vector{20, villageGround(), 10, 0})}
	for _, mesh := range []*scene.Mesh{walls, roof, door} {
		house.Children = append(house.Children, &scene.Node{Name: mesh.Name, Transform: graphics.Identity(), Mesh: mesh})
	}
	return house
}

// squareNode is a paved square in front of the house, plastered benches around it.
func squareNode() *scene.Node {
	paving := boxMesh("square", [3]float32{-8, 0, -6}, [3]float32{8, 0.2, 6},
		&scene.Material{Name: "cobbles", BaseColor: graphics.Vector{0.6, 0.58, 0.55, 1}, Texture: builtIn("cobbles"), TextureScale: repeatsPerUnit(1.75)})
	bench := boxMesh("bench", [3]float32{-3, 0, -0.4}, [3]float32{3, 0.8, 0.4},
		&scene.Material{Name: "plaster", BaseColor: graphics.Vector{0.85, 0.8, 0.7, 1}, Texture: builtIn("plaster"), TextureScale: repeatsPerUnit(2)})
	square := &scene.Node{Name: "square", Transform: graphics.Translate(graphics.Vector{20, villageGround() - 0.1, 20, 0}),
		Mesh: paving}
	square.Children = append(square.Children, &scene.Node{Name: "bench", Transform: graphics.Translate(graphics.Vector{0, 0.2, 4, 0}), Mesh: bench})
	return square
}

// The lamp stands at lampX, lampZ on the village's ground, its lantern lanternMiddle above it.
const lampX, lampZ, lanternMiddle = 28, 20, 3.3

// lampNode is a post with a glowing lantern.
func lampNode() *scene.Node {
	post := boxMesh("post", [3]float32{-0.1, 0, -0.1}, [3]float32{0.1, 3, 0.1},
		&scene.Material{Name: "iron", BaseColor: graphics.Vector{0.15, 0.15, 0.16, 1}})
	lantern := boxMesh("lantern", [3]float32{-0.3, 3, -0.3}, [3]float32{0.3, 3.6, 0.3},
		&scene.Material{Name: "light", Kind: scene.GlowKind, BaseColor: graphics.Vector{1, 0.8, 0.4, 1}})
	lamp := &scene.Node{Name: "lamp", Transform: graphics.Translate(graphics.Vector{lampX, villageGround(), lampZ, 0}), Mesh: post}
	lamp.Children = append(lamp.Children, &scene.Node{Name: "lantern", Transform: graphics.Identity(), Mesh: lantern})
	return lamp
}

// The lamp's light: full within lampLightInner of the lantern, gone at lampLightOuter (scene
// units), as warm as the lantern.
const lampLightInner, lampLightOuter = 2, 12

// lampLight is the light of the lamp's lantern, for the night.
func lampLight() scene.PointLight {
	return scene.PointLight{Position: graphics.Vector{lampX, villageGround() + lanternMiddle, lampZ, 1},
		Color: graphics.Vector{1, 0.8, 0.4, 1}, Inner: lampLightInner, Outer: lampLightOuter}
}

// waterfallNode is a sheet of falling water down a cliff on the north side.
func waterfallNode() *scene.Node {
	sheet := &scene.Mesh{Name: "waterfall", Material: &scene.Material{Name: "falling water", Shading: water.Waterfall(),
		BaseColor: graphics.Vector{0.8, 0.9, 0.95, 0.7}, Transparent: true, DoubleSided: true}}
	top := float32(heightAt(0, -40))
	sheet.Positions = []float32{-3, top, -40, 3, top, -40, 3, 0, -48, -3, top, -40, 3, 0, -48, -3, 0, -48}
	sheet.ComputeNormals()
	return &scene.Node{Name: "waterfall", Transform: graphics.Identity(), Mesh: sheet}
}

// flagNode is a flag in a flat colour on a pole by the harbour.
func flagNode() *scene.Node {
	flag := boxMesh("flag", [3]float32{0, 5, 0}, [3]float32{2, 6.2, 0.05},
		&scene.Material{Name: "flag", Kind: scene.UnlitKind, BaseColor: graphics.Vector{0.8, 0.15, 0.12, 1}})
	return &scene.Node{Name: "flag", Transform: graphics.Translate(graphics.Vector{12, villageGround(), 24, 0}), Mesh: flag}
}

// glassNode is a translucent glass box, a greenhouse.
func glassNode() *scene.Node {
	glass := boxMesh("greenhouse", [3]float32{-2, 0, -2}, [3]float32{2, 3, 2},
		&scene.Material{Name: "glass", BaseColor: graphics.Vector{0.7, 0.85, 0.9, 0.35}, Transparent: true})
	return &scene.Node{Name: "greenhouse", Transform: graphics.Translate(graphics.Vector{34, villageGround(), 8, 0}), Mesh: glass}
}

// plough is a made-up constellation of seven stars.
func plough() scene.Constellation {
	stars := []graphics.Vector{{0.2, 0.9, -0.3, 0}, {0.3, 0.88, -0.32, 0}, {0.38, 0.85, -0.3, 0}, {0.45, 0.82, -0.25, 0},
		{0.5, 0.78, -0.33, 0}, {0.42, 0.78, -0.4, 0}, {0.36, 0.8, -0.38, 0}}
	for index := range stars {
		stars[index] = stars[index].Normalize()
	}
	return scene.Constellation{Name: "Plough", Stars: stars,
		Lines: [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 3}}, Color: graphics.Vector{0.7, 0.8, 1, 1}}
}
