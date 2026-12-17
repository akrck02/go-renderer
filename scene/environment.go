package scene

import (
	"cmp"

	"github.com/akrck02/go-renderer/graphics"
)

// Environment holds the lighting and atmosphere. Its zero value is daylight, as DefaultEnvironment
// gives: each light field left zero means the default one (Effective), and every other field
// says what its zero means, so a Scene literal is lit. A light whose zeros mean none (a cave, a
// night lit only by lamps) says so with ExactLight, which DefaultEnvironment, scene.New and
// gltf's scenes already set.
type Environment struct {
	SunDirection  graphics.Vector // towards the sun, normalized
	SunColor      graphics.Vector
	SkyZenith     graphics.Vector
	SkyHorizon    graphics.Vector
	GroundAmbient graphics.Vector
	Ambient       float32
	FogColor      graphics.Vector
	FogNear       float32
	FogFar        float32 // 0 = no fog
	VerticalScale float32 // vertical exaggeration applied to the whole scene (0 = 1)
	Sky           *Sky    // sky over the day and night (nil = DefaultSky)
	Wind          Wind
	Snow          *Snow           // snow on the ground above a height (nil = none)
	FoliageTint   graphics.Vector // colour foliage materials take (alpha = how much; zero = none): the season's
	// ExactLight says the light fields are exact: a field left zero is none, an ambient of 0 no
	// ambient at all. Without it, each light field left zero takes its default (Effective).
	ExactLight bool
}

// Snow covers the lit surfaces that face up above a height, blending over a band.
type Snow struct {
	Level float32         // world units, before vertical scaling
	Blend float32         // world units over which the snow fades in
	Color graphics.Vector // linear
}

// Wind moves clouds and bends plants (materials with Sway).
type Wind struct {
	Direction graphics.Vector // horizontal direction the wind blows towards
	Strength  float32         // 0 calm, 1 strong
}

// DefaultEnvironment returns a daylight environment.
func DefaultEnvironment() Environment {
	return Environment{
		SunDirection:  graphics.Vector{-0.5, 0.6, 0.6, 0}.Normalize(),
		SunColor:      graphics.Vector{1, 0.95, 0.85, 1},
		SkyZenith:     graphics.Vector{0.28, 0.48, 0.72, 1},
		SkyHorizon:    graphics.Vector{0.74, 0.82, 0.86, 1},
		GroundAmbient: graphics.Vector{0.23, 0.27, 0.2, 1},
		Ambient:       0.55,
		ExactLight:    true,
		FogColor:      graphics.Vector{0.74, 0.82, 0.86, 1},
		VerticalScale: 1,
		Sky:           DefaultSky(),
		Wind:          Wind{Direction: graphics.Vector{1, 0, 0.3, 0}.Normalize(), Strength: 0.35},
	}
}

var fallbackSky = DefaultSky()

// fallbackLight is made once: DefaultEnvironment makes a sky, and Effective runs every frame.
var fallbackLight = DefaultEnvironment()

// Effective is the environment with each field left zero set to its default: the sky
// (DefaultSky) and the vertical scale (1) always, and each light field unless ExactLight says
// its zeros mean none. It is small enough to be inlined, as it is read many times in a frame: an
// environment with nothing to fill in, as scene.New makes, is returned as it is.
func (environment Environment) Effective() Environment {
	if environment.Sky == nil || environment.VerticalScale == 0 || !environment.ExactLight {
		environment.fillDefaults()
	}
	return environment
}

// fillDefaults sets the sky, the vertical scale and, unless ExactLight, each light field left
// zero to its default: the sun's direction and colour, the sky's and the ground's ambient
// colours, the ambient amount and the fog's colour, one by one, as Material's Effective fields
// are. A program that sets only the sun's direction keeps the default colours; a dim moon set dim
// stays dim.
func (environment *Environment) fillDefaults() {
	environment.Sky = cmp.Or(environment.Sky, fallbackSky)
	environment.VerticalScale = cmp.Or(environment.VerticalScale, 1)
	if environment.ExactLight {
		return
	}
	defaults := &fallbackLight
	environment.SunDirection = orDefault(environment.SunDirection, defaults.SunDirection)
	environment.SunColor = orDefault(environment.SunColor, defaults.SunColor)
	environment.SkyZenith = orDefault(environment.SkyZenith, defaults.SkyZenith)
	environment.SkyHorizon = orDefault(environment.SkyHorizon, defaults.SkyHorizon)
	environment.GroundAmbient = orDefault(environment.GroundAmbient, defaults.GroundAmbient)
	environment.FogColor = orDefault(environment.FogColor, defaults.FogColor)
	environment.Ambient = cmp.Or(environment.Ambient, defaults.Ambient)
}

// orDefault is value, or fallback when value is zero.
func orDefault(value, fallback graphics.Vector) graphics.Vector {
	if value == (graphics.Vector{}) {
		return fallback
	}
	return value
}
