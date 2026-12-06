// Package sceneplan decides what a frame of a scene.Scene draws, for any graphics backend: the
// draw commands in order, what the camera and the sun see, the level of detail of every mesh and
// group of instances, where the shadow map and the seabed map look. It makes no graphics calls; a
// backend (OpenGL, Metal) draws the plan, so both draw the same thing.
package sceneplan

import (
	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Planner plans the frames of one renderer. It remembers what does not change between frames:
// the boxes of meshes, the grids of instances and the batches the backend keeps for them, the
// water meshes, the size of the scene. It forgets the meshes and instances frames stop meeting.
type Planner struct {
	// WaterGridDivisions is the number of cells per side of the water surface (0 = 256). Fewer
	// suit GPUs that draw few triangles and no waves, such as the 3DS's.
	WaterGridDivisions int

	batches          BatchStore
	meshBoxes        meshBoxes
	instancedDetails map[instancedKey]*instancedDetail
	waterPlane       *scene.Node // the water surface's node, made with its mesh on first use
	waterFloor       *scene.Node // the dark floor under the water, likewise
	waterPlaneSize   float32     // the Water.Size waterPlane was made for
	waterFloorSize   float32     // the Water.Size waterFloor was made for
	verticalScale    float32     // of the frame being planned
	counters         [passCount]counter
	sceneMeasure     sceneMeasure
	sceneSize        float32 // horizontal size of the measured scene
	sceneHeight      float32 // vertical span of the measured scene (before vertical scaling)
	seabed           seabedPlanner
	framesToSweep    int    // frames left before the meshes and instances not met are forgotten
	frameNumber      uint64 // counts the frames planned, to tell what a frame has asked for
	// spareSelections are the selections of swept groups, by pass, with their batches' handles:
	// the store has no way to free a handle, so the next new group takes them over instead
	spareSelections [passCount][]*instanceSelection

	// reused from frame to frame, so planning makes no garbage: a frame's commands hold until
	// the next Plan
	commands   []Command
	lights     []FrameLight
	walkCamera camera.Lens
	walked     int                                               // how many of the commands are the scene's nodes, ahead of the water's
	collectOne func(node *scene.Node, transform graphics.Matrix) // made once: a closure made every frame is garbage
}

// NewPlanner makes a planner whose instance batches live in batches.
func NewPlanner(batches BatchStore) *Planner {
	return &Planner{batches: batches,
		meshBoxes: meshBoxes{boxes: map[*scene.Mesh]seenBox{}}, instancedDetails: map[instancedKey]*instancedDetail{}}
}

// Frame is the plan of one frame.
type Frame struct {
	Matrices    CameraMatrices
	Light       scene.Daylight
	View        Viewpoint    // what the camera sees
	Opaque      []Command    // drawn first, in order
	Transparent []Command    // drawn after the sky, farthest first
	Commands    []Command    // all of them, opaque first
	Lights      []FrameLight // the scene's point lights; each command says which it takes
	Shadow      ShadowPlan
	Seabed      SeabedPlan
}

// ShadowPlan is where the shadow map looks this frame.
type ShadowPlan struct {
	Enabled bool
	Region  ShadowRegion
	View    Viewpoint // what the sun sees, at one level of detail coarser
}

// Plan plans a frame of the scene from the camera, for a framebuffer of this size. It also resets
// the counts that Count adds to.
func (planner *Planner) Plan(world *scene.Scene, camera camera.Lens, width, height int, shadows ShadowSettings) Frame {
	planner.forgetWhatFramesNoLongerMeet()
	planner.frameNumber++
	planner.verticalScale = world.Environment.EffectiveVerticalScale()
	planner.counters = [passCount]counter{}
	frame := Frame{Matrices: ComputeCameraMatrices(camera, width, height), Light: world.Environment.Daylight()}
	frame.View = newViewpoint(frame.Matrices.ViewProjection, camera)
	frame.Lights = planner.prepareLights(world)
	frame.Commands = planner.collectCommands(world, camera)
	if shadows.Enabled {
		planner.measureScene(frame.Commands[:planner.walked]) // in the walk's order, before they are sorted
	}
	sortOpaqueBeforeTransparent(frame.Commands)
	frame.Opaque, frame.Transparent = splitOpaqueAndTransparent(frame.Commands)
	frame.Seabed = planner.seabed.planFor(world, frame.Commands, &planner.meshBoxes)
	if shadows.Enabled {
		frame.Shadow = planner.planShadows(world, camera, frame, shadows)
	}
	return frame
}

// framesBetweenSweeps is how often the planner forgets what it no longer meets: a mesh or a group
// of instances left out of the scene is let go one to two seconds later, at 60 frames a second.
// Sweeping now and then, not every frame, keeps planning a frame free of the work.
const framesBetweenSweeps = 60

// forgetWhatFramesNoLongerMeet counts a frame and, every framesBetweenSweeps frames, drops the
// mesh boxes and instance grids no frame asked for since the last sweep.
func (planner *Planner) forgetWhatFramesNoLongerMeet() {
	if planner.framesToSweep > 0 {
		planner.framesToSweep--
		return
	}
	planner.framesToSweep = framesBetweenSweeps
	for key, detail := range planner.instancedDetails {
		if detail.seen != planner.meshBoxes.generation {
			planner.keepSpareSelections(detail)
			delete(planner.instancedDetails, key)
		}
	}
	planner.meshBoxes.forgetUnseen()
}

// keepSpareSelections keeps a swept group's selections, with their batches' handles, for the next
// new group: without them, a group that leaves the view for a while and comes back would make
// new GPU buffers each time, and the old ones would never be freed.
func (planner *Planner) keepSpareSelections(detail *instancedDetail) {
	for which, selection := range detail.selections {
		selection.forgetBatchMeshes()
		planner.spareSelections[which] = append(planner.spareSelections[which], selection)
	}
}

// newSelection is a selection for a new group in a pass: a spare one when a group was swept.
func (planner *Planner) newSelection(which Pass) *instanceSelection {
	spares := planner.spareSelections[which]
	if len(spares) == 0 {
		return &instanceSelection{}
	}
	selection := spares[len(spares)-1]
	spares[len(spares)-1] = nil
	planner.spareSelections[which] = spares[:len(spares)-1]
	return selection
}

// planShadows fits the shadow map's region to the camera and the scene.
func (planner *Planner) planShadows(world *scene.Scene, camera camera.Lens, frame Frame, settings ShadowSettings) ShadowPlan {
	verticalScale := world.Environment.EffectiveVerticalScale()
	extent := shadowExtent(camera, planner.sceneSize)
	depthRange := extent*2 + planner.sceneHeight*verticalScale*2
	region := fitShadowRegion(frame.Light.LightDirection, shadowCenter(camera, extent), extent, depthRange, settings.EffectiveResolution())
	view := frame.View
	view.volume = frustumFromMatrix(region.LightViewProjection())
	view.levelBias += shadowLevelBias
	return ShadowPlan{Enabled: true, Region: region, View: view}
}

// measureScene keeps the size of the scene, used to size the shadow region, measured again
// whenever a node is added, removed, moved or changed (sceneMeasure).
func (planner *Planner) measureScene(walked []Command) {
	if !planner.sceneMeasure.refresh(walked) {
		return
	}
	minimum, maximum := planner.sceneMeasure.minimum, planner.sceneMeasure.maximum
	_, planner.sceneSize = scene.Footprint(minimum, maximum)
	planner.sceneHeight = maximum[1] - minimum[1]
	if planner.sceneSize == 0 {
		planner.sceneSize, planner.sceneHeight = 1, 1
	}
}
