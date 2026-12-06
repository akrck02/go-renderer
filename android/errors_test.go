//go:build android

package android

import "testing"

func TestVideoNotOpenedIsNamedForItsPackage(test *testing.T) {
	if VideoNotOpened.Name() != "android.video-not-opened" {
		test.Fatalf("VideoNotOpened is %s", VideoNotOpened.Name())
	}
}

func TestHeadsetContextNotMadeIsNamedForItsPackage(test *testing.T) {
	if HeadsetContextNotMade.Name() != "android.headset-context-not-made" {
		test.Fatalf("HeadsetContextNotMade is %s", HeadsetContextNotMade.Name())
	}
}
