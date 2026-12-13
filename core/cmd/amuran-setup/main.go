package main

import (
	"crypto/sha256"
	"encoding/hex"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

//go:embed all:payload
var payloadFS embed.FS

//go:embed wizard.ps1
var setupWizardPS1 string

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	// CREATE_NO_WINDOW suppresses the PowerShell console without applying SW_HIDE to WinForms dialogs
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	return c
}

func normalizeRole(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "student":
		return "student"
	case "both":
		return "both"
	default:
		return "master"
	}
}

func shouldIncludeForRole(relSlash, role string) bool {
	if role == "both" {
		return true
	}
	if role == "master" {
		// Master-Only does not need Student Agent background endpoint
		return relSlash != "bin/amuran-agent.exe"
	}
	// Student-Only gets ONLY Student Endpoint, Import launcher, Uninstaller, assets, config, docs
	switch relSlash {
	case "AMURAN-Configurator.exe",
		"bin/amuran-master.exe",
		"bin/amuran-relay.exe",
		"bin/amuran-cli.exe",
		"ui/index.html",
		"ui/app.js",
		"ui/configurator.html",
		"ui/configurator.js":
		return false
	}
	return true
}

func stopRunningInstallProcesses(installDir string) {
	absDir, err := filepath.Abs(installDir)
	if err != nil {
		absDir = installDir
	}
	escapedDir := strings.ReplaceAll(absDir, "'", "''")
	psCmd := fmt.Sprintf(`Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith('%s', [System.StringComparison]::OrdinalIgnoreCase) -and $_.ProcessId -ne %d } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`,
		escapedDir, os.Getpid())
	_ = hiddenCmd("powershell", "-NoProfile", "-Command", psCmd).Run()
	time.Sleep(450 * time.Millisecond)
}

func writeFileRetry(target string, data []byte) error {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.WriteFile(target, data, 0755); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt == 2 {
			// On Windows, a recently exited process may linger slightly; moving aside clears the path
			_ = os.Remove(target + ".old")
			_ = os.Rename(target, target+".old")
		}
		time.Sleep(250 * time.Millisecond)
	}
	return lastErr
}

func installFiles(installDir, role string, noShortcut bool) error {
	role = normalizeRole(role)
	fmt.Println("================================================================")
	fmt.Println("               AMURAN MONITOR v3.1 - SETUP WIZARD")
	fmt.Println("                     Acting Developer: BK")
	fmt.Println("================================================================")
	fmt.Printf("Target Directory : %s\n", installDir)
	fmt.Printf("Selected Role    : %s\n", strings.ToUpper(role))
	fmt.Println("Security Suite   : RSA-4096 + ECDH P-256 + AES-256-GCM E2EE")
	fmt.Println("----------------------------------------------------------------")

	if err := os.MkdirAll(installDir, 0755); err != nil {
		return fmt.Errorf("failed to create install directory: %w", err)
	}
	stopRunningInstallProcesses(installDir)

	var hashes []string
	count := 0
	err := fs.WalkDir(payloadFS, "payload", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, "payload")
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if !d.IsDir() && !shouldIncludeForRole(relSlash, role) {
			return nil
		}
		target := filepath.Join(installDir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := payloadFS.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := writeFileRetry(target, data); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		hashes = append(hashes, fmt.Sprintf("%s  %s", hex.EncodeToString(sum[:]), relSlash))
		fmt.Printf("  [OK] %s\n", rel)
		count++
		return nil
	})
	if err != nil {
		return fmt.Errorf("installation failed: %w", err)
	}

	// Persist selected role so Student-Only stays strictly locked and Both enables Dual-Role controls
	cfgDir := filepath.Join(installDir, "config")
	_ = os.MkdirAll(cfgDir, 0755)
	roleBytes, _ := json.MarshalIndent(map[string]string{"role": role}, "", "  ")
	rolePath := filepath.Join(cfgDir, "install-role.json")
	if err := os.WriteFile(rolePath, append(roleBytes, '\n'), 0644); err != nil {
		return err
	}
	roleSum := sha256.Sum256(append(roleBytes, '\n'))
	hashes = append(hashes, fmt.Sprintf("%s  config/install-role.json", hex.EncodeToString(roleSum[:])))
	fmt.Println("  [OK] config/install-role.json")
	count++

	sort.Strings(hashes)
	sumPath := filepath.Join(installDir, "SHA256SUMS.txt")
	_ = os.WriteFile(sumPath, []byte(strings.Join(hashes, "\n")+"\n"), 0644)
	fmt.Println("  [OK] SHA256SUMS.txt")

	if !noShortcut {
		registerUninstall(installDir, role)
		createShortcuts(installDir, role)
	}

	fmt.Println("----------------------------------------------------------------")
	fmt.Printf("Installation Complete! (%d files installed)\n", count+1)
	return nil
}

func runWizardGUI(defaultDir, defaultRole string) error {
	tmpDir, err := os.MkdirTemp("", "amuran-setup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	icoBytes, _ := payloadFS.ReadFile("payload/ui/assets/amuran.ico")
	pngBytes, _ := payloadFS.ReadFile("payload/ui/assets/amuran-logo.png")
	icoPath := filepath.Join(tmpDir, "amuran.ico")
	pngPath := filepath.Join(tmpDir, "amuran-logo.png")
	if len(icoBytes) > 0 {
		_ = os.WriteFile(icoPath, icoBytes, 0644)
	}
	if len(pngBytes) > 0 {
		_ = os.WriteFile(pngPath, pngBytes, 0644)
	}

	selfExe, err := os.Executable()
	if err != nil {
		return err
	}

	psScript := filepath.Join(tmpDir, "wizard.ps1")
	_ = os.WriteFile(psScript, []byte(setupWizardPS1), 0600)

	cmd := hiddenCmd("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", psScript)
	cmd.Env = append(os.Environ(),
		"AMURAN_SETUP_EXE="+selfExe,
		"AMURAN_DEFAULT_DIR="+defaultDir,
		"AMURAN_DEFAULT_ROLE="+normalizeRole(defaultRole),
		"AMURAN_ICON_PATH="+icoPath,
		"AMURAN_LOGO_PATH="+pngPath,
	)
	return cmd.Run()
}

func main() {
	defaultDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "AMURAN Monitor")
	if os.Getenv("LOCALAPPDATA") == "" {
		home, _ := os.UserHomeDir()
		defaultDir = filepath.Join(home, "AMURAN Monitor")
	}

	installDir := flag.String("dir", "", "Installation directory (triggers silent/CLI mode when -quiet is set)")
	role := flag.String("role", "master", "PC installation role: student | master | both")
	noShortcut := flag.Bool("no-shortcut", false, "Skip Desktop/StartMenu shortcuts and registry registration")
	quiet := flag.Bool("quiet", false, "Run headless silent installation without GUI Wizard")
	flag.Parse()

	if *quiet {
		target := *installDir
		if target == "" {
			target = defaultDir
		}
		if err := installFiles(target, *role, *noShortcut); err != nil {
			log.Fatal(err)
		}
		return
	}

	startDir := *installDir
	if startDir == "" {
		startDir = defaultDir
	}
	if err := runWizardGUI(startDir, *role); err != nil {
		// Fallback to console install if WinForms cannot open
		if err2 := installFiles(startDir, *role, *noShortcut); err2 != nil {
			log.Fatal(err2)
		}
	}
}

func registerUninstall(installDir, role string) {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AMURANMonitor`
	ico := filepath.Join(installDir, "ui", "assets", "amuran.ico")
	uninst := filepath.Join(installDir, "amuran-uninstall.exe")

	displayName := "AMURAN Monitor"
	if role == "student" {
		displayName = "AMURAN Monitor (Student PC)"
	} else if role == "both" {
		displayName = "AMURAN Monitor (Master + Student)"
	}

	entries := [][3]string{
		{"DisplayName", "REG_SZ", displayName},
		{"DisplayVersion", "REG_SZ", "3.1.0"},
		{"Publisher", "REG_SZ", "BK"},
		{"InstallLocation", "REG_SZ", installDir},
		{"DisplayIcon", "REG_SZ", ico},
		{"UninstallString", "REG_SZ", fmt.Sprintf(`"%s"`, uninst)},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
	}
	for _, e := range entries {
		_ = hiddenCmd("reg", "add", key, "/v", e[0], "/t", e[1], "/d", e[2], "/f").Run()
	}
	fmt.Println("  [OK] Registered in Windows Apps & Features (Publisher: BK)")
}

func createShortcuts(installDir, role string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	desktop := filepath.Join(home, "Desktop")
	ico := filepath.Join(installDir, "ui", "assets", "amuran.ico")
	cfgIco := filepath.Join(installDir, "ui", "assets", "amuran-configurator.ico")
	if _, err := os.Stat(cfgIco); err != nil {
		cfgIco = ico
	}
	launcher := filepath.Join(installDir, "AMURAN-Monitor.exe")
	configurator := filepath.Join(installDir, "AMURAN-Configurator.exe")
	uninst := filepath.Join(installDir, "amuran-uninstall.exe")

	guideSrc := filepath.Join(installDir, "docs", "AMURAN-Monitor-Guide.txt")
	if role != "student" {
		if b, err := os.ReadFile(guideSrc); err == nil {
			_ = os.WriteFile(filepath.Join(desktop, "AMURAN-Monitor-Guide.txt"), b, 0644)
			fmt.Println("  [OK] Copied AMURAN-Monitor-Guide.txt to Desktop")
		}
	}

	makeLnk := func(lnk, target, iconPath string) {
		ps := fmt.Sprintf(
			`$s=(New-Object -COM WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s';$s.Save()`,
			strings.ReplaceAll(lnk, "'", "''"),
			strings.ReplaceAll(target, "'", "''"),
			strings.ReplaceAll(installDir, "'", "''"),
			strings.ReplaceAll(iconPath, "'", "''"),
		)
		_ = hiddenCmd("powershell", "-NoProfile", "-Command", ps).Run()
	}

	if _, err := os.Stat(desktop); err == nil {
		if role == "student" {
			// Do not clutter Student Desktop with shortcuts; clean up legacy shortcut if upgrading
			_ = os.Remove(filepath.Join(desktop, "AMURAN Student.lnk"))
			_ = os.Remove(filepath.Join(desktop, "AMURAN-Monitor-Guide.txt"))
			fmt.Println("  [OK] Student role: skipped Desktop icon (background startup + Start Menu only)")
		} else {
			makeLnk(filepath.Join(desktop, "AMURAN Monitor.lnk"), launcher, ico)
			makeLnk(filepath.Join(desktop, "AMURAN Configurator.lnk"), configurator, cfgIco)
			fmt.Println("  [OK] Created Desktop shortcuts (with AMURAN icons)")
		}
	}

	if appData := os.Getenv("APPDATA"); appData != "" {
		smDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AMURAN Monitor")
		_ = os.MkdirAll(smDir, 0755)
		if role == "student" {
			makeLnk(filepath.Join(smDir, "AMURAN Student.lnk"), launcher, ico)
		} else {
			makeLnk(filepath.Join(smDir, "AMURAN Monitor.lnk"), launcher, ico)
			makeLnk(filepath.Join(smDir, "AMURAN Configurator.lnk"), configurator, cfgIco)
		}
		makeLnk(filepath.Join(smDir, "Uninstall AMURAN Monitor.lnk"), uninst, ico)
		fmt.Println("  [OK] Created Start Menu shortcuts")
	}
}
