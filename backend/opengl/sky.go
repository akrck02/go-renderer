package opengl

import (
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// skyRenderer draws the sky dome (procedural or images) and the constellations.
type skyRenderer struct {
	program              *shaderProgram
	constellationProgram *shaderProgram
	emptyArray           uint32
	constellations       []*constellationBuffers // those of the skies scenes show, uploaded once each
	placeholders         placeholderTextures
	owner                contextOwner // the renderer whose context the sky images are uploaded in
	// uses are the day and night images each scene's last draw showed: an image's texture is
	// deleted once no scene still alive shows it. unused is the list of images a draw stopped
	// showing, reused.
	uses   []skyUse
	unused []*scene.SkyImage
}

// skyUse is the day and night images a scene's last draw showed. The scene is held weakly: a scene
// the program let go of stops keeping its images.
type skyUse struct {
	world  weak.Pointer[scene.Scene]
	sky    *scene.Sky
	images [2]*scene.SkyImage
}

// constellationBuffers holds the stars and lines of the constellations of one sky.
type constellationBuffers struct {
	sky                       *scene.Sky
	vertexArray, vertexBuffer uint32
	pointCount                int32
	lineRanges                []sceneplan.LineRange
}

const (
	dayPanoramaUnit   = 3
	nightPanoramaUnit = 4
	dayCubeUnit       = 5
	nightCubeUnit     = 6
)

func newSkyRenderer() (*skyRenderer, error) {
	program, err := newShaderProgram(skyVertexShader, skyFragmentShader)
	if err != nil {
		return nil, err
	}
	constellationProgram, err := newShaderProgram(constellationVertexShader, constellationFragmentShader)
	if err != nil {
		gl.DeleteProgram(program.handle)
		return nil, err
	}
	renderer := &skyRenderer{program: program, constellationProgram: constellationProgram, placeholders: newPlaceholderTextures()}
	gl.GenVertexArrays(1, &renderer.emptyArray)
	return renderer, nil
}

// draw paints the sky where the opaque scene left the far plane uncovered, so the covered pixels
// cost nothing; it leaves depth testing ready for the transparent scene. The environment is
// already effective (Environment.Effective).
func (renderer *skyRenderer) draw(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens, matrices sceneplan.CameraMatrices, seconds float64) {
	inverse, invertible := matrices.ViewProjection.Inverse()
	if !invertible {
		return
	}
	// drawn after the opaque scene, only where nothing covers the far plane
	gl.DepthMask(false)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LEQUAL)
	renderer.drawDome(environment, light, camera, inverse, seconds)
	renderer.drawConstellations(environment.Sky, light, camera, matrices)
	gl.DepthMask(true)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LEQUAL)
}

func (renderer *skyRenderer) drawDome(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens, inverse graphics.Matrix, seconds float64) {
	sky := environment.Sky
	program := renderer.program
	gl.UseProgram(program.handle)
	program.setMatrix("inverseViewProjection", inverse)
	program.setVector3("cameraPosition", camera.Position)
	program.setFloat("time", float32(seconds))
	setSunAndDaylight(program, environment, light)
	setStars(program, sky.Stars)
	setMoon(program, sky.Moon, light.MoonDirection)
	setClouds(program, sky.Clouds)
	setWind(program, environment.Wind)
	renderer.placeholders.bind(dayPanoramaUnit, nightPanoramaUnit, dayCubeUnit, nightCubeUnit)
	renderer.bindSkyImage(program, sky.DayImage, "dayImageKind", "dayPanorama", "dayCube", dayPanoramaUnit, dayCubeUnit)
	renderer.bindSkyImage(program, sky.NightImage, "nightImageKind", "nightPanorama", "nightCube", nightPanoramaUnit, nightCubeUnit)
	gl.BindVertexArray(renderer.emptyArray)
	gl.DrawArrays(gl.TRIANGLES, 0, 3)
}

func setSunAndDaylight(program *shaderProgram, environment scene.Environment, light scene.Daylight) {
	sky := environment.Sky
	program.setVector3("sunDirection", environment.SunDirection.Normalize())
	program.setVector3("sunColor", environment.SunColor)
	program.setFloat("sunVisible", light.SunVisible)
	program.setVector3("skyColor", light.Zenith)
	program.setVector3("horizonColor", light.Horizon)
	program.setVector3("twilightColor", sky.TwilightColor)
	program.setFloat("dayAmount", light.DayAmount)
	program.setFloat("twilightAmount", light.TwilightAmount)
	program.setMatrix("starRotation", light.StarRotation)
}

func setStars(program *shaderProgram, stars scene.Stars) {
	program.setFloat("starDensity", stars.Density)
	program.setFloat("starBrightness", stars.Brightness)
	program.setFloat("starTwinkle", stars.Twinkle)
	program.setFloat("starDaytimeVisibility", stars.DaytimeVisibility)
}

func setMoon(program *shaderProgram, moon *scene.Moon, direction graphics.Vector) {
	if moon == nil {
		program.setInteger("moonEnabled", 0)
		return
	}
	program.setInteger("moonEnabled", 1)
	program.setVector3("moonDirection", direction)
	program.setFloat("moonRadius", moon.AngularSize/2)
	program.setVector3("moonColor", moon.Color)
	program.setFloat("moonPhase", moon.Phase)
}

func setClouds(program *shaderProgram, clouds scene.Clouds) {
	program.setFloat("cloudCoverage", clouds.Coverage)
	program.setVector3("cloudColor", sceneplan.ColorOrWhite(clouds.Color))
	program.setFloat("cloudSpeed", clouds.Speed)
	program.setFloat("cloudScale", sceneplan.ScaleOrOne(clouds.Scale))
	gl.Uniform2f(program.location("cloudOffset"), clouds.Offset[0], clouds.Offset[2])
}

// setWind gives a program the horizontal wind direction and strength.
func setWind(program *shaderProgram, wind scene.Wind) {
	directionX, directionZ := sceneplan.WindDirection(wind)
	gl.Uniform2f(program.location("windDirection"), directionX, directionZ)
	program.setFloat("windStrength", wind.Strength)
}

// drawConstellations draws the lines and stars of every constellation, fading them with daylight.
func (renderer *skyRenderer) drawConstellations(sky *scene.Sky, light scene.Daylight, camera viewpoint.Lens, matrices sceneplan.CameraMatrices) {
	if len(sky.Constellations) == 0 {
		return
	}
	buffers := renderer.constellationBuffersFor(sky)
	visibility := sceneplan.ConstellationVisibility(sky, light)
	program := renderer.constellationProgram
	gl.UseProgram(program.handle)
	program.setMatrix("viewProjection", matrices.ViewProjection)
	program.setVector3("cameraPosition", camera.Position)
	program.setMatrix("starRotation", light.StarRotation)
	program.setFloat("visibility", visibility)
	program.setFloat("pointSize", 5)
	setBlending(sceneplan.BlendAlpha)
	gl.Enable(gl.PROGRAM_POINT_SIZE)
	gl.BindVertexArray(buffers.vertexArray)
	drawConstellationLines(program, buffers)
	drawConstellationStars(program, buffers, sky)
	gl.Disable(gl.PROGRAM_POINT_SIZE)
	gl.Disable(gl.BLEND)
	gl.BindVertexArray(0)
}

func drawConstellationLines(program *shaderProgram, buffers *constellationBuffers) {
	program.setInteger("drawingPoints", 0)
	for _, lines := range buffers.lineRanges {
		program.setVector4("lineColor", sceneplan.LineColor(lines.Color))
		gl.DrawArrays(gl.LINES, lines.First, lines.Count)
	}
}

func drawConstellationStars(program *shaderProgram, buffers *constellationBuffers, sky *scene.Sky) {
	program.setInteger("drawingPoints", 1)
	program.setVector4("lineColor", graphics.Vector{1, 1, 1, 1})
	gl.DrawArrays(gl.POINTS, 0, buffers.pointCount)
}

// constellationBuffersFor uploads the constellations of a sky the first time it is drawn, and
// finds them after: each sky keeps its own, so scenes under different skies drawn into one frame
// do not upload theirs again at every draw.
func (renderer *skyRenderer) constellationBuffersFor(sky *scene.Sky) *constellationBuffers {
	for _, buffers := range renderer.constellations {
		if buffers.sky == sky {
			return buffers
		}
	}
	vertices, pointCount, lineRanges := sceneplan.ConstellationVertices(sky.Constellations)
	buffers := &constellationBuffers{sky: sky, pointCount: pointCount, lineRanges: lineRanges}
	gl.GenVertexArrays(1, &buffers.vertexArray)
	gl.BindVertexArray(buffers.vertexArray)
	gl.GenBuffers(1, &buffers.vertexBuffer)
	gl.BindBuffer(gl.ARRAY_BUFFER, buffers.vertexBuffer)
	gl.BufferData(gl.ARRAY_BUFFER, len(vertices)*bytesPerFloat, gl.Ptr(vertices), gl.STATIC_DRAW)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, 3*bytesPerFloat, 0)
	gl.BindVertexArray(0)
	renderer.constellations = append(renderer.constellations, buffers)
	return buffers
}

// deleteUnshownConstellations deletes the buffers of the constellations of skies no scene's last
// draw showed: a sky replaced, or the scene let go of. Kept, they would stay on the GPU for as
// long as the renderer lives, a pair of buffers for every sky a program ever drew.
func (renderer *skyRenderer) deleteUnshownConstellations() {
	kept := renderer.constellations[:0]
	for _, buffers := range renderer.constellations {
		if renderer.showsSky(buffers.sky) {
			kept = append(kept, buffers)
			continue
		}
		gl.DeleteBuffers(1, &buffers.vertexBuffer)
		gl.DeleteVertexArrays(1, &buffers.vertexArray)
	}
	clear(renderer.constellations[len(kept):]) // the deleted skies may be collected
	renderer.constellations = kept
}

// showsSky tells whether a scene's last draw showed the sky.
func (renderer *skyRenderer) showsSky(sky *scene.Sky) bool {
	for _, use := range renderer.uses {
		if use.sky == sky {
			return true
		}
	}
	return false
}
