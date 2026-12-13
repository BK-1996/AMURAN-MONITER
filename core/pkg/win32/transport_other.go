//go:build !windows

package win32

import "fmt"

func DetectTailscale() (installed bool, exePath string, ip string) { return false, "", "" }
func DetectCloudflared() (installed bool, exePath string)          { return false, "" }
func InstallWingetPackage(pkgID string) (string, error) {
	return "", fmt.Errorf("winget only supported on Windows")
}
func OpenAMURANFirewallPorts() {}
func EnsureTailscaleConnected(exePath string) (string, string, error) {
	return "", "", fmt.Errorf("tailscale automation only supported on Windows")
}
func GetActiveCloudflaredURL(metricsPort int) string { return "" }
func StartCloudflaredTunnel(exePath string, metricsPort, targetPort int) (string, error) {
	return "", fmt.Errorf("cloudflared automation only supported on Windows")
}
