//go:build windows

package win32

import (
	"testing"
	"unsafe"
)

func TestSendInputStructSizesAMD64(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if got := unsafe.Sizeof(inputStruct{}); got != 40 {
			t.Fatalf("mouse inputStruct size = %d, want 40", got)
		}
		if got := unsafe.Sizeof(keyInputStruct{}); got != 40 {
			t.Fatalf("keyInputStruct size = %d, want 40", got)
		}
	}
}
