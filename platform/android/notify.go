//go:build android

package android

/*
#include <stdlib.h>
#include "activity.h"
*/
import "C"

import "unsafe"

// Channel is a channel notifications go on: Android 8 and later list it, by its label, in the
// application's settings, where the person can turn it off. The label should be in the person's
// language.
type Channel struct {
	Identifier, Label string
}

// MessagesChannel is a channel for the program's messages, with an English label.
func MessagesChannel() Channel { return Channel{Identifier: "messages", Label: "Messages"} }

// Notify shows a notification on a channel in the system's shade, as other applications' are,
// even while the program is in the background: a title and a line, and touching it opens the
// program. The same number replaces the notification shown with it before. It returns false when it
// could not: most often because the person has not allowed notifications, and always before
// Android 8 (API 26), which has no channels (NotificationsAllowed). Each text ends at its first
// NUL byte, as C's strings do. Safe from any goroutine.
func Notify(channel Channel, number int, title, text string) bool {
	return NotifyAbout(channel, number, title, text, "")
}

// NotifyAbout is Notify with a target: what the notification is about, in the program's own words
// (a screen, a thing's id). Touching it opens the program, and OpenedNotification then returns the
// target, so the program can show that thing.
func NotifyAbout(channel Channel, number int, title, text, target string) bool {
	if !NotificationsAllowed() {
		return false
	}
	strings := []*C.char{C.CString(channel.Identifier), C.CString(channel.Label), C.CString(title), C.CString(text), C.CString(target)}
	defer func() {
		for _, text := range strings {
			C.free(unsafe.Pointer(text))
		}
	}()
	return C.post_notification(C.int(number), strings[0], strings[1], strings[2], strings[3], strings[4]) != 0
}

// OpenedNotification is the target of the notification touched to open the program (NotifyAbout),
// and true, once; then "" and false until another is touched. Ask it in every frame: it looks at
// the activity's intent only when the program has just come to the front. The program's activity
// must be go-renderer's Activity for a touch to reach a program already open (go-ui-apk's
// manifest names it); with Android's NativeActivity only the touch that starts the program does.
func OpenedNotification() (string, bool) {
	target := C.notification_target()
	if target == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(target))
	return C.GoString(target), true
}

// NotificationsAllowed tells whether the program may show notifications: never before Android 8
// (API 26), whose notifications need no channel and which Notify does not post to; always from it
// to Android 12; and on Android 13 and later once the person allowed them (AskForNotifications).
func NotificationsAllowed() bool { return C.notifications_allowed() != 0 }

// AskForNotifications shows Android's question to allow the program's notifications, on Android 13
// and later; the package's manifest must name android.permission.POST_NOTIFICATIONS. Ask when the
// person does something that needs them, not at start. The answer is read with
// NotificationsAllowed afterwards.
func AskForNotifications() { C.ask_for_notifications() }
