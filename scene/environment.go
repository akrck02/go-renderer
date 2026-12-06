package scene

import (
	"cmp"

	"github.com/akrck02/go-renderer/graphics"
)

// Water is an animated sea: a plane Size wide at Level, deep and shallow colours, and waves.
type Water struct {
	Level      float32
	Shallow    graphics.Vector
	Deep       graphics.Vector
	Size       float32         // extent of the plane (world units)
	WaveLength float32         // length of the main wave (world units); 0 = Size / 2000
	FloorDepth float32         // depth of an opaque floor drawn under the water; 0 = Size / 500
	ColorDepth float32         // water depth at which the color is about two thirds of the way from Shallow to Deep; 0 = FloorDepth / 8
	Variation  *LevelVariation // raises and lowers the surface over an area (tides, for example); nil = flat
	ShoreFade  float32         // depth over which the sea fades into the shore; 0 = ColorDepth / 20
}

// EffectiveShoreFade returns the shore fade depth, deriving it from the color depth when unset.
func (water *Water) EffectiveShoreFade() float32 {
	if water.ShoreFade > 0 {
		return water.ShoreFade
	}
	return water.EffectiveColorDepth() / 20
}

// LevelAt returns the height of the water surface at a point.
func (water *Water) LevelAt(x, z float32) float32 {
	if water.Variation == nil {
		return water.Level
	}
	return water.Level + water.Variation.OffsetAt(x, z)
}

// EffectiveWaveLength returns the wave length, deriving it from the size when unset.
func (water *Water) EffectiveWaveLength() float32 {
	if water.WaveLength > 0 {
		return water.WaveLength
	}
	return water.Size / 2000
}

// EffectiveFloorDepth returns the floor depth, deriving it from the size when unset.
func (water *Water) EffectiveFloorDepth() float32 {
	if water.FloorDepth > 0 {
		return water.FloorDepth
	}
	return water.Size / 500
}

// EffectiveColorDepth returns the color depth, deriving it from the floor depth when unset.
func (water *Water) EffectiveColorDepth() float32 {
	if water.ColorDepth > 0 {
		return water.ColorDepth
	}
	return water.EffectiveFloorDepth() / 8
}

// Environment holds the lighting and atmosphere. Its zero value is daylight, as DefaultEnvironment
// gives: each light field left zero means the default one (EffectiveLight), and every other field
// says what its zero means, so a Scene literal is lit. A light whose zeros mean none (a cave, a
// night lit only by lamps) says so with ExactLight, which DefaultEnvironment, scene.New and the
// loaders' scenes already set.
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
	Water         *Water
	VerticalScale float32 // vertical exaggeration applied to the whole scene (0 = 1)
	Sky           *Sky    // sky over the day and night (nil = DefaultSky)
	Wind          Wind
	Snow          *Snow           // snow on the ground above a height (nil = none)
	FoliageTint   graphics.Vector // colour foliage materials take (alpha = how much; zero = none): the season's
	// ExactLight says the light fields are exact: a field left zero is none, an ambient of 0 no
	// ambient at all. Without it, each light field left zero takes its default (EffectiveLight).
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

// fallbackLight is made once: DefaultEnvironment makes a sky, and EffectiveLight runs every frame.
var fallbackLight = DefaultEnvironment()

// EffectiveSky returns the sky, or the default sky when unset.
func (environment Environment) EffectiveSky() *Sky {
	return cmp.Or(environment.Sky, fallbackSky)
}

// EffectiveLight returns the environment with each light field left zero set to the default
// one: the sun's direction and colour, the sky's and the ground's ambient colours, the ambient
// amount and the fog's colour, one by one, as Material's Effective fields are. A program that sets
// only the sun's direction keeps the default colours; a dim moon set dim stays dim. With
// ExactLight the light is returned as it is, its zeros meaning none.
func (environment Environment) EffectiveLight() Environment {
	if environment.ExactLight {
		return environment
	}
	defaults := fallbackLight
	environment.SunDirection = orDefault(environment.SunDirection, defaults.SunDirection)
	environment.SunColor = orDefault(environment.SunColor, defaults.SunColor)
	environment.SkyZenith = orDefault(environment.SkyZenith, defaults.SkyZenith)
	environment.SkyHorizon = orDefault(environment.SkyHorizon, defaults.SkyHorizon)
	environment.GroundAmbient = orDefault(environment.GroundAmbient, defaults.GroundAmbient)
	environment.FogColor = orDefault(environment.FogColor, defaults.FogColor)
	environment.Ambient = cmp.Or(environment.Ambient, defaults.Ambient)
	return environment
}

// orDefault is value, or fallback when value is zero.
func orDefault(value, fallback graphics.Vector) graphics.Vector {
	if value == (graphics.Vector{}) {
		return fallback
	}
	return value
}

// EffectiveVerticalScale returns the vertical scale, treating 0 as 1.
func (environment Environment) EffectiveVerticalScale() float32 {
	return cmp.Or(environment.VerticalScale, 1)
}
