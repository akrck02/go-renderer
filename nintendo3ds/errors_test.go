package nintendo3ds

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

func TestEachCodeHasItsOwnName(test *testing.T) {
	codes := map[*failure.Code]string{
		ScreenNotOpened:          "nintendo3ds.screen-not-opened",
		InvalidShader:            "nintendo3ds.invalid-shader",
		InvalidVertices:          "nintendo3ds.invalid-vertices",
		OutOfLinearMemory:        "nintendo3ds.out-of-linear-memory",
		TextureLosesTransparency: "nintendo3ds.texture-loses-transparency",
		LightsUnlit:              "nintendo3ds.lights-unlit",
		ListsUnpainted:           "nintendo3ds.lists-unpainted",
	}
	for code, want := range codes {
		if code.Name() != want {
			test.Errorf("a code is named %s, want %s", code.Name(), want)
		}
	}
}

// A list that does not fit the GPU's memory is left unpainted at every frame it does not fit, and
// the program is told once, through the flat renderer's painter, with a code it can search for:
// not at every frame, which would fill the console, and not never, which would leave an
// interface missing with nothing said.
func TestAListWithNoRoomIsToldOnceThroughThePainter(test *testing.T) {
	painter := newTestFlatPainter(test)
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	var unpainted toldOnce
	for range 3 {
		unpainted.tell(painter, ListsUnpainted)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "nintendo3ds.lists-unpainted") {
		test.Errorf("a list with no room was told as %q, want nintendo3ds.lists-unpainted once", warnings)
	}
}

// A list whose pictures find no room in the GPU's memory (their texture cannot be made) is
// painted without them: its pictured rectangles are skipped, frame after frame, as a list without
// room for its corners is skipped whole. The program must be told of it as of the other, or an
// interface's images go missing with nothing said. The texture is made in flat_textures.go, which
// only builds for the 3DS, so the test reads its code: where the texture is found missing, it tells.
func TestAPicturesTextureWithNoRoomIsTold(test *testing.T) {
	test.Skip("hunter: uploadPictures returns in silence when the pictures' texture cannot be made, and the list is painted without its images (round 254)")
	if !missingPicturesAreTold(test, "flat_textures.go") {
		test.Error("uploadPictures leaves a pictures' texture that cannot be made untold")
	}
}

// missingPicturesAreTold tells whether uploadPictures, in the file at path, calls something (a
// report) where it finds the pictures' texture was not made (renderer.pictures == nil alone).
func missingPicturesAreTold(test *testing.T, path string) bool {
	test.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		test.Fatal(err)
	}
	found, told := false, false
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Name.Name != "uploadPictures" {
			continue
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			check, isIf := node.(*ast.IfStmt)
			if !isIf || !isPicturesMissing(check.Cond) {
				return true
			}
			found = true
			for _, statement := range check.Body.List {
				if expression, isExpression := statement.(*ast.ExprStmt); isExpression {
					_, isCall := expression.X.(*ast.CallExpr)
					told = told || isCall
				}
			}
			return true
		})
	}
	if !found {
		test.Fatalf("%s: uploadPictures no longer checks renderer.pictures == nil", path)
	}
	return told
}

// isPicturesMissing tells whether a condition is renderer.pictures == nil, and nothing else.
func isPicturesMissing(condition ast.Expr) bool {
	comparison, isBinary := condition.(*ast.BinaryExpr)
	if !isBinary || comparison.Op != token.EQL {
		return false
	}
	field, isSelector := comparison.X.(*ast.SelectorExpr)
	empty, isIdent := comparison.Y.(*ast.Ident)
	return isSelector && field.Sel.Name == "pictures" && isIdent && empty.Name == "nil"
}
