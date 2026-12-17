package opengl

import (
	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// frameInputs are what every program that draws a frame's commands is given, once a frame.
type frameInputs struct {
	environment  scene.Environment // the effective one (Environment.Effective)
	light        scene.Daylight    // the sun's or the moon's
	camera       viewpoint.Lens
	matrices     sceneplan.CameraMatrices
	seconds      float64
	shadowRegion sceneplan.ShadowRegion
	shadowsReady bool
	water        *scene.Water
}

// beginFrame keeps what the frame's programs share, for useProgram to give them, and readies the
// surface textures.
func (renderer *SceneRenderer) beginFrame(world *scene.Scene, frame sceneplan.Frame, camera viewpoint.Lens, seconds float64, shadowsReady bool) {
	renderer.frameNumber++
	renderer.frame = frameInputs{environment: world.Environment.Effective(), light: frame.Light, camera: camera,
		matrices: frame.Matrices, seconds: seconds, shadowRegion: frame.Shadow.Region, shadowsReady: shadowsReady,
		water: world.Environment.Water}
	renderer.textures.beginFrame()
}

// useProgram makes a scene program the one that draws, giving it what the frame's programs share
// the first time the frame uses it: the core's and each shading's are given it alike.
func (renderer *SceneRenderer) useProgram(program *shaderProgram) {
	gl.UseProgram(program.handle)
	if program.preparedFrame == renderer.frameNumber {
		return
	}
	program.preparedFrame = renderer.frameNumber
	frame := &renderer.frame
	setFrameUniforms(program, frame)
	renderer.shadow.bindForLighting(program, frame.shadowRegion, frame.shadowsReady)
	renderer.seabed.bindForWater(program, frame.water)
	renderer.levelVariation.bind(program, frame.water)
	program.setInteger("surfaceTexture", surfaceTextureUnit)
	setShadingSamplers(program)
}

// setFrameUniforms sets what every draw of the frame shares, from the effective environment
// (Environment.Effective), on the program in use; the light is the sun or the moon.
func setFrameUniforms(program *shaderProgram, frame *frameInputs) {
	environment, light, matrices := &frame.environment, &frame.light, &frame.matrices
	program.setMatrix("projection", matrices.Projection)
	program.setMatrix("view", matrices.View)
	program.setVector4("depthBiasAxis", sceneplan.DepthBiasAxis(matrices.View, matrices.Projection))
	program.setFloat("verticalScale", environment.VerticalScale)
	program.setVector3("sunDirection", light.LightDirection)
	program.setVector3("sunColor", light.LightColor)
	program.setVector3("skyColor", light.SkyLight)
	program.setVector3("horizonColor", light.Horizon)
	program.setVector3("groundColor", light.GroundLight)
	program.setFloat("ambient", environment.Ambient)
	program.setVector3("fogColor", light.Fog)
	program.setFloat("brightness", light.Brightness)
	setWind(program, environment.Wind)
	gl.Uniform2f(program.location("fogRange"), environment.FogNear, environment.FogFar)
	setSeason(program, *environment)
	program.setVector3("cameraPosition", frame.camera.Position)
	program.setFloat("time", float32(frame.seconds))
	program.setFloat("waveLength", sceneplan.WaveLengthFor(environment.Water))
}

// setSeason sets the snow and the colour of the foliage.
func setSeason(program *shaderProgram, environment scene.Environment) {
	program.setVector4("foliageTint", environment.FoliageTint)
	if environment.Snow == nil {
		program.setInteger("snowEnabled", 0)
		return
	}
	program.setInteger("snowEnabled", 1)
	program.setFloat("snowLevel", environment.Snow.Level)
	program.setFloat("snowBlend", max(environment.Snow.Blend, 1e-6))
	program.setVector3("snowColor", environment.Snow.Color)
}
