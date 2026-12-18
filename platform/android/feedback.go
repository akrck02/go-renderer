//go:build android

package android

/*
#include "activity.h"
*/
import "C"

import "sync"

// androidLevel is the phone's Android API level, asked once.
var androidLevel = sync.OnceValue(func() int { return int(C.android_level()) })

// Feel gives a buzz of a kind, if the person has touch feedback on. Safe from any goroutine.
func Feel(feeling Feeling) {
	C.feel(C.int(constantFor(feeling, androidLevel())))
}

// FeelLongPress gives the short buzz Android's own applications give when a touch becomes a long
// press, if the person has touch feedback on. Safe from any goroutine.
func FeelLongPress() { Feel(FeelingLongPress) }
