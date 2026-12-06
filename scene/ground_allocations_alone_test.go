//go:build !js

package scene

import (
	"os"
	"os/exec"
	"testing"
)

// The ground index's allocation test counts every allocation the process makes while the index
// is built, the runtime's own included. Run on its own, the build sets off the process's first
// collections, whose start allocates too, and the test fails with 11 allocations; run after the
// rest of the package has warmed the runtime, it passes. Its outcome depends on which tests ran
// before it, so `go test -run TestBuildingTheGroundIndex ./scene` fails on a clean checkout.
func TestTheGroundAllocationTestPassesOnItsOwn(test *testing.T) {
	test.Skip("hunter: the ground index's allocation test fails when it runs alone, and passes only after other tests (round 222)")
	program, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	alone := exec.Command(program, "-test.run=^TestBuildingTheGroundIndexTakesAFewAllocations$", "-test.count=1")
	if output, err := alone.CombinedOutput(); err != nil {
		test.Errorf("run on its own, the ground index's allocation test fails: %v\n%s", err, output)
	}
}
