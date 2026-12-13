//go:build windows

package win32

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

func DetectTailscale() (installed bool, exePath string, ip string) {
	candidates := []string{
		`C:\Program Files\Tailscale\tailscale.exe`,
		`C:\Program Files (x86)\Tailscale\tailscale.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			exePath = c
			break
		}
	}
	if exePath == "" {
		if p, err := exec.LookPath("tailscale"); err == nil {
			exePath = p
		}
	}
	if exePath == "" {
		return false, "", ""
	}
	out, err := HiddenCmd(exePath, "ip", "-4").Output()
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "100.") {
				ip = line
				break
			}
		}
	}
	return true, exePath, ip
}

func DetectCloudflared() (installed bool, exePath string) {
	candidates := []string{
		`C:\Program Files (x86)\cloudflared\cloudflared.exe`,
		`C:\Program Files\cloudflared\cloudflared.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return true, c
		}
	}
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return true, p
	}
	return false, ""
}

// InstallWingetPackage installs an official signed package ONLY after explicit user permission.
func InstallWingetPackage(pkgID string) (string, error) {
	out, err := HiddenCmd("winget", "install", "--id", pkgID, "--exact", "--silent",
		"--accept-source-agreements", "--accept-package-agreements").CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func OpenAMURANFirewallPorts() {
	ps := `New-NetFirewallRule -DisplayName "AMURAN Relay (TCP 8443)" -Direction Inbound -Protocol TCP -LocalPort 8443 -Profile Any -Action Allow -ErrorAction SilentlyContinue | Out-Null; ` +
		`New-NetFirewallRule -DisplayName "AMURAN Student (TCP 12100)" -Direction Inbound -Protocol TCP -LocalPort 12100 -Profile Any -Action Allow -ErrorAction SilentlyContinue | Out-Null; ` +
		`New-NetFirewallRule -DisplayName "AMURAN Discovery (UDP 12101)" -Direction Inbound -Protocol UDP -LocalPort 12101 -Profile Any -Action Allow -ErrorAction SilentlyContinue | Out-Null`
	_ = HiddenCmd("powershell", "-NoProfile", "-Command", ps).Run()
}

var urlRegex = regexp.MustCompile(`https://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)

// EnsureTailscaleConnected brings Tailscale online cleanly (opening official auth URL in browser if login is required).
func EnsureTailscaleConnected(exePath string) (ip string, loginURL string, err error) {
	OpenAMURANFirewallPorts()
	_, foundExe, curIP := DetectTailscale()
	if exePath == "" {
		exePath = foundExe
	}
	if exePath == "" {
		return "", "", fmt.Errorf("tailscale.exe not found")
	}
	if curIP != "" {
		return curIP, "", nil
	}
	// Trigger tailscale up with short timeout so any interactive Tailscale login URL surfaces cleanly
	out, upErr := HiddenCmd(exePath, "up", "--timeout=4s").CombinedOutput()
	txt := string(out)
	if m := urlRegex.FindString(txt); m != "" {
		loginURL = m
		_ = OpenURL(loginURL)
	}
	// Check briefly if already authorized silently
	for i := 0; i < 6; i++ {
		_, _, ip2 := DetectTailscale()
		if ip2 != "" {
			return ip2, loginURL, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	if loginURL != "" {
		return "", loginURL, nil
	}
	if upErr != nil {
		return "", "", fmt.Errorf("%v: %s", upErr, strings.TrimSpace(txt))
	}
	return "", "", nil
}

func GetActiveCloudflaredURL(metricsPort int) string {
	if metricsPort <= 0 {
		metricsPort = 20241
	}
	cl := &http.Client{Timeout: 800 * time.Millisecond}
	rdy, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/ready", metricsPort))
	if err != nil {
		return ""
	}
	_ = rdy.Body.Close()
	if rdy.StatusCode != 200 {
		return ""
	}
	qt, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/quicktunnel", metricsPort))
	if err != nil {
		return ""
	}
	defer qt.Body.Close()
	var res struct {
		Hostname string `json:"hostname"`
	}
	if json.NewDecoder(qt.Body).Decode(&res) == nil && res.Hostname != "" {
		return "wss://" + res.Hostname
	}
	return ""
}

// StartCloudflaredTunnel starts an HTTP/2 Quick Tunnel pointing to local targetPort and returns wss://... once ready.
func StartCloudflaredTunnel(exePath string, metricsPort, targetPort int) (string, error) {
	if metricsPort <= 0 {
		metricsPort = 20241
	}
	if existing := GetActiveCloudflaredURL(metricsPort); existing != "" {
		return existing, nil
	}
	if exePath == "" {
		_, exePath = DetectCloudflared()
	}
	if exePath == "" {
		return "", fmt.Errorf("cloudflared.exe not found")
	}
	_ = HiddenCmd("taskkill", "/F", "/IM", filepath.Base(exePath)).Run()
	time.Sleep(300 * time.Millisecond)

	cmd := exec.Command(
		exePath,
		"tunnel", "--no-autoupdate", "--protocol", "http2", "--edge-ip-version", "4",
		"--metrics", fmt.Sprintf("127.0.0.1:%d", metricsPort),
		"--url", fmt.Sprintf("http://127.0.0.1:%d", targetPort),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000200} // CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return "", err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.Now().Add(22 * time.Second)
	for time.Now().Before(deadline) {
		if u := GetActiveCloudflaredURL(metricsPort); u != "" {
			return u, nil
		}
		select {
		case err := <-exited:
			return "", fmt.Errorf("cloudflared exited early (%v) — network may block Cloudflare Edge; use Tailscale instead", err)
		case <-time.After(450 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("cloudflared did not reach ready=200 within 22s (your Wi-Fi/firewall may block Cloudflare; try Tailscale instead)")
}
