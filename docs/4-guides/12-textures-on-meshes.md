# 🧱 Textures on meshes

This guide is for a program that wants pictures on its 3D surfaces. That may be a tiling detail
(stones, panels, a grid), a picture it makes at run time, or the textures a model brings. At the
end you will know how to give a material a texture, how it repeats, and what each target does with
it.

<p align="center">
  <img alt="The sample island's village drawn by OpenGL: cobbles on the square, brick walls, a slate roof, a plank door and mottled ground, each a built-in texture" src="../images/textures-village.jpg" width="640">
</p>

## A texture in four lines

```go
// square is the *scene.Mesh of a paved square
cobbles, _ := scene.BuiltInTexture("cobbles")
square.Material = &scene.Material{
	BaseColor:    graphics.Vector{0.6, 0.58, 0.55, 1},
	Texture:      cobbles,
	TextureScale: [2]float32{0.5, 0.5}, // one repeat every two units
}
```

The surface's colour is `BaseColor` × its vertex colours × the texture, lit as before. The
built-in textures are grey, so `BaseColor` tints them: one texture serves a red brick wall and a
grey one.

**Where the texture lies** comes from the mesh's `UVs`, two numbers per vertex, as `Positions`
has three: (0, 0) is the picture's top-left corner and (1, 1) its bottom-right. A mesh without UVs
takes them from where its vertices are, one unit of the model a repeat. That is x and z on what
faces up, and along the wall and up on walls (`Mesh.SurfaceUVs`). That is how a terrain or a box made in code
can wear a tiling texture with no UVs at all.

**How often it repeats** is `TextureScale`, the repeats for each unit of UV along u and v (0
counts as 1). `TextureOffset` slides it, in repeats.

## The built-in textures

`scene.BuiltInTexture(name)` paints a texture's pixels in Go the first time it is asked for and
keeps them, so every material that asks for one shares them, painted and uploaded once. Each call
gives a `Texture` of its own over them: one material can set `Sharp`, `Wrap` or `Format` without
changing any other's. Each is a square, 64 or 128 pixels a side, that
repeats without a seam (a test checks each edge runs into the other). Each has a `Gain` that
brings its average to white, so a cobbled square is as bright as its `BaseColor`. Give a
picture of your own a `Gain` for the same:

| Surfaces | Details |
|---|---|
| cobbles, masonry, plaster, shingles, planks, grass | panels, grid, stripes, carbon, hexagons, worn, camouflage, windows |

In a `.glb`, a material's extras can ask for one: `"texture": "planks", "textureScale": 2`.

## A picture of your own

Any decoded picture becomes a texture through `draw2d.Image`, the same type 2D lists draw:

```go
picture, err := draw2d.DecodeImage(file) // a PNG, JPEG or GIF
if err != nil {
	return err
}
poster := &scene.Texture{Picture: picture}
```

Give it to as many materials as you like: each renderer uploads its pixels once for each way it is
sampled (its `Wrap` and `Sharp`). To show other pixels, write them into `picture.Pixels` and call
`picture.Changed()`. Each renderer uploads it again, once, and every mesh that shows it changes. A
picture's colours are sRGB, as a PNG's are, and come out as they went in under white light.

| Setting | Values | Default |
|---|---|---|
| `Wrap` | `scene.Repeat`, `scene.Clamp`, `scene.Mirror` | Repeat |
| `Sharp` | nearest pixel (pixel art) instead of blended | smooth |
| `Format` | on the 3DS: `scene.RGBA8`, `scene.RGB565`, `scene.ETC1` | RGBA8 |

<p align="center">
  <img alt="One picture of four squares, repeated eight times across two quads: red and smooth on the left, blue and sharp on the right" src="../images/textures-tinted.png" width="256">
</p>

## Models that bring their own

`gltf.LoadScene` and `ReadScene` read a glTF's materials' base colour texture. It may be a PNG
or JPEG inside the `.glb`, in a data URI (`data:`, in any case), or beside a `.gltf`. Beside is
`LoadScene` only, as a scene read from bytes has no folder to look in. A mesh may carry several
sets of UVs, and the texture says which one it is laid by (its `texCoord`, `TEXCOORD_0` when it
names none). So that is the set read. A texture transform (`KHR_texture_transform`) is applied to
it as the scene loads.
The sampler's wrapping along u becomes `Wrap`, and a nearest magnification `Sharp`. Two
materials that name the same texture share one `scene.Texture`, and two textures that name the
same image share one picture: it is decoded once.

## What is refused

A texture that cannot be shown as the file says is refused, with an error whose code says why,
rather than drawn some other way. `draw2d.DecodeImage` refuses a picture it cannot decode
(`draw2d.image-not-decoded`). It refuses one that declares more than 16,384 × 16,384 pixels
(`draw2d.picture-too-large`) before it decodes a single one. The glTF loader holds a model's
textures to more:

| What the file does | Code |
|---|---|
| A picture that is not a PNG or a JPEG (a GIF, say: glTF allows only those two), that cannot be decoded, or that declares more than 16,384 × 16,384 pixels (`draw2d.picture-too-large` under it) | `loaders.image-not-decoded` |
| A picture whose `mimeType` (or data URI type) is another format than its own; one in a buffer view with no `mimeType` | `loaders.invalid-gltf` |
| A texture, picture or sampler number that names none, or a texture laid by a `TEXCOORD_n` its primitive lacks | `loaders.invalid-gltf` |
| Pictures whose pixels, as their headers declare them, take more memory than the file's size allows (64 bytes for each of its bytes, and at least 256 MiB, with everything else it declares) | `loaders.declares-too-much` |
| A picture beside the file, in a scene read from bytes (`ReadScene`) | `loaders.named-file-refused` |

The numbers and the `mimeType` rules are the same for every part of a glTF file: see
[the glTF guide](4-gltf-extras.md).

## On each target

| Target | What it does |
|---|---|
| OpenGL (desktop) | Textures with smaller copies for distance (mipmaps), sampled as each texture asks; their colours turned linear by the power 2.2, as in gles, so they match the same colour given as a material. A picture longer than the card's largest texture is shrunk as in gles, and `opengl.picture-shrunk` is reported once |
| OpenGL ES (browser, Android) | The same. On OpenGL ES 2 only, a picture whose sides are not powers of two is clamped, without smaller copies, as ES 2 requires; OpenGL ES 3 and WebGL2 (every browser) repeat and shrink any picture. A picture wider than the device's largest texture is shrunk to fit as it is uploaded, and `gles.picture-shrunk` is reported once; one that changes every frame is shrunk every frame, so keep such pictures within the device. See [when the device is small](15-when-the-device-is-small.md) |
| Metal | The same as the desktop, a picture past 16,384 pixels shrunk too (`metal.picture-shrunk`); written without a Mac, still to be built and looked at on one |
| Nintendo 3DS | Sides scaled to powers of two from 8 to 1024; RGBA8, RGB565 or ETC1; the texture multiplies the baked light. Water and moving nodes draw without it. See [the 3DS guide](8-3ds.md#textures) |

A scene without textures costs what it did before them. UVs live in a buffer of their own, made
only for meshes drawn with a texture (see [the measurements](../proposals/2-textures-on-meshes.md#measurements-2026-10-26)).
