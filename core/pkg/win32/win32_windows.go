//go:build windows

package win32

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procCreateMutexW           = kernel32.NewProc("CreateMutexW")
	procOpenMutexW             = kernel32.NewProc("OpenMutexW")
	procCloseHandle            = kernel32.NewProc("CloseHandle")
	procSetProcessDPIAware     = user32.NewProc("SetProcessDPIAware")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procStretchBlt             = gdi32.NewProc("StretchBlt")
	procSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procSendInput              = user32.NewProc("SendInput")
	procSetCursorPos           = user32.NewProc("SetCursorPos")
	procLockWorkStation        = user32.NewProc("LockWorkStation")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW       = comdlg32.NewProc("GetSaveFileNameW")
)

func init() {
	_, _, _ = procSetProcessDPIAware.Call()
}

const (
	smCxScreen   = 0
	smCyScreen   = 1
	srccopy      = 0x00CC0020
	halftoneMode = 4
	dibRGBColors = 0

	inputMouse    = 0
	inputKeyboard = 1

	mouseeventfMove       = 0x0001
	mouseeventfLeftDown   = 0x0002
	mouseeventfLeftUp     = 0x0004
	mouseeventfRightDown  = 0x0008
	mouseeventfRightUp    = 0x0010
	mouseeventfMiddleDown = 0x0020
	mouseeventfMiddleUp   = 0x0040
	mouseeventfWheel      = 0x0800
	mouseeventfAbsolute   = 0x8000

	keyeventfKeyUp   = 0x0002
	keyeventfUnicode = 0x0004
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

// Persistent capture buffers eliminate multi-MB per-frame heap allocations & GC spikes.
var capState struct {
	mu      sync.Mutex
	w, h    int
	rawBuf  []byte
	img     *image.RGBA
	imgW    int
	imgH    int
	jpegBuf bytes.Buffer
}

func fastSampleHash(buf []byte) uint64 {
	var h uint64 = 14695981039346656037
	const prime uint64 = 1099511628211
	step := 256 // sample every 64th BGRA pixel (~0.03ms on 1080p)
	for i := 0; i+3 < len(buf); i += step {
		v := uint64(buf[i]) | uint64(buf[i+1])<<8 | uint64(buf[i+2])<<16
		h ^= v
		h *= prime
	}
	return h
}

// CaptureScreenJPEGIfChanged uses GDI StretchBlt (HALFTONE) + reused buffers for low-latency 30fps streaming.
func CaptureScreenJPEGIfChanged(quality int, maxWidth int, lastHash uint64, force bool) ([]byte, int, int, uint64, bool, error) {
	w, h := ScreenSize()
	dw, dh := w, h
	if maxWidth > 0 && w > maxWidth {
		dw = maxWidth
		dh = (h * maxWidth) / w
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, w, h, 0, false, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, w, h, 0, false, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(dw), uintptr(dh))
	if hbm == 0 {
		return nil, w, h, 0, false, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hbm)

	old, _, _ := procSelectObject.Call(hdcMem, hbm)
	defer procSelectObject.Call(hdcMem, old)

	var ret uintptr
	if dw == w && dh == h {
		ret, _, _ = procBitBlt.Call(hdcMem, 0, 0, uintptr(w), uintptr(h), hdcScreen, 0, 0, srccopy)
	} else {
		_, _, _ = procSetStretchBltMode.Call(hdcMem, halftoneMode)
		ret, _, _ = procStretchBlt.Call(hdcMem, 0, 0, uintptr(dw), uintptr(dh), hdcScreen, 0, 0, uintptr(w), uintptr(h), srccopy)
	}
	if ret == 0 {
		return nil, w, h, 0, false, fmt.Errorf("BitBlt/StretchBlt failed")
	}

	capState.mu.Lock()
	defer capState.mu.Unlock()

	needBytes := dw * dh * 4
	if cap(capState.rawBuf) < needBytes {
		capState.rawBuf = make([]byte, needBytes)
	}
	capState.rawBuf = capState.rawBuf[:needBytes]
	capState.w, capState.h = dw, dh

	bi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(dw),
		BiHeight:      -int32(dh),
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0,
	}

	r, _, _ := procGetDIBits.Call(
		hdcMem,
		hbm,
		0,
		uintptr(dh),
		uintptr(unsafe.Pointer(&capState.rawBuf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
	if r == 0 {
		return nil, w, h, 0, false, fmt.Errorf("GetDIBits failed")
	}

	newHash := fastSampleHash(capState.rawBuf)
	if !force && newHash == lastHash && lastHash != 0 {
		return nil, w, h, newHash, false, nil
	}

	if capState.img == nil || capState.imgW != dw || capState.imgH != dh {
		capState.img = image.NewRGBA(image.Rect(0, 0, dw, dh))
		capState.imgW = dw
		capState.imgH = dh
	}

	pix := capState.img.Pix
	raw := capState.rawBuf
	for i := 0; i < needBytes; i += 4 {
		pix[i] = raw[i+2]
		pix[i+1] = raw[i+1]
		pix[i+2] = raw[i]
		pix[i+3] = 255
	}

	capState.jpegBuf.Reset()
	if quality <= 0 || quality > 100 {
		quality = 50
	}
	if err := jpeg.Encode(&capState.jpegBuf, capState.img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, w, h, newHash, false, err
	}
	outCopy := make([]byte, capState.jpegBuf.Len())
	copy(outCopy, capState.jpegBuf.Bytes())
	return outCopy, w, h, newHash, true, nil
}

// CaptureScreenJPEG captures the primary Windows desktop (backward-compatible wrapper).
func CaptureScreenJPEG(quality int) ([]byte, int, int, error) {
	maxW := 0
	if quality <= 55 {
		maxW = 960
	}
	b, w, h, _, _, err := CaptureScreenJPEGIfChanged(quality, maxW, 0, true)
	return b, w, h, err
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func MoveMouseNorm(nx, ny float64) {
	nx, ny = clamp01(nx), clamp01(ny)
	w, h := ScreenSize()
	_, _, _ = procSetCursorPos.Call(uintptr(int(nx*float64(w))), uintptr(int(ny*float64(h))))
}

func MouseButtonNorm(nx, ny float64, button string, down bool) {
	nx, ny = clamp01(nx), clamp01(ny)
	var btnFlag uint32
	switch button {
	case "left":
		if down {
			btnFlag = mouseeventfLeftDown
		} else {
			btnFlag = mouseeventfLeftUp
		}
	case "right":
		if down {
			btnFlag = mouseeventfRightDown
		} else {
			btnFlag = mouseeventfRightUp
		}
	case "middle":
		if down {
			btnFlag = mouseeventfMiddleDown
		} else {
			btnFlag = mouseeventfMiddleUp
		}
	default:
		return
	}
	w, h := ScreenSize()
	_, _, _ = procSetCursorPos.Call(uintptr(int(nx*float64(w))), uintptr(int(ny*float64(h))))
	in := inputStruct{
		Type: inputMouse,
		Mi: mouseInput{
			Dx:      int32(nx * 65535),
			Dy:      int32(ny * 65535),
			DwFlags: mouseeventfAbsolute | mouseeventfMove | btnFlag,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func MouseButton(button string, down bool) {
	MouseButtonNorm(0, 0, button, down)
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

// TypeText injects Unicode characters cleanly independent of keyboard layout.
func TypeText(text string) {
	if text == "" {
		return
	}
	units := utf16.Encode([]rune(text))
	inputs := make([]keyInputStruct, 0, len(units)*2)
	for _, u := range units {
		inputs = append(inputs,
			keyInputStruct{Type: inputKeyboard, Ki: keybdInput{WScan: u, DwFlags: keyeventfUnicode}},
			keyInputStruct{Type: inputKeyboard, Ki: keybdInput{WScan: u, DwFlags: keyeventfUnicode | keyeventfKeyUp}},
		)
	}
	if len(inputs) > 0 {
		_, _, _ = procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(keyInputStruct{}))
	}
}

// SendKeyCombo presses all virtual keys in sequence, then releases in reverse order.
func SendKeyCombo(vks []int) {
	for _, vk := range vks {
		KeyEvent(vk, true)
	}
	for i := len(vks) - 1; i >= 0; i-- {
		KeyEvent(vks[i], false)
	}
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

func ConfirmPrompt(title, msg string) bool {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(msg)
	// MB_YESNO (0x04) | MB_ICONQUESTION (0x20) | MB_TOPMOST (0x40000)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), 0x00040024)
	return ret == 6 // IDYES
}

func OpenFileDialog(title string) (string, error) {
	buf := make([]uint16, 1024)
	tPtr, _ := syscall.UTF16PtrFromString(title)
	filter := append(syscall.StringToUTF16("AMURAN Auth Files (*.amuranauth;*.veyonauth)"), syscall.StringToUTF16("*.amuranauth;*.veyonauth")...)
	filter = append(filter, syscall.StringToUTF16("AMURAN Auth (*.amuranauth)")...)
	filter = append(filter, syscall.StringToUTF16("*.amuranauth")...)
	filter = append(filter, syscall.StringToUTF16("Veyon Compatibility (*.veyonauth)")...)
	filter = append(filter, syscall.StringToUTF16("*.veyonauth")...)
	filter = append(filter, syscall.StringToUTF16("All Files (*.*)")...)
	filter = append(filter, syscall.StringToUTF16("*.*")...)
	filter = append(filter, 0)

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter: &filter[0],
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  tPtr,
		flags:       0x00080000 | 0x00001000 | 0x00000800 | 0x00000008,
	}
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", fmt.Errorf("file dialog cancelled")
	}
	return syscall.UTF16ToString(buf), nil
}

// SaveFileDialog opens the native Windows Save As dialog and returns the selected destination path.
func SaveFileDialog(title, defaultName, filterDesc, filterPattern, defaultExt string) (string, error) {
	buf := make([]uint16, 1024)
	if defaultName != "" {
		copy(buf, syscall.StringToUTF16(defaultName))
	}
	tPtr, _ := syscall.UTF16PtrFromString(title)
	defExtPtr, _ := syscall.UTF16PtrFromString(defaultExt)
	filter := append(syscall.StringToUTF16(filterDesc), syscall.StringToUTF16(filterPattern)...)
	filter = append(filter, syscall.StringToUTF16("All Files (*.*)")...)
	filter = append(filter, syscall.StringToUTF16("*.*")...)
	filter = append(filter, 0)

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter: &filter[0],
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  tPtr,
		lpstrDefExt: defExtPtr,
		flags:       0x00080000 | 0x00000002 | 0x00000800 | 0x00000008, // EXPLORER | OVERWRITEPROMPT | PATHMUSTEXIST | NOCHANGEDIR
	}
	ret, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", fmt.Errorf("save dialog cancelled")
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

// HiddenCmd prepares an exec.Cmd with CREATE_NO_WINDOW so helper tools never flash a console.
func HiddenCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	return cmd
}

// LaunchHiddenDetached starts an executable detached without a console window, breaking out of any parent Job tree when permitted.
func LaunchHiddenDetached(exePath string, args ...string) error {
	cmd := exec.Command(exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000 | 0x00000200 | 0x01000000, // CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP | CREATE_BREAKAWAY_FROM_JOB
	}
	if err := cmd.Start(); err == nil {
		return nil
	}
	cmd2 := exec.Command(exePath, args...)
	cmd2.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000 | 0x00000200, // Fallback if nested Job forbids breakaway
	}
	return cmd2.Start()
}

// IsMutexHeld reports whether another process currently holds the named Windows mutex.
func IsMutexHeld(name string) bool {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	h, _, _ := procOpenMutexW.Call(0x00100000, 0, uintptr(unsafe.Pointer(ptr))) // SYNCHRONIZE
	if h == 0 {
		return false
	}
	_, _, _ = procCloseHandle.Call(h)
	return true
}

// AcquireSingleInstanceMutex creates a named Windows mutex to prevent duplicate agent processes.
func AcquireSingleInstanceMutex(name string) (uintptr, bool) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, true
	}
	h, _, lastErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(ptr)))
	if h == 0 {
		return 0, false
	}
	if errno, ok := lastErr.(syscall.Errno); ok && errno == 183 { // ERROR_ALREADY_EXISTS
		_, _, _ = procCloseHandle.Call(h)
		return 0, false
	}
	return h, true
}

// ReleaseMutexHandle closes a mutex handle acquired by AcquireSingleInstanceMutex.
func ReleaseMutexHandle(handle uintptr) {
	if handle != 0 {
		_, _, _ = procCloseHandle.Call(handle)
	}
}

// EnableStartupRunKey registers a standard per-user Windows Run startup entry.
func EnableStartupRunKey(name, commandLine string) error {
	out, err := HiddenCmd("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", name, "/t", "REG_SZ", "/d", commandLine, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RemoveStartupRunKey removes a per-user Windows Run startup entry if present.
func RemoveStartupRunKey(name string) error {
	_ = HiddenCmd("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", name, "/f").Run()
	return nil
}

// EnableKeepAliveTask registers per-user Windows logon + 1-minute hidden Task Scheduler recovery jobs (works on battery, no UAC required).
func EnableKeepAliveTask(taskName, exePath, args string) error {
	script := `
$act = New-ScheduledTaskAction -Execute $env:AMURAN_TASK_EXE -Argument $env:AMURAN_TASK_ARGS
$trigLogon = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
$trigMin = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 1)
$set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -Hidden -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName $env:AMURAN_TASK_NAME -Action $act -Trigger @($trigLogon, $trigMin) -Settings $set -Force | Out-Null
`
	cmd := HiddenCmd("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.Env = append(os.Environ(),
		"AMURAN_TASK_NAME="+taskName,
		"AMURAN_TASK_EXE="+exePath,
		"AMURAN_TASK_ARGS="+args,
	)
	if err := cmd.Run(); err == nil {
		_ = HiddenCmd("schtasks", "/delete", "/tn", "AMURANStudentLogon", "/f").Run()
		return nil
	}
	tr := fmt.Sprintf(`"%s" %s`, exePath, args)
	return HiddenCmd("schtasks", "/create", "/tn", taskName, "/sc", "MINUTE", "/mo", "1", "/tr", tr, "/f").Run()
}

// RemoveKeepAliveTask deletes per-user Task Scheduler recovery jobs if present.
func RemoveKeepAliveTask(taskName string) error {
	_ = HiddenCmd("schtasks", "/delete", "/tn", "AMURANStudentLogon", "/f").Run()
	return HiddenCmd("schtasks", "/delete", "/tn", taskName, "/f").Run()
}

// OpenDesktopAppWindow launches a standalone native Desktop App window (no browser tabs or URL bar).
func OpenDesktopAppWindow(urlStr, profileName string, width, height int) error {
	if width <= 0 {
		width = 1320
	}
	if height <= 0 {
		height = 840
	}
	candidates := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	browserExe := ""
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			browserExe = c
			break
		}
	}
	if browserExe == "" {
		if p, err := exec.LookPath("msedge"); err == nil {
			browserExe = p
		} else if p, err := exec.LookPath("chrome"); err == nil {
			browserExe = p
		}
	}
	if browserExe != "" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = os.TempDir()
		}
		profileDir := filepath.Join(base, "AMURAN Monitor", "app-profile-"+profileName)
		_ = os.MkdirAll(profileDir, 0755)
		args := []string{
			"--app=" + urlStr,
			"--user-data-dir=" + profileDir,
			fmt.Sprintf("--window-size=%d,%d", width, height),
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-features=msEdgeSidebarV2",
		}
		return LaunchHiddenDetached(browserExe, args...)
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", urlStr).Start()
}

// PromptPassword displays a masked Windows password prompt dialog and returns the entered text.
func PromptPassword(title, promptText string) string {
	script := `Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$f = New-Object System.Windows.Forms.Form
$f.Text = $env:AMURAN_DLG_TITLE
$f.Size = New-Object System.Drawing.Size(430, 185)
$f.StartPosition = 'CenterScreen'
$f.TopMost = $true
$f.FormBorderStyle = 'FixedDialog'
$f.MaximizeBox = $false
$f.MinimizeBox = $false
$l = New-Object System.Windows.Forms.Label
$l.Location = New-Object System.Drawing.Point(14, 14)
$l.Size = New-Object System.Drawing.Size(390, 38)
$l.Text = $env:AMURAN_DLG_PROMPT
$f.Controls.Add($l)
$tb = New-Object System.Windows.Forms.TextBox
$tb.Location = New-Object System.Drawing.Point(14, 56)
$tb.Size = New-Object System.Drawing.Size(386, 24)
$tb.UseSystemPasswordChar = $true
$f.Controls.Add($tb)
$ok = New-Object System.Windows.Forms.Button
$ok.Location = New-Object System.Drawing.Point(234, 98)
$ok.Size = New-Object System.Drawing.Size(80, 28)
$ok.Text = 'OK'
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$cancel = New-Object System.Windows.Forms.Button
$cancel.Location = New-Object System.Drawing.Point(320, 98)
$cancel.Size = New-Object System.Drawing.Size(80, 28)
$cancel.Text = 'Cancel'
$cancel.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $cancel
$f.Controls.Add($cancel)
$f.Add_Shown({ $f.Activate(); $tb.Select() })
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($tb.Text) }`
	cmd := HiddenCmd("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", script)
	cmd.Env = append(os.Environ(), "AMURAN_DLG_TITLE="+title, "AMURAN_DLG_PROMPT="+promptText)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\r\n")
}
