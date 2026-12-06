package gles

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 94: vertex array objects (7422570) against describing every draw, in the cases
// the change's own scenes leave out.

// fanMesh is a fan of triangles round the origin, every one with its own three vertices, so its
// vertex count is three times its triangles; with indices, or drawn in order without them.
func fanMesh(triangles int, indexed bool) (positions, normals []float32, indices []uint32) {
	for index := range triangles {
		x := float32(index)
		positions = append(positions, 0, 0, 0, x+1, 0, 0, x+1, 0, 1)
		normals = append(normals, 0, 1, 0, 0, 1, 0, 0, 1, 0)
		if indexed {
			first := uint32(3 * index)
			indices = append(indices, first, first+1, first+2)
		}
	}
	return positions, normals, indices
}

// reshape gives a mesh new vertices: a fan of that many triangles, and marks it changed.
func reshape(mesh *scene.Mesh, triangles int, indexed bool) {
	mesh.Positions, mesh.Normals, mesh.Indices = fanMesh(triangles, indexed)
	mesh.UVs = nil
	mesh.Dirty = true
}

// expectSameReads fails at the first draw that reads other vertices, UVs or indices with vertex
// array objects than without them.
func expectSameReads(test *testing.T, without, with []string) {
	test.Helper()
	for index := range min(len(without), len(with)) {
		if without[index] != with[index] {
			test.Fatalf("draw %d reads %q with vertex array objects, %q without", index, with[index], without[index])
		}
	}
	if len(without) != len(with) {
		test.Fatalf("%d draws with vertex array objects, %d without", len(with), len(without))
	}
}

// compareVertexReads runs the same frames over a context without vertex array objects and over
// one with them, and checks every draw reads the same.
func compareVertexReads(test *testing.T, frames func(test *testing.T, functions Functions, model *vertexModel)) {
	test.Helper()
	without := newVertexModel()
	frames(test, without, without)
	with := &vertexArrayModel{vertexModel: newVertexModel()}
	frames(test, with, with.vertexModel)
	if with.made == 0 {
		test.Fatal("no vertex array object was made: the frames did not take the new path")
	}
	expectSameReads(test, without.reads, with.reads)
}

// A mesh whose vertices are sent again at other sizes: grown, shrunk, without indices and with
// them again, textured and not, reads its own buffers and indices at every draw.
func TestAMeshSentAgainAtOtherSizesReadsWhatItHolds(test *testing.T) {
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		textured := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
		node := triangle(textured, []float32{0, 0, 1, 0, 0, 1})
		world := scene.New()
		world.Nodes = []*scene.Node{node}
		_, _, lens := newTexturedScene(test)
		renderer.Draw(world, lens, 640, 480)
		for step, shape := range []struct {
			triangles int
			indexed   bool
			material  *scene.Material
		}{{300, true, textured}, {1, true, &scene.Material{}}, {50, false, textured}, {2000, false, &scene.Material{}}, {7, true, textured}, {7, true, &scene.Material{}}} {
			reshape(node.Mesh, shape.triangles, shape.indexed)
			node.Mesh.Material = shape.material
			renderer.Draw(world, lens, 640, 480)
			if len(model.reads) == 0 {
				test.Fatalf("step %d drew nothing", step)
			}
		}
	})
}

// Two scene renderers and a flat one share a context, as a page with a map beside its scene does:
// each draws the same mesh in turn, the flat one in between, and every draw reads its own
// renderer's buffers.
func TestTwoSceneRenderersAndAFlatOneOnOneContextReadTheirOwnVertices(test *testing.T) {
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		first, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		second, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		flat, err := NewFlatRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		textured := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
		node := triangle(textured, []float32{0, 0, 1, 0, 0, 1})
		plain := triangle(&scene.Material{}, nil)
		world := scene.New()
		world.Nodes = []*scene.Node{node, plain}
		world.Overlay.Drawing = &draw2d.List{}
		world.Overlay.Drawing.Rectangle(draw2d.Rectangle{X: 10, Y: 10, Width: 30, Height: 30}, 4, draw2d.MustHex("#ffffff"), draw2d.MustHex("#000000"), 1)
		var card draw2d.List
		card.Rectangle(draw2d.Rectangle{X: 5, Y: 5, Width: 50, Height: 20}, 6, draw2d.MustHex("#eeeeee"), draw2d.MustHex("#222222"), 1)
		card.Text("Harbour", 10, 18, 12, draw2d.Medium, draw2d.MustHex("#000000"))
		_, _, lens := newTexturedScene(test)
		for round := range 3 {
			first.Draw(world, lens, 640, 480)
			flat.Draw(&card, draw2d.MustHex("#ffffff"), 200, 100, 1)
			second.Draw(world, lens, 320, 240)
			if round == 1 {
				reshape(node.Mesh, 40, true) // the first renderer's next draw sends it again; the second's too
			}
			second.DrawViews(world, lens, 1, []View{{Width: 100, Height: 100, View: lens.ViewMatrix(), Projection: lens.ProjectionMatrix(1), Eye: lens.Position}})
			flat.Draw(&card, draw2d.MustHex("#ffffff"), 200, 100, 1)
		}
		if !slices.ContainsFunc(model.reads, func(read string) bool { return read != "" }) {
			test.Fatal("no draw read any vertices")
		}
	})
}

// A mesh cut into pieces, because the device reads only 16-bit indices, then sent again whole
// and cut again, reads each piece's own buffers: the pieces kept past the slice's length keep
// their vertex array objects.
func TestAMeshCutIntoPiecesAndSentAgainReadsEachPiecesBuffers(test *testing.T) {
	const manyTriangles = 30000 // 90,000 vertices: more than 16-bit indices number
	compareVertexReads(test, func(test *testing.T, functions Functions, model *vertexModel) {
		model.recorder.limits = Limits{LargestTextureSide: Unlimited.LargestTextureSide}
		renderer, err := NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		node := triangle(&scene.Material{}, nil)
		world := scene.New()
		world.Nodes = []*scene.Node{node}
		_, _, lens := newTexturedScene(test)
		for _, triangles := range []int{manyTriangles, 3, manyTriangles, 2 * manyTriangles, 3} {
			reshape(node.Mesh, triangles, true)
			renderer.Draw(world, lens, 640, 480)
		}
	})
}
