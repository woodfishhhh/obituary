//go:build darwin && cgo

package winfs

/*
#cgo darwin CFLAGS: -x objective-c -fobjc-arc
#cgo darwin LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

static int obitTrashItem(const char *path, char **outResult, char **outErr) {
	@autoreleasepool {
		NSString *nsPath = [NSString stringWithUTF8String:path];
		if (!nsPath) {
			*outErr = strdup("invalid UTF-8 path");
			return 0;
		}
		NSURL *url = [NSURL fileURLWithPath:nsPath];
		NSURL *resulting = nil;
		NSError *error = nil;
		BOOL ok = [[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&resulting error:&error];
		if (!ok) {
			NSString *desc = error ? [error localizedDescription] : @"NSFileManager trashItemAtURL failed";
			*outErr = strdup([desc UTF8String]);
			return 0;
		}
		if (resulting && resulting.path) {
			*outResult = strdup([resulting.path UTF8String]);
		}
		return 1;
	}
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func trashDarwinItem(absPath string) (string, error) {
	cPath := C.CString(absPath)
	defer C.free(unsafe.Pointer(cPath))
	var outResult *C.char
	var outErr *C.char
	ok := C.obitTrashItem(cPath, &outResult, &outErr)
	if outResult != nil {
		defer C.free(unsafe.Pointer(outResult))
	}
	if outErr != nil {
		defer C.free(unsafe.Pointer(outErr))
	}
	if ok == 0 {
		msg := "move to macOS Trash failed"
		if outErr != nil {
			msg = C.GoString(outErr)
		}
		return "", fmt.Errorf("move %s to macOS Trash: %s", absPath, msg)
	}
	if outResult == nil {
		return "", nil
	}
	return C.GoString(outResult), nil
}
