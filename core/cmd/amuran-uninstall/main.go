package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	quiet := flag.Bool("quiet", false, "Uninstall without interactive prompt")
	flag.Parse()

	self, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	installDir := filepath.Dir(self)

	fmt.Println("====================================================")
	fmt.Println("        AMURAN Monitor - Uninstaller (by BK)")
	fmt.Println("====================================================")
	fmt.Printf("Install directory: %s\n\n", installDir)

	if !*quiet {
		fmt.Print("Are you sure you want to completely remove AMURAN Monitor? [y/N]: ")
		var ans string
		_, _ = fmt.Scanln(&ans)
		ans = strings.ToLower(strings.TrimSpace(ans))
		if ans != "y" && ans != "yes" {
			fmt.Println("Uninstall cancelled.")
			return
		}
	}

	// 1. Stop running AMURAN processes
	for _, proc := range []string{"amuran-master.exe", "amuran-agent.exe", "amuran-relay.exe", "AMURAN-Monitor.exe"} {
		_ = exec.Command("taskkill", "/F", "/IM", proc).Run()
	}
	fmt.Println("  [-] Stopped background AMURAN services")

	// 2. Remove Desktop & Start Menu shortcuts
	home, _ := os.UserHomeDir()
	if home != "" {
		desktop := filepath.Join(home, "Desktop")
		_ = os.Remove(filepath.Join(desktop, "AMURAN Monitor.lnk"))
		_ = os.Remove(filepath.Join(desktop, "AMURAN-Monitor-Guide.txt"))
	}
	appData := os.Getenv("APPDATA")
	if appData != "" {
		_ = os.RemoveAll(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AMURAN Monitor"))
	}
	fmt.Println("  [-] Removed Desktop & Start Menu shortcuts")

	// 3. Remove Windows Apps & Features registry key
	_ = exec.Command("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AMURANMonitor`, "/f").Run()
	fmt.Println("  [-] Unregistered from Windows Apps & Features")

	// 4. Clean up contents inside installDir, then schedule self-delete of installDir
	entries, _ := os.ReadDir(installDir)
	for _, e := range entries {
		p := filepath.Join(installDir, e.Name())
		if strings.EqualFold(p, self) {
			continue
		}
		_ = os.RemoveAll(p)
	}
	// Deferred self-deletion of remaining directory (run from Temp so no handle locks installDir)
	psCmd := fmt.Sprintf(`Start-Sleep -Seconds 2; Remove-Item -Recurse -Force -LiteralPath '%s' -ErrorAction SilentlyContinue`,
		strings.ReplaceAll(installDir, "'", "''"))
	c := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psCmd)
	c.Dir = os.TempDir()
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := c.Start(); err != nil {
		fmt.Printf("  [!] Cleanup helper warning: %v\n", err)
	}

	fmt.Println("\nAMURAN Monitor has been uninstalled cleanly.")
}
