package sceneplan

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/scene"
)

func TestStatisticsCountTheDrawsOfThePlannedFrameOnly(test *testing.T) {
	world := scene.New()
	planner := NewPlanner(MergingStore{})
	triangle := litTriangle()
	planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	planner.Count(MainPass, triangle, 0)
	planner.Count(MainPass, triangle, 10)
	planner.Count(ShadowPass, triangle, 0)
	statistics := planner.Statistics(time.Millisecond)
	want := FrameStatistics{DrawCalls: 2, Triangles: 11, Instances: 10, ShadowDrawCalls: 1, ShadowTriangles: 1, CPU: time.Millisecond}
	if statistics != want {
		test.Fatalf("got %+v, want %+v", statistics, want)
	}
	planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if statistics := planner.Statistics(0); statistics.DrawCalls != 0 || statistics.ShadowDrawCalls != 0 {
		test.Fatalf("a new plan kept the last frame's counts: %+v", statistics)
	}
}
