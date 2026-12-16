package nintendo3ds

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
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
	waterLight    graphics.Vector // sky × ambient + sun × its height: water's flat light
	skyReflection graphics.Vector // the sky × brightness, which water reflects at grazing angles
	fogColour     graphics.Vector
	settings      graphics.Vector // vertical scale, its inverse, -, brightness
	fog           graphics.Vector // fog near, 1 / (far - near) (0 without fog), -, -
}

// shadingFor works out a frame's shading from the environment, its daylight and the camera. The
// ambient amount is the environment's effective one (scene.Environment.EffectiveLight), as gles and
// opengl read it, so a scene literal is lit as the default environment is.
func shadingFor(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens) frameShading {
	sunDirection := light.LightDirection.Normalize()
	ambient := environment.EffectiveLight().Ambient
	verticalScale := environment.EffectiveVerticalScale()
	shading := frameShading{
		camera:        graphics.Vector{camera.Position[0], camera.Position[1], camera.Position[2], 1},
		sunDirection:  graphics.Vector{sunDirection[0], sunDirection[1], sunDirection[2], 0},
		sunColour:     light.LightColor,
		ambientGround: scaled(light.GroundLight, ambient),
		ambientSpan:   scaled(difference(light.SkyLight, light.GroundLight), ambient),
		waterLight:    scaled(light.SkyLight, ambient).Add(scaled(light.LightColor, max(sunDirection[1], 0))),
		skyReflection: scaled(light.SkyLight, light.Brightness),
		fogColour:     light.Fog,
		settings:      graphics.Vector{verticalScale, 1 / verticalScale, 0, light.Brightness},
	}
	if environment.FogFar > environment.FogNear {
		shading.fog = graphics.Vector{environment.FogNear, 1 / (environment.FogFar - environment.FogNear), 0, 0}
	}
	return shading
}

// materialWeights selects a material's shading in scene.v.pica without branches: x lit, y flat
// (unlit, waterfalls), z water, each 1 or 0; w is the glow of glowing materials, which shine with
// their own colour as the light goes.
func materialWeights(kind scene.MaterialKind, brightness float32) graphics.Vector {
	switch kind {
	case scene.LitKind:
		return graphics.Vector{1, 0, 0, 0}
	case scene.GlowKind:
		return graphics.Vector{1, 0, 0, (1 - brightness) * 1.4}
	case scene.WaterKind:
		return graphics.Vector{0, 0, 1, 0}
	default:
		return graphics.Vector{0, 1, 0, 0}
	}
}

// minimumAlpha is how opaque a material is at least: water is never more than a quarter clear.
func minimumAlpha(kind scene.MaterialKind) float32 {
	if kind == scene.WaterKind {
		return 0.75
	}
	return 0
}

// screenGamma is the gamma of the 3DS's screens: colours are worked out in linear light and
// turned into it at the end, by gammaOf.
const screenGamma = 2.2

// gammaOf is a linear channel in the screen's gamma; nothing below 0.
func gammaOf(value float32) float64 {
	if value <= 0 {
		return 0
	}
	return math.Pow(float64(value), 1/screenGamma)
}

// screenColour turns a linear colour into the screen's gamma and packs it as 0xRRGGBBAA, for
// clearing the screen to the horizon the fog fades into.
func screenColour(colour graphics.Vector) uint32 {
	channel := func(value float32) uint32 { return uint32(math.Round(gammaOf(min(value, 1)) * 255)) }
	return channel(colour[0])<<24 | channel(colour[1])<<16 | channel(colour[2])<<8 | 0xFF
}

// inScreenGamma turns a linear colour into the screen's gamma, keeping it as floats.
func inScreenGamma(colour graphics.Vector) graphics.Vector {
	return graphics.Vector{float32(gammaOf(colour[0])), float32(gammaOf(colour[1])), float32(gammaOf(colour[2])), colour[3]}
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
