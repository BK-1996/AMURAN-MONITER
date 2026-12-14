package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"amuran-monitor/pkg/crypto"
	"amuran-monitor/pkg/win32"
)

//go:embed uninstall_wizard.ps1
var uninstallWizardPS1 string

type uninstallAgentConfig struct {
	AuthorizedMasters []crypto.AuthorizedMaster `json:"authorized_masters"`
	AdminHashB64      string                    `json:"admin_hash_b64"`
	MasterStopped     bool                      `json:"master_stopped"`
}

func readInstalledRole(installDir string) string {
	p := filepath.Join(installDir, "config", "install-role.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	var doc struct {
		Role string `json:"role"`
	}
	if json.Unmarshal(b, &doc) == nil {
		return strings.ToLower(strings.TrimSpace(doc.Role))
	}
	return ""
}

func defaultAgentConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "agent-config.json"
	}
	return filepath.Join(home, ".amuran-monitor", "agent-config.json")
}

func requestAgentPermission(agentURL, password string) (approved, offline, hasPassword, allowFallback bool, via, msg string, reachable bool) {
	healthClient := &http.Client{Timeout: 1500 * time.Millisecond}
	hr, err := healthClient.Get(strings.TrimRight(agentURL, "/") + "/health")
	if err != nil {
		return false, true, false, false, "", err.Error(), false
	}
	var h struct {
		AuthorizedCount int `json:"authorized_count"`
	}
	_ = json.NewDecoder(hr.Body).Decode(&h)
	_ = hr.Body.Close()
	if h.AuthorizedCount == 0 {
		return true, false, false, false, "unmanaged", "no master keys configured", true
	}

	reqBody, _ := json.Marshal(map[string]string{
		"action":   "uninstall",
		"password": password,
		"reason":   "Student launched AMURAN Uninstaller",
	})
	permClient := &http.Client{Timeout: 60 * time.Second}
	pr, err := permClient.Post(strings.TrimRight(agentURL, "/")+"/request-permission", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return false, true, false, false, "", err.Error(), false
	}
	defer pr.Body.Close()
	var res struct {
		Approved              bool   `json:"approved"`
		Offline               bool   `json:"offline"`
		HasPassword           bool   `json:"has_password"`
		AllowPasswordFallback bool   `json:"allow_password_fallback"`
		Via                   string `json:"via"`
		Message               string `json:"message"`
		Error                 string `json:"error"`
	}
	_ = json.NewDecoder(pr.Body).Decode(&res)
	if res.Approved {
		return true, false, res.HasPassword, res.AllowPasswordFallback, res.Via, res.Message, true
	}
	return false, res.Offline, res.HasPassword, res.AllowPasswordFallback, res.Via, res.Error, true
}

func verifyMasterPermission(agentURL, cfgFile, password string, quiet bool) error {
	approved, offline, hasPassword, allowFallback, via, msg, reachable := requestAgentPermission(agentURL, password)
	if reachable {
		if approved {
			fmt.Printf("  [+] Master permission granted (%s): %s\n", via, msg)
			return nil
		}
		if hasPassword && (offline || allowFallback) && password == "" && !quiet {
			promptMsg := "Master is offline. Enter the Master Password to authorize uninstall:"
			if !offline {
				promptMsg = "Master did not respond in time. Enter the Master Password to authorize uninstall:"
			}
			entered := win32.PromptPassword("AMURAN Monitor — Master Permission Required", promptMsg)
			if entered != "" {
				approved2, _, _, _, via2, msg2, _ := requestAgentPermission(agentURL, entered)
				if approved2 {
					fmt.Printf("  [+] Master permission granted (%s): %s\n", via2, msg2)
					return nil
				}
				return fmt.Errorf(msg2)
			}
		}
		if msg == "" {
			if offline && !hasPassword {
				msg = "Master is offline and no Master Password was configured on this key. Open AMURAN Master on PC or Android so this Student PC connects, then retry Uninstall."
			} else {
				msg = "Master permission required to uninstall AMURAN Monitor"
			}
		}
		return fmt.Errorf(msg)
	}

	// Agent not currently listening; inspect disk config so closing/killing agent doesn't bypass protection
	raw, err := os.ReadFile(cfgFile)
	if err != nil {
		return nil // Fresh or unconfigured install
	}
	var cfg uninstallAgentConfig
	if json.Unmarshal(raw, &cfg) != nil {
		return nil
	}
	if cfg.MasterStopped || len(cfg.AuthorizedMasters) == 0 {
		return nil
	}
	if cfg.AdminHashB64 != "" {
		pw := password
		if pw == "" && !quiet {
			pw = win32.PromptPassword("AMURAN Monitor — Master Password Required",
				"Student Agent is stopped. Enter the Master Password to authorize uninstall:")
		}
		if pw != "" && crypto.VerifyPassword(pw, cfg.AdminHashB64) {
			fmt.Println("  [+] Offline Master Password verified.")
			return nil
		}
		return fmt.Errorf("invalid or missing Master Password; uninstall refused")
	}
	return fmt.Errorf("student protection active (no Master Password configured on this key); start AMURAN Student Agent and obtain live Master approval from PC or Android")
}

func launchUninstallGUI(selfExe, installDir, role string) error {
	tmpDir := filepath.Join(os.TempDir(), fmt.Sprintf("amuran-uninst-%d", os.Getpid()))
	_ = os.MkdirAll(tmpDir, 0755)
	icoSrc := filepath.Join(installDir, "ui", "assets", "amuran.ico")
	logoSrc := filepath.Join(installDir, "ui", "assets", "amuran-logo.png")
	psScript := filepath.Join(tmpDir, "uninstall_wizard.ps1")
	if err := os.WriteFile(psScript, []byte(uninstallWizardPS1), 0600); err != nil {
		return err
	}
	c := exec.Command("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", psScript)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	c.Env = append(os.Environ(),
		"AMURAN_UNINSTALL_EXE="+selfExe,
		"AMURAN_INSTALL_DIR="+installDir,
		"AMURAN_INSTALL_ROLE="+role,
		"AMURAN_ICON_PATH="+icoSrc,
		"AMURAN_LOGO_PATH="+logoSrc,
	)
	return c.Run()
}

func main() {
	quiet := flag.Bool("quiet", false, "Skip confirmation/GUI wizard and password prompt (for headless automation)")
	noConfirm := flag.Bool("no-confirm", false, "Skip GUI/console confirmation (launched from Uninstaller UI)")
	password := flag.String("password", "", "Master Import/Admin Password to authorize Student uninstall")
	agentURL := flag.String("agent-url", "http://127.0.0.1:12100", "Local AMURAN Student Agent URL")
	cfgPath := flag.String("config", defaultAgentConfigPath(), "Path to agent-config.json")
	flag.Parse()

	self, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	installDir := filepath.Dir(self)
	role := readInstalledRole(installDir)

	if !*quiet && !*noConfirm {
		if err := launchUninstallGUI(self, installDir, role); err == nil {
			return
		}
		fmt.Println("====================================================")
		fmt.Println("        AMURAN Monitor v3.1 - Uninstaller (by BK)")
		fmt.Println("====================================================")
		fmt.Printf("Install directory: %s\n\n", installDir)
		fmt.Print("Are you sure you want to completely remove AMURAN Monitor? [y/N]: ")
		var ans string
		_, _ = fmt.Scanln(&ans)
		ans = strings.ToLower(strings.TrimSpace(ans))
		if ans != "y" && ans != "yes" {
			fmt.Println("Uninstall cancelled.")
			return
		}
	}

	if role == "master" || role == "both" {
		fmt.Printf("  [+] %s installation detected; no Master permission required to uninstall.\n", strings.ToUpper(role))
	} else {
		fmt.Println("  [*] Checking Master permission guard...")
		if err := verifyMasterPermission(*agentURL, *cfgPath, *password, *quiet); err != nil {
			fmt.Printf("\n  [BLOCKED] Uninstall refused: %v\n", err)
			if !*quiet && !*noConfirm {
				win32.ShowTextMessage("AMURAN Monitor — Uninstall Blocked", "Master permission is required to uninstall AMURAN Monitor.\n\nDetails: "+err.Error())
			}
			os.Exit(2)
		}
	}

	// 1. Remove Windows startup Run key and scheduled tasks if non-master (or full cleanup if present)
	if role != "master" {
		_ = win32.RemoveStartupRunKey("AMURANAgent")
		_ = win32.RemoveStartupRunKey("AMURANAgentGuardian")
		_ = win32.RemoveKeepAliveTask("AMURANStudentKeepAlive")
		_ = win32.RemoveKeepAliveTask("AMURANMonitorAgent")
	}

	// 2. Stop running AMURAN processes belonging to this installation (avoid touching other directories during tests)
	if *agentURL == "http://127.0.0.1:12100" {
		procs := []string{"amuran-master.exe", "amuran-relay.exe", "AMURAN-Monitor.exe", "AMURAN-Configurator.exe"}
		if role != "master" {
			procs = append(procs, "amuran-agent.exe")
		}
		for _, proc := range procs {
			_ = win32.HiddenCmd("taskkill", "/F", "/IM", proc).Run()
		}
	} else {
		time.Sleep(700 * time.Millisecond)
		escapedDir := strings.ReplaceAll(installDir, "'", "''")
		stopLocalPS := fmt.Sprintf(`Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith('%s', [System.StringComparison]::OrdinalIgnoreCase) -and $_.ProcessId -ne %d } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`,
			escapedDir, os.Getpid())
		_ = win32.HiddenCmd("powershell", "-NoProfile", "-Command", stopLocalPS).Run()
		time.Sleep(250 * time.Millisecond)
	}
	if role != "master" {
		_ = os.Remove(*cfgPath)
		_ = os.Remove(filepath.Join(filepath.Dir(*cfgPath), "enrolled-key.amuranauth"))
	}
	fmt.Println("  [-] Stopped background AMURAN services & removed startup registration")

	// 3. Remove Desktop & Start Menu shortcuts
	home, _ := os.UserHomeDir()
	if home != "" {
		desktop := filepath.Join(home, "Desktop")
		_ = os.Remove(filepath.Join(desktop, "AMURAN Monitor.lnk"))
		_ = os.Remove(filepath.Join(desktop, "AMURAN Configurator.lnk"))
		_ = os.Remove(filepath.Join(desktop, "AMURAN Student.lnk"))
		_ = os.Remove(filepath.Join(desktop, "AMURAN-Monitor-Guide.txt"))
	}
	appData := os.Getenv("APPDATA")
	if appData != "" {
		_ = os.RemoveAll(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AMURAN Monitor"))
	}
	fmt.Println("  [-] Removed Desktop & Start Menu shortcuts")

	// 4. Remove Windows Apps & Features registry key
	_ = win32.HiddenCmd("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AMURANMonitor`, "/f").Run()
	fmt.Println("  [-] Unregistered from Windows Apps & Features")

	// 5. Clean up contents inside installDir, then schedule self-delete of installDir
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
