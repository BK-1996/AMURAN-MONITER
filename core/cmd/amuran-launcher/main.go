package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"amuran-monitor/pkg/win32"
)

func portOpen(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func isAmuranMasterRunning(port int) bool {
	cl := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var m map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return false
	}
	p, _ := m["product"].(string)
	return p == "AMURAN Monitor"
}

func isAmuranRelayRunning(port int) bool {
	cl := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var m map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return false
	}
	p, _ := m["product"].(string)
	return p == "AMURAN Monitor Relay"
}

func findFreePort(preferred int, checkSelf func(int) bool) (port int, alreadyRunning bool) {
	if !portOpen(fmt.Sprintf("127.0.0.1:%d", preferred)) {
		return preferred, false
	}
	if checkSelf(preferred) {
		return preferred, true
	}
	for p := preferred + 10; p < preferred+30; p++ {
		if !portOpen(fmt.Sprintf("127.0.0.1:%d", p)) {
			return p, false
		}
		if checkSelf(p) {
			return p, true
		}
	}
	return preferred, false
}

func startHidden(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Start()
}

func readInstallRole(baseDir string) string {
	rolePath := filepath.Join(baseDir, "config", "install-role.json")
	if b, err := os.ReadFile(rolePath); err == nil {
		var doc struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(b, &doc) == nil && (doc.Role == "student" || doc.Role == "master" || doc.Role == "both") {
			return doc.Role
		}
	}
	return "master"
}

func openBrowser(urlStr string) {
	_ = win32.OpenDesktopAppWindow(urlStr, "master", 1360, 860)
}

func main() {
	self, err := os.Executable()
	if err != nil {
		self = "."
	}
	baseDir := filepath.Dir(self)
	binDir := filepath.Join(baseDir, "bin")
	uiDir := filepath.Join(baseDir, "ui")
	role := readInstallRole(baseDir)

	// Student-Only installations launch ONLY the background Agent and Key Import page (no Master/Configurator UI)
	if role == "student" {
		if !portOpen("127.0.0.1:12100") {
			agentExe := filepath.Join(binDir, "amuran-agent.exe")
			if err := startHidden(agentExe, "--background", "--no-prompt", "--role", "student"); err != nil {
				os.Exit(1)
			}
			for i := 0; i < 25; i++ {
				if portOpen("127.0.0.1:12100") {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
		}
		_ = win32.OpenDesktopAppWindow("http://127.0.0.1:12100/", "student", 580, 520)
		return
	}

	if role == "both" && !portOpen("127.0.0.1:12100") {
		agentExe := filepath.Join(binDir, "amuran-agent.exe")
		_ = startHidden(agentExe, "--background", "--no-prompt", "--role", "both")
	}

	// Single-instance check for Master UI
	masterPort, masterRunning := findFreePort(8080, isAmuranMasterRunning)
	if masterRunning {
		openBrowser(fmt.Sprintf("http://127.0.0.1:%d", masterPort))
		return
	}

	// Start Relay if not running
	relayPort, relayRunning := findFreePort(8443, isAmuranRelayRunning)
	if !relayRunning {
		relayExe := filepath.Join(binDir, "amuran-relay.exe")
		_ = startHidden(relayExe, "-listen", fmt.Sprintf(":%d", relayPort))
	}

	masterExe := filepath.Join(binDir, "amuran-master.exe")
	if err := startHidden(masterExe, "-listen", fmt.Sprintf(":%d", masterPort), "-ui-dir", uiDir); err != nil {
		os.Exit(1)
	}

	for i := 0; i < 25; i++ {
		if portOpen(fmt.Sprintf("127.0.0.1:%d", masterPort)) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	openBrowser(fmt.Sprintf("http://127.0.0.1:%d", masterPort))
}
