package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A sky image a scene named but no renderer ever drew is forgotten when the scene stops showing
// it: forgetting must leave it as it was, not make it a list of uploads to hold nothing.
func TestForgettingASkyImageNeverUploadedLeavesItUntouched(test *testing.T) {
	var image scene.SkyImage
	var noRenderer contextOwner // no context is needed: nothing was uploaded to delete
	forgetSkyImage(noRenderer, &image)
	if image.GPU != nil {
		test.Errorf("forgetting an image never uploaded left %T in it", image.GPU)
	}
}
