package rules

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// floatsTurnedToIntsElsewhere are the functions that may turn a JSON number into an int without
// partNumber, each with why: partNumber holds the rule, and extraCount reads a count, not a
// part's number, with its own rule (whole, from 1).
var floatsTurnedToIntsElsewhere = map[string]string{
	"partNumber": "the rule itself",
	"extraCount": "a count of cells, held whole and from 1 there",
}

// A number in the extras is a float64, and int() cuts 1.5 to 1: a number naming a part read that
// way names the part below instead of none. Every such number goes through partNumber, so no
// other function of the loader turns a float64 into an integer by itself.
func TestEveryJSONNumberTurnedIntoAnIntGoesThroughPartNumber(test *testing.T) {
	paths, err := filepath.Glob("gltf/*.go")
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	var parsed []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			test.Fatal(err)
		}
		parsed = append(parsed, file)
	}
	for _, cut := range floatsCutToIntegers(test, files, parsed) {
		test.Errorf("%s: a floating-point number becomes an integer: use partNumber", cut)
	}
}

// floatsCutToIntegers type-checks the files as one package and gives where each conversion of a
// floating-point number to an integer type is, outside the functions of
// floatsTurnedToIntsElsewhere: in a function, a generic one included, or in a package variable's
// function. Types say it whatever the shape: int(value.(float64)), int32(extraNumber(...)),
// int(math.Floor(number)).
func floatsCutToIntegers(test *testing.T, files *token.FileSet, parsed []*ast.File) []string {
	test.Helper()
	information := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	checker := types.Config{Importer: importer.ForCompiler(files, "source", nil)}
	if _, err := checker.Check("probe", files, parsed, information); err != nil {
		test.Fatal(err)
	}
	var cuts []string
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && floatsTurnedToIntsElsewhere[function.Name.Name] != "" {
				continue
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				if call, isCall := node.(*ast.CallExpr); isCall && cutsAFloat(information, call) {
					cuts = append(cuts, files.Position(call.Pos()).String())
				}
				return true
			})
		}
	}
	return cuts
}

// cutsAFloat tells whether a call converts a value that may be a floating-point number (a float32,
// a float64, or a type parameter that allows one) to an integer type. A constant is left out: Go
// refuses one that is not whole.
func cutsAFloat(information *types.Info, call *ast.CallExpr) bool {
	conversion := information.Types[call.Fun]
	if !conversion.IsType() || len(call.Args) != 1 {
		return false
	}
	target, isBasic := conversion.Type.Underlying().(*types.Basic)
	operand := information.Types[call.Args[0]]
	return isBasic && target.Info()&types.IsInteger != 0 && operand.Value == nil && allowsAFloat(operand.Type)
}

// allowsAFloat tells whether a value of a type may be a floating-point number: the type is one,
// or is a type parameter whose constraint lets one in.
func allowsAFloat(valueType types.Type) bool {
	if parameter, isParameter := valueType.(*types.TypeParam); isParameter {
		return allowsAFloat(parameter.Constraint())
	}
	switch underlying := valueType.Underlying().(type) {
	case *types.Basic:
		return underlying.Info()&types.IsFloat != 0
	case *types.Interface:
		for index := range underlying.NumEmbeddeds() {
			if allowsAFloat(underlying.EmbeddedType(index)) {
				return true
			}
		}
	case *types.Union:
		for index := range underlying.Len() {
			if allowsAFloat(underlying.Term(index).Type()) {
				return true
			}
		}
	}
	return false
}

// The guard above must see every way a JSON number becomes an integer, or a number naming a part
// slips past partNumber again: each of these cuts 1.5 to 1 and must be found.
var floatsCutInEveryShape = map[string]string{
	"in one expression":   `package probe; func star(entry map[string]any) int { return int(entry["star"].(float64)) }`,
	"to another int type": `package probe; func star(entry map[string]any) int32 { number, _ := entry["star"].(float64); return int32(number) }`,
	"rounded down first":  `package probe; import "math"; func star(entry map[string]any) int { number, _ := entry["star"].(float64); return int(math.Floor(number)) }`,
	"to an unsigned type": `package probe; func star(entry map[string]any) uint { number, _ := entry["star"].(float64); return uint(number) }`,
	"declared with var":   `package probe; func star(entry map[string]any) int { var number, _ = entry["star"].(float64); return int(number) }`,
}

func TestTheGuardOnJSONNumbersSeesEveryWayToCutOne(test *testing.T) {
	for name, source := range floatsCutInEveryShape {
		files := token.NewFileSet()
		parsed, err := parser.ParseFile(files, "probe.go", source, 0)
		if err != nil {
			test.Fatal(err)
		}
		if len(floatsCutToIntegers(test, files, []*ast.File{parsed})) == 0 {
			test.Errorf("a JSON number cut to an integer %s is not found", name)
		}
	}
}

// The loader reads most extras through extraNumber, which gives a JSON number as a float32, and a
// generic helper can take a float64 under a type parameter: both cut 1.5 to 1 as surely as int()
// of a float64 does, so the guard must find them too.
var floatsCutPastFloat64 = map[string]string{
	"read as a float32 first": `package probe; func extraNumber(extras map[string]any, key string) float32 { number, _ := extras[key].(float64); return float32(number) }
func star(entry map[string]any) int { return int(extraNumber(entry, "star")) }`,
	"under a type parameter": `package probe; func whole[Number ~float64](number Number) int { return int(number) }
func star(entry map[string]any) int { number, _ := entry["star"].(float64); return whole(number) }`,
	"in a function stored in a variable": `package probe; var whole = func(number float64) int { return int(number) }
func star(entry map[string]any) int { number, _ := entry["star"].(float64); return whole(number) }`,
}

func TestTheGuardOnJSONNumbersSeesThemPastAFloat64(test *testing.T) {
	for name, source := range floatsCutPastFloat64 {
		files := token.NewFileSet()
		parsed, err := parser.ParseFile(files, "probe.go", source, 0)
		if err != nil {
			test.Fatal(err)
		}
		if len(floatsCutToIntegers(test, files, []*ast.File{parsed})) == 0 {
			test.Errorf("a JSON number cut to an integer %s is not found", name)
		}
	}
}
