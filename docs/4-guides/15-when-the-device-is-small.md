# 📏 When the device is small

This guide is for a program that may run on a small GPU: an old phone, a cheap tablet, a browser
on a weak laptop. At the end you will know what Go Renderer does when your scene asks for more
than the device can take, what it costs, and how you hear about it.

## The short answer: nothing to do

A program calls nothing new. A `gles` renderer asks its device two things once, when it is made
(`Functions.Limits`):

- how wide a texture may be, in pixels (`GL_MAX_TEXTURE_SIZE`);
- whether it reads 32-bit indices. OpenGL ES 3, WebGL2 and desktop OpenGL always do; OpenGL ES 2
  does only with the `GL_OES_element_index_uint` extension.

Everything that could go past those limits is fitted when it is uploaded, never in a frame. On a
large GPU nothing changes. On Android, a context the system loses is made again with new
renderers, so they ask the new context.

## What is fitted, and what you see

| You give | On a small device | Said once as |
|---|---|---|
| A picture wider or taller than the largest texture | shrunk to fit, keeping its shape: each new pixel averages the pixels it covers, weighted by their opacity | `gles.picture-shrunk` (`opengl.picture-shrunk` or `metal.picture-shrunk` from the desktop's scene renderers) |
| A mesh with an index of 65,535 or more, on a device without 32-bit indices | drawn in pieces whose indices fit: more draws, the whole mesh | `gles.mesh-split` |
| More text and overlay pictures than the largest texture holds | the atlas and the pictures sheet stop growing at that side (`Painter.SetLargestTextureSide`) and make room by letting go of what earlier frames drew; what a frame still finds no room for is not drawn | `overlay.atlas-full` |
| A frame wider or taller than the largest texture, with a blurred backdrop | the backdrop's tint is drawn over the pixels as they are, without the blur | `gles.backdrop-unblurred` |
| A shading's data texture (a sea's tide, for one) with more columns or rows than the largest texture | its grid shrunk to fit, each side on its own: each new cell averages the cells it covers; the program's own copy (`water.Tide.OffsetAt`) still reads the whole grid | nothing |
| A frame more than twice as wide or tall as the largest texture, with 2D lights | the light, drawn at half the screen's resolution on every device, is drawn into a coarser picture still, which hardly shows | nothing |

Some fits happen on every device:

- **16-bit indices.** A mesh whose indices all fit in 16 bits is uploaded with them, which halves
  its index memory.
- **Merged batches.** The planner's merged batches of instances hold at most 65,535 vertices each,
  so they need no splitting, unless one copy of the instanced mesh is larger on its own.
- **Sampling.** On OpenGL ES 2, a picture is repeated and given its smaller copies (mipmaps)
  only when its sides are powers of two; any other is clamped at its edges. That is ES 2's rule
  alone: OpenGL ES 3, WebGL2 (every browser) and the desktop repeat and shrink a picture of any
  sides (`gles.Limits.SamplesAnySides`). The rule is decided on the size actually uploaded, so a
  picture shrunk to such sides gains both.
- **Order.** A translucent mesh that is split keeps its triangles' order, because that order
  changes how it blends. So when its triangles come in no useful order, it may split into many
  more pieces: a shuffled grid of a million vertices makes 89 where 16 would do.

## Hearing about it

The renderers tell you with a warning on `log/slog`'s default logger. A program that wants the
notices elsewhere sets its own logger with `slog.SetDefault`; the renderers have no hook of their
own for them. Each one starts with its code, which is stable; the rest of the line is for people.
Each code is said once per renderer, the first time it applies.

```go
slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
// later, on a 2048-pixel GPU, the first time a 4096-pixel picture is uploaded:
// time=… level=WARN msg="gles.picture-shrunk: a picture was larger than the device's largest texture, and is drawn shrunk to fit"
```

## What it costs

- **Per frame: nothing.** A test draws unchanged frames and counts no allocations.
- **At start:** a few queries to the driver, a matter of microseconds.
- **On huge input, once per change** (measured on an 8-core desktop):
  - a 16,384-pixel picture shrunk to 4,096 by a whole factor: about 0.7 s and 64 MB;
  - the same picture shrunk to 4,095, where no whole factor exists: about 1.9 s;
  - a mesh of a million vertices split: about 23 ms when its triangles come in order, up to
    about 185 ms when they do not.

So a program that changes a huge picture every frame pays the shrink every frame. Give the picture
at the size it is drawn at.

## Where it applies

The fitting lives in the `gles` renderers. They draw for the browser (WebGL2), Android and the
desktop's flat renderer (`opengl.FlatRenderer`). The desktop's scene renderer draws through
OpenGL 4.1, which promises 32-bit indices and textures of at least 16,384 pixels: it fits only
what can still be larger, a picture (shrunk as gles does, told once as `opengl.picture-shrunk`)
and a shading's data texture. Its picture store reads the largest side once, when it is made. The Nintendo 3DS fits with its own fixed limits: 1024-pixel textures and 16-bit indices
(see [On the Nintendo 3DS](8-3ds.md)). Metal fits pictures and data textures to 16,384 pixels a
side, the largest every Mac's GPU takes, and tells of a shrunk picture once as
`metal.picture-shrunk`. Every backend keeps its shrunk copies in the same place,
`internal/fitting`'s `Pictures`: one copy per picture and version, which no frame that changes
nothing ever asks for.
