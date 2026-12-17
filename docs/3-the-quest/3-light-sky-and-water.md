# Lesson 3: light, sky and water

So far the island floats in grey. In this lesson you fill `scene.Environment`: the sea around it,
fog in the distance, wind in the trees, clouds, and the night, with a lamp that glows in it.

| Mission | Pieces | Time |
|---|---|---|
| The sea, the wind, clouds and the night | `scene.Environment`, `water.Sea`, `Sky`, `GlowKind` | 15 min |

#### The idea

The scene's **weather report**: one struct says where the sun is, how far the fog reaches, how high the sea comes and which way the wind blows. There is no clock in it: **the sun's height is the time of day**, as a sundial reads it.

## The environment

This lesson adds one import, the `water` package, to lesson 2's:

```go
package main

import (
	"flag"
	"log"
	"math"
	"math/rand/v2"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewer"
	"github.com/akrck02/go-renderer/water"
)
```

Each snippet goes in `main`, before `viewer.Run`.

Most of what is not a node lives in `world.Environment`: the sun, the sky, fog, wind, snow and
the season's tint on leaves. `scene.New()` starts from `scene.DefaultEnvironment()`, a
clear afternoon; you change only what you need.

Why start from a full forecast instead of an empty one? Because an empty one would be pitch black:
a sun of no colour and no light from the sky. So even a scene written by hand
(`&scene.Scene{}`) is lit: each light field left at zero takes its default
(`Environment.Effective()`), so setting only the sun's direction keeps the usual colours.
`scene.New()` also sets `ExactLight`, which says your zeros mean what they say: an `Ambient` of 0
is no light from the sky at all, which a cave or a night lit only by lamps wants.

### The sea

The sea is not part of the environment: it comes from the `water` package, as a lake or a sky
dome could come from a package of their own. A `water.Sea` is a translucent surface with waves
over a dark floor, both following the camera, so the sea never ends in sight. It is coloured by
how deep the water is over the ground below it, so the shore shines turquoise and the open sea
turns dark blue on its own:

```go
sea := water.NewSea(water.SeaSettings{
	Level:   1,    // one metre above zero: the hill's edges go under
	Size:    2000, // how far the surface reaches around the camera
	Shallow: graphics.Vector{0.1, 0.5, 0.55, 1},
	Deep:    graphics.Vector{0.02, 0.12, 0.25, 1},
})
sea.AddTo(world)
options.Blocked = sea.Blocks(world) // the walker (Tab) stops at the water's edge
```

How does a package teach the renderer to draw water? The surface's material carries its own
**shading** (`scene.Shading`): a few lines of shader in each language the backends speak, with the
numbers they read. The core lights everything else as it always does, and knows nothing of seas.
A `water.Tide` in the settings lifts and lowers the surface from place to place, and
`water.River` and `water.Waterfall` are shadings for a river's material and a waterfall's.

### Fog and wind

```go
world.Environment.FogColor = graphics.Vector{0.75, 0.8, 0.85, 1}
world.Environment.FogNear, world.Environment.FogFar = 80, 400 // FogFar 0 means no fog
world.Environment.Wind = scene.Wind{Direction: graphics.Vector{1, 0, 0.3, 0}, Strength: 0.5}
```

The wind moves the clouds and bends every material with a `Sway`. `Sway` is set for plants
modelled with their base at the origin and a height of one. The bend grows with the square of a
vertex's height in the model, times the size its node or instance gives it. Lesson 2's cone is
three metres tall in the model, so its tip would bend nine times as far as a plant of one: a sway
of a third, 0.1, makes it bend as a one-metre plant of 0.3 grown to three metres would:

```go
forest.Mesh.Material.Sway = 0.1 // 0.3 for a plant one unit tall; the cone is three
```

### The evening sun

`SunDirection` points towards the sun. Low in the west, it makes an evening, with long shadows
through the forest:

```go
world.Environment.SunDirection = graphics.Vector{-0.8, 0.3, 0.3, 0}.Normalize() // west is −x
```

### Clouds

`scene.Sky` describes the sky over a whole day: stars, a moon with phases, clouds, constellations,
or pictures (a skybox). Start from Earth's:

```go
sky := scene.DefaultSky()
sky.Clouds = scene.Clouds{Coverage: 0.4, Color: graphics.Vector{1, 1, 1, 1}, Speed: 0.01, Scale: 1}
world.Environment.Sky = sky
```

![The island in the sea in the evening light, the forest's shadows long](../images/tutorial/tutorial-3.jpg)

## Day and night

There is no clock in the renderer: **the sun's height is the time of day**. Above the horizon it
is day, near it twilight, below it night, when the moon lights the scene and the stars turn about
the pole. `Environment.SunDirection` points towards the sun; the viewer's keys `I` `K` `J` `L` move
it and `N` jumps between day and night, and the flags `-night`, `-sun-elevation` and `-sun-azimuth`
start there.

A lighthouse should shine at night. A **glowing** material is lit like any other by day and shows
its own colour in the dark:

```go
lamp.Mesh.Material.Kind = scene.GlowKind
```

```bash
go run . -night
```

![The island at night, the lamp glowing yellow on the dark tower](../images/tutorial/tutorial-3-night.jpg)

### Lamps that light around them

A glowing lamp shows itself, but lights nothing around it. A **point light** does: it shines
from a point all around, full within its inner radius and fading smoothly to nothing at its
outer one, and lights the lit materials it reaches, besides the sun and the sky:

```go
world.Lights = []scene.PointLight{{
	Position: graphics.Vector{0, 12, 0, 1},        // the lamp: the tower's foot at 4, eight metres up
	Color:    graphics.Vector{1, 0.85, 0.5, 1.5},  // warm, at one and a half times (alpha is the intensity)
	Inner:    0.5,
	Outer:    12, // far enough to reach the hill, eight metres below
}}
```

<p align="center"><img alt="A grey floor at night with three cubes, lit by an orange lamp on the left, a blue one in the middle and a green one on the right: each lights the floor in a soft circle and the faces of the cubes that face it" src="../images/point-lights.png" width="480"></p>

**How many?** As many as the scene wants, but each draw takes at most the four nearest whose
reach meets it (`MaxLightsPerDraw` in the module's `internal/sceneplan`), chosen once a frame on the processor, so the
shaders stay short on every platform: this is what Unity's and Godot's forward renderers do on
phones. Lamps far apart can light a whole village; four lamps piled on one small thing are as
many as it shows. Move a lamp by changing its position between frames. The 3DS bakes the lamps
into its colours with the sun ([the 3DS guide](../4-guides/8-3ds.md#point-lights-in-3d)).

### Material kinds

| Kind | Shading |
|---|---|
| `LitKind` | Sun or moon, sky light, point lights, shadows, fog: most things |
| `UnlitKind` | Its colour as it is (plus fog): flags, markers, things that should not darken |
| `GlowKind` | Lit by day, shining in the dark: lamps, windows, glowing flowers |

Water is not a kind: a river's material takes `water.River(sea.WaveLength())` as its `Shading`,
and a waterfall's `water.Waterfall()`, both `Transparent`.

#### Checkpoint

The hill rises out of a sea, turquoise at the shore and dark further out; the trees sway; with `-night`, the lamp glows yellow over the dark island.

![Achievement unlocked: Weatherman](../images/tutorial/quest/achievement-weatherman.svg)

## What you learnt

- `Environment` holds the sun, the sky, fog, wind and snow; `water.Sea` adds the sea.
- The sun's height is the time of day; the night comes with the moon and the stars.
- `Sway` bends plants in the wind; `GlowKind` shines at night; `Lights` light around them.

## Bonus (optional)

Give the island a winter: snow above two and a half metres, fading in over half a metre, and
foliage turned a little brown.

<details>
<summary>🔓 Show the solution</summary>

```go
world.Environment.Snow = &scene.Snow{Level: 2.5, Blend: 0.5, Color: graphics.Vector{0.95, 0.97, 1, 1}}
forest.Mesh.Material.Foliage = true // takes the season's tint
world.Environment.FoliageTint = graphics.Vector{0.55, 0.45, 0.3, 0.5} // the colour, and how much
```

Snow settles on surfaces facing up, so the tower's walls stay clear.

</details>

---

[← Lesson 2](2-making-things-move.md) · [Lesson 4: labels and the overlay →](4-labels-and-the-overlay.md)
