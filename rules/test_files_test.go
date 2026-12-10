package rules

import (
	"bufio"
	"go/build/constraint"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// examplesFile is Go's own name for a package's runnable examples, which test no one source file.
const examplesFile = "example_test.go"

// operatingSystems and architectures are the GOOS and GOARCH values Go reads at the end of a
// file's name (go/build keeps its lists private): x_linux_test.go, x_amd64_test.go and
// x_linux_amd64_test.go may test x.go, and also x_linux.go or x_linux_amd64.go.
var (
	operatingSystems = map[string]bool{
		"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true,
		"hurd": true, "illumos": true, "ios": true, "js": true, "linux": true, "nacl": true,
		"netbsd": true, "openbsd": true, "plan9": true, "solaris": true, "wasip1": true,
		"windows": true, "zos": true,
	}
	architectures = map[string]bool{
		"386": true, "amd64": true, "amd64p32": true, "arm": true, "armbe": true, "arm64": true,
		"arm64be": true, "loong64": true, "mips": true, "mipsle": true, "mips64": true,
		"mips64le": true, "mips64p32": true, "mips64p32le": true, "ppc": true, "ppc64": true,
		"ppc64le": true, "riscv": true, "riscv64": true, "s390": true, "s390x": true,
		"sparc": true, "sparc64": true, "wasm": true,
	}
)

// A test file is named after the source file it tests: whoever opens x.go finds what it promises
// in x_test.go, and a test file with no source beside it hides which code it covers. The guards
// in wholeModuleTests test no source of their own, and example_test.go holds a package's examples.
// A test of one build may carry a tag its //go:build line requires (painter_ownicons_test.go
// tests painter.go with the ownicons tag).
func TestEveryTestFileIsNamedAfterTheSourceFileItTests(test *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == ".git" || path == wholeModuleTests || entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, "_test.go") || name == examplesFile {
			return nil
		}
		if !hasSourceFile(filepath.Dir(path), strings.TrimSuffix(name, "_test.go"), buildLine(test, path)) {
			test.Errorf("%s has no source file of the same name beside it", path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// hasSourceFile tells whether folder holds a source (not a test) named stem.go, or named after a
// shorter stem: one without the tags the file's build line requires at its end (x_ownicons), and
// then without the _GOARCH and the _GOOS Go reads before them, in that order (x_linux_amd64).
func hasSourceFile(folder, stem string, build constraint.Expr) bool {
	if strings.HasSuffix(stem, "_test") {
		return false // a test file is no source
	}
	for _, candidate := range shorterStems(stem, build) {
		if _, err := os.Stat(filepath.Join(folder, candidate+".go")); err == nil {
			return true
		}
	}
	return false
}

// shorterStems are stem and each stem it may test, longest first: required tags taken off its
// end one by one, then one _GOARCH, then one _GOOS, as Go reads x_GOOS_GOARCH.
func shorterStems(stem string, build constraint.Expr) []string {
	stems := []string{stem}
	for {
		rest, last, found := cutLastPart(stem)
		if !found || !requiresTag(build, last) {
			break
		}
		stem = rest
		stems = append(stems, stem)
	}
	if rest, last, found := cutLastPart(stem); found && architectures[last] {
		stem = rest
		stems = append(stems, stem)
	}
	if rest, last, found := cutLastPart(stem); found && operatingSystems[last] {
		stems = append(stems, rest)
	}
	return stems
}

// cutLastPart splits a stem at its last underscore: "window_linux" is "window" and "linux".
func cutLastPart(stem string) (rest, last string, found bool) {
	cut := strings.LastIndex(stem, "_")
	if cut <= 0 {
		return stem, "", false
	}
	return stem[:cut], stem[cut+1:], true
}

// buildLine is the //go:build line of a Go file, or nil when it has none.
func buildLine(test *testing.T, path string) constraint.Expr {
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close() // only read: closing cannot lose anything
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "package ") {
			return nil
		}
		if !constraint.IsGoBuild(line) {
			continue
		}
		parsed, err := constraint.Parse(line)
		if err != nil {
			test.Fatalf("%s: %v", path, err)
		}
		return parsed
	}
	return nil
}

// requiresTag tells whether a build line holds only when tag is set: the tag itself, an and with
// either side requiring it, or an or with both sides requiring it. A negated tag (!js) does not.
func requiresTag(build constraint.Expr, tag string) bool {
	switch typed := build.(type) {
	case *constraint.TagExpr:
		return typed.Tag == tag
	case *constraint.AndExpr:
		return requiresTag(typed.X, tag) || requiresTag(typed.Y, tag)
	case *constraint.OrExpr:
		return requiresTag(typed.X, tag) && requiresTag(typed.Y, tag)
	}
	return false
}

// The build suffixes let a variant's test pair with its base or with the variant itself.
func TestAPlatformTestPairsWithItsBaseOrItsVariant(test *testing.T) {
	folder := test.TempDir()
	for _, name := range []string{"window.go", "frame_linux.go"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("package x\n"), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	for stem, want := range map[string]bool{
		"window":              true,
		"window_linux":        true,
		"window_linux_amd64":  true,
		"frame_linux":         true,
		"frame":               false,
		"window_profile":      false,
		"window_profile_wasm": false,
	} {
		if got := hasSourceFile(folder, stem, nil); got != want {
			test.Errorf("hasSourceFile(%q) = %v, want %v", stem, got, want)
		}
	}
}

// A tag in a test file's name pairs it with its source only when the file's build line requires
// that tag: x_ownicons_test.go under "ownicons" tests x.go, but not under "!ownicons", "ownicons
// || js", or with no build line at all.
func TestATagInATestFilesNamePairsOnlyWhenItsBuildLineRequiresIt(test *testing.T) {
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "painter.go"), []byte("package x\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	for line, want := range map[string]bool{
		"//go:build ownicons":                           true,
		"//go:build ownfonts && ownicons":               true,
		"//go:build ownicons && !js":                    true,
		"//go:build (ownicons && a) || (ownicons && b)": true,
		"//go:build !ownicons":                          false,
		"//go:build ownicons || js":                     false,
		"//go:build ownfonts":                           false,
		"":                                              false,
	} {
		path := filepath.Join(folder, "painter_ownicons_test.go")
		if err := os.WriteFile(path, []byte(line+"\n\npackage x\n"), 0o600); err != nil {
			test.Fatal(err)
		}
		if got := hasSourceFile(folder, "painter_ownicons", buildLine(test, path)); got != want {
			test.Errorf("painter_ownicons_test.go with %q pairs with painter.go: %v, want %v", line, got, want)
		}
	}
}

// Hunter q, round 271: hasSourceFile strips build suffixes as long as it finds them, and stops at
// any file named stem.go. Go reads only the name's last one or two parts (_linux, _amd64,
// _linux_amd64): window_amd64_linux_test.go is the Linux test of a window_amd64.go, and
// window_linux_linux_test.go of a window_linux.go, neither of which exists. And a stem that ends
// in _test pairs with a test file, which is no source: ground_test_test.go tests no code.
func TestATestFilePairsOnlyWithASourceAndOnlyThroughSuffixesGoReads(test *testing.T) {
	folder := test.TempDir()
	for _, name := range []string{"window.go", "ground.go", "ground_test.go"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("package x\n"), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	for _, stem := range []string{"window_amd64_linux", "window_linux_linux", "window_wasm_wasm", "ground_test"} {
		if hasSourceFile(folder, stem, nil) {
			test.Errorf("%s_test.go pairs with a source, but no source of its name is beside it", stem)
		}
	}
}
