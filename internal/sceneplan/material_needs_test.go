package sceneplan

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// sceneRenderers are the folders of the renderers that draw a scene.Scene; the guide's table names
// each column by its package, the folder's last part.
var sceneRenderers = []string{"backend/opengl", "backend/gles", "backend/metal", "platform/nintendo3ds"}

// moduleFolder is the module's root, seen from this package's folder.
const moduleFolder = "../.."

// Every field of a scene.Material asks something of the renderers, and the planner's list says
// what: a field added without a need is a promise no renderer was asked to keep.
func TestEveryFieldOfAMaterialHasANeed(test *testing.T) {
	var fields, listed []string
	material := reflect.TypeFor[scene.Material]()
	for index := range material.NumField() {
		if field := material.Field(index); field.IsExported() {
			fields = append(fields, field.Name)
		}
	}
	for _, need := range materialNeeds {
		listed = append(listed, need.Field)
	}
	if !slices.Equal(fields, listed) {
		test.Errorf("materialNeeds lists %v; scene.Material's fields, in order, are %v", listed, fields)
	}
}

// honouredNeeds are the fields of a material a renderer's code honours: a read of the field of a
// material, a call of the planner's function that answers it, or a value that answer gives, used
// in a way that can change what is drawn. A value thrown away (_ = material.Sway) honours nothing; an answer only compared
// with some of its values honours only the fields those values stand for (Values).
func honouredNeeds(test *testing.T, folder string) map[string]bool {
	honoured := map[string]bool{}
	for _, parsed := range sourceFiles(test, folder) {
		var parents []ast.Node
		ast.Inspect(parsed, func(node ast.Node) bool {
			if node == nil {
				parents = parents[:len(parents)-1]
				return true
			}
			var parent ast.Node
			if len(parents) > 0 {
				parent = parents[len(parents)-1]
			}
			noteUse(node, parent, honoured)
			parents = append(parents, node)
			return true
		})
	}
	return honoured
}

// sourceFiles are a folder's Go files, tests left out, in every build.
func sourceFiles(test *testing.T, folder string) []*ast.File {
	paths, err := filepath.Glob(filepath.Join(moduleFolder, folder, "*.go"))
	if err != nil {
		test.Fatal(err)
	}
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		files = append(files, parsed)
	}
	return files
}

// noteUse marks what a node honours: a material's field read, or the planner's answer asked.
func noteUse(node, parent ast.Node, honoured map[string]bool) {
	if isThrownAway(node, parent) {
		return
	}
	switch typed := node.(type) {
	case *ast.SelectorExpr:
		if strings.EqualFold(lastName(typed.X), "material") {
			honoured[typed.Sel.Name] = true
		}
		if lastName(typed.X) == "sceneplan" {
			noteValue(typed.Sel.Name, honoured)
		}
	case *ast.CallExpr:
		function, isSelector := typed.Fun.(*ast.SelectorExpr)
		if !isSelector || lastName(function.X) != "sceneplan" {
			return
		}
		compared := comparedValue(node, parent)
		for _, need := range materialNeeds {
			if need.AnsweredBy == function.Sel.Name && (compared == "" || len(need.Values) == 0 || slices.Contains(need.Values, compared)) {
				honoured[need.Field] = true
			}
		}
	}
}

// noteValue marks the fields a planner's value stands for (Values), used on its own: a Drawer
// that handles sceneplan.BlendAdditive in its SetBlending draws what Planner.Walk asked of
// sceneplan.BlendingOf.
func noteValue(value string, honoured map[string]bool) {
	for _, need := range materialNeeds {
		if slices.Contains(need.Values, value) {
			honoured[need.Field] = true
		}
	}
}

// isThrownAway tells whether a value goes nowhere: assigned to _ alone, or a call's result left
// unused in a statement of its own.
func isThrownAway(node, parent ast.Node) bool {
	switch typed := parent.(type) {
	case *ast.ExprStmt:
		return typed.X == node
	case *ast.AssignStmt:
		for _, target := range typed.Lhs {
			if name, isName := target.(*ast.Ident); !isName || name.Name != "_" {
				return false
			}
		}
		return slices.Contains(typed.Rhs, node.(ast.Expr))
	}
	return false
}

// comparedValue is the planner's value an answer is compared with (BlendNone in
// sceneplan.BlendingOf(command) != sceneplan.BlendNone), or nothing when it is used otherwise.
func comparedValue(node, parent ast.Node) string {
	comparison, isBinary := parent.(*ast.BinaryExpr)
	if !isBinary || (comparison.Op != token.EQL && comparison.Op != token.NEQ) {
		return ""
	}
	other := comparison.Y
	if comparison.Y == node {
		other = comparison.X
	}
	if value, isSelector := other.(*ast.SelectorExpr); isSelector && lastName(value.X) == "sceneplan" {
		return value.Sel.Name
	}
	return ""
}

// lastName is the last name of an expression: material for material, Material for
// command.Material, and nothing for a call or an index.
func lastName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.SelectorExpr:
		return typed.Sel.Name
	}
	return ""
}

// architectureGuide is the guide whose table says which renderer honours which field.
const architectureGuide = "docs/4-guides/1-architecture.md"

// A material's field that a renderer ignores is drawn as if it were not set, silently. The guide's
// table makes that visible: it says, for each field, which renderer honours it, and is held here
// to the renderers' code, so a renderer that starts or stops honouring one changes the table too.
func TestTheGuideSaysWhichRendererHonoursEachMaterialField(test *testing.T) {
	guide, err := os.ReadFile(filepath.Join(moduleFolder, architectureGuide))
	if err != nil {
		test.Fatal(err)
	}
	if want := materialNeedsTable(test); !strings.Contains(string(guide), want) {
		test.Errorf("%s does not hold the table of what each renderer draws of a material; it should be:\n%s", architectureGuide, want)
	}
}

// materialNeedsTable is the guide's table as the planner's list and the renderers' code make it.
func materialNeedsTable(test *testing.T) string {
	honoured := map[string]map[string]bool{}
	for _, folder := range sceneRenderers {
		honoured[folder] = honouredNeeds(test, folder)
	}
	var table strings.Builder
	table.WriteString("| Field | What it asks | Worked out by |")
	for _, folder := range sceneRenderers {
		table.WriteString(" " + filepath.Base(folder) + " |")
	}
	table.WriteString("\n")
	table.WriteString("|---|---|---|" + strings.Repeat("---|", len(sceneRenderers)) + "\n")
	for _, need := range materialNeeds {
		answeredBy := "each renderer"
		switch {
		case need.Field == nameField:
			answeredBy = "—"
		case need.AnsweredBy != "":
			answeredBy = "`sceneplan." + need.AnsweredBy + "`"
		}
		table.WriteString("| `" + need.Field + "` | " + need.Asks + " | " + answeredBy + " |")
		for _, folder := range sceneRenderers {
			table.WriteString(" " + yesOrNo(honoured[folder][need.Field], need.Field == nameField) + " |")
		}
		table.WriteString("\n")
	}
	return table.String()
}

// nameField is the one field of a material that asks nothing of a renderer.
const nameField = "Name"

// yesOrNo writes whether a renderer honours a field, or a dash for a field that asks nothing.
func yesOrNo(honoured, asksNothing bool) string {
	switch {
	case asksNothing:
		return "—"
	case honoured:
		return "yes"
	}
	return "no"
}

// ignoringRenderer is a renderer that reads two fields of a material only to throw them away: it
// takes a wind it has none of, and asks the planner's blending only whether to blend at all, so
// an additive surface is mixed by its alpha like any other.
const ignoringRenderer = `package ignoring

import "github.com/akrck02/go-renderer/internal/sceneplan"

func draw(command sceneplan.Command) bool {
	_ = command.Material.Sway // no wind here
	return sceneplan.BlendingOf(command) != sceneplan.BlendNone
}
`

// folderOf writes a renderer's one file in a folder of its own and gives that folder as the
// guide's test reads one, from the module's root.
func folderOf(test *testing.T, source string) string {
	test.Helper()
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "draw.go"), []byte(source), 0o600); err != nil {
		test.Fatal(err)
	}
	root, err := filepath.Abs(moduleFolder)
	if err != nil {
		test.Fatal(err)
	}
	relative, err := filepath.Rel(root, folder)
	if err != nil {
		test.Fatal(err)
	}
	return relative
}

// The guide's table says a renderer honours a field when its code reads the field or calls the
// planner's function that answers it. Reading is not honouring: a renderer that reads Sway into
// nothing, or calls BlendingOf only to tell opaque from not, would be marked as bending in the
// wind and adding light, and the table would promise what it does not draw. One call to
// BlendingOf marks Transparent and Additive at once. A field read only to be dropped is not
// counted as honoured.
func TestAFieldReadOnlyToBeIgnoredIsNotCountedAsHonoured(test *testing.T) {
	honoured := honouredNeeds(test, folderOf(test, ignoringRenderer))
	for _, field := range []string{"Sway", "Additive"} {
		if honoured[field] {
			test.Errorf("a renderer that ignores %s is said to honour it", field)
		}
	}
}
