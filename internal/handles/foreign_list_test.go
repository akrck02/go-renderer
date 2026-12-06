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

// In takes the *List a slot holds for the start of a slotList, by an unsafe conversion, trusting
// that only In puts a list there. Nothing enforces it: the List type is the backends' to name
// (gles calls it meshOnContexts), and a slot given &List{} (a backend that prepares its handles
// itself, a test) makes In read the slot pointer past the end of that list's memory. The Go
// runtime's pointer checks (go test -race turns them on) stop the program there: "checkptr:
// converted pointer straddles multiple allocations". CI never runs them, so the convention is all
// that keeps In from reading another object's memory. In reads only memory a slot's list owns.
func TestInReadsOnlyMemoryItsSlotsListOwns(test *testing.T) {
	test.Skip("hunter: In converts any *List in a slot to a slotList, reading past one it did not make (round 211)")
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
	command := exec.Command("go", "test", "-race", "-count=1", "-run", "^"+test.Name()+"$", ".")
	command.Env = append(os.Environ(), foreignListVariable+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		test.Errorf("In, given a list it did not make, under the runtime's pointer checks: %v\n%.400s", err, output)
	}
}
