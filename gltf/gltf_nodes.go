package gltf

import (
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// buildTree builds the tree of nodes under a root, marking each in built. It keeps its way down
// the tree in a list, not in the call stack, so a tree as deep as largestNodeDepth is built within
// a console's small, fixed stack (the 3DS's 128 KiB), as Walk walks it.
func (file *gltfFile) buildTree(rootNumber int, built []bool, meshes [][]*scene.Mesh) (*scene.Node, error) {
	root, err := file.buildNode(rootNumber, 1, built, meshes)
	if err != nil {
		return nil, err
	}
	levels := []buildLevel{{parent: root, children: file.content.document.Nodes[rootNumber].Children, depth: 2}}
	for len(levels) > 0 {
		level := &levels[len(levels)-1]
		if len(level.children) == 0 {
			levels = levels[:len(levels)-1]
			continue
		}
		number, depth := level.children[0], level.depth
		level.children = level.children[1:]
		child, err := file.buildNode(number, depth, built, meshes)
		if err != nil {
			return nil, err
		}
		level.parent.Children = append(level.parent.Children, child)
		levels = append(levels, buildLevel{parent: child, children: file.content.document.Nodes[number].Children, depth: depth + 1})
	}
	return root, nil
}

// buildNode builds a node, depth levels down its tree, without its children but with room for
// them, marking it in built.
// glTF's nodes form trees, so a node met a second time has two parents, or is its own ancestor:
// both are invalid, and building either would copy it once per listing, or forever.
func (file *gltfFile) buildNode(nodeNumber, depth int, built []bool, meshes [][]*scene.Mesh) (*scene.Node, error) {
	if err := checkNumber("node", nodeNumber, len(file.content.document.Nodes)); err != nil {
		return nil, err
	}
	if depth > largestNodeDepth {
		return nil, wrap(NodesTooDeep, "node "+strconv.Itoa(nodeNumber)+" is more than "+strconv.Itoa(largestNodeDepth)+" levels down", nil)
	}
	if built[nodeNumber] {
		return nil, wrap(InvalidGLTF, "node "+strconv.Itoa(nodeNumber)+" is listed twice in the tree", nil)
	}
	built[nodeNumber] = true
	definition := file.content.document.Nodes[nodeNumber]
	if err := checkNodeTransform(nodeNumber, definition); err != nil {
		return nil, err
	}
	node := &scene.Node{Name: definition.Name, Transform: nodeTransform(definition), Tags: definition.Extras}
	instances, err := file.readInstances(definition.Extensions.Instancing)
	if err != nil {
		return nil, err
	}
	var primitives []*scene.Mesh
	if definition.Mesh != nil {
		if err := checkNumber("mesh", *definition.Mesh, len(meshes)); err != nil {
			return nil, err
		}
		primitives = meshes[*definition.Mesh]
		if err := file.reservePrimitiveNodes(nodeNumber, len(primitives)); err != nil {
			return nil, err
		}
	}
	if childCount := max(len(primitives)-1, 0) + len(definition.Children); childCount > 0 {
		node.Children = make([]*scene.Node, 0, childCount)
	}
	if definition.Mesh != nil {
		attachPrimitives(node, primitives, instances, isGround(definition.Extras))
	}
	return node, nil
}

// checkNodeTransform refuses a node whose transform the schema does not allow: a matrix of other
// than 16 numbers, a translation or scale of other than 3, a rotation of other than 4, or a
// matrix whose bottom row is not 0 0 0 1 (a projection, which no translation, rotation and scale
// make). Read anyway, the missing numbers would be the identity's, and the node drawn where its
// maker never put it.
func checkNodeTransform(nodeNumber int, definition gltfNodeDefinition) error {
	parts := [...]struct {
		name   string
		values []float32
		length int
	}{{"matrix", definition.Matrix, 16}, {"translation", definition.Translation, 3}, {"rotation", definition.Rotation, 4}, {"scale", definition.Scale, 3}}
	for _, part := range parts {
		if part.values != nil && len(part.values) != part.length {
			return wrap(InvalidGLTF, "node "+strconv.Itoa(nodeNumber)+"'s "+part.name+" has "+strconv.Itoa(len(part.values))+" numbers, not "+strconv.Itoa(part.length), nil)
		}
	}
	if matrix := definition.Matrix; matrix != nil && (matrix[3] != 0 || matrix[7] != 0 || matrix[11] != 0 || matrix[15] != 1) {
		return wrap(InvalidGLTF, "node "+strconv.Itoa(nodeNumber)+"'s matrix is a projection: its bottom row is not 0 0 0 1", nil)
	}
	return nil
}

func nodeTransform(definition gltfNodeDefinition) graphics.Matrix {
	if len(definition.Matrix) == 16 {
		var matrix graphics.Matrix
		copy(matrix[:], definition.Matrix)
		return matrix
	}
	return graphics.FromTranslationRotationScale(
		vectorOrDefault(definition.Translation, graphics.Vector{}),
		vectorOrDefault(definition.Rotation, graphics.Vector{0, 0, 0, 1}),
		vectorOrDefault(definition.Scale, graphics.Vector{1, 1, 1, 1}),
	)
}

// reservePrimitiveNodes counts the child nodes attachPrimitives makes for a node showing a mesh of
// primitiveCount primitives: one for each primitive but the first. Every node showing the mesh
// gets its own, so nodes times primitives is the file's to inflate, and is counted as nodes are.
// It runs on every such node, so the error's message is written only when they are refused.
func (file *gltfFile) reservePrimitiveNodes(nodeNumber, primitiveCount int) error {
	if primitiveCount <= 1 || file.content.memory.claim(int64(primitiveCount-1), bytesPerPrimitiveNode) {
		return nil
	}
	return wrap(DeclaresTooMuch, "the nodes for the other primitives of node "+strconv.Itoa(nodeNumber), nil)
}

// attachPrimitives puts the first primitive on the node and the others on child nodes, appended to
// node.Children, which its caller sizes for them and the node's own children together. A node
// marked as ground is walkable itself (scene.Node.Ground), with the children it makes for its
// other primitives: the mark is not written on the meshes, which other nodes may show too.
func attachPrimitives(node *scene.Node, primitives []*scene.Mesh, instances *scene.Instances, ground bool) {
	node.Ground = ground
	for primitiveNumber, mesh := range primitives {
		if primitiveNumber == 0 {
			node.Mesh, node.Instances = mesh, instances
			continue
		}
		node.Children = append(node.Children, &scene.Node{Name: node.Name, Transform: graphics.Identity(), Mesh: mesh, Instances: instances, Ground: ground})
	}
}

// readInstances builds the instance transforms and colors of EXT_mesh_gpu_instancing.
func (file *gltfFile) readInstances(extension *gltfInstancingExtension) (*scene.Instances, error) {
	if extension == nil {
		return nil, nil
	}
	attribute := func(name string) ([]float32, int, error) {
		accessorNumber, found := extension.Attributes[name]
		if !found {
			return nil, 0, nil
		}
		return file.content.readAccessor(accessorNumber)
	}
	translations, _, err := attribute("TRANSLATION")
	if err != nil {
		return nil, err
	}
	rotations, _, err := attribute("ROTATION")
	if err != nil {
		return nil, err
	}
	scales, _, err := attribute("SCALE")
	if err != nil {
		return nil, err
	}
	colors, colorComponents, err := attribute("_COLOR")
	if err != nil {
		return nil, err
	}
	count := max(len(translations)/3, len(rotations)/4, len(scales)/3)
	if err := file.content.memory.reserve(int64(count), bytesPerInstance, "the instances of a node"); err != nil {
		return nil, err
	}
	return &scene.Instances{
		Transforms: instanceTransforms(count, translations, rotations, scales),
		Colors:     instanceColors(count, colors, colorComponents),
	}, nil
}

func instanceTransforms(count int, translations, rotations, scales []float32) []graphics.Matrix {
	transforms := make([]graphics.Matrix, count)
	for instance := range count {
		transforms[instance] = graphics.FromTranslationRotationScale(
			elementOrDefault(translations, instance, 3, graphics.Vector{}),
			elementOrDefault(rotations, instance, 4, graphics.Vector{0, 0, 0, 1}),
			elementOrDefault(scales, instance, 3, graphics.Vector{1, 1, 1, 1}),
		)
	}
	return transforms
}

func instanceColors(count int, colors []float32, components int) []graphics.Vector {
	if components < 3 || len(colors) < count*components {
		return nil
	}
	result := make([]graphics.Vector, count)
	for instance := range count {
		result[instance] = elementOrDefault(colors, instance, components, graphics.Vector{1, 1, 1, 1})
	}
	return result
}

// elementOrDefault returns element number `index` of a flat array with `size` components per element.
func elementOrDefault(values []float32, index, size int, fallback graphics.Vector) graphics.Vector {
	if (index+1)*size > len(values) {
		return fallback
	}
	return vectorOrDefault(values[index*size:(index+1)*size], fallback)
}

func vectorOrDefault(values []float32, fallback graphics.Vector) graphics.Vector {
	result := fallback
	for component := 0; component < len(values) && component < 4; component++ {
		result[component] = values[component]
	}
	return result
}

// rootNodesAndExtras are the chosen scene's roots and extras: the one scene names (checked by
// then), or else the first. A file without scenes shows every node, from its parentless nodes:
// holdsEveryNode says so, and that the tree must reach them all.
func (file *gltfFile) rootNodesAndExtras() (roots []int, extras map[string]any, holdsEveryNode bool) {
	document := file.content.document
	if len(document.Scenes) > 0 {
		chosen := document.Scenes[0]
		if document.Scene != nil {
			chosen = document.Scenes[*document.Scene]
		}
		return chosen.Nodes, chosen.Extras, false
	}
	return parentlessNodes(document.Nodes), nil, true
}

// parentlessNodes are the nodes no other node lists as a child: the roots of a file without scenes.
func parentlessNodes(nodes []gltfNodeDefinition) []int {
	isChild := make([]bool, len(nodes))
	for _, node := range nodes {
		for _, child := range node.Children {
			if child >= 0 && child < len(nodes) {
				isChild[child] = true
			}
		}
	}
	var roots []int
	for nodeNumber, child := range isChild {
		if !child {
			roots = append(roots, nodeNumber)
		}
	}
	return roots
}

type gltfNodeDefinition struct {
	Name        string    `json:"name"`
	Mesh        *int      `json:"mesh"`
	Children    []int     `json:"children"`
	Matrix      []float32 `json:"matrix"`
	Translation []float32 `json:"translation"`
	Rotation    []float32 `json:"rotation"`
	Scale       []float32 `json:"scale"`
	Extensions  struct {
		Instancing *gltfInstancingExtension `json:"EXT_mesh_gpu_instancing"`
	} `json:"extensions"`
	Extras map[string]any `json:"extras"`
}

type gltfInstancingExtension struct {
	Attributes map[string]int `json:"attributes"`
}

// buildTrees builds the tree under each root node. holdsEveryNode tells that the roots were
// found as the nodes no other names, so a node left unbuilt is one of a loop of ancestors.
func (file *gltfFile) buildTrees(rootNodes []int, holdsEveryNode bool, meshes [][]*scene.Mesh) ([]*scene.Node, error) {
	if err := file.content.memory.reserve(int64(len(file.content.document.Nodes)), bytesPerNode, "the nodes"); err != nil {
		return nil, err
	}
	built := make([]bool, len(file.content.document.Nodes))
	var trees []*scene.Node
	for _, nodeNumber := range rootNodes {
		node, err := file.buildTree(nodeNumber, built, meshes)
		if err != nil {
			return nil, err
		}
		trees = append(trees, node)
	}
	if holdsEveryNode && slices.Contains(built, false) {
		return nil, wrap(InvalidGLTF, "nodes that are their own ancestors have no root", nil)
	}
	return trees, nil
}
