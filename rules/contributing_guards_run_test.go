package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Hunter q, round 228: the contributing chapter's table maps each structure rule to the test that
// checks it, and says so when that test is skipped (structure_rules_test.go). It also names
// comment_names_declared_test.go as checking that "a name a comment gives is declared", but that
// file's one test is skipped too, and the table does not say so: a reader is told a rule is
// guarded that nothing checks. TestEveryGuardTheContributingChapterNamesExists sees only that the
// file exists.

// guardRow is a row of the rules table: the rule, then the guards in its "Checked by" cell.
var guardRow = regexp.MustCompile("^\\| (.+) \\| (`[A-Za-z0-9_/]+_test\\.go`.*) \\|$")

// guardFile is a test file a "Checked by" cell names.
var guardFile = regexp.MustCompile("`([A-Za-z0-9_/]+_test\\.go)`")

// Every guard the rules table names, unless its row says it is skipped, has a test that runs: one
// whose first statement is not a call to Skip.
func TestEveryGuardTheContributingChapterNamesRuns(test *testing.T) {
	page, err := os.ReadFile(contributingPage)
	if err != nil {
		test.Fatal(err)
	}
	for line := range strings.Lines(string(page)) {
		row := guardRow.FindStringSubmatch(strings.TrimSpace(line))
		if row == nil || strings.Contains(row[2], "skipped") {
			continue
		}
		for _, file := range guardFile.FindAllStringSubmatch(row[2], -1) {
			if !hasARunningTest(test, file[1]) {
				test.Errorf("the table says %s checks %q, but every test in it is skipped", file[1], row[1])
			}
		}
	}
}

// hasARunningTest tells whether a test file has a Test function whose first statement is not a
// call to Skip.
func hasARunningTest(test *testing.T, path string) bool {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if isFunction && strings.HasPrefix(function.Name.Name, "Test") && !startsWithSkip(function.Body) {
			return true
		}
	}
	return false
}

// startsWithSkip tells whether a function body's first statement calls a method named Skip.
func startsWithSkip(body *ast.BlockStmt) bool {
	if body == nil || len(body.List) == 0 {
		return false
	}
	statement, isExpression := body.List[0].(*ast.ExprStmt)
	if !isExpression {
		return false
	}
	call, isCall := statement.X.(*ast.CallExpr)
	if !isCall {
		return false
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	return isSelector && selector.Sel.Name == "Skip"
}

// Hunter q, round 271: the converse. Round c126 added the row for test_files_test.go saying the
// guard is "skipped until the window, backend, platform, overlay, gltf, viewer and svg tests are
// renamed"; once a121 and b149 were merged its Skip went, and the row still tells a reader that
// nothing checks the rule. A row that says its guard is skipped names a file with a skipped test.
func TestEveryGuardTheContributingChapterCallsSkippedIsSkipped(test *testing.T) {
	page, err := os.ReadFile(contributingPage)
	if err != nil {
		test.Fatal(err)
	}
	for line := range strings.Lines(string(page)) {
		row := guardRow.FindStringSubmatch(strings.TrimSpace(line))
		if row == nil || !strings.Contains(row[2], "skipped") {
			continue
		}
		skipped := false
		for _, file := range guardFile.FindAllStringSubmatch(row[2], -1) {
			skipped = skipped || hasASkippedTest(test, file[1])
		}
		if !skipped {
			test.Errorf("the table says the guard of %q is skipped, but no test of %s is", row[1], row[2])
		}
	}
}

// hasASkippedTest tells whether a test file has a Test function whose first statement is a call to
// Skip.
func hasASkippedTest(test *testing.T, path string) bool {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if isFunction && strings.HasPrefix(function.Name.Name, "Test") && startsWithSkip(function.Body) {
			return true
		}
	}
	return false
}
