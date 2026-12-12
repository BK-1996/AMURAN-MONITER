//go:build windows

package win32

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procSetProcessDPIAware     = user32.NewProc("SetProcessDPIAware")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procSendInput              = user32.NewProc("SendInput")
	procSetCursorPos           = user32.NewProc("SetCursorPos")
	procLockWorkStation        = user32.NewProc("LockWorkStation")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
)

func init() {
	_, _, _ = procSetProcessDPIAware.Call()
}

const (
	smCxScreen   = 0
	smCyScreen   = 1
	srccopy      = 0x00CC0020
	dibRGBColors = 0

	inputMouse    = 0
	inputKeyboard = 1

	mouseeventfLeftDown   = 0x0002
	mouseeventfLeftUp     = 0x0004
	mouseeventfRightDown  = 0x0008
	mouseeventfRightUp    = 0x0010
	mouseeventfMiddleDown = 0x0020
	mouseeventfMiddleUp   = 0x0040
	mouseeventfWheel      = 0x0800

	keyeventfKeyUp = 0x0002
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type mouseInput struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
	Pad         [8]byte
}

type inputStruct struct {
	Type uint32
	Pad  uint32
	Mi   mouseInput
}

type keyInputStruct struct {
	Type uint32
	Pad  uint32
	Ki   keybdInput
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

func ScreenSize() (int, int) {
	w, _, _ := procGetSystemMetrics.Call(smCxScreen)
	h, _, _ := procGetSystemMetrics.Call(smCyScreen)
	if w == 0 || h == 0 {
		return 1920, 1080
	}
	return int(w), int(h)
}

// CaptureScreenJPEG captures the primary Windows desktop using GDI BitBlt and encodes to JPEG.
// Downscales oversized >1600px widths by 2x when quality <= 55 for low-latency thumbnail streaming.
func CaptureScreenJPEG(quality int) ([]byte, int, int, error) {
	w, h := ScreenSize()
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, w, h, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, w, h, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	if hbm == 0 {
		return nil, w, h, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hbm)

	old, _, _ := procSelectObject.Call(hdcMem, hbm)
	defer procSelectObject.Call(hdcMem, old)

	ret, _, _ := procBitBlt.Call(hdcMem, 0, 0, uintptr(w), uintptr(h), hdcScreen, 0, 0, srccopy)
	if ret == 0 {
		return nil, w, h, fmt.Errorf("BitBlt failed")
	}

	bi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(w),
		BiHeight:      -int32(h),
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0,
	}

	buf := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(
		hdcMem,
		hbm,
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
	if r == 0 {
		return nil, w, h, fmt.Errorf("GetDIBits failed")
	}

	var img *image.RGBA
	if quality <= 55 && w > 1280 {
		// Fast 2x downsample for bandwidth-friendly thumbnail grid
		dw, dh := w/2, h/2
		img = image.NewRGBA(image.Rect(0, 0, dw, dh))
		for y := 0; y < dh; y++ {
			srcRow := (y * 2) * w * 4
			dstRow := y * dw * 4
			for x := 0; x < dw; x++ {
				si := srcRow + (x*2)*4
				di := dstRow + x*4
				img.Pix[di] = buf[si+2]
				img.Pix[di+1] = buf[si+1]
				img.Pix[di+2] = buf[si]
				img.Pix[di+3] = 255
			}
		}
	} else {
		img = image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(buf); i += 4 {
			img.Pix[i] = buf[i+2]
			img.Pix[i+1] = buf[i+1]
			img.Pix[i+2] = buf[i]
			img.Pix[i+3] = 255
		}
	}

	var out bytes.Buffer
	if quality <= 0 || quality > 100 {
		quality = 55
	}
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, w, h, err
	}
	return out.Bytes(), w, h, nil
}

func MoveMouseNorm(nx, ny float64) {
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}
	w, h := ScreenSize()
	x := int(nx * float64(w))
	y := int(ny * float64(h))
	_, _, _ = procSetCursorPos.Call(uintptr(x), uintptr(y))
}

func MouseButton(button string, down bool) {
	var flags uint32
	switch button {
	case "left":
		if down {
			flags = mouseeventfLeftDown
		} else {
			flags = mouseeventfLeftUp
		}
	case "right":
		if down {
			flags = mouseeventfRightDown
		} else {
			flags = mouseeventfRightUp
		}
	case "middle":
		if down {
			flags = mouseeventfMiddleDown
		} else {
			flags = mouseeventfMiddleUp
		}
	default:
		return
	}
	in := inputStruct{
		Type: inputMouse,
		Mi:   mouseInput{DwFlags: flags},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func MouseWheel(delta int) {
	in := inputStruct{
		Type: inputMouse,
		Mi:   mouseInput{DwFlags: mouseeventfWheel, MouseData: uint32(int32(delta))},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func KeyEvent(vk int, down bool) {
	if vk <= 0 || vk > 255 {
		return
	}
	var flags uint32
	if !down {
		flags = keyeventfKeyUp
	}
	in := keyInputStruct{
		Type: inputKeyboard,
		Ki:   keybdInput{WVk: uint16(vk), DwFlags: flags},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func LockScreen() error {
	ret, _, err := procLockWorkStation.Call()
	if ret == 0 {
		return err
	}
	return nil
}

func ShowTextMessage(title, msg string) {
	go func() {
		tPtr, _ := syscall.UTF16PtrFromString(title)
		mPtr, _ := syscall.UTF16PtrFromString(msg)
		_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), 0x00001040)
	}()
}

func OpenFileDialog(title string) (string, error) {
	buf := make([]uint16, 1024)
	tPtr, _ := syscall.UTF16PtrFromString(title)
	// Double-null terminated filter string
	filter := append(syscall.StringToUTF16("AMURAN Onboarding (*.veyonauth)"), syscall.StringToUTF16("*.veyonauth")...)
	filter = append(filter, syscall.StringToUTF16("All Files (*.*)")...)
	filter = append(filter, syscall.StringToUTF16("*.*")...)
	filter = append(filter, 0)

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter: &filter[0],
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  tPtr,
		flags:       0x00080000 | 0x00001000 | 0x00000800, // OFN_EXPLORER | OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST
	}
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", fmt.Errorf("file dialog cancelled")
	}
	return syscall.UTF16ToString(buf), nil
}

func PowerDown() error {
	return exec.Command("shutdown", "/s", "/t", "5").Start()
}

func Reboot() error {
	return exec.Command("shutdown", "/r", "/t", "5").Start()
}

func Logoff() error {
	return exec.Command("shutdown", "/l").Start()
}

func OpenURL(urlStr string) error {
	return exec.Command("cmd", "/c", "start", "", urlStr).Start()
}

func StartApp(appCmd string) error {
	return exec.Command("cmd", "/c", "start", "", appCmd).Start()
}
