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

func main() {
	self, err := os.Executable()
	if err != nil {
		self = "."
	}
	baseDir := filepath.Dir(self)
	binDir := filepath.Join(baseDir, "bin")
	uiDir := filepath.Join(baseDir, "ui")

	fmt.Println("AMURAN Monitor v2.0 (Developer: BK)")

	// Single-instance check for Master UI
	masterPort, masterRunning := findFreePort(8080, isAmuranMasterRunning)
	if masterRunning {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", fmt.Sprintf("http://127.0.0.1:%d", masterPort)).Start()
		return
	}

	// Start Relay if not running
	relayPort, relayRunning := findFreePort(8443, isAmuranRelayRunning)
	if !relayRunning {
		relayExe := filepath.Join(binDir, "amuran-relay.exe")
		if err := startHidden(relayExe, "-listen", fmt.Sprintf(":%d", relayPort)); err != nil {
			fmt.Printf("Warning: could not start relay: %v\n", err)
		}
	}

	masterExe := filepath.Join(binDir, "amuran-master.exe")
	if err := startHidden(masterExe, "-listen", fmt.Sprintf(":%d", masterPort), "-ui-dir", uiDir); err != nil {
		fmt.Printf("Error starting AMURAN Master: %v\n", err)
		time.Sleep(3 * time.Second)
		os.Exit(1)
	}

	for i := 0; i < 25; i++ {
		if portOpen(fmt.Sprintf("127.0.0.1:%d", masterPort)) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", fmt.Sprintf("http://127.0.0.1:%d", masterPort)).Start()
}
