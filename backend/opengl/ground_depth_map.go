package opengl

import (
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
)

// groundDepthMap is the depth of the ground seen straight from above, over the whole scene. A
// shading that reads the ground's depth (scene.Shading.ReadsGroundDepth) learns from it how far
// below each point the ground lies, through groundHeightBelow. It is rendered once per scene and
// again when a ground mesh changes (sceneplan decides).
type groundDepthMap struct {
	framebuffer, depthTexture uint32
	resolution                int32
	programs                  *depthPrograms
	plan                      sceneplan.GroundDepthPlan
	owner                     contextOwner // the renderer whose context the ground is drawn in
}

const groundDepthResolution = 2048

func newGroundDepthMap(resolution int32, owner contextOwner) (*groundDepthMap, error) {
	programs, err := newDepthPrograms()
	if err != nil {
		return nil, err
	}
	depthMap := &groundDepthMap{resolution: resolution, programs: programs, owner: owner}
	depthMap.depthTexture = newDepthTexture(resolution)
	if depthMap.framebuffer, err = newDepthFramebuffer(depthMap.depthTexture, "ground depth map"); err != nil {
		depthMap.delete()
		return nil, err
	}
	return depthMap, nil
}

// update renders the ground depth map when the plan says the ground changed.
func (depthMap *groundDepthMap) update(plan sceneplan.GroundDepthPlan, textures *textureStore) {
	depthMap.plan = plan
	if plan.Redraw && plan.Available {
		depthMap.render(plan.Region, plan.Casters, textures)
	}
}

// render draws the ground depth from above, without vertical exaggeration. It leaves the ground
// depth map's framebuffer bound: the scene renderer binds the caller's again.
func (depthMap *groundDepthMap) render(region sceneplan.GroundDepthRegion, commands []sceneplan.Command, textures *textureStore) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, depthMap.framebuffer)
	gl.Viewport(0, 0, depthMap.resolution, depthMap.resolution)
	gl.Clear(gl.DEPTH_BUFFER_BIT)
	gl.Enable(gl.DEPTH_TEST)
	gl.DepthFunc(gl.LESS)
	gl.DepthMask(true)
	depthMap.programs.start(func(program *shaderProgram) {
		program.setMatrix("projection", region.ViewProjection)
		program.setMatrix("view", graphics.Identity())
		program.setFloat("verticalScale", 1)
	})
	depthMap.programs.eachInProgramOrder(commands, func(command sceneplan.Command) {
		drawWholeMesh(depthMap.owner, depthMap.programs.forMaterial(command.Material, textures), command)
	})
}

// bind gives a scene program the ground depth map (texture unit 2), which a surface reads
// through groundHeightBelow.
func (depthMap *groundDepthMap) bind(program *shaderProgram) {
	program.setInteger("groundDepthMap", 2)
	// bound even when unused: some drivers check every sampler on every draw
	gl.ActiveTexture(gl.TEXTURE2)
	gl.BindTexture(gl.TEXTURE_2D, depthMap.depthTexture)
	gl.ActiveTexture(gl.TEXTURE0)
	program.setInteger("groundDepthAvailable", boolToInteger(depthMap.plan.Available))
	if !depthMap.plan.Available {
		return
	}
	program.setMatrix("groundDepthViewProjection", depthMap.plan.Region.ViewProjection)
	gl.Uniform2f(program.location("groundDepthHeightRange"), depthMap.plan.Region.Top, depthMap.plan.Region.Bottom)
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
