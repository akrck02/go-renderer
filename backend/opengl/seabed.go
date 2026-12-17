package opengl

import (
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// seabedMap is the depth of the ground seen straight from above, over the whole scene. The water
// shader reads it to know how deep the water is under each point and colors it accordingly.
// It is rendered once per scene and again when a ground mesh changes (sceneplan decides).
type seabedMap struct {
	framebuffer, depthTexture uint32
	resolution                int32
	programs                  *depthPrograms
	plan                      sceneplan.GroundDepthPlan
	owner                     contextOwner // the renderer whose context the ground is drawn in
}

const seabedResolution = 2048

func newSeabedMap(resolution int32, owner contextOwner) (*seabedMap, error) {
	programs, err := newDepthPrograms()
	if err != nil {
		return nil, err
	}
	seabed := &seabedMap{resolution: resolution, programs: programs, owner: owner}
	seabed.depthTexture = newDepthTexture(resolution)
	if seabed.framebuffer, err = newDepthFramebuffer(seabed.depthTexture, "seabed map"); err != nil {
		seabed.delete()
		return nil, err
	}
	return seabed, nil
}

// update renders the seabed map when the plan says the ground changed.
func (seabed *seabedMap) update(plan sceneplan.GroundDepthPlan, textures *textureStore) {
	seabed.plan = plan
	if plan.Redraw && plan.Available {
		seabed.render(plan.Region, plan.Casters, textures)
	}
}

// render draws the ground depth from above, without vertical exaggeration. It leaves the seabed
// map's framebuffer bound: the scene renderer binds the caller's again.
func (seabed *seabedMap) render(region sceneplan.GroundDepthRegion, commands []sceneplan.Command, textures *textureStore) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, seabed.framebuffer)
	gl.Viewport(0, 0, seabed.resolution, seabed.resolution)
	gl.Clear(gl.DEPTH_BUFFER_BIT)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LESS)
	gl.DepthMask(true)
	seabed.programs.start(func(program *shaderProgram) {
		program.setMatrix("projection", region.ViewProjection)
		program.setMatrix("view", graphics.Identity())
		program.setFloat("verticalScale", 1)
	})
	seabed.programs.eachInProgramOrder(commands, func(command sceneplan.Command) {
		drawWholeMesh(seabed.owner, seabed.programs.forMaterial(command.Material, textures), command)
	})
}

// bindForWater gives a scene program the ground depth map (texture unit 2), which a surface reads
// through groundHeightBelow, and the water colors.
func (seabed *seabedMap) bindForWater(program *shaderProgram, water *scene.Water) {
	program.setInteger("groundDepthMap", 2)
	// bound even when unused: some drivers check every sampler on every draw
	gl.ActiveTexture(gl.TEXTURE2)
	gl.BindTexture(gl.TEXTURE_2D, seabed.depthTexture)
	gl.ActiveTexture(gl.TEXTURE0)
	program.setInteger("groundDepthAvailable", boolToInteger(seabed.plan.Available))
	if !seabed.plan.Available {
		return
	}
	program.setMatrix("groundDepthViewProjection", seabed.plan.Region.ViewProjection)
	gl.Uniform2f(program.location("groundDepthHeightRange"), seabed.plan.Region.Top, seabed.plan.Region.Bottom)
	if water == nil {
		return
	}
	program.setVector4("waterShallowColor", sceneplan.ShallowColorOf(water))
	effective := water.Effective()
	program.setFloat("waterColorDepth", effective.ColorDepth)
	program.setFloat("shoreFadeDepth", effective.ShoreFade)
}

// drawWholeMesh draws a command's full mesh (or all its instances) without culling.
func drawWholeMesh(owner contextOwner, program *shaderProgram, command sceneplan.Command) {
	program.setModel(command.World)
	program.setFloat("sway", command.Material.Sway)
	program.setFloat("depthBias", 0) // uniforms keep their last value; only the main pass has a bias
	buffers := uploadMesh(owner, command.Node.Mesh)
	if command.Node.Instances != nil {
		drawInstanced(program, wholeInstances(owner, command.Node.Instances, buffers), len(command.Node.Instances.Transforms))
		return
	}
	drawSingle(program, buffers)
}

// wholeInstances is every instance of a set in one batch, kept in Instances.GPU for the owner's
// context and filled again on every call: the map is drawn again only when its ground changed.
// The batch is deleted once the set is collected, as a mesh's buffers are. It reads no mark: the
// planner takes them, and redraws the map when they change.
func wholeInstances(owner contextOwner, instances *scene.Instances, mesh *meshBuffers) *instanceBatch {
	contexts := handles.In[SceneRenderer, *instanceBatch](&instances.GPU)
	batch, _, _ := contexts.Of(owner)
	if batch != nil && batch.mesh != mesh {
		releaseBatch(owner, batch)
		batch = nil
	}
	if batch == nil {
		batch = newInstanceBatch(owner, mesh)
		contexts.Set(owner, batch, 0)                   // its mesh, not a version, tells when it is made again
		if renderer := owner.Value(); renderer != nil { // it draws, so it lives
			handles.ReleaseWhenCollected(instances, weak.Make(renderer.releasedBatches), batch)
		}
	}
	fillInstanceBuffer(batch.instanceBuffer, sceneplan.PackInstances(instances))
	return batch
}
