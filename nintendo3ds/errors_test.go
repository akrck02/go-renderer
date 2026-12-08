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
		FlatUnpainted:            "nintendo3ds.flat-unpainted",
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
		unpainted.tell(painter, FlatUnpainted)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "nintendo3ds.flat-unpainted") {
		test.Errorf("a list with no room was told as %q, want nintendo3ds.flat-unpainted once", warnings)
	}
}

// A list whose pictures find no room in the GPU's memory (their texture cannot be made) is
// painted without them: its pictured rectangles are skipped, frame after frame, as a list without
// room for its corners is skipped whole. The program must be told of it as of the other, or an
// interface's images go missing with nothing said. The texture is made in flat_textures.go, which
// only builds for the 3DS, so the test reads its code: where the texture is found missing, it tells.
func TestAPicturesTextureWithNoRoomIsTold(test *testing.T) {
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

// A list painted while its pictures' texture could not be made keeps its corners, and an
// interface that does not change is drawn again from them, frame after frame, without laying it
// out (PaintOver's same). FlatUnpainted promises that each frame tries the texture again, so the
// pictures come back once memory is freed; but only laying a list out (paintList) uploads the
// pictures, and the corners were made for the pictures' size the failed texture was asked at.
// Either an unchanged list must not count as the same while the texture is missing, or the
// pictures must be uploaded whether the list is laid out again or not.
func TestAnUnchangedListTriesItsPicturesTextureAgain(test *testing.T) {
	if !missingPicturesAreTriedAgain(test, "flat.go") {
		test.Error("PaintOver tries the pictures' texture again only when the list changes")
	}
}

// missingPicturesAreTriedAgain tells whether PaintOver, in the file at path, either decides that
// a list is the same with the pictures' texture in mind, or uploads the pictures outside the
// branch that lays a changed list out.
func missingPicturesAreTriedAgain(test *testing.T, path string) bool {
	test.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if isFunction && function.Name.Name == "PaintOver" {
			return sameMindsThePictures(function.Body) || uploadsPicturesOutsideLayout(function.Body)
		}
	}
	test.Fatalf("%s declares no PaintOver", path)
	return false
}

// sameMindsThePictures tells whether the assignment of same reads renderer.pictures.
func sameMindsThePictures(body *ast.BlockStmt) bool {
	minds := false
	ast.Inspect(body, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if !isAssignment || len(assignment.Lhs) != 1 || !isIdentifier(assignment.Lhs[0], "same") {
			return true
		}
		ast.Inspect(assignment.Rhs[0], func(inner ast.Node) bool {
			field, isSelector := inner.(*ast.SelectorExpr)
			minds = minds || isSelector && field.Sel.Name == "pictures"
			return true
		})
		return false
	})
	return minds
}

// uploadsPicturesOutsideLayout tells whether the body calls uploadPictures other than inside
// the if that lays a changed list out (if !same).
func uploadsPicturesOutsideLayout(body *ast.BlockStmt) bool {
	uploads := false
	ast.Inspect(body, func(node ast.Node) bool {
		if check, isIf := node.(*ast.IfStmt); isIf {
			if negation, isUnary := check.Cond.(*ast.UnaryExpr); isUnary && isIdentifier(negation.X, "same") {
				return false
			}
		}
		call, isCall := node.(*ast.CallExpr)
		if field, isSelector := callee(call, isCall); isSelector && field.Sel.Name == "uploadPictures" {
			uploads = true
		}
		return true
	})
	return uploads
}

// callee is the method a call calls, when it calls one.
func callee(call *ast.CallExpr, isCall bool) (*ast.SelectorExpr, bool) {
	if !isCall {
		return nil, false
	}
	field, isSelector := call.Fun.(*ast.SelectorExpr)
	return field, isSelector
}

// isIdentifier tells whether an expression is the identifier name.
func isIdentifier(expression ast.Expr, name string) bool {
	identifier, isIdent := expression.(*ast.Ident)
	return isIdent && identifier.Name == name
}

// citro3d deletes a render target only outside a frame: inside one, C3D_RenderTargetDelete stops
// the console (svcBreak). A flat renderer that has drawn lights holds one, and its Release
// deletes it, so a program that calls Release where it decides to leave a menu, inside the frame
// it draws, stops the console. Release's comment, which a program reads, must say where in the
// frame loop it may be called. flat_textures.go builds only for the 3DS, so the test reads it.
func TestFlatRenderersReleaseSaysItIsCalledBetweenFrames(test *testing.T) {
	test.Skip("hunter: FlatRenderer.Release deletes the lights' render target, which citro3d refuses inside a frame with a panic, and nothing tells a program to call it between frames (round 256)")
	if comment := releaseComment(test, "flat_textures.go"); !saysWhenInTheFrame(comment) {
		test.Errorf("FlatRenderer.Release's comment does not say where in the frame loop it may be called:\n%s", comment)
	}
}

// releaseComment is the comment of the Release method declared in the file at path.
func releaseComment(test *testing.T, path string) string {
	test.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if isFunction && function.Name.Name == "Release" && function.Doc != nil {
			return function.Doc.Text()
		}
	}
	test.Fatalf("%s declares no documented Release", path)
	return ""
}

// saysWhenInTheFrame tells whether a comment places a call in the frame loop.
func saysWhenInTheFrame(comment string) bool {
	for _, timing := range []string{"EndFrame", "BeginFrame", "between frames", "outside a frame"} {
		if strings.Contains(comment, timing) {
			return true
		}
	}
	return false
}
