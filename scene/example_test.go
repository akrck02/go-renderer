package scene_test

import (
	"fmt"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// ExampleEnvironment_EffectiveLight shows the two ways a scene's light can be read. A program
// that writes an Environment by hand and sets only what it cares about (here a low sun) keeps the
// default for every light field it left zero; one that means its zeros (a cave with no ambient
// light) says so with ExactLight.
func ExampleEnvironment_EffectiveLight() {
	sketched := scene.Environment{SunDirection: graphics.Vector{0, 0.3, 1, 0}}
	fmt.Println("sketched ambient:", sketched.EffectiveLight().Ambient > 0)

	cave := scene.Environment{SunDirection: graphics.Vector{0, 0.3, 1, 0}, ExactLight: true}
	fmt.Println("cave ambient:", cave.EffectiveLight().Ambient)
	// Output:
	// sketched ambient: true
	// cave ambient: 0
}

// ExampleScene_GroundHeight walks over a scene: a mesh marked Ground is a surface a walker stands
// on, and GroundHeight says how high it is at a point, or that there is none.
func ExampleScene_GroundHeight() {
	terrace := &scene.Mesh{Ground: true, Positions: []float32{
		0, 2, 0,
		0, 2, 10,
		10, 2, 0,
	}}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: terrace}}

	height, found := world.GroundHeight(1, 1)
	fmt.Println("on the terrace:", height, found)
	_, found = world.GroundHeight(50, 50)
	fmt.Println("far away:", found)
	// Output:
	// on the terrace: 2 true
	// far away: false
}

// ExampleMesh_LevelForScreenSize gives a mesh a simpler version for when it looks small: the
// renderer then draws the version whose ScreenSize the model's apparent size is still under.
func ExampleMesh_LevelForScreenSize() {
	tree := &scene.Mesh{Name: "tree"}
	card := &scene.Mesh{Name: "tree card"}
	tree.Details = []scene.DetailLevel{{Mesh: card, ScreenSize: 0.05}} // under a twentieth of the screen

	for _, apparent := range []float32{0.5, 0.01} {
		fmt.Printf("%.2f of the screen: %s\n", apparent, tree.Level(tree.LevelForScreenSize(apparent)).Name)
	}
	// Output:
	// 0.50 of the screen: tree
	// 0.01 of the screen: tree card
}

// ExampleFootprint fits a view to what a scene holds: the middle of its bounds on the ground and
// their longer side. An empty scene's bounds measure nothing, and the footprint says so with a
// side of 0 instead of a middle that is not a number.
func ExampleFootprint() {
	middle, side := scene.Footprint(graphics.Vector{-10, 0, 0, 1}, graphics.Vector{30, 5, 20, 1})
	fmt.Println("a field:", middle[0], middle[2], side)

	_, side = scene.Footprint(scene.New().Bounds())
	fmt.Println("nothing:", side)
	// Output:
	// a field: 10 10 40
	// nothing: 0
}
