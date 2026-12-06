package handles

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

// foreignListVariable asks the test to put a list In did not make in a slot, in a process of its
// own built with the runtime's pointer checks.
const foreignListVariable = "HANDLES_FOREIGN_LIST"

// A slot given a list In did not make (&List{}: a backend that prepares its handles itself, a
// test) must not make In read past that list's memory. In once took the slot's *List for the
// start of a larger record by an unsafe conversion, which the Go runtime's pointer checks stop:
// "checkptr: converted pointer straddles multiple allocations". The slot now holds In's own
// record, and a value of any other type is replaced, so the checks find nothing to stop. They are
// turned on with -d=checkptr, which every architecture has (-race, which also turns them on, is
// not on 386).
func TestInReadsOnlyMemoryItsSlotsListOwns(test *testing.T) {
	if os.Getenv(foreignListVariable) != "" {
		var slot any = &List[renderer, int]{}
		if list := In[renderer, int](&slot); list == nil {
			test.Fatal("no list")
		}
		return
	}
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		test.Skip("no processes to start here")
	}
	command := exec.Command("go", "test", "-gcflags=all=-d=checkptr", "-count=1", "-run", "^"+test.Name()+"$", ".")
	command.Env = append(os.Environ(), foreignListVariable+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		test.Errorf("In, given a list it did not make, under the runtime's pointer checks: %v\n%.400s", err, output)
	}
}
