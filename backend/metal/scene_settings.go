package metal

import "github.com/akrck02/go-renderer/internal/sceneplan"

// ShadowSettings controls the sun's shadows: whether they are drawn, and the shadow map's
// resolution in texels per side (0 for 4096), as in the OpenGL backend. It names sceneplan's
// type, which a program outside this module cannot import.
type ShadowSettings = sceneplan.ShadowSettings

// DefaultShadowSettings turns shadows on, with a map of 4096 texels per side.
func DefaultShadowSettings() ShadowSettings { return sceneplan.DefaultShadowSettings() }

// FrameStatistics describes a frame drawn: its draw calls, triangles and instances, the time it
// took on the processor and, with Profiling, on the GPU.
type FrameStatistics = sceneplan.FrameStatistics

// PassTimes are the GPU's time on each pass of a frame, measured when Profiling is on. Metal
// measures the frame as a whole, counted in Scene.
type PassTimes = sceneplan.PassTimes
