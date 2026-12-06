package loaders

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// applyEnvironment overrides the environment with the values present in the scene extras.
func applyEnvironment(environment *scene.Environment, extras map[string]any) {
	environment.SunDirection = extraVector(extras, "sunDirection", environment.SunDirection).Normalize()
	environment.SunColor = extraVector(extras, "sunColor", environment.SunColor)
	environment.SkyZenith = extraVector(extras, "skyZenith", environment.SkyZenith)
	environment.SkyHorizon = extraVector(extras, "skyHorizon", environment.SkyHorizon)
	environment.GroundAmbient = extraVector(extras, "groundAmbient", environment.GroundAmbient)
	environment.Ambient = extraNumber(extras, "ambient", environment.Ambient)
	environment.VerticalScale = extraNumber(extras, "verticalScale", environment.VerticalScale)
	environment.FogColor = environment.SkyHorizon
	if fog, found := extras["fog"].(map[string]any); found {
		applyFog(environment, fog)
	}
	if water, found := extras["water"].(map[string]any); found {
		environment.Water = waterFromExtras(water)
	}
	if snow, found := extras["snow"].(map[string]any); found {
		environment.Snow = &scene.Snow{Level: extraNumber(snow, "level", 0), Blend: extraNumber(snow, "blend", 0),
			Color: extraVector(snow, "color", graphics.Vector{0.92, 0.94, 0.97, 1})}
	}
	environment.FoliageTint = extraVector(extras, "foliageTint", environment.FoliageTint)
	if wind, found := extras["wind"].(map[string]any); found {
		environment.Wind.Direction = extraVector(wind, "direction", environment.Wind.Direction).Normalize()
		environment.Wind.Strength = extraNumber(wind, "strength", environment.Wind.Strength)
	}
}

func applyFog(environment *scene.Environment, fog map[string]any) {
	environment.FogColor = extraVector(fog, "color", environment.FogColor)
	environment.FogNear = extraNumber(fog, "near", 0)
	environment.FogFar = extraNumber(fog, "far", 0)
}

func waterFromExtras(water map[string]any) *scene.Water {
	return &scene.Water{
		Level:      extraNumber(water, "level", 0),
		Deep:       extraVector(water, "deep", graphics.Vector{0.05, 0.22, 0.28, 0.85}),
		Shallow:    extraVector(water, "shallow", graphics.Vector{0.3, 0.62, 0.6, 0.5}),
		Size:       extraNumber(water, "size", 1000),
		WaveLength: extraNumber(water, "waveLength", 0),
		FloorDepth: extraNumber(water, "floorDepth", 0),
		ColorDepth: extraNumber(water, "colorDepth", 0),
		ShoreFade:  extraNumber(water, "shoreFade", 0),
	}
}

// applyEnvironmentExtras applies the scene's "environment" extras, if it has any: light, fog and
// water, the sky, and the level variation.
func (file *gltfFile) applyEnvironmentExtras(environment *scene.Environment, sceneExtras map[string]any) error {
	extras, found := sceneExtras["environment"].(map[string]any)
	if !found {
		return nil
	}
	applyEnvironment(environment, extras)
	if err := file.applySky(environment, extras); err != nil {
		return err
	}
	return file.applyLevelVariation(environment, extras)
}
