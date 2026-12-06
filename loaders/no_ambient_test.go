package loaders

import (
	"bytes"
	"encoding/json"
	"testing"
)

// sceneWithAmbient is a scene of no nodes whose extras ask for an ambient amount.
func sceneWithAmbient(test *testing.T, ambient float64) []byte {
	test.Helper()
	document := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{
		"nodes": []int{}, "extras": map[string]any{"environment": map[string]any{"ambient": ambient}}}}}
	encoded, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(encoded, nil)
}

// The extras guide lets a scene file say its ambient amount. Since each light field left zero
// takes its default on its own (Environment.EffectiveLight), a file that says "ambient": 0, a
// cave or a night with no light but the lamps, is drawn with the default 0.55, more than a file
// that asks for 0.01: the less ambient it asks for, the less it gets, until it asks for none and
// gets the most. A scene's own number, written in its file, is what it is drawn with.
func TestASceneFileThatAsksForNoAmbientGetsNone(test *testing.T) {
	test.Skip("hunter: \"ambient\": 0 in a scene file is drawn as the default 0.55 (round 220)")
	for _, asked := range []float64{0.01, 0} {
		world, err := ReadScene(bytes.NewReader(sceneWithAmbient(test, asked)))
		if err != nil {
			test.Fatal(err)
		}
		if drawn := world.Environment.EffectiveLight().Ambient; float64(drawn) > asked+1e-6 {
			test.Errorf("a scene asking for an ambient of %v is drawn with %v", asked, drawn)
		}
	}
}
