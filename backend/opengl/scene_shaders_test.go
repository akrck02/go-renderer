package opengl

import (
	"os"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// sunkenRiver is a red unlit square just under the floor's middle, as a river lies on terrain whose
// simpler far version rises over it, pulled towards the camera by bias.
func sunkenRiver(bias float32) *scene.Node {
	const depth = -0.05 // under the floor at 0
	river := &scene.Mesh{Positions: []float32{-2, depth, -2, -2, depth, 2, 2, depth, 2, 2, depth, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DepthBias: bias}}
	return &scene.Node{Name: "river", Mesh: river}
}

// Material.DepthBias pulls a thin surface towards the camera so a river or a road stays over the
// terrain's simpler far versions. opengl and metal honour it, and so must gles, which draws the
// same scenes in a browser and on a phone: without it the river sinks under the land there. Both renderers that draw on a desktop show a river with a bias over the floor it
// lies just under.
func TestARiverWithADepthBiasShowsOverTheFloorInBothRenderers(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		world, lens := nightGround()
		const bias = 0.02 // of the camera's 12 units: about a quarter of a unit nearer
		world.Nodes = append(world.Nodes, sunkenRiver(bias))
		renderer.draw(world, lens)
		if shown := middlePixel(); shown[1] != 0 || shown[0] == 0 {
			test.Errorf("%s: a river under the floor with a bias of %v shows %v; want the river over the floor", renderer.name, bias, shown)
		}
	}
}

// offsetRiver is a red unlit strip off the middle of the view, from x = 2 to 5, pulled towards the
// camera by bias.
func offsetRiver(bias float32) *scene.Scene {
	const left, right, half = 2, 5, 1.5
	river := &scene.Mesh{Positions: []float32{left, 0, -half, left, 0, half, right, 0, half, right, 0, -half},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DepthBias: bias, DoubleSided: true}}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "river", Mesh: river}}
	return world
}

// redColumns is how many pixels of the middle row are red.
func redColumns() int {
	count := 0
	for column := range lightTestSide {
		var pixel [4]uint8
		glFinishAndRead(column, lightTestSide/2, &pixel)
		if pixel[0] > 0 && pixel[1] == 0 {
			count++
		}
	}
	return count
}

// biasLenses are a perspective camera and an orthographic map camera, both straight above the
// middle at 12 units.
func biasLenses() map[string]viewpoint.Lens {
	above := viewpoint.Lens{Position: graphics.Vector{0, 12, 0.001, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	mapView := above
	mapView.OrthographicHeight = 14 // units of the world shown from top to bottom
	return map[string]viewpoint.Lens{"perspective": above, "orthographic": mapView}
}

// A depth bias pulls a surface towards the camera's position, which a perspective camera sees
// along the same ray: only its depth changes. An orthographic camera (a map) sees along parallel
// rays, so pulling towards one point slides the surface across the screen towards the middle and
// shrinks it: a river on a map drifts off its banks, more the farther it lies from the middle. A
// depth bias changes no surface's place or size on screen, whatever the camera.
func TestADepthBiasMovesNothingAcrossTheScreen(test *testing.T) {
	const bias = 0.2 // large, so a slide is many pixels wide
	for _, renderer := range desktopRenderers(test) {
		for camera, lens := range biasLenses() {
			renderer.draw(offsetRiver(0), lens)
			unbiased := redColumns()
			renderer.draw(offsetRiver(bias), lens)
			if biased := redColumns(); biased != unbiased {
				test.Errorf("%s, %s camera: the river is %d pixels wide with a bias, %d without", renderer.name, camera, biased, unbiased)
			}
		}
	}
}

// maskedCard is a red square card over the floor's middle, cut under an opacity of 0.5, as glTF's
// alphaMode MASK cuts a leaf or a fence: its own opacity is opacity.
func maskedCard(opacity float32) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, opacity}, AlphaCutoff: 0.5}}
	return &scene.Node{Name: "card", Mesh: card}
}

// A masked card is not drawn where its opacity is under its cutoff, and drawn opaque where it is
// over it, by both renderers that draw on a desktop: opengl's own, and gles's on the desktop's
// functions (as it draws in a browser and on Android).
func TestAMaskedCardIsCutWhereItsOpacityIsUnderItsCutoff(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		world, lens := nightGround()
		renderer.draw(world, lens)
		floor := middlePixel()
		world.Nodes = append(world.Nodes, maskedCard(0.2))
		renderer.draw(world, lens)
		if cut := middlePixel(); cut != floor {
			test.Errorf("%s: a card at 0.2 cut under 0.5 shows %v over the floor's %v", renderer.name, cut, floor)
		}
		world.Nodes[1] = maskedCard(0.8)
		renderer.draw(world, lens)
		if shown := middlePixel(); shown[0] <= floor[0] || shown[1] != 0 || shown[3] != 255 {
			test.Errorf("%s: a card at 0.8 cut under 0.5 shows %v over the floor's %v; want it opaque red", renderer.name, shown, floor)
		}
	}
}

// cardFacingDown is a red unlit card over the floor's middle whose front faces the ground: seen
// from the camera above, it shows its back.
func cardFacingDown(doubleSided bool) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, -1, 0, 0, -1, 0, 0, -1, 0, 0, -1, 0}, Indices: []uint32{0, 2, 1, 0, 3, 2},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DoubleSided: doubleSided}}
	return &scene.Node{Name: "card", Mesh: card}
}

// Material.DoubleSided is glTF's doubleSided, which the loader copies: false asks that a surface's
// back is not drawn (back-face culling, in glTF's words), so a single-sided card seen from behind
// must not cover what is beyond it. opengl and gles leave out the back of a single-sided card,
// and draw that of a double-sided one; metal (the author's) and the 3DS still draw every back.
func TestASingleSidedCardSeenFromBehindIsNotDrawn(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		world, lens := nightGround()
		renderer.draw(world, lens)
		floor := middlePixel()
		world.Nodes = append(world.Nodes, cardFacingDown(false))
		renderer.draw(world, lens)
		if shown := middlePixel(); shown != floor {
			test.Errorf("%s: the back of a single-sided card shows %v over the floor's %v", renderer.name, shown, floor)
		}
		world.Nodes[1] = cardFacingDown(true)
		renderer.draw(world, lens)
		if shown := middlePixel(); shown == floor {
			test.Errorf("%s: the back of a double-sided card is not drawn", renderer.name)
		}
	}
}

// lessonOne is the tutorial's first lesson, which teaches which way a triangle faces.
const lessonOne = "../../docs/3-the-quest/1-meshes-and-nodes.md"

// litFloorWound is a grey lit floor under the camera of nightGround, its triangles listed in the
// given order (counter-clockwise from above faces up), with the normals that order gives.
func litFloorWound(indices []uint32) *scene.Node {
	floor := &scene.Mesh{Positions: []float32{-10, 0, -10, -10, 0, 10, 10, 0, 10, 10, 0, -10}, Indices: indices,
		Material: &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}}}
	floor.ComputeNormals()
	return &scene.Node{Name: "floor", Mesh: floor}
}

// Lesson 1 tells a newcomer what triangles wound the wrong way do, so that a hill that vanishes
// sends them to its index order: "Get it backwards and the surface vanishes: you see the sky
// through your hill. Material.DoubleSided draws both sides, lit alike." (It once said such a
// surface still showed, lit from the wrong side, which stopped being true when opengl and gles
// began to honour DoubleSided.) The renderer must do what the page says.
func TestLessonOnesBackwardsTrianglesShowAsThePageSays(test *testing.T) {
	page, err := os.ReadFile(lessonOne)
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(page), "Get it backwards and the\nsurface vanishes") {
		test.Fatal("lesson 1 no longer says a backwards surface vanishes; this test checks that claim")
	}
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	world, lens := nightGround()
	world.Environment = scene.DefaultEnvironment()
	drawn := func(nodes ...*scene.Node) [4]byte {
		world.Nodes = nodes
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		return middlePixel()
	}
	sky, good := drawn(), drawn(litFloorWound([]uint32{0, 1, 2, 0, 2, 3}))
	backwards := litFloorWound([]uint32{0, 2, 1, 0, 3, 2})
	if shown := drawn(backwards); shown != sky {
		test.Errorf("a single-sided floor wound backwards shows %v; the page says it vanishes, the sky is %v", shown, sky)
	}
	backwards.Mesh.Material.DoubleSided = true
	if shown := drawn(backwards); !closeColours(shown, good) {
		test.Errorf("a double-sided floor wound backwards shows %v; the page says it is lit like the good one, %v", shown, good)
	}
}

// closeColours tells whether two pixels differ by at most a couple of steps in each channel.
func closeColours(first, second [4]byte) bool {
	for channel := range 3 {
		if max(first[channel], second[channel])-min(first[channel], second[channel]) > 2 {
			return false
		}
	}
	return true
}

// A floor mirrored or flattened along its height is the same floor, and must be lit as it was,
// as a node and as an instance. A mirror (a model's left half made from its right, as exporters
// write symmetric models) turns its triangles round: glTF says their front is then the side whose
// corners go clockwise, so the fragment shader must not take a mirrored triangle's front for its
// back (gl_FrontFacing) and light it from the other side. A flattening (a scale of 0 in y, which
// changes nothing of a flat floor) has no inverse, so normals are turned by cofactors, never by
// transpose(inverse(model)), whose infinities would make the normal NaN; and as the determinant
// is then 0, its handedness is read from the cofactors too (sceneplan's handedness).
func TestAFloorMirroredOrFlattenedIsLitAsItWas(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer := newTestSceneRenderer(test)
	transforms := map[string]graphics.Matrix{
		"mirrored left for right":    graphics.Scale(graphics.Vector{-1, 1, 1, 1}),
		"flattened along its height": graphics.Scale(graphics.Vector{1, 0, 1, 1}),
		"flattened and mirrored":     graphics.Scale(graphics.Vector{-1, 0, 1, 1}),
	}
	for name, transform := range transforms {
		for _, instanced := range []bool{false, true} {
			plain, transformed := floorLitBeforeAndAfter(renderer, transform, instanced)
			if transformed != plain {
				test.Errorf("a floor %s (instanced: %v) shows %v where the plain floor showed %v", name, instanced, transformed, plain)
			}
		}
	}
}

// floorLitBeforeAndAfter draws nightGround's floor under a slanting sun, plain and then
// transformed, as a node or as its one instance, and reads the middle of each frame.
func floorLitBeforeAndAfter(renderer *SceneRenderer, transform graphics.Matrix, instanced bool) (plain, transformed [4]byte) {
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{0.3, 1, 0.2, 0}.Normalize()
	world.Environment.Ambient = 0.3
	floor := world.Nodes[0]
	floor.Transform = graphics.Identity()
	if instanced {
		floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	plain = middlePixel()
	if instanced {
		floor.Instances.Transforms[0] = transform
		floor.Instances.Dirty = true
	} else {
		floor.Transform = transform
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	return plain, middlePixel()
}

// Environment.Snow covers what is lit and faces up above its level. The sample island's peak is
// white on the desktop, so it must be white in the browser, on a phone and in a headset too, which
// draw with gles: both renderers that draw on a desktop cover a floor above the snow's level, and
// leave one below it bare. The snow here is blue, so it cannot be taken for the lit grey floor.
func TestSnowCoversAFloorAboveItsLevelInBothRenderers(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		for _, level := range []float32{-1, 1} { // the floor is at 0: above the first, below the second
			world, lens := nightGround()
			world.Environment.SunDirection = graphics.Vector{0, 1, 0, 0}
			world.Environment.Snow = &scene.Snow{Level: level, Blend: 0.5, Color: graphics.Vector{0, 0, 1, 1}}
			renderer.draw(world, lens)
			shown := middlePixel()
			covered := shown[2] > shown[0]+blueMargin
			if wantCovered := level < 0; covered != wantCovered {
				test.Errorf("%s: a floor at 0 under snow from %v shows %v; covered %v, want %v", renderer.name, level, shown, covered, wantCovered)
			}
		}
	}
}

// blueMargin is how much bluer than red a pixel must be to count as blue snow or a blue tint, in
// steps of 255.
const blueMargin = 40

// Environment.FoliageTint colours the materials marked Foliage, and only them: leaves turn with
// the season in the browser, on a phone and in a headset as on the desktop. The tint here is
// blue, so it cannot be taken for the lit grey floor.
func TestTheFoliageTintColoursOnlyFoliageInBothRenderers(test *testing.T) {
	for _, renderer := range desktopRenderers(test) {
		for _, foliage := range []bool{true, false} {
			world, lens := nightGround()
			world.Environment.SunDirection = graphics.Vector{0, 1, 0, 0}
			world.Environment.FoliageTint = graphics.Vector{0, 0, 1, 1}
			world.Nodes[0].Mesh.Material.Foliage = foliage
			renderer.draw(world, lens)
			shown := middlePixel()
			if tinted := shown[2] > shown[0]+blueMargin; tinted != foliage {
				test.Errorf("%s: a floor whose Foliage is %v shows %v; tinted %v, want %v", renderer.name, foliage, shown, tinted, foliage)
			}
		}
	}
}
