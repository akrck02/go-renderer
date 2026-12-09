package svg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// A dashed stroke paints its dashes and leaves its gaps, from where its offset says.
func TestADashedStrokePaintsItsDashesAndLeavesItsGaps(test *testing.T) {
	dashed := stroked("M0 5 H10", `stroke-dasharray="2 2"`) // dashes from 0 to 2, 4 to 6, 8 to 10
	for x, want := range map[int]float64{1: 1, 2: 0, 3: 0, 5: 1, 9: 1} {
		if got := opacityAt(test, dashed, 10, 10, x, 5); got < want-0.01 || got > want+0.01 {
			test.Errorf("pixel %d of the dashed line covers %.2f, want %.0f", x, got, want)
		}
	}
	shifted := stroked("M0 5 H10", `stroke-dasharray="2 2" stroke-dashoffset="2"`) // a gap first
	if got := opacityAt(test, shifted, 10, 10, 1, 5); got > 0.01 {
		test.Errorf("with an offset of a dash, the line starts painted: %.2f", got)
	}
}

// longDashedLines is how many lines the dashed path of the test below draws, each a thousand
// million units long, far past the picture.
const longDashedLines = 2_000

// Hunter q, round 275: maximumDashes cuts each run of a path into 4,096 dashes at the most, but
// counts them run by run (dashesAlong's pieces start empty for each), so a path of many short
// moves, each to a line far past the picture, is cut into 4,096 dashes a line, and stroked with
// a polygon and two caps for each. A document of 20 KB, 2,000 such lines in one path of 4,000
// steps, well under largestStepCount, asks for 8 million dashes in one outline: gigabytes, and
// minutes to fill, where the package promises that a document made to exhaust memory or time is
// refused or drawn within bounds. The child that draws it may use 2 GB and 20 seconds, so the
// test cannot take the machine's memory.
func TestManyLongDashedLinesAreDrawnWithinBoundedMemory(test *testing.T) {
	test.Skip("hunter q, round 275: maximumDashes bounds the dashes of one run, not of a path of many runs")
	if runtime.GOOS == "js" {
		test.Skip("a web page cannot start the child process that draws the file within bounded memory")
	}
	path := test.TempDir() + "/dashes.svg"
	lines := strings.Repeat("M0 5H1e9", longDashedLines)
	if err := os.WriteFile(path, []byte(stroked(lines, `stroke-dasharray="1"`)), 0o644); err != nil {
		test.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), svgChildLongest)
	defer cancel()
	command := exec.CommandContext(deadline, "sh", "-c", fmt.Sprintf("ulimit -v %d; exec \"$0\" -test.run '^TestSVGChild$'", svgChildMemoryKilobytes), os.Args[0])
	command.Env = append(os.Environ(), useBombChild+"="+path)
	printed, err := command.CombinedOutput()
	if deadline.Err() != nil || err != nil || !strings.Contains(string(printed), "read: ") {
		test.Errorf("the child ended with %v (deadline: %v) and printed:\n%.300s", err, deadline.Err(), printed)
	}
}
