package gltf

import (
	"testing"
)

func TestNodeExtrasBecomeTheOverlay(test *testing.T) {
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1, 2, 3}}},
		"nodes": []any{
			map[string]any{"name": "lighthouse", "translation": []float32{5, 0, 0},
				"extras": map[string]any{"label": "Lighthouse", "icon": "lighthouse", "badge": "on", "label_color": "#2563eb"}},
			map[string]any{"name": "clock", "extras": map[string]any{"label": "12:00", "icon": "clock", "pinned": 1}},
			map[string]any{"name": "tide", "extras": map[string]any{"label": "Tide rising", "pinned": 2}},
			map[string]any{"name": "rock"},
		},
	}
	loaded, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	labels := loaded.Overlay.Labels
	if len(labels) != 1 || labels[0].Text != "Lighthouse" || labels[0].Icon != "lighthouse" || labels[0].Badge != "on" {
		test.Fatalf("one label for the lighthouse, got %+v", labels)
	}
	if labels[0].Node != loaded.Nodes[0] || labels[0].Tint[2] < 0.9 {
		test.Fatalf("anchored to its node and tinted blue: %+v", labels[0])
	}
	header := loaded.Overlay.Header
	if len(header) != 2 || header[0].Text != "12:00" || header[1].Text != "Tide rising" {
		test.Fatalf("pinned nodes go to the header in order, got %+v", header)
	}
}

// A pinned node's line in the header keeps its label's colour.
func TestAPinnedLineKeepsItsLabelsColour(test *testing.T) {
	document := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "tide", "extras": map[string]any{"label": "Tide", "pinned": 1, "label_color": "#2563eb"}}}}
	loaded, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	if header := loaded.Overlay.Header; len(header) != 1 || header[0].Tint[2] < 0.9 {
		test.Errorf("the pinned line is %+v, want one tinted blue", header)
	}
}

// TestANodesExtrasReachItsTagsAsTheTutorialSays holds the harbour example of
// docs/3-the-quest/6-scenes-from-files.md: a label with an anchor, and
// node.Tags["berths"] holding 12 as a float64, as JSON numbers are.
func TestANodesExtrasReachItsTagsAsTheTutorialSays(test *testing.T) {
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{
			map[string]any{"name": "harbour",
				"extras": map[string]any{"label": "Harbour", "icon": "anchor", "berths": 12}},
		},
	}
	loaded, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	berths, isNumber := loaded.Nodes[0].Tags["berths"].(float64)
	if !isNumber || berths != 12 {
		test.Fatalf("berths should be the float64 12, got %#v", loaded.Nodes[0].Tags["berths"])
	}
	labels := loaded.Overlay.Labels
	if len(labels) != 1 || labels[0].Text != "Harbour" || labels[0].Icon != "anchor" {
		test.Fatalf("one label with an anchor, got %+v", labels)
	}
}
