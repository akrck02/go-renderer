# 📏 When the device is small

> **Not yet true.** This page describes the behaviour planned in the device-limits work. It lands
> with steps 4 to 6 of that plan; until then, a picture or a mesh too large for the GPU still
> draws blank.

This guide is for a program that may run on a small GPU: an old phone, a cheap tablet, a browser
on a weak laptop. At the end you will know what Go Renderer does when your scene asks for more
than the device can take, what it costs, and how you hear about it.

## The short answer: nothing to do

A program calls nothing new. Each renderer asks its device two questions once, when it is made:

- how wide a texture may be, in pixels;
- whether it reads 32-bit indices (OpenGL ES 3, WebGL2 and desktop OpenGL do; OpenGL ES 2 does
  only with the `OES_element_index_uint` extension).

Everything that could go past those limits is fitted when it is uploaded, and each fit is
reported once. On a large GPU nothing changes at all. On Android a context the system takes away
and gives back is asked again, because the renderers are made again with it.

## What is fitted, and what you see

| You give | On a small device | Reported once as |
|---|---|---|
| A picture wider than the largest texture | it is shrunk, once, by averaging the pixels each new one covers: softer, never blank | `gles.picture-shrunk` |
| A mesh of more than 65,535 vertices, on a device without 32-bit indices | it is drawn in several pieces: more draws, never a missing mesh | `gles.mesh-split` |
| More glyphs and icon pictures than fit the largest texture | the overlay's atlas and pictures sheet grow no further | `overlay.atlas-full` |
| A frame wider than the largest texture, with a blurred backdrop | the backdrop's tint is drawn over the pixels as they are, without the blur | `gles.backdrop-unblurred` |
| The same frame with 2D lights | the light layer is drawn at a coarser scale | nothing |

Two fits happen on every device, because they cost nothing to see:

- A mesh whose indices all fit in 16 bits is uploaded with 16-bit indices: half the index memory.
- The planner's merged batches stay under 65,535 vertices, so they never need splitting.

Repeating and mipmaps are decided on the size actually uploaded. A picture shrunk to a power of
two repeats and has mipmaps, even if the one you gave did not.

Translucent meshes are never reordered when split, because the order changes how they blend.

## Hearing about it

The notices go where the overlay's other warnings go: the default `slog` logger, so
`slog.SetDefault` decides where they end up. Each message starts with its code, which is stable;
the rest (which picture, which sizes) is for people.

```go
slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
// later, on a 2048-pixel GPU, with a 4096-pixel picture, once:
// level=WARN msg="gles.picture-shrunk: ..."
```

## What it costs

- **Per frame: nothing.** Every check runs at start or at upload; a test draws an unchanged frame
  and counts no allocations.
- **At start:** a few queries, about 6 µs on the desktop.
- **On huge input, once per change:** a 16,384-pixel picture shrunk to 4,096 takes about 0.5 s
  when the factor is whole and up to 2 s when it is not, with 64 MB for the result; a mesh of a
  million vertices splits in 120 to 160 ms.

So a program that changes a huge picture every frame pays the shrink every frame. Give the picture
at the size you need instead.

## Where it applies

The fitting lives in the `gles` renderers, which draw for the browser (WebGL2), Android and the
desktop. The Nintendo 3DS already works this way with its own fixed limits: 1024-pixel textures and
16-bit indices (see [On the Nintendo 3DS](8-3ds.md)). The Metal backend is not covered yet.
