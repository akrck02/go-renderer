// The C side of the Android window: what Android's NativeActivity calls, EGL, and the system's
// insets and theme through JNI. Go does the rest (activity.go, loop.go, painting.go).

#ifndef GO_RENDERER_ANDROID_ACTIVITY_H
#define GO_RENDERER_ANDROID_ACTIVITY_H

#include <EGL/egl.h>
#include <android/input.h>
#include <android/looper.h>
#include <android/native_activity.h>
#include <android/native_window.h>
#include <jni.h>
#include <stdint.h>

// The activity this library runs in, set when Android creates it.
extern ANativeActivity *current_activity;

// surface is an OpenGL ES context drawing into a window.
typedef struct {
	EGLDisplay display;
	EGLSurface surface;
	EGLContext context;
	ANativeWindow *window; // what it draws into: its size is the one to draw at
	int version; // the OpenGL ES major version the context speaks (3 or 2)
} surface;

int surface_open(ANativeWindow *window, surface *opened);
void surface_close(surface *opened);
int surface_present(surface *opened);
void surface_size(surface *opened, int *width, int *height);
int surface_behind(surface *opened);

// Called on the drawing thread, with the JNI environment of that thread.
JNIEnv *attach_thread(void);

// java_threw clears the exception a JNI call left, if any, and tells whether there was one: a
// thread with an exception pending may make no other JNI call (system.c, for every C file).
int java_threw(JNIEnv *env);
// call_object calls an object's method that takes nothing and returns an object: NULL when the
// object is NULL, the method is missing or Java threw.
jobject call_object(JNIEnv *env, jobject object, const char *name, const char *signature);
int window_insets(JNIEnv *env, int *top, int *bottom, int *left, int *right);
int bar_height(JNIEnv *env, const char *name);
int night_mode(JNIEnv *env);
int display_quarter_turns(JNIEnv *env);
int key_character(JNIEnv *env, int action, int code, int meta, int device);
void soft_keyboard(int show);
void leave_program(void);

// Notifications (notify.c): safe from any thread, which they attach to Java.
int notifications_allowed(void);
void ask_for_notifications(void);
int post_notification(int id, const char *channel_id, const char *channel_label, const char *title, const char *text, const char *target);
void note_resumed(void);
char *notification_target(void);
int system_colours(JNIEnv *env, const char **palettes, int palette_count, const int *tones, int tone_count, unsigned int *colours);
int screen_density(void);

// The buzz of a long press (system.c): safe from any thread.
void feel(int constant);
int android_level(void);
int sdk_level(JNIEnv *env);

// The phone's services (services.c). font_scale runs on the drawing thread with its JNI
// environment; the others are safe from any thread, which they attach to Java.
float font_scale(JNIEnv *env);
char *clipboard_text(void);
int set_clipboard_text(const char *text);
int open_link(const char *link);
int share_text(const char *title, const char *text);

// The screen reader (screenreader.c, with ScreenReader.java): install runs on the interface thread
// when Android makes the activity; the others are safe from any thread.
void screen_reader_install(JNIEnv *env, jobject activity);
void screen_reader_update(int count, const int *ids, const int *parents, const int *flags, const float *bounds,
	const float *ranges, const jchar *characters, const int *offsets);
void screen_reader_hover(int action, float x, float y);

// load_package_class loads one of the package's own Java classes (screenreader.c), on the
// interface thread.
jclass load_package_class(JNIEnv *env, jobject activity, const char *class_name);

// The on-screen keyboard's text (textinput.c, with TextInput.java): install runs on the interface
// thread when Android makes the activity; it says whether the package has the class. The others
// are safe from any thread.
int text_input_install(JNIEnv *env, jobject activity);
int text_input_show(int typing);
void text_input_set(jlong field, int edit, const jchar *characters, int length, int selection_start,
	int selection_end, int composing_start, int composing_end, int kind);

// The phone's own emoji (emoji.c, with EmojiPicture.java): install runs on the interface thread
// when Android makes the activity; draw is safe from any thread, and its answer is freed by the
// caller.
void emoji_install(JNIEnv *env, jobject activity);
int emoji_available(void);
jint *emoji_draw(int character, int pixels, int *length);

// The file chooser (files.c, with FileChooser.java): install runs on the interface thread when
// Android makes the activity; the others are safe from any thread.
void files_install(JNIEnv *env, jobject activity);
int files_available(void);
int files_open(jlong largest);

// Running without a window (headset.c), for an OpenXR runtime: all on the drawing thread.
typedef struct {
	EGLDisplay display;
	EGLConfig config;
	EGLContext context;
	EGLSurface surface; // a small pbuffer, or EGL_NO_SURFACE when the context is surfaceless
} headset_context;

int headset_context_open(headset_context *opened);
void headset_context_close(headset_context *opened);
void headset_drain_queue(AInputQueue *queue);
// headset_handles are what an OpenXR runtime needs: JavaVM*, the activity (jobject), EGLDisplay,
// EGLConfig and EGLContext, as numbers. Several are not addresses Go may hold as pointers (a global
// reference is an encoded index, EGLDisplay is often 1), so they cross to Go as uintptr_t.
typedef struct {
	uintptr_t java_vm, activity, display, config, context;
} headset_handles;

void headset_handles_fill(JNIEnv *env, headset_context *opened, headset_handles *handles);
void headset_handles_release(JNIEnv *env, headset_handles *handles);
void detach_thread(void);
void finish_activity(void);

// The rotation sensor (rotation.c): safe from any thread. rotation_start says whether the phone has
// the sensor; rotation_read whether a reading came yet, and gives it as x, y, z, w.
int rotation_start(void);
void rotation_stop(void);
int rotation_read(float *values);

// log_text writes a line to Android's log, under the tag Go.
void log_text(int priority, const char *text);

#endif
