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

// sceneRenderers are the folders of the renderers that draw a scene.Scene, as the guide's table
// names them in its columns.
var sceneRenderers = []string{"opengl", "gles", "metal", "nintendo3ds"}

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
	for _, need := range MaterialNeeds {
		listed = append(listed, need.Field)
	}
	if !slices.Equal(fields, listed) {
		test.Errorf("MaterialNeeds lists %v; scene.Material's fields, in order, are %v", listed, fields)
	}
}

// honouredNeeds are the fields of a material a renderer's code honours: it reads the field of a
// material, or calls the planner's function that answers it.
func honouredNeeds(test *testing.T, folder string) map[string]bool {
	read, called := materialReads(test, folder)
	honoured := map[string]bool{}
	for _, need := range MaterialNeeds {
		honoured[need.Field] = read[need.Field] || (need.AnsweredBy != "" && called[need.AnsweredBy])
	}
	return honoured
}

// materialReads are the fields a folder's code reads of something named a material
// (material.Sway, command.Material.Sway), and the planner's functions it calls, in every build.
func materialReads(test *testing.T, folder string) (read, called map[string]bool) {
	read, called = map[string]bool{}, map[string]bool{}
	files, err := filepath.Glob(filepath.Join(moduleFolder, folder, "*.go"))
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
				switch named := lastName(selector.X); {
				case named == "sceneplan":
					called[selector.Sel.Name] = true
				case strings.EqualFold(named, "material"):
					read[selector.Sel.Name] = true
				}
			}
			return true
		})
	}
	return read, called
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
	table.WriteString("| Field | What it asks | Worked out by | " + strings.Join(sceneRenderers, " | ") + " |\n")
	table.WriteString("|---|---|---|" + strings.Repeat("---|", len(sceneRenderers)) + "\n")
	for _, need := range MaterialNeeds {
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
