# Lesson 6: scenes from files

Building meshes in Go is good for learning and for things a program generates. Real islands are
modelled in a 3D editor, or built from a map by a tool. In this lesson you load a **glTF** file,
add the renderer's own information to it through **extras**, and carry the scene inside the
program.

| Mission | Pieces | Time |
|---|---|---|
| The island from a file | `gltf.LoadScene`, extras, `waterfile`, `ReadScene` | 10 min |

#### The idea

glTF is a **shipping container for 3D**: every tool packs it the same way, so the renderer can unload one from anyone. What the standard boxes have no room for (the tide, the walkable ground, a label) travels in the **extras**, a note taped to each box.

## glTF in one paragraph

[glTF 2.0](https://www.khronos.org/gltf/) is the open format for 3D scenes: nodes, meshes and
materials, in a `.gltf` (JSON beside its binary buffers) or a single `.glb`. Blender exports it
(*File → Export → glTF 2.0*), and so does Go Scene Builder, which turns a 2D map and a relief into
a whole scene.

## Opening a file

The island of this lesson is a small file made for it: `docs/3-the-quest/island.glb`, beside these
pages in the Go Renderer folder. It holds lesson 1's hill (walkable, in grass), the tower with its
*North Point* label, the glowing lamp, and the sea and the wind. Copy it beside your `main.go`. In
`main`, instead of building the scene by hand:

```go
world, err := gltf.LoadScene("island.glb", waterfile.NewReader())
if err != nil {
	log.Fatal(err)
}
if sea := water.SeaIn(world); sea != nil {
	options.Blocked = sea.Blocks(world) // the walker stays out of the sea
}
if err := viewer.Run(world, options, "Island", nil); err != nil {
	log.Fatal(err)
}
```

The sea is not the core's: it is the `water` package's, and `waterfile.NewReader()` is the
extension that reads it from the file's extras. Leave it out and the island loads dry. Its
`Blocks` tells the viewer where the walker must stop, at the water's edge.

That is the heart of `cmd/visor`: from the Go Renderer folder,
`go run ./cmd/visor docs/3-the-quest/island.glb` opens the file without writing a line, and
`-sample island` opens a built-in island instead.

The loader reads the node tree, positions, normals, vertex colours (`COLOR_0`), UVs
(`TEXCOORD_0`, or the set the texture names), indices, the base colour of materials and its
texture (a PNG or JPEG in the file or beside it, with its sampler's wrapping, moved or turned by
`KHR_texture_transform`), `doubleSided` and `alphaMode`, unlit materials
(`KHR_materials_unlit`), compressed attributes (`KHR_mesh_quantization`) and instancing
(`EXT_mesh_gpu_instancing`).

It passes over the rest, and the file still opens. It skips cameras, animations, skins and
morph targets, and lights (`KHR_lights_punctual`). It skips the other `KHR_materials_`
extensions and maps (normals, roughness, emission). It skips extra UV or colour sets too
(`TEXCOORD_1` when no texture names it, `COLOR_1`). A file that *requires* an extension the loader does not know is refused with an
error rather than drawn wrong.

`alphaMode` says how a surface's opacity is used. `BLEND` makes it see-through: it is drawn after
everything else, mixed over what is behind it. `MASK` cuts it instead, which is how leaves, grass
and fences are drawn as flat cards with a picture on them: where the opacity is under
`alphaCutoff` (0.5 if the file gives none) nothing is drawn, and the rest is drawn solid, sorted
and casting shadows as any opaque surface does (`scene.Material.AlphaCutoff`). gles, opengl, Metal
and the 3DS cut it; the software, Vulkan and WebGPU backends draw such a card whole for now.
In opengl and Metal its shadow, and what a sea sees of it as ground, is cut as the card is: the shadow
and ground depth passes read the card's opacity, picture included, and only a masked caster binds its
texture there. Those passes draw the whole casters first and the masked ones after, so a forest
that mixes them switches its depth program once a pass, not once a tree.

## Extras: what glTF cannot say

glTF has no word for the tide, the walkable ground or a label. It lets any object carry free JSON,
its **extras**, and Go Renderer reads its own there. In Blender, *custom properties* become extras
when *Include → Custom Properties* is ticked in the exporter.

| On | Extra | Becomes |
|---|---|---|
| The scene | `environment`: `sunDirection`, `fog`, `wind`, `sky`, `snow`… | `world.Environment` (lesson 3) |
| The scene | `environment`: `water`, read by `waterfile.NewReader()` | A `water.Sea` in the scene, found with `water.SeaIn` |
| A mesh, a primitive or a node | `"ground": true` | `Mesh.Ground`: walkable, found by `GroundHeight` |
| A material | `"kind": "glow"`, `"sway": 0.3`, `"texture": "cobbles"`, `"textureScale": 0.5` | `Material.Kind`, `Sway`, a built-in `Texture` and its `TextureScale` (lessons 1–3) |
| A mesh | `"detail": [{"mesh": 3, "screenSize": 0.05}]` | Simpler versions drawn far away |
| A node | `"label"`, `"icon"`, `"badge"`, `"label_color"`, `"pinned"` | A label, or a line of the header (lesson 4) |

A node's extras, all of them, are also in `node.Tags`, for your program's own data: a lighthouse's
range, a building's owner. For example, a node exported like this:

```json
{
  "name": "harbour",
  "mesh": 0,
  "extras": { "label": "Harbour", "icon": "anchor", "berths": 12 }
}
```

gets a label with an anchor, and `node.Tags["berths"]` holds `12` (a `float64`, as JSON numbers
are). The full list is in [glTF extras](../4-guides/4-gltf-extras.md).

## Finding nodes

A loaded scene is the same `scene.Scene` you built by hand, so everything in lessons 2 to 5 works
on it. To animate a node, find it by name:

```go
// findNode finds the first node of a name in a tree of nodes, or nil.
func findNode(nodes []*scene.Node, name string) *scene.Node {
	for _, node := range nodes {
		if node.Name == name {
			return node
		}
		if found := findNode(node.Children, name); found != nil {
			return found
		}
	}
	return nil
}
```

and then, in `main`, after the scene is loaded:

```go
lamp := findNode(world.Nodes, "lamp")
```

## Carrying the scene inside the program

A program for a web page or a phone has no files beside it. Embed the `.glb` and read it from its
bytes (`ReadScene` takes any `io.Reader`). Here is a whole program that does, with `island.glb`
beside it:

```go
package main

import (
	"bytes"
	_ "embed" // go:embed needs the package, even when nothing in it is named
	"flag"
	"log"

	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/viewer"
	"github.com/akrck02/go-renderer/water"
	"github.com/akrck02/go-renderer/water/waterfile"
)

//go:embed island.glb
var islandFile []byte

func main() {
	options := viewer.DefaultOptions()
	options.RegisterFlags(flag.CommandLine)
	flag.Parse()

	world, err := gltf.ReadScene(bytes.NewReader(islandFile), waterfile.NewReader())
	if err != nil {
		log.Fatal(err)
	}
	if sea := water.SeaIn(world); sea != nil {
		options.Blocked = sea.Blocks(world)
	}
	if err := viewer.Run(world, options, "Island", nil); err != nil {
		log.Fatal(err)
	}
}
```

The buffers and pictures must be inside the file, as a `.glb`'s are, or written into it as
`data:` URIs. `ReadScene` refuses any other file the scene names, with the error code
`gltf.NamedFileRefused`, and here is why: bytes that came over a network have no folder of their
own, and a name like `../../secrets.txt` could reach anywhere on the disk. `LoadScene` does read
the files beside a scene, even in a folder above it (`../textures/grass.png`), because you chose
that file yourself: the trust follows whoever picked it.

#### Checkpoint

`go run ./cmd/visor docs/3-the-quest/island.glb` opens a scene made elsewhere, and its *North Point* label, its sea and its walkable ground come with it: press `Tab` and walk up the hill. A file from Blender or Go Scene Builder opens the same way.

![Achievement unlocked: Librarian](../images/tutorial/quest/achievement-librarian.svg)

## What you learnt

- `gltf.LoadScene` opens a `.glb` or `.gltf`; `ReadScene` reads embedded bytes. Extensions such as
  `waterfile.NewReader()` read what belongs to packages outside the core, as the sea.
- Extras carry what glTF cannot: the environment, the ground, material kinds, labels.
- A loaded scene is an ordinary `scene.Scene`: find nodes by name and change them.

## Final challenge · Lighthouse keeper

Back in lesson 5's program, build a **second lighthouse** on the island's eastern shore, shorter and red, with its own lamp turning **the other way** and its own label.

> **Hint:** the tower is another node with `box`; the lamp a child of it; `GroundHeight` says where the shore's ground is; the edit function already turns one lamp and can turn two.

Try it on your own first, then compare with the solution.

![The final challenge at night: North Point and the red East Light, both lamps glowing](../images/tutorial/final.jpg)

<details>
<summary>🔓 Show the solution</summary>

```go
height, _ := world.GroundHeight(18, 0)
second := &scene.Node{Name: "east lighthouse", Transform: graphics.Translate(graphics.Vector{18, height, 0, 1}),
	Mesh: box(1.5, 5, 1.5, graphics.Vector{0.75, 0.2, 0.15, 1})}
secondLamp := &scene.Node{Name: "east lamp", Transform: graphics.Translate(graphics.Vector{0, 5, 0, 1}),
	Mesh: box(2, 0.4, 0.4, graphics.Vector{1, 0.85, 0.3, 1})}
secondLamp.Mesh.Material.Kind = scene.GlowKind
second.Children = append(second.Children, secondLamp)
world.Nodes = append(world.Nodes, second)
world.Overlay.AddLabel(&scene.Label{Node: second, Height: 6, Icon: "lightbulb", Text: "East Light"})

// in the edit function, after the first lamp:
secondLamp.Transform = graphics.Translate(graphics.Vector{0, 5, 0, 1}).Multiply(graphics.RotateY(-angle))
```

</details>

![Rare achievement unlocked: Lighthouse keeper](../images/tutorial/quest/achievement-final.svg)

## Well done

![Every achievement of the quest](../images/tutorial/quest/achievements-all.svg)

## Where next

You have used every part of Go Renderer a program usually needs. From here:

- **Put an interface over the island**: panels, buttons, sliders, with
  [Go UI](https://github.com/akrck02/go-ui). Its own tutorial starts where this one ends.
- **Run it elsewhere**: [in a web browser](../4-guides/5-web.md) and [on Android](../4-guides/6-android.md).
- **Understand the inside**: [architecture](../4-guides/1-architecture.md), the [overlay](../4-guides/3-overlay.md), and
  how a frame is planned and drawn.
- **Look things up** in [the reference](../5-reference/0-packages.md).

---

[← Lesson 5](5-editing-with-the-pointer.md) · [Tutorial](0-the-quest.md) · [Reference →](../5-reference/0-packages.md)
