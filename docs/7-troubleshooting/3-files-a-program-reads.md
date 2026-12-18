# 🧰 Files a program reads

This page is for anyone whose scene, picture, colour or font would not load. Find the message you
see, and read the fix under it.

## Scenes

### `loaders.file-not-read`, `loaders.invalid-gltf` or `loaders.unsupported-accessor`

The visor prints these after `visor.scene-not-loaded: <path>:`, and exits with code 2.

- **`loaders.file-not-read`:** the scene, or a buffer or picture it names beside it, could not be
  opened: a wrong path, or a `.gltf` moved without its `.bin`. Check the path the message gives.
- **`loaders.not-a-file`:** the path names a folder, a device (`/dev/zero`), a pipe or a socket,
  not a file. A device or a pipe could be read forever, so the loader does not open it.
- **`loaders.nodes-too-deep`:** the file's nodes are nested more than 1,024 levels deep, each
  the child of the one before. A skeleton is a few dozen joints deep; a deeper tree is a broken
  export, or a file made to take the program's memory. Export it again with fewer levels.
- **`loaders.file-too-large`:** a file, or the content given to `ReadScene`, is 2 GiB or more,
  more than the loader reads whole (2 GiB less a byte, the longest slice a 32-bit program
  holds). No real scene is that big; check that the path names the file you meant, or that the
  reader ends.
- **`loaders.invalid-gltf`:** the file is not glTF 2.0, or breaks one of its rules. It may have a
  chunk cut short, an index past the vertices, a node in a loop, or a node's matrix, translation,
  rotation or scale of the wrong length (or a matrix that is a projection); the message says which.
  Export it again, as a binary `.glb`. The rules are listed in [glTF
  extras](../4-guides/4-gltf-extras.md).
- **`loaders.unsupported-accessor`:** the file stores some values as a kind the loader does not
  read, such as a 2 × 2 or 3 × 3 matrix, or an unknown number type. The message names it. Export
  again with the exporter's default settings.

### `waterfile.invalid-tide`

A file read with `waterfile.NewReader()` describes a sea whose tide (the water's `variation`
extras) cannot be read. Its `columns` or `rows` are not whole numbers from 1 on, an accessor it
names is missing, a grid does not hold one height per cell, or its area from `minimum` to
`maximum` has no width or no depth. The message says which; the
layout is in [glTF extras](../4-guides/4-gltf-extras.md). Export the tide again, `rows × columns`
heights in each of `inPhase` and `inQuadrature`.

### `loaders.named-file-refused`

A scene given to `ReadScene` as bytes (downloaded, embedded in the program) names a buffer, a
picture or a sky image in a file; the message names it. Nobody chose those bytes on this disk,
and they have no folder of their own. So the loader reads no file they name, wherever the name
leads: it would otherwise open files in whatever folder the program runs in. Either open the
scene with `LoadScene`, if it is a file you chose, or export it as a binary `.glb`, which carries
its buffers and pictures inside.

## Pictures and colours

### `draw2d.image-not-decoded`, `svg.not-an-svg` or `svg.bad-path`

Each one means a file that is not what it should be:

- `draw2d.image-not-decoded`: a picture that is not a PNG, JPEG or GIF, or is damaged, or
  declares a side of 0 pixels. Under the loader it is `loaders.image-not-decoded`, which a GIF
  gets too: glTF's pictures are PNG or JPEG.
- `svg.not-an-svg`: a document that is not XML with `<svg>` at its root.
- `svg.bad-path`: a path whose `d` breaks SVG's grammar.

Open the file in another program to see whether it is whole, and save it again.

`svg.too-deep` is a document whose elements are nested more than 1,024 deep, one inside
another: icons nest a few groups. `svg.too-many-steps` is a document whose shapes hold over a
million steps (lines, curves, moves) together. An icon holds thousands; a long path painted again
by thousands of `<use>` elements reaches that. Simplify the drawing, or draw the repeated shape
once.

### `draw2d.invalid-colour`

`draw2d.ParseHex` takes a colour as on a web page, `#rrggbb`, `#rrggbbaa`, `#rgb` or `#rgba`: `#2563eb`,
not `2563eb` or `blue`. `draw2d.MustHex` panics with the same error, as it is meant for colours
written in the program.

### `opengl.frame-not-saved`, `metal.frame-not-saved` or `metal.nothing-captured`

`-capture` drew the frame but could not write it (its folder does not exist, or you may not
write there), or, in Metal, the capture drew nothing. Name a file in a folder you can write to;
for Metal, try `-backend opengl` and open an issue.

## Fonts

### `overlay.font-not-read` or `overlay.system-font-not-found`

There are two cases. In the first, a font given in `overlay.Fonts` is not a TrueType or OpenType
file, or one x/image cannot read. A few CJK fonts put a table off the four-byte boundary it asks
for. Give a `.ttf`, `.otf` or collection (`.ttc`, of which the first font is drawn with).

The words after the code say which font of `overlay.Fonts` it was (`Fonts.Regular`), and end with
the cause, from the reader of font files under it:

- `fontfiles.not-a-font`: the file holds no font that can be read, or none at the index asked for
  in a collection.
- `fontfiles.file-not-read`: the file could not be opened or mapped into memory.
- `fontfiles.file-changed`: the file changed on disk while it was read; read it again.
- `colourfont.invalid`: a colour emoji font that cannot be read. It is passed over, not printed,
  and its emoji come from the next font that has them, or are drawn as text.

In the second, `SystemFonts` found none of the interface fonts it knows on this computer. The Go
fonts still draw. `SystemFonts` hands out only fonts a painter reads, passing over a file it
cannot for the next one. Of a collection fontconfig names, it hands out the font fontconfig means.

### `overlay.font-missing`

The program was built with the `ownfonts` tag, which builds in no text font, and gave no
`overlay.Fonts.Regular` to draw text with. Give one (the system's, through `SystemFonts`, or a
file of the program's), or build without the tag.
