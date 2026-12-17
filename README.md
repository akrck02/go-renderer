<p align="center"><img alt="" src="docs/images/logo.svg" width="120"></p>

<div align="center">

# Go Renderer

**A tiny, educational graphics renderer built in Go.** Draw shapes every frame, or load a whole
glTF scene (terrain, forests, towns, sea and sky) and explore it in a viewer, on the desktop, in a
web page or on a phone.

[![Test](https://github.com/akrck02/go-renderer/actions/workflows/test.yaml/badge.svg)](.github/workflows/test.yaml)
[![Licence](https://img.shields.io/github/license/akrck02/go-renderer)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/akrck02/go-renderer)](go.mod)
![Backends](https://img.shields.io/badge/backends-OpenGL%20%7C%20Metal%20%7C%20WebGL2%20%7C%20OpenGL%20ES%20%7C%20Nintendo%203DS-informational)

</div>

**Status: educational experiment, pending thorough review.** It is not suitable for production
use: APIs will break and errors are likely.

<p align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-dark.png">
  <img alt="The village of the built-in sample island seen from above: the harbour house with its label, a paved square, a river and the forest around them, by day (light theme) or at night (dark theme)" src="docs/images/hero-light.png" width="720">
</picture>
</p>

## 🚀 Try it

```bash
go run ./cmd/visor -sample island   # a made-up island: drag to orbit, Tab to walk, M for a map
```

Any `.glb` scene opens the same way: `go run ./cmd/visor scene.glb`. Every key and option is in
[the viewer](docs/4-guides/2-viewer.md).

## 📦 Install

The latest tagged release, v0.4.0, is far behind the code these docs describe, so clone it:

```bash
git clone https://github.com/akrck02/go-renderer
```

The desktop window needs OpenGL 4.1 (or Metal on macOS) and the OpenGL, X11/Wayland and GLFW
build headers: [get started](docs/2-get-started.md) lists them for each system.

## 📚 Documentation

1. [Overview](docs/1-overview.md): what it is, who it is for, the family of projects.
2. [Get started](docs/2-get-started.md): install, the sample island, your first scene.
3. [The quest](docs/3-the-quest/0-the-quest.md): six levels that build an island with a lighthouse.
4. [Guides](docs/4-guides/1-architecture.md): the architecture, the viewer, web, Android, the 3DS…
5. [Reference](docs/5-reference/0-packages.md): every package, type and function.
6. [The project](docs/6-project/1-performance.md): performance, the roadmap, [moving to v0.5.0](docs/6-project/3-moving-to-v0.5.md).
7. [Troubleshooting](docs/7-troubleshooting/1-building-and-opening-a-window.md): the errors people meet, and the fix.
8. [Contributing](docs/8-contributing.md): the code's layout, building, testing, proposing a change.

## 🤖 AI disclosure

Much of this project (the scene renderer, the platforms, the viewer and the docs) was written with
an AI assistant and is pending thorough review. [Which parts, and since when](docs/8-contributing.md#hand-written-and-ai-written-code).

## Licence

MIT, see [LICENSE](LICENSE). The overlay embeds the Go fonts (BSD, through `golang.org/x/image`)
and the [Lucide](https://lucide.dev) icon font (ISC, licence in `overlay/lucide/LICENSE`).
