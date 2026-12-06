package loaders

import (
	"encoding/json"
	"testing"
)

// A list's elements are counted by the commas between them alone, not those in their strings,
// arrays or objects, so the slice is made at the length it is read to.
func TestAListsElementsAreCountedBeforeItIsRead(test *testing.T) {
	cases := map[string]int{
		`[]`: 0, ` [ ] `: 0, `null`: 0, `[{}]`: 1, `[{},{},{}]`: 3,
		`[{"name":"a,b"},{"children":[1,2,3]}]`:   2,
		`[{"name":"a quote \" and, a comma"},{}]`: 2,
		`[{"name":"ends in a backslash\\"},{}]`:   2,
	}
	for text, want := range cases {
		if count := countElements([]byte(text)); count != want {
			test.Errorf("%s counts %d elements, want %d", text, count, want)
		}
	}
}

// A list read into a presizedList takes one slice of its length: no copies as it grows.
func TestAPresizedListIsReadIntoOneSliceOfItsLength(test *testing.T) {
	var list presizedList[gltfNodeDefinition]
	if err := json.Unmarshal([]byte(`[{"name":"first"},{},{"children":[0]}]`), &list); err != nil {
		test.Fatal(err)
	}
	if len(list) != 3 || cap(list) != 3 || list[0].Name != "first" || len(list[2].Children) != 1 {
		test.Errorf("read %d of %d: %+v", len(list), cap(list), list)
	}
}
