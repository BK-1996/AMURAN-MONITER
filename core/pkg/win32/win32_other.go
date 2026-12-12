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

func MoveMouseNorm(nx, ny float64)        {}
func MouseButton(button string, down bool) {}
func MouseWheel(delta int)                 {}
func KeyEvent(vk int, down bool)           {}
func LockScreen() error                    { return nil }
func ShowTextMessage(title, msg string)    {}
func OpenFileDialog(title string) (string, error) {
	return "", fmt.Errorf("file dialog only supported on Windows")
}
func PowerDown() error             { return exec.Command("shutdown", "-h", "now").Start() }
func Reboot() error                { return exec.Command("shutdown", "-r", "now").Start() }
func Logoff() error                { return nil }
func OpenURL(urlStr string) error  { return exec.Command("xdg-open", urlStr).Start() }
func StartApp(appCmd string) error { return exec.Command("sh", "-c", appCmd).Start() }
