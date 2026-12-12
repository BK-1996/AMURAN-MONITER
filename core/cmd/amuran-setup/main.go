package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed all:payload
var payloadFS embed.FS

func main() {
	defaultDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "AMURAN Monitor")
	if os.Getenv("LOCALAPPDATA") == "" {
		home, _ := os.UserHomeDir()
		defaultDir = filepath.Join(home, "AMURAN Monitor")
	}

	installDir := flag.String("dir", defaultDir, "Installation directory")
	noShortcut := flag.Bool("no-shortcut", false, "Skip Desktop/StartMenu shortcuts and registry registration")
	noPause := flag.Bool("quiet", false, "Do not wait for Enter at the end")
	flag.Parse()

	fmt.Println("================================================================")
	fmt.Println("               AMURAN MONITOR v2.0 - SETUP WIZARD")
	fmt.Println("                     Acting Developer: BK")
	fmt.Println("================================================================")
	fmt.Printf("Target Directory : %s\n", *installDir)
	fmt.Println("Security Suite   : RSA-4096 + ECDH P-256 + AES-256-GCM E2EE")
	fmt.Println("----------------------------------------------------------------")

	if err := os.MkdirAll(*installDir, 0755); err != nil {
		log.Fatalf("Failed to create install directory: %v", err)
	}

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
		target := filepath.Join(*installDir, filepath.FromSlash(rel))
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
		if err := os.WriteFile(target, data, 0755); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		hashes = append(hashes, fmt.Sprintf("%s  %s", hex.EncodeToString(sum[:]), filepath.ToSlash(rel)))
		fmt.Printf("  [OK] %s\n", rel)
		count++
		return nil
	})
	if err != nil {
		log.Fatalf("Installation failed: %v", err)
	}

	sort.Strings(hashes)
	sumPath := filepath.Join(*installDir, "SHA256SUMS.txt")
	_ = os.WriteFile(sumPath, []byte(strings.Join(hashes, "\n")+"\n"), 0644)
	fmt.Println("  [OK] SHA256SUMS.txt")

	if !*noShortcut {
		registerUninstall(*installDir)
		createShortcuts(*installDir)
	}

	fmt.Println("----------------------------------------------------------------")
	fmt.Printf("Installation Complete! (%d files installed)\n\n", count+1)
	fmt.Println("Quick Start:")
	fmt.Println("  1. Double-click 'AMURAN Monitor' on your Desktop.")
	fmt.Println("  2. Read 'AMURAN-Monitor-Guide.txt' on your Desktop for simple steps.")
	fmt.Println("  3. To uninstall anytime, use Windows Settings > Apps or run amuran-uninstall.exe.")
	if !*noPause {
		fmt.Print("\nPress Enter to finish...")
		_, _ = fmt.Scanln()
	}
}

func registerUninstall(installDir string) {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AMURANMonitor`
	ico := filepath.Join(installDir, "ui", "assets", "amuran.ico")
	uninst := filepath.Join(installDir, "amuran-uninstall.exe")

	entries := [][3]string{
		{"DisplayName", "REG_SZ", "AMURAN Monitor"},
		{"DisplayVersion", "REG_SZ", "2.0.0"},
		{"Publisher", "REG_SZ", "BK"},
		{"InstallLocation", "REG_SZ", installDir},
		{"DisplayIcon", "REG_SZ", ico},
		{"UninstallString", "REG_SZ", fmt.Sprintf(`"%s"`, uninst)},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
	}
	for _, e := range entries {
		_ = exec.Command("reg", "add", key, "/v", e[0], "/t", e[1], "/d", e[2], "/f").Run()
	}
	fmt.Println("  [OK] Registered in Windows Apps & Features (Publisher: BK)")
}

func createShortcuts(installDir string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	desktop := filepath.Join(home, "Desktop")
	ico := filepath.Join(installDir, "ui", "assets", "amuran.ico")
	launcher := filepath.Join(installDir, "AMURAN-Monitor.exe")
	uninst := filepath.Join(installDir, "amuran-uninstall.exe")

	// Copy guide to Desktop
	guideSrc := filepath.Join(installDir, "docs", "AMURAN-Monitor-Guide.txt")
	if b, err := os.ReadFile(guideSrc); err == nil {
		_ = os.WriteFile(filepath.Join(desktop, "AMURAN-Monitor-Guide.txt"), b, 0644)
		fmt.Println("  [OK] Copied AMURAN-Monitor-Guide.txt to Desktop")
	}

	makeLnk := func(lnk, target string) {
		ps := fmt.Sprintf(
			`$s=(New-Object -COM WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s';$s.Save()`,
			strings.ReplaceAll(lnk, "'", "''"),
			strings.ReplaceAll(target, "'", "''"),
			strings.ReplaceAll(installDir, "'", "''"),
			strings.ReplaceAll(ico, "'", "''"),
		)
		_ = exec.Command("powershell", "-NoProfile", "-Command", ps).Run()
	}

	if _, err := os.Stat(desktop); err == nil {
		makeLnk(filepath.Join(desktop, "AMURAN Monitor.lnk"), launcher)
		fmt.Println("  [OK] Created Desktop shortcut (with AMURAN icon)")
	}

	if appData := os.Getenv("APPDATA"); appData != "" {
		smDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AMURAN Monitor")
		_ = os.MkdirAll(smDir, 0755)
		makeLnk(filepath.Join(smDir, "AMURAN Monitor.lnk"), launcher)
		makeLnk(filepath.Join(smDir, "Uninstall AMURAN Monitor.lnk"), uninst)
		fmt.Println("  [OK] Created Start Menu shortcuts")
	}
}
