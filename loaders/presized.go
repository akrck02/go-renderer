package loaders

import (
	"bytes"
	"encoding/json"
)

// presizedList is a list of a glTF document ("nodes", "accessors"…) that encoding/json reads into
// a slice made once at its length. Grown as it is read instead, a large slice grows a quarter at a
// time, and its copies took five times the list: 890 MB for a million nodes written {} in 3 MB.
type presizedList[Element any] []Element

// UnmarshalJSON reads the list, counting its elements first. encoding/json has checked data is
// valid JSON before it calls this.
func (list *presizedList[Element]) UnmarshalJSON(data []byte) error {
	elements := make([]Element, 0, countElements(data))
	if err := json.Unmarshal(data, &elements); err != nil {
		return err
	}
	*list = elements
	return nil
}

// countElements counts the elements of a valid JSON array: 0 for an empty array, or for a value
// that is not an array.
func countElements(data []byte) int {
	array := bytes.TrimSpace(data)
	if len(array) < 2 || array[0] != '[' || len(bytes.TrimSpace(array[1:len(array)-1])) == 0 {
		return 0
	}
	return outerCommas(array) + 1
}

// outerCommas counts the commas of a valid JSON array that part its own elements: not those in
// its strings, or in the arrays and objects inside it.
func outerCommas(array []byte) int {
	depth, commas, inString, escaped := 0, 0, false, false
	for _, character := range array {
		switch {
		case escaped:
			escaped = false
		case inString && character == '\\':
			escaped = true
		case character == '"':
			inString = !inString
		case inString:
		case character == '[' || character == '{':
			depth++
		case character == ']' || character == '}':
			depth--
		case character == ',' && depth == 1:
			commas++
		}
	}
	return commas
}
