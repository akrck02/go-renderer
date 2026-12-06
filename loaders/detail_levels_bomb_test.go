package loaders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hunter q, round 109: a mesh's "detail" extras list the simpler meshes it is drawn with from afar,
// and every primitive of the mesh gets the whole list. Neither count is the file's to inflate
// unchecked: a small file of many primitives and a long list multiplies them.

// detailBombSide is how many primitives the mesh has, and how many detail levels it lists: their
// product is the levels made, 16 bytes each, 2.3 GB for a file of about 500 KB.
const detailBombSide = 12_000

// detailBomb writes a .glb whose one mesh has detailBombSide primitives, all of one small
// triangle, and lists itself as a detail level detailBombSide times.
func detailBomb(test *testing.T) string {
	test.Helper()
	data := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	primitives := make([]any, detailBombSide)
	for index := range primitives {
		primitives[index] = map[string]any{"attributes": map[string]int{"POSITION": 0}}
	}
	levels := make([]any, detailBombSide)
	for index := range levels {
		levels[index] = map[string]any{"mesh": 0}
	}
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": primitives, "extras": map[string]any{"detail": levels}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(data)}},
		"buffers":     []any{map[string]any{"byteLength": len(data)}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "details.glb")
	if err := os.WriteFile(path, glbContainer(jsonData, data), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// A file whose primitives times detail levels come to gigabytes is refused with a code, as one
// declaring too many instances or nodes is (DeclaresTooMuch), in a child process given 2 GB: the
// loader must not die there with "fatal error: out of memory", which no program can recover.
func TestManyPrimitivesTimesManyDetailLevelsAreRefused(test *testing.T) {
	test.Skip("hunter: attachDetailLevels gives every primitive the whole detail list without counting it against the allowance: a 500 KB file makes 144 million levels and the child dies out of memory (severity 3, pre-existing)")
	printed, err := loadInChild(test, detailBomb(test))
	if err != nil || !strings.Contains(printed, "loaded: loaders.") {
		test.Errorf("the child ended with %v and printed:\n%.600s", err, printed)
	}
}
