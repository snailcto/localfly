//go:build darwin && cgo

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=12.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework UniformTypeIdentifiers -framework QuartzCore -framework Carbon
#include <stdlib.h>
void lfRun(const char *url, const char *root);
void lfUpdate(const char *json);
void lfSetLocale(const char *json);
void lfAlert(const char *message, int error);
void lfOpen(const char *path, int reveal);
void lfShow(void);
void lfQuit(void);
void lfFinishQuit(void);
void lfFocusLatest(const char *peer);
void lfQuickResult(const char *request, const char *error);
void lfQuickQueued(const char *request);
*/
import "C"
import "unsafe"

var OnAction func(action, payload string)

func ConfigureLocale(payload string) {
	s := C.CString(payload)
	defer C.free(unsafe.Pointer(s))
	C.lfSetLocale(s)
}

//export goNativeAction
func goNativeAction(action, payload *C.char) {
	if OnAction != nil {
		OnAction(C.GoString(action), C.GoString(payload))
	}
}
func Run(url, root string) {
	s := C.CString(url)
	defer C.free(unsafe.Pointer(s))
	r := C.CString(root)
	defer C.free(unsafe.Pointer(r))
	C.lfRun(s, r)
}
func Update(state string)  { s := C.CString(state); defer C.free(unsafe.Pointer(s)); C.lfUpdate(s) }
func Alert(message string) { s := C.CString(message); defer C.free(unsafe.Pointer(s)); C.lfAlert(s, 1) }
func Notice(message string) {
	s := C.CString(message)
	defer C.free(unsafe.Pointer(s))
	C.lfAlert(s, 0)
}
func Open(path string, reveal bool) {
	s := C.CString(path)
	defer C.free(unsafe.Pointer(s))
	v := C.int(0)
	if reveal {
		v = 1
	}
	C.lfOpen(s, v)
}
func Show()       { C.lfShow() }
func Quit()       { C.lfQuit() }
func FinishQuit() { C.lfFinishQuit() }
func FocusLatest(peer string) {
	s := C.CString(peer)
	defer C.free(unsafe.Pointer(s))
	C.lfFocusLatest(s)
}
func QuickResult(requestID, detail string) {
	r := C.CString(requestID)
	defer C.free(unsafe.Pointer(r))
	e := C.CString(detail)
	defer C.free(unsafe.Pointer(e))
	C.lfQuickResult(r, e)
}
func QuickQueued(requestID string) {
	s := C.CString(requestID)
	defer C.free(unsafe.Pointer(s))
	C.lfQuickQueued(s)
}
