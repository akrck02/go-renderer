package overlay

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 91: text far longer than the frame.

// A line of text that runs far past the frame's edge (a long log line, a pasted file) paints
// quads only for what the frame shows: an 800-pixel frame holds a few hundred letters a line.
// Every letter becomes a quad wherever it lands, so 100,000 letters make 87,500 quads (spaces make none), and an
// 8 MB line 7.3 million (1.4 GB, 1.3 s a frame, out of memory with 3 GB).
func TestALineFarPastTheFrameOnlyPaintsWhatTheFrameShows(test *testing.T) {
	const letters = 100_000
	const mostQuadsOnALine = 2000 // far more than 800 pixels hold at 20 pixels a letter's height
	drawing := &draw2d.List{}
	drawing.Text(strings.Repeat("harbour ", letters/8), 10, 300, 20, draw2d.Regular, draw2d.MustHex("#ffffff"))
	painter := newTestPainter(test)
	if quads := painter.Paint(&scene.Overlay{Drawing: drawing}, nil, testFrame()); len(quads) > mostQuadsOnALine {
		test.Errorf("a line of %d letters in an 800-pixel frame paints %d quads, want at most %d", letters, len(quads), mostQuadsOnALine)
	}
}

// Lines that start outside the frame (above it, below it, right of it) paint nothing, while one
// whose letters reach into it, even stretched past the largest glyph size, keeps them.
func TestOnlyTextThatReachesTheFramePaints(test *testing.T) {
	cases := []struct {
		name           string
		left, baseline float32
		size           float32
		visible        bool
	}{
		{"above", 10, -100, 20, false},
		{"below", 10, 5000, 20, false},
		{"right", 5000, 300, 20, false},
		{"in", 10, 300, 20, true},
		{"rising from below", 10, 900, 600, true},
	}
	painter := newTestPainter(test)
	for _, line := range cases {
		drawing := &draw2d.List{}
		drawing.Text("harbour", line.left, line.baseline, line.size, draw2d.Regular, draw2d.MustHex("#ffffff"))
		quads := painter.Paint(&scene.Overlay{Drawing: drawing}, nil, testFrame())
		if (len(quads) > 0) != line.visible {
			test.Errorf("a line %s the frame paints %d quads, want visible %t", line.name, len(quads), line.visible)
		}
	}
}
