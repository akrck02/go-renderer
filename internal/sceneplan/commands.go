package sceneplan

import (
	"cmp"
	"slices"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Command is one node to draw this frame.
type Command struct {
	Node                  *scene.Node
	World                 graphics.Matrix
	Material              *scene.Material
	SquaredCameraDistance float32
	Transparent           bool
	SeaSurface            bool // the environment's water plane: the only surface the level variation moves
	// Lights are the frame's point lights this draw takes (see Frame.Lights); none for the sea,
	// whose look is its own.
	Lights DrawLights
	// textureOrder groups the draws of one texture (see textureOrder), worked out once a frame.
	textureOrder uint64
}

// CameraMatrices are the matrices of one frame, in OpenGL's clip space (depth from -1 to 1); a
// backend with another clip space converts them.
type CameraMatrices struct {
	Projection, View, ViewProjection graphics.Matrix
}

// ComputeCameraMatrices returns the camera's matrices for a framebuffer of this size.
func ComputeCameraMatrices(lens viewpoint.Lens, width, height int) CameraMatrices {
	projection := lens.ProjectionMatrix(viewpoint.Aspect(width, height))
	view := lens.ViewMatrix()
	return CameraMatrices{Projection: projection, View: view, ViewProjection: projection.Multiply(view)}
}

// DepthBiasAxis is what a scene shader pulls a depth-biased surface (scene.Material.DepthBias)
// along: the direction the camera looks (xyz, from the view matrix) and whether its projection is
// orthographic (w: 1) or a perspective (w: 0). A perspective camera sees a point along the line to
// its eye, so the surface is pulled towards the eye; an orthographic one sees along parallel
// lines, so it is pulled along the axis, and stays where it is on screen.
func DepthBiasAxis(view, projection graphics.Matrix) graphics.Vector {
	return graphics.Vector{-view[2], -view[6], -view[10], projection[15]}
}

// IsTransparent tells whether a material is blended over what is behind it.
func IsTransparent(material *scene.Material) bool {
	return material.Transparent || material.Additive || material.Kind == scene.WaterKind || material.Kind == scene.WaterfallKind
}

// Blending is how a surface is mixed with what is behind it.
type Blending int

const (
	BlendNone     Blending = iota // opaque: it covers what is behind, and writes depth
	BlendAlpha                    // translucent: its alpha mixes it over what is behind
	BlendAdditive                 // its light, scaled by its alpha, adds to what is behind
)

// BlendingOf is how a command's surface is mixed with what is behind it.
func BlendingOf(command Command) Blending {
	switch {
	case !command.Transparent:
		return BlendNone
	case command.Material.Additive:
		return BlendAdditive
	}
	return BlendAlpha
}

// CastsShadow tells whether a command is drawn into the shadow map. A node that follows the
// camera does not: it is everywhere, and would shade everything.
func CastsShadow(command Command) bool {
	return !command.Transparent && command.Material.Kind != scene.UnlitKind && !followsCamera(command)
}

// BaseColorOf returns a material's colour, white when it is unset, times its texture's gain when
// it has one (scene.Texture.Gain), so the texture keeps the surface's brightness.
func BaseColorOf(material *scene.Material) graphics.Vector {
	color := material.BaseColor
	if color == (graphics.Vector{}) {
		color = graphics.Vector{1, 1, 1, 1}
	}
	if !IsTextured(material) {
		return color
	}
	gain := material.Texture.EffectiveGain()
	return graphics.Vector{color[0] * gain, color[1] * gain, color[2] * gain, color[3]}
}

// defaultMaterial is what a mesh without a material (a glTF file may have none) is drawn with:
// white and opaque. It is one for every such mesh, so a frame allocates nothing for them; nothing
// writes to it.
var defaultMaterial = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}

func materialOrDefault(material *scene.Material) *scene.Material {
	if material == nil {
		return defaultMaterial
	}
	return material
}

func squaredHorizontalDistance(first, second graphics.Vector) float32 {
	deltaX, deltaZ := first[0]-second[0], first[2]-second[2]
	return deltaX*deltaX + deltaZ*deltaZ
}

// collectCommands lists every node with a mesh, then the nodes that follow the camera, then the
// sea and its floor when there is water, in the planner's own list: it holds until the next call.
func (planner *Planner) collectCommands(world *scene.Scene, camera viewpoint.Lens, view Viewpoint) []Command {
	previousLength, previousFollowers := len(planner.commands), len(planner.followers)
	planner.commands, planner.walkCamera, planner.walkView = planner.commands[:0], camera, view
	planner.followers = planner.followers[:0]
	if planner.collectOne == nil {
		planner.collectOne = planner.collectNode
	}
	world.Walk(planner.collectOne)
	planner.walked = len(planner.commands)
	planner.addFollowers(camera)
	clearTail(planner.followers, previousFollowers)
	if world.Environment.Water != nil {
		planner.commands = append(planner.commands, planner.waterFloorCommand(world.Environment.Water, camera))
		planner.commands = append(planner.commands, planner.waterCommand(world.Environment.Water, camera))
	}
	clearTail(planner.commands, previousLength)
	return planner.commands
}

// clearTail zeroes what a reused list held past its new length, up to the length it had before:
// cut to [:0], its backing array would keep the last frames' nodes, and their meshes, alive.
func clearTail[Element any](list []Element, previousLength int) {
	if previousLength > len(list) {
		clear(list[len(list):previousLength])
	}
}

// collectNode adds a node's command, when it has a mesh. An instanced node whose levels differ in
// whether they blend gets two: one for its opaque levels, drawn with what is opaque, and one for
// its transparent levels, drawn after the sky (InstanceBatches gives each only its own levels).
func (planner *Planner) collectNode(node *scene.Node, transform graphics.Matrix) {
	if node.Mesh == nil {
		return
	}
	if node.FollowsCamera && node.Instances == nil {
		planner.followers = append(planner.followers, followedNode{node: node, transform: transform})
		return
	}
	if node.Instances != nil {
		if opaque, transparent := firstLevelOfEachKind(node.Mesh); opaque != nil && transparent != nil {
			planner.addCommand(node, transform, opaque)
			planner.addCommand(node, transform, transparent)
			return
		}
	}
	planner.addCommand(node, transform, planner.materialToDraw(node, transform))
}

// addCommand adds a command drawing a node in a material.
func (planner *Planner) addCommand(node *scene.Node, transform graphics.Matrix, material *scene.Material) {
	planner.commands = append(planner.commands, Command{
		Node: node, World: transform, Material: material, Transparent: IsTransparent(material),
		SquaredCameraDistance: squaredHorizontalDistance(transform.Apply(graphics.Vector{0, 0, 0, 1}), planner.walkCamera.Position),
		Lights:                planner.lightsOfNode(node, transform), textureOrder: textureOrder(material),
	})
}

// firstLevelOfEachKind is the material of a mesh's finest opaque level and of its finest
// transparent one, nil for a kind no level is of.
func firstLevelOfEachKind(mesh *scene.Mesh) (opaque, transparent *scene.Material) {
	base := materialOrDefault(mesh.Material)
	for index := range mesh.LevelCount() {
		level := mesh.Level(index)
		if level == nil {
			continue
		}
		material := levelMaterial(level, base)
		switch {
		case IsTransparent(material) && transparent == nil:
			transparent = material
		case !IsTransparent(material) && opaque == nil:
			opaque = material
		}
	}
	return opaque, transparent
}

// materialToDraw is the material of the version of a node's mesh the frame's view draws. A simpler
// version (a detail level) is a mesh of its own, with its own material (a far tree as a card with
// a picture), or its finer version's when it has none. An instanced node's cells each choose
// their level, so it keeps its mesh's.
func (planner *Planner) materialToDraw(node *scene.Node, transform graphics.Matrix) *scene.Material {
	mesh := node.Mesh
	if len(mesh.Details) == 0 || node.Instances != nil {
		return materialOrDefault(mesh.Material)
	}
	if level, visible := planner.levelToDraw(mesh, transform, planner.walkView); visible {
		return levelMaterial(level, materialOrDefault(mesh.Material))
	}
	return materialOrDefault(mesh.Material)
}

// levelMaterial is the material a version of a mesh is drawn in: its own, or finer, its finer
// version's, when it has none. A renderer drawing an instanced node's batches, each cell at its
// own level, asks it for each batch, with the command's material as finer; the batches of one
// command all blend, or all do not, as the command does (collectNode, InstanceBatches).
func levelMaterial(level *scene.Mesh, finer *scene.Material) *scene.Material {
	if level.Material != nil {
		return level.Material
	}
	return finer
}

// sortOpaqueBeforeTransparent draws opaque commands first, grouped by texture so each texture is
// bound once (untextured ones first, each group in the order it came, and those that follow the
// camera after them all), and transparent ones last, farthest first, so blending composes
// correctly. A transparent command whose distance is
// not a number (a node moved by a NaN) is drawn after all the others, rather than compared equal
// to each, which would let the sort leave a near pane before a far one.
func sortOpaqueBeforeTransparent(commands []Command) {
	slices.SortStableFunc(commands, compareForDrawing) // no reflection, no closure: no garbage
}

// compareForDrawing orders two commands as sortOpaqueBeforeTransparent draws them. It is a strict
// weak order, as a sort needs: cmp.Compare places a NaN distance below every number, so farthest
// first puts it last.
func compareForDrawing(first, second Command) int {
	switch {
	case first.Transparent != second.Transparent:
		if first.Transparent {
			return 1
		}
		return -1
	case !first.Transparent && followsCamera(first) != followsCamera(second):
		if followsCamera(first) {
			return 1
		}
		return -1
	case !first.Transparent:
		return compareTextures(first.textureOrder, second.textureOrder)
	}
	return cmp.Compare(second.SquaredCameraDistance, first.SquaredCameraDistance) // farthest first
}

func compareTextures(first, second uint64) int {
	switch {
	case first < second:
		return -1
	case first > second:
		return 1
	}
	return 0
}

// splitOpaqueAndTransparent cuts the sorted commands where the transparent ones start.
func splitOpaqueAndTransparent(commands []Command) (opaque, transparent []Command) {
	for index, command := range commands {
		if command.Transparent {
			return commands[:index], commands[index:]
		}
	}
	return commands, nil
}

// defaultDeepWater is the colour of deep water when the scene gives none: a dark, translucent teal.
var defaultDeepWater = graphics.Vector{0.05, 0.22, 0.28, 0.85}

// waterFloorDarkening is how much darker than deep water the floor under it is drawn.
const waterFloorDarkening = 0.6

// waterCommand returns a large water plane that follows the camera horizontally. Its node is made
// again only when the sea's size changes, so a frame of the same sea allocates nothing for it.
func (planner *Planner) waterCommand(water *scene.Water, camera viewpoint.Lens) Command {
	if planner.waterPlane == nil || planner.waterPlaneSize != water.Size {
		planner.waterPlane = &scene.Node{Name: "water", Mesh: newWaterGrid(water.Size, planner.WaterGridDivisions)}
		planner.waterPlaneSize = water.Size
	}
	mesh := planner.waterPlane.Mesh
	deepColor := water.Deep
	if deepColor == (graphics.Vector{}) {
		deepColor = defaultDeepWater
	}
	mesh.Material.BaseColor = deepColor
	world := graphics.Translate(graphics.Vector{camera.Position[0], water.Level, camera.Position[2], 0})
	return Command{Node: planner.waterPlane, World: world, Material: mesh.Material, SquaredCameraDistance: -1, Transparent: true, SeaSurface: true}
}

// waterFloorCommand returns an opaque dark floor under the water, so that nothing behind the
// scene shows through the translucent surface where the geometry ends. Like the surface, it is
// made again only when the sea's size changes.
func (planner *Planner) waterFloorCommand(water *scene.Water, camera viewpoint.Lens) Command {
	if planner.waterFloor == nil || planner.waterFloorSize != water.Size {
		mesh := newWaterPlane(water.Size)
		mesh.Material = &scene.Material{Name: "water floor", Kind: scene.UnlitKind, DoubleSided: true}
		planner.waterFloor = &scene.Node{Name: "water floor", Mesh: mesh}
		planner.waterFloorSize = water.Size
	}
	material := planner.waterFloor.Mesh.Material
	deep := water.Deep
	material.BaseColor = graphics.Vector{deep[0] * waterFloorDarkening, deep[1] * waterFloorDarkening, deep[2] * waterFloorDarkening, 1}
	depth := water.Level - water.Effective().FloorDepth
	world := graphics.Translate(graphics.Vector{camera.Position[0], depth, camera.Position[2], 0})
	return Command{Node: planner.waterFloor, World: world, Material: material}
}

// defaultWaterGridDivisions is the number of cells per side of the water surface.
const defaultWaterGridDivisions = 256

// newWaterGrid returns the water surface as a grid whose cells are small near its centre (the
// camera) and large far away, so a varying surface (tides) meets the coast accurately nearby.
func newWaterGrid(size float32, divisions int) *scene.Mesh {
	if size <= 0 {
		size = 1000
	}
	if divisions <= 0 {
		divisions = defaultWaterGridDivisions
	}
	half := size / 2
	vertices := divisions + 1
	// made at their size at once: grown by append, the slices of a grid this size were most of
	// planning a scene's first frame
	mesh := &scene.Mesh{Name: "water",
		Positions: make([]float32, 0, 3*vertices*vertices), Normals: make([]float32, 0, 3*vertices*vertices),
		Indices:  make([]uint32, 0, 6*divisions*divisions),
		Material: &scene.Material{Name: "water", Kind: scene.WaterKind, Transparent: true, DoubleSided: true}}
	for row := range vertices {
		for column := range vertices {
			mesh.Positions = append(mesh.Positions, half*denseNearCentre(column, vertices), 0, half*denseNearCentre(row, vertices))
			mesh.Normals = append(mesh.Normals, 0, 1, 0)
		}
	}
	for row := range divisions {
		for column := range divisions {
			corner := uint32(row*vertices + column)
			next := corner + uint32(vertices)
			mesh.Indices = append(mesh.Indices, corner, next, corner+1, corner+1, next, next+1)
		}
	}
	return mesh
}

// denseNearCentre maps a grid index to -1..1 with a quadratic spacing: fine in the middle.
func denseNearCentre(index, count int) float32 {
	linear := 2*float32(index)/float32(count-1) - 1
	if linear < 0 {
		return -linear * linear
	}
	return linear * linear
}

func newWaterPlane(size float32) *scene.Mesh {
	if size <= 0 {
		size = 1000
	}
	half := size / 2
	return &scene.Mesh{
		Name:      "water",
		Positions: []float32{-half, 0, -half, half, 0, -half, -half, 0, half, half, 0, half},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0},
		Indices:   []uint32{0, 2, 1, 1, 2, 3},
		Material:  &scene.Material{Name: "water", Kind: scene.WaterKind, Transparent: true, DoubleSided: true},
	}
}

// WaveLengthFor is the length of the sea's main wave, 1 without water.
func WaveLengthFor(water *scene.Water) float32 {
	if water == nil {
		return 1
	}
	if length := water.Effective().WaveLength; length > 0 {
		return length
	}
	return 1
}

// ShallowColorOf is the colour of shallow water, with a default when it is unset.
func ShallowColorOf(water *scene.Water) graphics.Vector {
	if water.Shallow == (graphics.Vector{}) {
		return graphics.Vector{0.3, 0.62, 0.6, 0.5}
	}
	return water.Shallow
}

// WindDirection is the horizontal direction of the wind, normalised, as x and z.
func WindDirection(wind scene.Wind) (float32, float32) {
	direction := graphics.Vector{wind.Direction[0], 0, wind.Direction[2], 0}.Normalize()
	return direction[0], direction[2]
}
