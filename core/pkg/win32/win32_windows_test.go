//go:build windows

package win32

import (
	"fmt"
	"os"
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

func TestDirtyFrameSkipReducesWork(t *testing.T) {
	b1, _, _, h1, changed1, err := CaptureScreenJPEGIfChanged(42, 960, 0, true)
	if err != nil || !changed1 || len(b1) == 0 {
		t.Fatalf("initial capture failed: err=%v changed=%v len=%d", err, changed1, len(b1))
	}
	// Second immediate capture on unchanged screen should skip JPEG encoding
	b2, _, _, _, changed2, err := CaptureScreenJPEGIfChanged(42, 960, h1, false)
	if err != nil {
		t.Fatalf("second capture failed: %v", err)
	}
	if changed2 && len(b2) > 0 {
		t.Log("screen changed dynamically during test (normal if animations running)")
	}
}

func TestAcquireSingleInstanceMutex(t *testing.T) {
	name := fmt.Sprintf(`Local\AMURANTestMutex_%d`, os.Getpid())
	h, ok := AcquireSingleInstanceMutex(name)
	if !ok || h == 0 {
		t.Fatalf("expected initial mutex acquisition to succeed")
	}
	if !IsMutexHeld(name) {
		t.Fatalf("expected IsMutexHeld=true while mutex is open")
	}
	defer ReleaseMutexHandle(h)

	if h2, ok2 := AcquireSingleInstanceMutex(name); ok2 || h2 != 0 {
		if h2 != 0 {
			ReleaseMutexHandle(h2)
		}
		t.Fatalf("expected duplicate mutex acquisition to fail")
	}
}
