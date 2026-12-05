package loaders

import "testing"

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
