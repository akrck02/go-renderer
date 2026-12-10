package sceneplan

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// NormalMatrix is the inverse transpose of a model matrix's rotation and scale: what turns normals
// so they stay perpendicular to surfaces scaled differently along each axis. It is worked out
// from the cofactors (the inverse transpose times the determinant), which need no division: a
// model flattened along an axis (a scale of 0) has no inverse, but its cofactors still turn
// normals the way it faces, and are then scaled so the longest column is of unit length, on the
// side the model's handedness gives (see handedness). The same is done when dividing by a tiny
// determinant would overflow a float32. A model with two axes flattened, or not finite, keeps its
// normals (the identity).
func NormalMatrix(model graphics.Matrix) [9]float32 {
	columns := turnColumns(model)
	cofactors := cofactorsOf(columns)
	// dividing by the determinant keeps its sign, so a mirrored model's normals keep their side
	divisor := dot(columns[0], cofactors[0])
	if divisor == 0 || overflowsFloat32(cofactors, divisor) {
		divisor = math.Copysign(longestColumn(cofactors), handedness(cofactors, divisor))
	}
	if divisor == 0 || math.IsNaN(divisor) || math.IsInf(divisor, 0) {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	var turn [9]float32
	for column := range cofactors {
		for row := range 3 {
			turn[3*column+row] = float32(cofactors[column][row] / divisor)
		}
	}
	return turn
}

// Handedness is -1 for a model that turns its triangles round (a negative scale along one axis,
// or three), whose front faces are then wound clockwise, and 1 for one that does not. It reads
// the sign as NormalMatrix does, so it holds for a model flattened along an axis too, whose
// determinant is 0: a shader told it turns normals and faces the same way.
func Handedness(model graphics.Matrix) float32 {
	columns := turnColumns(model)
	cofactors := cofactorsOf(columns)
	if handedness(cofactors, dot(columns[0], cofactors[0])) < 0 {
		return -1
	}
	return 1
}

// isMirrored tells whether a model turns its triangles round (Handedness).
func isMirrored(model graphics.Matrix) bool { return Handedness(model) < 0 }

// turnColumns are the columns of a model's turn and scale (its upper 3 × 3), in float64.
func turnColumns(model graphics.Matrix) [3][3]float64 {
	columns := [3][3]float64{}
	for column := range columns {
		for row := range 3 {
			columns[column][row] = float64(model[4*column+row])
		}
	}
	return columns
}

// cofactorsOf is a 3 × 3 matrix's cofactors, by column: the transposed inverse times the
// determinant.
func cofactorsOf(columns [3][3]float64) [3][3]float64 {
	return [3][3]float64{
		cross(columns[1], columns[2]),
		cross(columns[2], columns[0]),
		cross(columns[0], columns[1]),
	}
}

func cross(first, second [3]float64) [3]float64 {
	return [3]float64{
		first[1]*second[2] - first[2]*second[1],
		first[2]*second[0] - first[0]*second[2],
		first[0]*second[1] - first[1]*second[0],
	}
}

func dot(first, second [3]float64) float64 {
	return first[0]*second[0] + first[1]*second[1] + first[2]*second[2]
}

// handedness is a number whose sign is the model's: its determinant when it has one. A model
// flattened along one axis has none, and is taken as squashed towards a scale of +0 along it:
// the sign is then how the two other axes turn about the flattened one, the flattened axis's own
// cofactor read along that axis (the 2 × 2 determinant of the other two). So a mirror keeps its
// side at 0 as it does at 1e-6. Turned 90° off its own axes, that reading is 0 and the model is
// taken as unmirrored; the matrix alone cannot tell a mirror from a half turn once flattened.
func handedness(cofactors [3][3]float64, determinant float64) float64 {
	if determinant != 0 {
		return determinant
	}
	flattened := 0
	for column := range cofactors {
		if dot(cofactors[column], cofactors[column]) > dot(cofactors[flattened], cofactors[flattened]) {
			flattened = column
		}
	}
	if cofactors[flattened][flattened] < 0 {
		return -1
	}
	return 1
}

// overflowsFloat32 tells whether some cofactor divided by the divisor is past what a float32
// holds: a model squashed to about 1e-39 along one axis.
func overflowsFloat32(cofactors [3][3]float64, divisor float64) bool {
	for _, column := range cofactors {
		for _, value := range column {
			if math.Abs(value/divisor) > math.MaxFloat32 {
				return true
			}
		}
	}
	return false
}

// longestColumn is the length of a 3 × 3 matrix's longest column.
func longestColumn(columns [3][3]float64) float64 {
	return max(math.Sqrt(dot(columns[0], columns[0])), math.Sqrt(dot(columns[1], columns[1])), math.Sqrt(dot(columns[2], columns[2])))
}
