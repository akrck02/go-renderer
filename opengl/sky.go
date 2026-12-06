package opengl

import (
	"image"
	"image/draw"
	"slices"
	"weak"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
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

// placeholderTextures fill the image units of the sky when there is no image: some drivers check
// every sampler on every draw, even the ones the shader does not read.
type placeholderTextures struct {
	panorama, cube uint32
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
		return nil, err
	}
	renderer := &skyRenderer{program: program, constellationProgram: constellationProgram, placeholders: newPlaceholderTextures()}
	gl.GenVertexArrays(1, &renderer.emptyArray)
	return renderer, nil
}

// draw paints the sky where the opaque scene left the far plane uncovered, so the covered pixels
// cost nothing; it leaves depth testing ready for the transparent scene.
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
	renderer.drawConstellations(environment.EffectiveSky(), light, camera, matrices)
	gl.DepthMask(true)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LEQUAL)
}

func (renderer *skyRenderer) drawDome(environment scene.Environment, light scene.Daylight, camera viewpoint.Lens, inverse graphics.Matrix, seconds float64) {
	sky := environment.EffectiveSky()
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
	sky := environment.EffectiveSky()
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

// bindSkyImage uploads the image once and binds it to its texture unit; kind tells the shader
// whether it is absent (0), a panorama (1) or a cube (2).
func (renderer *skyRenderer) bindSkyImage(program *shaderProgram, skyImage *scene.SkyImage, kindName, panoramaName, cubeName string, panoramaUnit, cubeUnit int32) {
	program.setInteger(panoramaName, panoramaUnit)
	program.setInteger(cubeName, cubeUnit)
	if skyImage == nil {
		program.setInteger(kindName, 0)
		return
	}
	texture := uploadSkyImage(renderer.owner, skyImage)
	if skyImage.IsCube() {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(cubeUnit))
		gl.BindTexture(gl.TEXTURE_CUBE_MAP, texture)
		program.setInteger(kindName, 2)
	} else {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(panoramaUnit))
		gl.BindTexture(gl.TEXTURE_2D, texture)
		program.setInteger(kindName, 1)
	}
	gl.ActiveTexture(gl.TEXTURE0)
}

func newPlaceholderTextures() placeholderTextures {
	black := image.NewRGBA(image.Rect(0, 0, 1, 1))
	faces := [6]image.Image{black, black, black, black, black, black}
	return placeholderTextures{panorama: uploadPanoramaTexture(black), cube: uploadCubeTexture(faces)}
}

// bind puts the placeholders on the panorama and cube units; real images replace them afterwards.
func (placeholders placeholderTextures) bind(dayPanorama, nightPanorama, dayCube, nightCube int32) {
	for _, unit := range []int32{dayPanorama, nightPanorama} {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(unit))
		gl.BindTexture(gl.TEXTURE_2D, placeholders.panorama)
	}
	for _, unit := range []int32{dayCube, nightCube} {
		gl.ActiveTexture(gl.TEXTURE0 + uint32(unit))
		gl.BindTexture(gl.TEXTURE_CUBE_MAP, placeholders.cube)
	}
	gl.ActiveTexture(gl.TEXTURE0)
}

// uploadSkyImage gives the image's texture in the owner's context, uploading it the first time.
func uploadSkyImage(owner contextOwner, skyImage *scene.SkyImage) uint32 {
	contexts := handles.In[SceneRenderer, uint32](&skyImage.GPU)
	if texture, _, uploaded := contexts.Of(owner); uploaded {
		return texture
	}
	var texture uint32
	if skyImage.IsCube() {
		texture = uploadCubeTexture(skyImage.Faces)
	} else {
		texture = uploadPanoramaTexture(skyImage.Equirectangular)
	}
	contexts.Set(owner, texture, 0) // a sky image never changes
	return texture
}

// keepImagesShownBy records the sky and its images the scene was just drawn with, and deletes, in
// this renderer's context, the constellations of skies no scene shows any more
// (deleteUnshownConstellations) and the textures of the images no scene shows any more: those its last draw
// showed and this one does not, and those of scenes the program let go of. A sky image is kept
// by the scene, not by the renderer, so a texture left with a replaced image would stay on the GPU
// for as long as the renderer lives. Counting per scene keeps the images of several scenes drawn
// into one frame (DrawIn), each with its own sky, where keeping only the last draw's deleted
// and uploaded them all again in every frame. The image forgets its texture too, so drawn again
// it is uploaded again.
func (renderer *skyRenderer) keepImagesShownBy(world *scene.Scene) {
	sky := world.Environment.EffectiveSky()
	shown := [2]*scene.SkyImage{sky.DayImage, sky.NightImage}
	renderer.forgetCollectedScenes()
	key := weak.Make(world)
	index := slices.IndexFunc(renderer.uses, func(use skyUse) bool { return use.world == key })
	if index < 0 {
		renderer.uses = append(renderer.uses, skyUse{world: key, sky: sky, images: shown})
	} else {
		renderer.unused = append(renderer.unused, renderer.uses[index].images[:]...)
		renderer.uses[index].sky, renderer.uses[index].images = sky, shown
	}
	renderer.deleteUnshownConstellations()
	for _, image := range renderer.unused {
		if image != nil && !renderer.shown(image) {
			forgetSkyImage(renderer.owner, image)
		}
	}
	clear(renderer.unused) // the list is reused: its images must not stay reachable from it
	renderer.unused = renderer.unused[:0]
}

// forgetCollectedScenes drops the uses of scenes the program let go of, adding their images to
// the unused ones.
func (renderer *skyRenderer) forgetCollectedScenes() {
	kept := renderer.uses[:0]
	for _, use := range renderer.uses {
		if use.world.Value() == nil {
			renderer.unused = append(renderer.unused, use.images[:]...)
			continue
		}
		kept = append(kept, use)
	}
	clear(renderer.uses[len(kept):]) // the dropped uses' images may be collected
	renderer.uses = kept
}

// shown tells whether a scene's last draw showed the image.
func (renderer *skyRenderer) shown(image *scene.SkyImage) bool {
	for _, use := range renderer.uses {
		if use.images[0] == image || use.images[1] == image {
			return true
		}
	}
	return false
}

// forgetSkyImage deletes the image's texture in the owner's context and drops it from the image.
func forgetSkyImage(owner contextOwner, skyImage *scene.SkyImage) {
	contexts := handles.In[SceneRenderer, uint32](&skyImage.GPU)
	texture, _, uploaded := contexts.Of(owner)
	if !uploaded {
		return
	}
	gl.DeleteTextures(1, &texture)
	*contexts = slices.DeleteFunc(*contexts, func(entry handles.Entry[SceneRenderer, uint32]) bool { return entry.Owner == owner })
}

func uploadPanoramaTexture(panorama image.Image) uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.BindTexture(gl.TEXTURE_2D, texture)
	uploadImage(gl.TEXTURE_2D, panorama)
	gl.GenerateMipmap(gl.TEXTURE_2D)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return texture
}

func uploadCubeTexture(faces [6]image.Image) uint32 {
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.BindTexture(gl.TEXTURE_CUBE_MAP, texture)
	for faceNumber, face := range faces {
		uploadImage(gl.TEXTURE_CUBE_MAP_POSITIVE_X+uint32(faceNumber), face)
	}
	gl.TexParameteri(gl.TEXTURE_CUBE_MAP, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_CUBE_MAP, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	for _, wrap := range []uint32{gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T, gl.TEXTURE_WRAP_R} {
		gl.TexParameteri(gl.TEXTURE_CUBE_MAP, wrap, gl.CLAMP_TO_EDGE)
	}
	gl.BindTexture(gl.TEXTURE_CUBE_MAP, 0)
	return texture
}

// uploadImage sends an image as its colours are; the sky's shader turns them into linear light by
// the power 2.2, as for every picture (pictureColor in the scene's shader).
func uploadImage(target uint32, source image.Image) {
	pixels := toRGBA(source)
	size := pixels.Bounds().Size()
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.TexImage2D(target, 0, gl.RGBA8, int32(size.X), int32(size.Y), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pixels.Pix))
}

func toRGBA(source image.Image) *image.RGBA {
	if pixels, isRGBA := source.(*image.RGBA); isRGBA && pixels.Stride == pixels.Rect.Dx()*4 {
		return pixels
	}
	bounds := source.Bounds()
	pixels := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), source, bounds.Min, draw.Src)
	return pixels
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
// draw showed: a sky replaced, or the scene let go of. Kept, they stayed on the GPU for as long
// as the renderer lived, a pair of buffers for every sky a program ever drew.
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
