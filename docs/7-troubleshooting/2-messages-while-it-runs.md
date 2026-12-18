# 🧰 Messages while it runs

This page is for anyone whose program started but then printed an error or a warning. Find the
message you see, and read the fix under it.

## The visor's flags and files

### `visor.unknown-sample: "desert"`

`-sample` names a scene built into the visor, and there are two: `island` and `night`. The visor
exits with code 2. Pick one of them, or give a file instead: `go run ./cmd/visor island.glb`.

### `visor.no-scene`: the visor prints only its usage

The visor opens one scene file, or a sample named with `-sample`, and was given neither. It
prints its usage, not the code, and exits with code 2. Name one file:
`go run ./cmd/visor island.glb`, or `go run ./cmd/visor -sample island`.

### `visor.extra-arguments: -walk`

Something came after the scene: a second file, a file beside `-sample`, or a flag after the file.
Go reads flags only up to the first argument that is not one, so in `visor island.glb -walk` the
`-walk` is one more file. The words name what was left over; the visor exits with code 2. Put the
flags first and name one scene: `go run ./cmd/visor -walk island.glb`.

### `triangle.unknown-backend: "nowhere"` or `triangle.extra-arguments: scene.glb`

The triangle draws with the backend `-backend` names, and takes nothing else. A name no backend
has is `triangle.unknown-backend`; a word after the flags (a file, or a flag after a word, which
Go reads as one more word) is `triangle.extra-arguments`. Either way it prints its usage and
exits with code 2. Name one of opengl, software, vulkan, metal or webgpu, and no file:
`go run ./cmd/triangle -backend software`.

### `visor.capture-is-the-scene: scene.gltf`

`-capture` names the PNG to write, and it named the scene being opened, itself or through a link.
Writing the frame would lose the scene, so the visor writes nothing and exits with code 2. Give
the PNG its own name: `go run ./cmd/visor -capture frame.png scene.gltf`.

### `visor.profile-is-the-scene: scene.gltf` or `visor.profile-is-the-capture: frame.png`

`-cpu-profile` names the file to write the profile to, and it named the scene being opened or the
PNG `-capture` writes. The profile would lose the scene, or one of the two files the other, so the
visor writes nothing and exits with code 2. Give the profile its own name:
`go run ./cmd/visor -cpu-profile cpu.out scene.gltf`.

### `visor.invalid-flag: flag provided but not defined: -scene.glb`

A file whose name starts with `-` is read as a flag. When the file is there, the visor says so
under the error; put `--` before it, which ends the flags: `go run ./cmd/visor -- -scene.glb`
(or name it `./-scene.glb`).

### `visor.invalid-flag: invalid value "0" for flag -width: viewer.not-positive: "0"`

`-width`, `-height` and `-benchmark` count pixels or frames, so they take a whole number above
zero. The visor prints its usage and exits with code 2. Give a positive number, or leave the flag
out for its default. A side wider than 16384 pixels is `viewer.too-large` instead: OpenGL 4.1
promises framebuffers that wide, and X11 ends a program that asks for much more (`BadValue`).
An unknown flag gives `visor.invalid-flag` alone. It has four cousins:

- `viewer.not-a-whole-number`: those three flags are written in digits, as `800`; `800.0`, `8e2`
  and words are refused. Spaces around the number are fine.

- `viewer.invalid-point`: `-look-at` wants two finite numbers, `x,z`.
- `viewer.not-finite`: `-sun-elevation`, `-pitch`, `-zoom` and the other number flags take no
  `NaN` or `Inf`, which would keep the view moving forever.
- `viewer.unknown-backend`: `-backend` takes `opengl`, `metal` or `automatic`.

### `visor.profile-not-started: …/cpu.out: open …: no such file or directory`

`-cpu-profile` writes a profile of the processor to the file it names, and the file could not be
created: its folder does not exist, or you may not write there. The visor exits with code 1. Make
the folder first, or name a file in one you can write to.

## Scenes the loader refuses

### `loaders.declares-too-much: the instances of a node`

The file asks for more memory than its size makes sense of. What the loader builds from it may
take 64 bytes for each byte of the file and its buffers, and at least 256 MiB. The message names
what asked for too much:

- `the instances of a node`, `accessor 3`, `a copy of accessor 3`, or `transformed UVs of accessor 3`.
- `the detail levels of mesh 0`: every primitive of a mesh gets its whole `detail` list.
- `the points of accessor 3`: `LoadModel` gives every primitive points of its own.
- `the pixels of texture picture in buffer view 2` or `the pixels of sky image night.png`. A
  picture counts what `draw2d.DecodingBytes` says decoding it takes, from its header, before it
  is decoded. That is 4 bytes a pixel for an 8-bit colour PNG, and more for grey, a palette,
  16-bit colour or a JPEG.
- `the nodes for the other primitives of node 4`. A node showing a mesh of several primitives
  gets a child node for each primitive but its first. So every node showing the mesh multiplies
  them.
- `the nodes`: each node counts what the loader keeps for it, about 300 bytes, though `{},`
  writes one in three bytes.

A real model never grows that much. A broken export or a hostile file does (a kilobyte declaring
millions of instances of zeros). Export the file again; if it is real and still refused, open an
issue with it.

### `loaders.extension-required: KHR_draco_mesh_compression`

The file lists in `extensionsRequired` an extension the loader does not read, here Draco
compression. So its meshes could not be read; glTF says such a file must not be loaded. The
loader reads `KHR_mesh_quantization`, `EXT_mesh_gpu_instancing`, `KHR_texture_transform` and
`KHR_materials_unlit`.
Export the file again without the extension (Blender: untick *Compression*). `LoadModel` also
refuses a `KHR_mesh_quantization` file this way, as it reads no nodes: load it with `LoadScene`.

### `draw2d.picture-too-large: 50000 × 50000 pixels`

A picture (a texture, a sky, one you decode with `draw2d.DecodeImage`) declares more than
16,384 × 16,384 pixels, the largest most graphics chips hold. It is refused from its header,
before its pixels are made. Save it smaller: a larger one would be shrunk to fit anyway. Under the
loader it comes as `loaders.image-not-decoded`.

### `WARN loaders.vertex-not-finite: a vertex's position is not a number or is infinite: …`

A warning, printed once for the file, which is still read: some vertices are NaN or infinite, a
broken export. The cameras frame the rest; what the chip draws of those triangles is up to it.
Export the model again.

## Warnings from a small device

### `WARN gles.picture-shrunk: a picture was larger than the device's largest texture, …`

The rest of these messages are warnings, not errors: each one is printed once per renderer, and
the frame still draws. This one means a picture was wider or taller than the graphics chip can
hold, so it was shrunk to fit, and looks softer. Give pictures at the size they are drawn: a
phone's or a browser's chip may hold far fewer pixels a side than a desktop's.

### `WARN opengl.picture-shrunk` or `WARN metal.picture-shrunk: a picture was larger than …`

The same, from the desktop's scene renderers: a picture longer than the graphics card's largest
texture (16,384 pixels a side or more) was shrunk to fit. Such a picture is rarely what you meant
to draw; save it at the size it is drawn.

### `WARN gles.mesh-split: a mesh had more vertices than the device's indices can number, …`

Some devices number vertices only with 16 bits, so a mesh of more than 65,535 vertices is drawn in
pieces. It looks the same and costs a little more. There is nothing to fix; to avoid the split,
keep meshes under that size.

### `WARN gles.backdrop-unblurred: the frame was larger than the device's largest texture, …`

A frosted backdrop blurs a copy of the frame, and the frame was bigger than the chip's largest
texture, so the backdrop is drawn clear instead. Draw a smaller frame, or accept the clear glass.

### `WARN gles.lights-unavailable` or `WARN gles.blur-unavailable`

The chip would not build the shaders of the overlay's 2D lights or of the backdrops' blur. The
overlay is then drawn unlit, or its backdrops clear, and the renderer does not try again. The
message ends with the driver's own words: update the driver, and open an issue with them.

### `WARN overlay.atlas-full: the overlay's images are full at the device's largest texture, …`

The overlay keeps its letters and pictures in one image, and it has grown as large as the chip
allows. Letting go of what earlier frames drew did not make room. What is on screen needs more
than it holds, so some text or pictures are not drawn. Show fewer or smaller pictures, or fewer
text sizes, at once.

### `WARN overlay.glyph-too-large: a font's glyph is far larger than the size it is drawn at, …`

A font says how large each of its letters is. One of the fonts drawing your text says a letter
is more than eight times the text's size across. It may be yours, or a system font standing in
for a character yours lack. No real font's letters are, so the file is broken or made to harm:
drawn, one such letter could take gigabytes. The overlay leaves it out and keeps its place in the
line. Find which font draws the missing character and replace or remove the file.

### `WARN overlay.icon-unknown`, `overlay.icon-not-in-font` or `overlay.icon-font-missing`

A label or a draw list asked for an icon that is not drawn. The first says the name is no Lucide
icon: check it at lucide.dev/icons. The second says the icon font given holds only a part of
Lucide, without this icon (the `smallfonts` tag keeps `lucide.SmallIcons`). The third says the
program was built with the `ownicons` tag and gave no `overlay.Fonts.Icons`. Each is told once,
and the message names the icon.

Why each one happens, and what it costs, is in [when the device is
small](../4-guides/15-when-the-device-is-small.md).
