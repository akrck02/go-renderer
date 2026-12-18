# 🧾 glTF extras read by the renderer

glTF describes geometry and materials, but not things like the sky at night, the tide or which
surfaces you can walk on. The renderer reads those from the file's *extras*: free JSON that glTF
allows on scenes, nodes, meshes and materials. Any program that writes glTF (Go Scene Builder does)
can use them. Why extras and not an extension of our own? Every glTF reader keeps extras and is free
to ignore them. So a file that uses them still opens in any other viewer. A required extension of
our own would make those viewers refuse it.

<table>
<tr><th width="50%">The sky by day</th><th width="50%">The same sky at night</th></tr>
<tr>
<td><img alt="Clouds drifting over the harbour house by day" src="../images/walk-light.png"></td>
<td><img alt="Stars and darker clouds over the harbour house at night, the label still lit" src="../images/walk-dark.png"></td>
</tr>
<tr><td colspan="2" align="center">The sample island is built in Go, but it uses the same settings a file gives here: <code>sky.clouds</code>, <code>sky.stars</code>, the <code>moon</code>, a constellation, a <code>label</code> with an <code>icon</code> and a <code>badge</code>.</td></tr>
</table>

* scene `extras.environment`: `sunDirection`, `sunColor`, `skyZenith`, `skyHorizon`, `groundAmbient`, `ambient`. Each light value the file gives is drawn as it is, 0 as none. One it leaves out keeps the default.
* scene `extras.environment` also: `fog {color, near, far}`, `verticalScale`, `wind {direction, strength}`, `sky`:
  * `nightZenith`, `nightHorizon`, `nightAmbient`, `twilightColor`, `celestialPole`: vectors
  * `stars {density, brightness, twinkle, daytimeVisibility}`
  * `moon {direction, size (degrees), color, phase (0 new, 0.5 full), light}` or `false`
  * `clouds {coverage, color, speed, scale}`
  * `constellations [{name, stars: [[x, y, z], ...] as seen at midnight, lines: [[first, second], ...], color}]`
  * `dayImage`, `nightImage`: `"panorama.png"` or `{faces: [+X, -X, +Y, -Y, +Z, -Z]}`. The paths are relative to the glTF file (PNG or JPEG), and read as a texture's are. *Buffers and pictures* below says which files a scene may name. A scene read from bytes (`ReadScene`) has no folder, so it can name none. The night image turns with the stars
* scene `extras.environment` also: `snow {level, blend, color}`. Lit surfaces facing up above `level` turn white, fading in over `blend`.
* scene `extras.environment` also: `foliageTint [r, g, b, amount]`, the colour foliage materials take (a season's)
* material `extras.kind`: `lit` | `unlit` | `glow` (lit by day, shining with its own colour in the dark). Without it, a material of `KHR_materials_unlit` is unlit. It may also be `water` | `waterfall` when the [water reader](#-water-read-by-the-water-package) is passed in. Without the reader, they are lit.
* material `extras.foliage: true` takes the environment's `foliageTint`
* material `extras.depthBias`: the share of its distance the surface is pulled towards the camera. Rivers and roads lying on the terrain then stay visible over its simpler far versions.
* material `extras.sway`: how much the wind bends it (plants modelled with height 1 and the base at the origin)
* material `extras.texture`: a built-in texture (`cobbles`, `planks`, `panels`…, see [textures on meshes](12-textures-on-meshes.md)) for a material without a texture of its own, repeated `extras.textureScale` times a unit of UV. *Deprecated:* `extras.pattern` and `extras.patternScale` (the size of one stone, course or board in model units) still give the same texture, at the scale that keeps cells of that size
* mesh `extras.detail`: `[{"mesh": index, "screenSize": fraction of the screen height}, ...]`, simpler versions from finer to coarser; the renderer culls instanced nodes by cells and picks a level per cell
* mesh, primitive or node `extras.ground: true`: walkable surface (on a node, only that node: other nodes showing the same mesh stay as they are)
* node `extras.label`, `icon`, `badge`, `label_color`, `pinned`: the [overlay](3-overlay.md). A node may have a `label` (text), an `icon` (a [Lucide](https://lucide.dev/icons) name) or a `badge` (a short text). Then it gets a label above it, as high as its mesh. `label_color` (`"#rrggbb"`) tints the icon and the badge. With `pinned` (a number) it becomes that line of the header instead: `{"label": "12:00", "icon": "clock", "pinned": 1}`

## 🧩 Extras of your own

A program can keep its own things in a file's extras too, and read them with an **extension** it
passes to the loader. The loader calls the extension's `Material` function for each material it
built. It calls its `Scene` function once the scene is built. Both get the extras and the file, whose
accessors they may read. Nothing is registered anywhere: a scene loaded without the extension
simply ignores those extras.

```go
lava := gltf.Extension{
	Name: "lava",
	Material: func(material *scene.Material, extras map[string]any, _ gltf.File) error {
		if extras["kind"] == "lava" {
			material.Shading = lavaShading // a *scene.Shading the program made
		}
		return nil
	},
}
world, err := gltf.LoadScene("volcano.glb", lava)
```

Every lava material in `volcano.glb` now draws with the program's shading. An error the
extension returns stops the loading, with its own code; an accessor its extras name badly
(`file.AccessorNamed(extras, "heights")`) is `loaders.invalid-gltf`. Numbers and vectors are read
as the loader reads its own: `gltf.ExtraNumber(extras, "glow", 1)` and `gltf.ExtraVector(extras,
"color", fallback)` keep the fallback where a value is missing, is not a number, or is too large
for a float32 (`1e39` is valid JSON, but would become infinity).

An extension that keeps something between a file's materials and its scene (the rivers met, to
shade once the sea is known) sets `Begin` too. The loader calls it once each file's JSON and
buffers are read, before anything of its scene is built. So one extension can read many files,
and a file that failed half-way leaves nothing to the next.

## 🌊 Water, read by the water package

The core reads no water. The `water/waterfile` package is the extension that does, and a program
passes it to the loader, as the viewer does:

```go
world, err := gltf.LoadScene("island.glb", waterfile.NewReader())
sea := water.SeaIn(world) // nil when the file has no sea
```

It reads these keys, which files have always used:

* scene `extras.environment.water`: `{level, deep, shallow, size, waveLength, floorDepth, colorDepth, shoreFade, variation}`, a `water.Sea` added to the scene. The sea fades into the shore over `shoreFade` of depth, with a line of foam
* `water.variation`: the sea's tide, one harmonic that differs from place to place. It holds `{minimum: [x, z], maximum: [x, z], columns, rows, inPhase: accessor, inQuadrature: accessor, angle}`. The offset at a point is `inPhase·cos(angle) + inQuadrature·sin(angle)`. A simulation turns the angle with `Sea.SetTideAngle`; walking uses `Sea.LevelAt(x, z)`
* material `extras.kind`: `water` is a river (`water.River`, with the sea's waves), `waterfall` a waterfall (`water.Waterfall`); both are translucent. Rivers keep their own colour and do not follow the tide

A tide's columns and rows are whole numbers from 1 to 2,147,483,647. That is what a 32-bit int
holds, so a grid means the same on a console as on a desktop. Each grid holds one value per cell,
and its accessors are named by whole numbers. Its `maximum` lies past its `minimum` in both x and
z, so the area has cells to place the values in. Each side is checked on its own, as two negative sides could
multiply to the right count. A tide that breaks these is refused with `waterfile.invalid-tide`.

## 🧱 What a file may hold

The loader reads glTF 2.0 and refuses, with the error code `loaders.invalid-gltf`, a file that
breaks its rules instead of drawing something half broken:

* **Nodes form trees.** No node has two parents, and none is its own ancestor. A node listed twice
  (by two parents, or in a loop) is refused: built as written, it would be copied once per listing,
  or forever.
* **The scene.** `scene` chooses one of `scenes`, whose `nodes` are the roots; without `scene`,
  the first is shown. A file without scenes shows every node, from those no other node lists as
  a child. Then every node must be reached from them, so a loop with no root is refused.
* **Numbers that name something** must name one that exists. That goes for a scene, a node, a
  mesh, a material, a buffer, a buffer view and an accessor. It goes too for a texture, its picture
  or its sampler, a mesh in the `detail` extras and the two stars of a constellation's line. All
  are held to it alike. One that names none, -1, past the last or not whole (`0.5`) is refused. It
  is not read as if it were not there, nor cut to the number below. A `detail` level
  naming a mesh with no triangles is left out: that mesh has nothing to draw in the finer one's
  place.
* **A picture says what it is.** One in a buffer view declares its `mimeType`. Any picture's
  `mimeType` is its own format (`image/png` for a PNG, `image/jpeg` for a JPEG). A PNG declared
  `image/jpeg` is refused, as a viewer that trusts the declaration would read it wrong. A picture
  in a data URI with no `mimeType` is declared by the URI's own media type
  (`data:image/png;base64,…`). It is held to it the same way. glTF's schema allows only
  `image/png` and `image/jpeg` as written, but both are read leniently, as browsers read them.
  They are read in any case, with parameters set aside (`image/jpeg; charset=binary`). The names
  exporters write besides the registered ones are read as that format: `image/jpg` and
  `image/pjpeg` for a JPEG, `image/x-png` for a PNG. Only a picture of another format than the one
  declared is refused.
* **Buffers and pictures** are in the .glb, or in a base64 data URI (`data:` and `;base64`, in
  any case). They can also be in a file beside the document, named by a percent-encoded URI (`my%20plan.bin` for
  `my plan.bin`). `ReadScene` has no folder, so
  it reads only the first two. Which files a scene may name follows who chose it. A file the
  program opened with `LoadScene` was chosen, so its names are read wherever they lead: exporters
  write `../textures/grass.png`, and `%2E%2E/` or a symbolic link reach the same. A scene read with
  `ReadScene` came as bytes (over a network, inside a program), and nobody chose it on this disk.
  So it may name no file at all, in any form. It is refused with `loaders.named-file-refused`, a
  code of its own, so a program can tell it from a damaged file. The same goes for buffers,
  textures and sky images. Textures that name one image, even with different samplers,
  share one picture: the image is decoded once.
* **Buffer views** lie inside their buffer; **accessors** lie inside their buffer view, and their
  counts are not negative. An accessor without a buffer view reads as zeros, at most 2²⁴ elements.
  A **sparse** accessor's substitutions are applied: each names one of its elements, and its
  indices and values lie inside their buffer views.
* **Indices** are unsigned bytes, shorts or integers, one per element, and each names a vertex of
  its primitive.

A file that lists in `extensionsRequired` an extension the loader does not read (Draco compression,
for one) is refused with `loaders.extension-required`, as glTF asks: its meshes could not be read.
The three it reads are `KHR_mesh_quantization`, `EXT_mesh_gpu_instancing` and
`KHR_texture_transform`. A base colour texture's transform holds an offset, a rotation and a
scale; gltfpack writes one to undo the UVs it quantized. It is applied at load to a copy of the UVs
for each mesh, so meshes sharing a UV accessor are each moved once. The UV set laid is the one the
texture names (`texCoord`), or its transform's. It is `TEXCOORD_0` unless either says otherwise.
A primitive without that set is refused, as its texture would have nothing to lie on. `LoadModel` reads no
nodes, and a quantized file's positions only come right through its nodes' transforms, so it
refuses such a file with `loaders.extension-required`: `LoadScene` reads it.

A file is also read with an eye on what it asks for, since a stranger may hand it in:

* **Memory.** Each accessor is decoded once, however many nodes name it. The loader makes a
  file's accessors' values, its indices, its instances and its nodes. It also makes a child node
  for each primitive past the first, in every node showing a mesh. All that may take 64 bytes for
  each byte of the file and its buffers, and at least 256 MiB. Past that the file is refused with
  `loaders.declares-too-much`. A kilobyte that declares millions of instances is such a file.
* **Pictures** (textures and the sky's) declaring more than 16,384 × 16,384 pixels are refused,
  with `draw2d.picture-too-large` under `loaders.image-not-decoded`, before their pixels are made.
* **Vertices that are not numbers** (NaN, infinite) are read, and reported once for the file with
  `loaders.vertex-not-finite` on log/slog's default logger. The scene's bounds leave them out, so
  the cameras still frame the rest.

---

[← All the documentation](../1-overview.md)
