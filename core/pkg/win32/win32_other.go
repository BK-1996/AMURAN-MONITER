//go:build !windows

package win32

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os/exec"
)

func ScreenSize() (int, int) { return 1280, 720 }

func CaptureScreenJPEGIfChanged(quality int, maxWidth int, lastHash uint64, force bool) ([]byte, int, int, uint64, bool, error) {
	if !force && lastHash == 1 {
		return nil, 1280, 720, 1, false, nil
	}
	b, w, h, err := CaptureScreenJPEG(quality)
	return b, w, h, 1, true, err
}

func CaptureScreenJPEG(quality int) ([]byte, int, int, error) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1280; x++ {
			img.Set(x, y, color.RGBA{11, 17, 14, 255})
		}
	}
	var out bytes.Buffer
	_ = jpeg.Encode(&out, img, &jpeg.Options{Quality: 50})
	return out.Bytes(), 1280, 720, nil
}

func MoveMouseNorm(nx, ny float64)                       {}
func MouseButtonNorm(nx, ny float64, btn string, d bool) {}
func MouseButton(button string, down bool)               {}
func MouseWheel(delta int)                               {}
func KeyEvent(vk int, down bool)                         {}
func TypeText(text string)                               {}
func SendKeyCombo(vks []int)                             {}
func LockScreen() error                                  { return nil }
func ShowTextMessage(title, msg string) {}
func ConfirmPrompt(title, msg string) bool {
	return false
}
func OpenFileDialog(title string) (string, error) {
	return "", fmt.Errorf("file dialog only supported on Windows")
}
func SaveFileDialog(title, defaultName, filterDesc, filterPattern, defaultExt string) (string, error) {
	return "", fmt.Errorf("save dialog only supported on Windows")
}
func PowerDown() error             { return exec.Command("shutdown", "-h", "now").Start() }
func Reboot() error                { return exec.Command("shutdown", "-r", "now").Start() }
func Logoff() error                { return nil }
func OpenURL(urlStr string) error  { return exec.Command("xdg-open", urlStr).Start() }
func StartApp(appCmd string) error { return exec.Command("sh", "-c", appCmd).Start() }
func HiddenCmd(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }
func LaunchHiddenDetached(exePath string, args ...string) error {
	return exec.Command(exePath, args...).Start()
}
func AcquireSingleInstanceMutex(name string) (uintptr, bool) { return 1, true }
func IsMutexHeld(name string) bool                           { return false }
func ReleaseMutexHandle(handle uintptr)                      {}
func EnableStartupRunKey(name, commandLine string) error     { return nil }
func RemoveStartupRunKey(name string) error                  { return nil }
func EnableKeepAliveTask(taskName, exePath, args string) error { return nil }
func RemoveKeepAliveTask(taskName string) error                { return nil }
func OpenDesktopAppWindow(urlStr, profileName string, width, height int) error {
	return exec.Command("xdg-open", urlStr).Start()
}
func PromptPassword(title, promptText string) string         { return "" }
