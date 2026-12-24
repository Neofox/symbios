//go:build darwin && cgo

package gatekeeper

/*
#include <stdlib.h>
#include <sys/types.h>
int sandbox_check(pid_t pid, const char *operation, int type, ...);
static int refuses(pid_t pid, const char *operation) { return sandbox_check(pid, operation, 0); }
*/
import "C"

import "unsafe"

// fenced asks macOS whether a running program may open no connection.
func fenced(pid int) bool {
	op := C.CString("network-outbound")
	defer C.free(unsafe.Pointer(op))
	return C.refuses(C.pid_t(pid), op) == 1
}
