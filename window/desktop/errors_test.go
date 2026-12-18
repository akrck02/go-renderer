package desktop

import (
	"os"
	"strings"
	"testing"
)

func TestNotOnMainThreadIsNamedForItsPackage(test *testing.T) {
	if NotOnMainThread.Name() != "windowloop.not-on-main-thread" {
		test.Fatalf("NotOnMainThread is %s", NotOnMainThread.Name())
	}
}

// troubleshootingPage is the page that tells a person what windowloop.not-on-main-thread means.
const troubleshootingPage = "../../docs/7-troubleshooting/1-building-and-opening-a-window.md"

// The troubleshooting page and OnMainThread tell the same truth: only macOS checks the thread,
// because only macOS needs the first one.
func TestTheTroubleshootingPageSaysOnlyMacOSNeedsTheFirstThread(test *testing.T) {
	page, err := os.ReadFile(troubleshootingPage)
	if err != nil {
		test.Fatal(err)
	}
	_, entry, found := strings.Cut(string(page), "### `"+NotOnMainThread.Name())
	if !found {
		test.Fatalf("the page has no heading for %s", NotOnMainThread.Name())
	}
	entry, _, _ = strings.Cut(entry, "\n#")
	if !strings.Contains(entry, "Only macOS") {
		test.Errorf("the page's entry for %s does not say only macOS needs the first thread:%s", NotOnMainThread.Name(), entry)
	}
}
