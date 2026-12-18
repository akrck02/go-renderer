package svg

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// transform places a shape: a point (x, y) goes to (a·x + c·y + e, b·x + d·y + f), with
// a b c d e f in this order, as SVG's matrix() writes them.
type transform [6]float64

// identity leaves every point where it is.
var identity = transform{1, 0, 0, 1, 0, 0}

// then is this transform applied after inner: inner first, as a list in SVG reads ("A B" places
// a point by B, then by A).
func (outer transform) then(inner transform) transform {
	return transform{
		outer[0]*inner[0] + outer[2]*inner[1],
		outer[1]*inner[0] + outer[3]*inner[1],
		outer[0]*inner[2] + outer[2]*inner[3],
		outer[1]*inner[2] + outer[3]*inner[3],
		outer[0]*inner[4] + outer[2]*inner[5] + outer[4],
		outer[1]*inner[4] + outer[3]*inner[5] + outer[5],
	}
}

// place is where the transform puts a point. One it would put past the largest number is put at
// the largest number, so the edges made from it never work out infinity less infinity, which is
// no number: a side placed at infinity fills to the picture's edge, as one at 1e308 does.
func (matrix transform) place(at point) point {
	return point{
		finite(matrix[0]*at.x + matrix[2]*at.y + matrix[4]),
		finite(matrix[1]*at.x + matrix[3]*at.y + matrix[5]),
	}
}

// finite is a number, or the largest number of its sign when it is infinite.
func finite(value float64) float64 { return max(-math.MaxFloat64, min(value, math.MaxFloat64)) }

// largestStretch is the most the transform grows a length, along the direction it grows most:
// how many pixels a unit may become, which tolerances in pixels are turned into units by.
func (matrix transform) largestStretch() float64 {
	squares := matrix[0]*matrix[0] + matrix[1]*matrix[1] + matrix[2]*matrix[2] + matrix[3]*matrix[3]
	determinant := matrix[0]*matrix[3] - matrix[1]*matrix[2]
	return math.Sqrt((squares + math.Sqrt(max(0, squares*squares-4*determinant*determinant))) / 2)
}

// transformPattern is one function of a transform list: its name and its numbers.
var transformPattern = regexp.MustCompile(`([a-zA-Z]+)\s*\(([^)]*)\)`)

// readTransform reads a transform attribute: a list of matrix, translate, scale, rotate, skewX
// and skewY. What it cannot read leaves the shape where it is.
func readTransform(text string) transform {
	result := identity
	for _, function := range transformPattern.FindAllStringSubmatch(text, -1) {
		result = result.then(transformFunction(function[1], arguments(function[2])))
	}
	return result
}

// arguments are the numbers of one transform function, or none when one is left out between
// commas ("(,5)", "(1,,2)", "(1,)"): read as they are, translate(,5) would move 5 across.
func arguments(text string) []float64 {
	for _, argument := range strings.Split(text, ",") {
		if strings.TrimSpace(argument) == "" {
			return nil
		}
	}
	return numbers(text)
}

// numberCounts are the counts of numbers SVG allows each transform function; any other count
// leaves the shape where it is.
var numberCounts = map[string][]int{
	"matrix": {6}, "translate": {1, 2}, "scale": {1, 2}, "rotate": {1, 3}, "skewX": {1}, "skewY": {1},
}

// transformFunction is one function of a transform list, from its name and numbers: a name SVG
// does not have, or a count of numbers it does not allow, leaves the shape where it is.
func transformFunction(name string, values []float64) transform {
	value := func(index int, otherwise float64) float64 {
		if index < len(values) {
			return values[index]
		}
		return otherwise
	}
	if !slices.Contains(numberCounts[name], len(values)) {
		return identity
	}
	switch name {
	case "matrix":
		return transform(values)
	case "translate":
		return transform{1, 0, 0, 1, value(0, 0), value(1, 0)}
	case "scale":
		return transform{value(0, 1), 0, 0, value(1, value(0, 1)), 0, 0}
	case "rotate":
		angle := value(0, 0) * math.Pi / 180
		cosine, sine := math.Cos(angle), math.Sin(angle)
		around := point{value(1, 0), value(2, 0)}
		turn := transform{cosine, sine, -sine, cosine, 0, 0}
		return transform{1, 0, 0, 1, around.x, around.y}.then(turn).then(transform{1, 0, 0, 1, -around.x, -around.y})
	case "skewX":
		return transform{1, 0, math.Tan(value(0, 0) * math.Pi / 180), 1, 0, 0}
	case "skewY":
		return transform{1, math.Tan(value(0, 0) * math.Pi / 180), 0, 1, 0, 0}
	}
	return identity
}

// numbers reads a list of numbers as a path's are read: apart by spaces or commas, or running
// together ("4-2" is 4 and -2). The list ends where something that is not a number starts.
func numbers(text string) []float64 {
	var values []float64
	reader := pathReader{data: text}
	for reader.skipSeparators(); reader.at < len(reader.data); reader.skipSeparators() {
		value, err := reader.number()
		if err != nil || !isFinite(value) {
			return values
		}
		values = append(values, value)
	}
	return values
}

// placed is an outline moved by a transform.
func (matrix transform) placed(steps []step) []step {
	if matrix == identity {
		return steps
	}
	for index := range steps {
		for which := range steps[index].points {
			steps[index].points[which] = matrix.place(steps[index].points[which])
		}
	}
	return steps
}
