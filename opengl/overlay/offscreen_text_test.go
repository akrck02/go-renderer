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
	test.Skip("hunter: paintLine makes a quad for every glyph of a drawing's text, on the frame or not: 100,000 letters on one line make 87,500 quads in an 800-pixel frame, and an 8 MB line 7.3 million quads, 1.4 GB and 1.3 s a frame, out of memory under 3 GB (severity 2, pre-existing)")
	const letters = 100_000
	const mostQuadsOnALine = 2000 // far more than 800 pixels hold at 20 pixels a letter's height
	drawing := &draw2d.List{}
	drawing.Text(strings.Repeat("harbour ", letters/8), 10, 300, 20, draw2d.Regular, draw2d.MustHex("#ffffff"))
	painter := newTestPainter(test)
	if quads := painter.Paint(&scene.Overlay{Drawing: drawing}, nil, testFrame()); len(quads) > mostQuadsOnALine {
		test.Errorf("a line of %d letters in an 800-pixel frame paints %d quads, want at most %d", letters, len(quads), mostQuadsOnALine)
	}
}
