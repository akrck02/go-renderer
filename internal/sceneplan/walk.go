package sceneplan

import "github.com/akrck02/go-renderer/scene"

// Drawer is what a backend does on the GPU while the planner walks a frame's commands: Walk and
// DrawCommand decide what is drawn, in which material and in which order, and count it; the
// Drawer only sets state and draws. A backend keeps its Drawer in a field and passes a pointer to
// it, so a walk allocates nothing.
type Drawer interface {
	// SetBlending mixes what is drawn next with what is behind it (Walk calls it only when the
	// blending changes, and with BlendNone after the last command that blends).
	SetBlending(blending Blending)
	// BeginCommand sets what every draw of a command shares: its material, lights and place.
	BeginCommand(command Command)
	// SwitchMaterial sets a level's own material for the command's batches that follow.
	SwitchMaterial(command Command, material *scene.Material)
	// Draw draws a batch of instances in a material, or a single mesh when batch.Handle is nil
	// (and batch.Count is 0).
	Draw(batch Batch, material *scene.Material)
}

// Walk draws commands from the camera in their order, in the main pass, switching the blending
// when it changes and turning it off after them.
func (planner *Planner) Walk(commands []Command, view Viewpoint, drawer Drawer) {
	blending := BlendNone
	for _, command := range commands {
		if wanted := BlendingOf(command); wanted != blending {
			drawer.SetBlending(wanted)
			blending = wanted
		}
		planner.DrawCommand(command, view, MainPass, drawer)
	}
	if blending != BlendNone {
		drawer.SetBlending(BlendNone)
	}
}

// DrawCommand draws one command as seen from a viewpoint in a pass: an instanced node as the
// batches the planner chose, each level in its own material (in the shadow pass too, so a level
// cut out as a card casts the shadow of its picture); any other node's mesh culled and at the
// level of detail its apparent size calls for. Each draw is counted in the pass's statistics.
func (planner *Planner) DrawCommand(command Command, view Viewpoint, which Pass, drawer Drawer) {
	drawer.BeginCommand(command)
	if command.Node.Instances == nil {
		mesh, visible := planner.MeshToDraw(command, view)
		if !visible {
			return
		}
		drawer.Draw(Batch{Mesh: mesh}, command.Material)
		planner.Count(which, mesh, 0)
		return
	}
	drawn := command.Material // the material BeginCommand set
	for _, batch := range planner.InstanceBatches(command, view, which) {
		if batch.Handle == nil || batch.Count == 0 {
			continue
		}
		if material := LevelMaterial(batch.Mesh, command.Material); material != drawn {
			drawer.SwitchMaterial(command, material)
			drawn = material
		}
		drawer.Draw(batch, drawn)
		planner.Count(which, batch.Mesh, batch.Count)
	}
}
