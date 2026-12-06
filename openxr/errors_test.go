package openxr

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

func TestErrorsAreNamedForTheirPackage(test *testing.T) {
	codes := []*failure.Code{
		LoaderNotFound, ExtensionMissing, InstanceNotCreated, HeadsetNotFound, GraphicsUnsupported,
		SessionNotCreated, FramebufferIncomplete, ControlsNotCreated, FrameFailed, SessionLost, PassthroughNotStarted,
		PanelNotCreated, PanelNotDrawable,
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if !strings.HasPrefix(code.Name(), "openxr.") {
			test.Errorf("%s is not named for the package", code.Name())
		}
		if seen[code.Name()] {
			test.Errorf("%s is declared twice", code.Name())
		}
		seen[code.Name()] = true
	}
}

func TestACallErrorKeepsItsCodeAndNamesTheCall(test *testing.T) {
	err := callError(FrameFailed, "xrWaitFrame", "XR_ERROR_RUNTIME_FAILURE")
	if !failure.Is(err, FrameFailed) {
		test.Fatal("the error lost its code")
	}
	if err.Error() != "openxr.frame-failed: xrWaitFrame: XR_ERROR_RUNTIME_FAILURE" {
		test.Fatalf("message: %q", err.Error())
	}
}

// A panel the runtime would not make a swapchain for is PanelNotCreated, naming the call, as
// Session.NewPanel returns it.
func TestAPanelTheRuntimeRefusesIsPanelNotCreated(test *testing.T) {
	err := callError(PanelNotCreated, "xrCreateSwapchain", "XR_ERROR_SWAPCHAIN_FORMAT_UNSUPPORTED")
	if !failure.Is(err, PanelNotCreated) || failure.CodeOf(err) != PanelNotCreated {
		test.Fatalf("%v does not carry %s", err, PanelNotCreated.Name())
	}
	if want := "openxr.panel-not-created: xrCreateSwapchain: XR_ERROR_SWAPCHAIN_FORMAT_UNSUPPORTED"; err.Error() != want {
		test.Errorf("message %q, want %q", err.Error(), want)
	}
}
