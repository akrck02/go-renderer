# 🥽 Drawing for a headset

**Status:** in development. It runs on a Meta Quest 3 through Go for Meta Quest: both eyes and a
panel are drawn at 72 frames a second. The room behind the scene is not tried on a headset yet (see
*What was checked*, at the end).

A headset is not one screen but two: each eye gets its own picture, drawn from where that eye is,
with its own, lopsided field of view. The runtime (OpenXR, for example) tells the program every
frame where the eyes are and how wide they see, and hands it a framebuffer per eye to draw in.
This page is about the go-renderer side of that: turning what the headset reports into matrices,
and drawing one scene into several pictures without planning it several times.

## Poses and fields of view

The headset reports things in its own words, and `graphics` has a type for each:

| Type | What it is |
|---|---|
| `graphics.Quaternion` | A rotation as x, y, z, w, the way OpenXR and glTF write it. `Matrix`, `Rotate` and `Multiply` turn things with it. |
| `graphics.Pose` | Where something is (in metres) and which way it is turned: an eye, the head, a hand. `Matrix` puts the thing in the room; `ViewMatrix` is the other way round, the view matrix of an eye. |
| `graphics.FieldOfView` | How far an eye sees to the left, right, up and down, as four angles (left and down negative). |

`graphics.PerspectiveFromFieldOfView(field, near, far)` makes an eye's projection from those four
angles. A headset's eyes see more to the outside than towards the nose, so the picture is
off-centre: unlike `PerspectiveOpenGL`, the middle of the picture is not straight ahead. When the
angles happen to be symmetric, the two give the same matrix.

## The rig: where the room is in the world

The headset knows where you are *in your room*; the scene does not care about your room. A
`viewpoint.Rig` says where the room stands in the scene:

```go
rig := viewpoint.Rig{
	Position:   graphics.Vector{40, 0, -10, 1}, // the room's floor, in the world
	YawRadians: 0.5,                            // the room turned left a little
	Scale:      1,                              // scene units per metre (0 also means 1)
}
```

Walking in the room changes the poses the headset reports; walking with a stick, or teleporting,
moves the rig. Turning with the stick changes `YawRadians`. `Scale` above 1 makes you a giant. A
step crosses more of the scene and your eyes are further apart in it, so the world looks like a
model on a table. That is a handy way to look over a whole map.

With a rig, each eye becomes something the renderer understands:

- `rig.EyeView(eye)` is the eye's view matrix, from the world to the eye. It has no scale in it, so
  near and far stay in scene units, like a `Lens`'s.
- `rig.EyePosition(eye)` is the eye in the world, which lighting, fog and water need.
- `rig.Place(hand)` is the model matrix for a tracked thing, such as a controller. It keeps the
  rig's scale, so a hand modelled in metres looks hand-sized to a giant too.

### Walking with the sticks: RigWalk

`camera.RigWalk` moves the rig from a pad's sticks, as a headset's controllers give them. Call it
once a frame, with the head's pose as the headset reports it:

```go
walk := camera.RigWalk{Ground: ground} // optional: keep the floor on the ground

// every frame:
walk.Update(state, seconds, head, &rig)
```

- The left stick walks the way the head looks, flat on the ground: looking up does not lift you.
  A full stick is `SpeedMetres` a second (1.5 by default), multiplied by the rig's `Scale`, so a
  giant crosses the map as fast as its size suggests.
- The right stick turns in steps (`TurnRadians`, π/6 by default). It takes one step each time it
  is pushed most of the way, and the next only after it came back near the middle. The turn is around the head,
  so the player stays where they stand. A smooth turn the head does not make makes many people
  sick; a step does not.
- With `Ground`, the room's floor is put on the ground under the head at every update, where there
  is ground; elsewhere it keeps its height.

The program moves the room; only the player moves the head.

## One plan for both eyes: CoveringLens

Before go-renderer draws a frame it *plans* it: which meshes are in view, how detailed each one
must be, in what order the translucent ones go. Planning twice, once per eye, would cost twice and
could even choose different details for each eye, which the eyes would notice as shimmer.

`viewpoint.CoveringLens(rig, eyes, fields, near, far)` returns one ordinary, symmetric `Lens`, with
the aspect of its picture, that sees everything both eyes see. The frame is planned once from it,
and drawn twice.

```text
   \                 /     the covering lens's view
    \  \         /  /
     \  \       /  /       each eye's outer edge
      \  \     /  /
       \  L-+-R  /          the eyes; + is the middle between them
        \       /
         \     /
           C               the covering lens, a little behind
```

It looks the way the head looks, with angles as wide as the widest each eye sees. It stands on the
line through the middle of the eyes, but a little *behind* them. A camera right between the eyes
would need a much wider angle to take in what each eye sees right in front of its nose. A few
centimetres back (times the rig's scale), both eyes' views fit in the angles they already have, so
culling stays as tight as for a single eye. The tests check that every corner of each eye's view,
from the near plane to the far one, is inside the covering lens. They check it with the head
turned, tilted or looking up too.

### Large worlds: stay near the origin

Positions are `float32`, which keeps about seven digits. Near the origin that is far more than a
headset needs. Kilometres out, the digits left for the last few centimetres run short. The
covering lens's margin (0.1% past the angles and depths its corners need) runs short with them:

- **The picture's edges** keep their margin to about 4,000 km from the origin. Further out,
  `float32` rounds a corner 500 m from the eyes by as much as the margin itself (0.5 m).
- **The near plane** cannot keep its margin far out, whatever the lens. 50 km from the origin,
  `float32` numbers are about 4 mm apart. So a corner 0.1 m from an eye is rounded by about 4 mm,
  4% of its distance. What lies right at the eyes' near plane may be clipped by a hair.
- **The far plane** keeps its margin in distance but hardly in clip depth, which perspective
  squeezes there. A corner 0.1% inside Far lies only about 2·near·0.001/Far inside it (4e-7 for a
  near of 0.1 and a far of 500 m). So a hair of what lies exactly at the eyes' far plane may be
  clipped. This one does not depend on where you stand.

The tests check the first two numbers; the third is the projection's own arithmetic. The practical
advice for a large world: **keep what the player sees near the origin.** Build the world in tiles
or areas, and load the one around the player with its own origin. Or move the origin with the
player, shifting the scene and the rig back towards zero when the player walks far out.

TODO(akrck02): the module has no way to move the origin with the player yet. A program that needs
it must shift the scene's nodes and the rig's `Position` by the same amount itself.

## Drawing the views: DrawViews

`gles.SceneRenderer.DrawViews` draws the planned frame in every view:

```go
covering, aspect := viewpoint.CoveringLens(rig, eyePoses, eyeFields, 0.05, 2000)
views := make([]gles.View, len(eyePoses))
for index, eye := range eyePoses {
	views[index] = gles.View{
		Target: eyeFramebuffers[index], // with a depth buffer
		Width:  eyeWidth, Height: eyeHeight,
		View:       rig.EyeView(eye),
		Projection: graphics.PerspectiveFromFieldOfView(eyeFields[index], 0.05, 2000),
		Eye:        rig.EyePosition(eye),
	}
}
renderer.DrawViews(world, covering, aspect, views)
```

For each view it binds the target, sets the viewport, clears, and draws the same commands with the
view's own matrices. Lighting, fog and the water's sky reflection are worked out from the view's
`Eye`. Two views may share one target side by side, each in its own viewport. The target is then
cleared only before the first of them, so the second does not wipe the first out.

There is no overlay in `DrawViews`: no labels, header, notices or draw list. They are pinned to
the corners of a screen, and a headset has no screen to pin them to; an interface goes on a
[panel](#openxr-in-go-for-meta-quest) instead (Go for Meta Quest draws them). `Draw`, for screens, draws the overlay.

## Colour: LinearOutput

The scene shader works in linear colour and, at the very end, raises it to the power 1/2.2 to
suit a screen. Headset runtimes usually hand out sRGB framebuffers, which do that step themselves
when the colour is written. Doing it twice washes the picture out: everything looks pale and grey.

Set `renderer.LinearOutput = true` when the target encodes sRGB itself. The shader then leaves the
colour linear (the exponent is a uniform, so it is the same program either way) and the clear
colour, the horizon, is linear too. Leave it false for a screen, a phone's window or an `RGBA8`
framebuffer.

`gles.FlatRenderer` has the same switch for an interface drawn into such a target (a headset's
panel, in Go for Meta Quest). Its colours are a screen's. So with `LinearOutput` the quads' shader
raises them to the power 2.2, and the background with them, before the target encodes them back.

## OpenXR: in Go for Meta Quest

The other half is the session that asks the headset's runtime where the eyes are and gives it the
pictures back. It is package `openxr` of [Go for Meta Quest](https://github.com/akrck02/go-meta-quest).
[Its OpenXR guide](https://github.com/akrck02/go-meta-quest/blob/main/docs/4-openxr.md) explains
opening a session on the thread `android.RunHeadset` gives ([On Android](6-android.md#without-a-window)).
It also explains its states, a frame, the controllers, panels, vibration and the room behind the
scene. It lived
here until v0.5.0. It needs only this module's public packages, so by the rule of the
[architecture](1-architecture.md) it lives with the headset it is for, and this page keeps what
draws.

## What was checked

On a Meta Quest 3, through Go for Meta Quest's programs: each eye shows its own picture, and frames
keep the headset's 72 a second. A 1024 × 640 panel drawn by `FlatRenderer` in linear colour shows
its own colours (not washed out) over the scene. The room behind the scene (`SeeThrough`) has only
been compiled.

On a computer, unit tests check the maths: poses, fields of view, the covering lens, the rig and
its walk. With the recording fake of `gles`, they check which calls `DrawViews` makes.
