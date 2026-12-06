package frameloop

import "testing"

// A program that draws continuously draws its next frame at once, and one that draws on demand
// only after a frame that had input: the frame after it lays out what the input changed.
func TestAFrameIsFollowedAtOnceWhenContinuousOrAfterInput(test *testing.T) {
	for _, each := range []struct {
		name                    string
		drawsOnDemand, hadInput bool
		want                    bool
	}{
		{"a continuous program's frame", false, false, true},
		{"a continuous program's frame with input", false, true, true},
		{"a frame on demand with input", true, true, true},
		{"a frame on demand without input", true, false, false},
	} {
		if got := FollowedAtOnce(each.drawsOnDemand, each.hadInput); got != each.want {
			test.Errorf("%s: followed at once %v, want %v", each.name, got, each.want)
		}
	}
}
