package nintendo3ds

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/shading"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The PICA200 has no fragment shaders, so the scene is shaded per vertex (scene.v.pica). A shader
// instruction reads one uniform at most, so everything that is the same for the whole frame is
// worked out here first. The shading follows gles's scene shader.

// frameShading holds the per-frame uniforms of scene.v.pica, as x, y, z, w.
type frameShading struct {
	camera        graphics.Vector // the camera's position
	sunDirection  graphics.Vector // towards the light, of unit length
	sunColour     graphics.Vector
	ambientGround graphics.Vector // the ground's light times the ambient amount
	ambientSpan   graphics.Vector // (sky - ground) × ambient: added as the normal turns up
	sheenLight    graphics.Vector // sky × ambient + sun × its height: the sky sheen's flat light
	skyReflection graphics.Vector // the sky × brightness, which the sheen turns towards at grazing angles
	fogColour     graphics.Vector
	settings      graphics.Vector // vertical scale, its inverse, -, brightness
	fog           graphics.Vector // fog near, 1 / (far - near) (0 without fog), -, -
}

// shadingFor works out a frame's shading from the environment, its daylight and the camera. The
// ambient amount is the environment's effective one (scene.Environment.Effective), as gles and
// opengl read it, so a scene literal is lit as the default environment is.
func shadingFor(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens) frameShading {
	sunDirection := light.LightDirection.Normalize()
	effective := environment.Effective()
	ambient, verticalScale := effective.Ambient, effective.VerticalScale
	shading := frameShading{
		camera:        graphics.Vector{camera.Position[0], camera.Position[1], camera.Position[2], 1},
		sunDirection:  graphics.Vector{sunDirection[0], sunDirection[1], sunDirection[2], 0},
		sunColour:     light.LightColor,
		ambientGround: scaled(light.GroundLight, ambient),
		ambientSpan:   scaled(difference(light.SkyLight, light.GroundLight), ambient),
		sheenLight:    scaled(light.SkyLight, ambient).Add(scaled(light.LightColor, max(sunDirection[1], 0))),
		skyReflection: scaled(light.SkyLight, light.Brightness),
		fogColour:     light.Fog,
		settings:      graphics.Vector{verticalScale, 1 / verticalScale, 0, light.Brightness},
	}
	if environment.FogFar > environment.FogNear {
		shading.fog = graphics.Vector{environment.FogNear, 1 / (environment.FogFar - environment.FogNear), 0, 0}
	}
	return shading
}

// vertexLook is how scene.v.pica and the bake light a material's vertices: its simple look
// (scene.SimpleLook), and whether it glows with its own colour in the dark (the core's GlowKind).
type vertexLook struct {
	simple scene.SimpleLook
	glows  bool
}

// lookOf is how the 3DS lights a material: its shading's simple look, or its core kind's.
func lookOf(material *scene.Material) vertexLook {
	if material.Shading != nil {
		return vertexLook{simple: material.Shading.Simple}
	}
	switch material.Kind {
	case scene.LitKind:
		return vertexLook{simple: scene.SimpleLook{Lighting: scene.SimpleLit}}
	case scene.GlowKind:
		return vertexLook{simple: scene.SimpleLook{Lighting: scene.SimpleLit}, glows: true}
	default:
		return vertexLook{simple: scene.SimpleLook{Lighting: scene.SimpleUnlit}}
	}
}

// shadedOnTheGPU tells whether a material's vertices are lit by scene.v.pica at every frame
// rather than baked once: the sky sheen's light turns with the camera, and a moving node's with
// how it turns.
func shadedOnTheGPU(material *scene.Material, moving bool) bool {
	return moving || lookOf(material).simple.Lighting == scene.SimpleSkySheen
}

// materialWeights selects a look's shading in scene.v.pica without branches: x lit, y flat
// (unlit, and simple looks drawn flat), z the sky sheen, each 1 or 0; w is the glow of glowing materials, which
// shine with their own colour as the light goes.
func materialWeights(look vertexLook, brightness float32) graphics.Vector {
	switch look.simple.Lighting {
	case scene.SimpleLit:
		if look.glows {
			return graphics.Vector{1, 0, 0, (1 - brightness) * 1.4}
		}
		return graphics.Vector{1, 0, 0, 0}
	case scene.SimpleSkySheen:
		return graphics.Vector{0, 0, 1, 0}
	default:
		return graphics.Vector{0, 1, 0, 0}
	}
}

// opaqueInFog tells whether thick fog makes a material opaque, as in the other backends: a
// shading's say so itself (scene.Shading.OpaqueInFog, as the water does), and of the core's kinds
// glows are, so what lies behind them far away does not show through the fog's colour. The
// shaders take it as 1 or 0.
func opaqueInFog(material *scene.Material) float32 {
	if material.Shading != nil {
		return float32(boolToInt(material.Shading.OpaqueInFog))
	}
	return float32(boolToInt(material.Kind == scene.GlowKind))
}

// minimumAlpha is how opaque a look is at least (scene.SimpleLook.MinimumOpacity).
func minimumAlpha(look vertexLook) float32 {
	return look.simple.MinimumOpacity
}

// screenColour turns a linear colour into the screen's gamma and packs it as 0xRRGGBBAA, for
// clearing the screen to the horizon the fog fades into.
func screenColour(colour graphics.Vector) uint32 {
	channel := func(value float32) uint32 { return uint32(math.Round(shading.GammaOf(min(value, 1)) * 255)) }
	return channel(colour[0])<<24 | channel(colour[1])<<16 | channel(colour[2])<<8 | 0xFF
}

// inScreenGamma turns a linear colour into the screen's gamma, keeping it as floats.
func inScreenGamma(colour graphics.Vector) graphics.Vector {
	return graphics.Vector{float32(shading.GammaOf(colour[0])), float32(shading.GammaOf(colour[1])), float32(shading.GammaOf(colour[2])), colour[3]}
}

func scaled(vector graphics.Vector, factor float32) graphics.Vector {
	return graphics.Vector{vector[0] * factor, vector[1] * factor, vector[2] * factor, vector[3] * factor}
}

func difference(first, second graphics.Vector) graphics.Vector {
	return graphics.Vector{first[0] - second[0], first[1] - second[1], first[2] - second[2], first[3] - second[3]}
}

// alphaCutoffByte is a material's AlphaCutoff as the GPU's alpha test takes it, from 0 to 255,
// rounded as a baked colour's alpha is (linearByte), so the same opacities are cut as in gles and
// opengl. A cutoff above 0 is at least 1, so a cut material is always cut where it is clear.
func alphaCutoffByte(cutoff float32) int {
	if cutoff <= 0 {
		return 0
	}
	return max(1, int(linearByte(cutoff)))
}
