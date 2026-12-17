package gltf

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// applyEnvironment overrides the environment with the values present in the scene extras.
func applyEnvironment(environment *scene.Environment, extras map[string]any) {
	environment.SunDirection = ExtraVector(extras, "sunDirection", environment.SunDirection).Normalize()
	environment.SunColor = ExtraVector(extras, "sunColor", environment.SunColor)
	environment.SkyZenith = ExtraVector(extras, "skyZenith", environment.SkyZenith)
	environment.SkyHorizon = ExtraVector(extras, "skyHorizon", environment.SkyHorizon)
	environment.GroundAmbient = ExtraVector(extras, "groundAmbient", environment.GroundAmbient)
	environment.Ambient = ExtraNumber(extras, "ambient", environment.Ambient)
	environment.VerticalScale = ExtraNumber(extras, "verticalScale", environment.VerticalScale)
	environment.FogColor = environment.SkyHorizon
	if fog, found := extras["fog"].(map[string]any); found {
		applyFog(environment, fog)
	}
	if snow, found := extras["snow"].(map[string]any); found {
		environment.Snow = &scene.Snow{Level: ExtraNumber(snow, "level", 0), Blend: ExtraNumber(snow, "blend", 0),
			Color: ExtraVector(snow, "color", graphics.Vector{0.92, 0.94, 0.97, 1})}
	}
	environment.FoliageTint = ExtraVector(extras, "foliageTint", environment.FoliageTint)
	if wind, found := extras["wind"].(map[string]any); found {
		environment.Wind.Direction = ExtraVector(wind, "direction", environment.Wind.Direction).Normalize()
		environment.Wind.Strength = ExtraNumber(wind, "strength", environment.Wind.Strength)
	}
}

func applyFog(environment *scene.Environment, fog map[string]any) {
	environment.FogColor = ExtraVector(fog, "color", environment.FogColor)
	environment.FogNear = ExtraNumber(fog, "near", 0)
	environment.FogFar = ExtraNumber(fog, "far", 0)
}

// applyEnvironmentExtras applies the scene's "environment" extras, if it has any: light, fog,
// snow, wind and the sky.
func (file *gltfFile) applyEnvironmentExtras(environment *scene.Environment, sceneExtras map[string]any) error {
	extras, found := sceneExtras["environment"].(map[string]any)
	if !found {
		return nil
	}
	applyEnvironment(environment, extras)
	return file.applySky(environment, extras)
}
