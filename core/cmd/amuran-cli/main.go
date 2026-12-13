package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"

	"amuran-monitor/pkg/crypto"
	"amuran-monitor/pkg/protocol"
)

func usage() {
	fmt.Println(`amuran-cli (AMURAN Monitor CLI - Developed by BK)

Modules:
  authkeys create <name>                  Create new 4096-bit RSA key pair
  authkeys list                           List installed authentication keys
  authkeys import <name> <pem-file>       Import Veyon/AMURAN private or public PEM key
  authkeys import-system [dir]            Import all keys from C:\ProgramData\Veyon\keys
  authkeys export <name> <private|public> <out-file>
  authkeys extract <name>                 Extract public key from private key
  authkeys delete <name> [private|public|both]
  doc create <key-name> <relay-url> <out.amuranauth> [location] [-password pw] [-mode auto|lan_only] [-transport auto|tailscale|cloudflare] [-veyon]
  doc inspect <file.amuranauth> [-password pw]   Inspect an .amuranauth or .veyonauth document
  feature list                            List all Veyon-compatible Feature UIDs
  power on <mac>                          Send Wake-on-LAN magic packet`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	ks := crypto.NewKeyStore(crypto.DefaultKeyStoreDir())
	mod := os.Args[1]

	switch mod {
	case "authkeys":
		if len(os.Args) < 3 {
			usage()
			os.Exit(1)
		}
		cmd := os.Args[2]
		switch cmd {
		case "create":
			if len(os.Args) < 4 {
				fatalf("usage: authkeys create <name>")
			}
			priv, pub, err := ks.GenerateKeyPair(os.Args[3])
			must(err)
			fmt.Printf("Created 4096-bit RSA key pair %q\n  Private: %s\n  Public:  %s\n  SHA-256: %s\n",
				priv.Name, priv.Path, pub.Path, priv.Fingerprint)
		case "list":
			keys, err := ks.ListKeys()
			must(err)
			for _, k := range keys {
				fmt.Printf("%-20s %-8s %d-bit  %s  (%s)\n", k.Name, k.Type, k.Bits, k.Fingerprint[:16]+"...", k.Path)
			}
		case "import":
			if len(os.Args) < 5 {
				fatalf("usage: authkeys import <name> <pem-file>")
			}
			data, err := os.ReadFile(os.Args[4])
			must(err)
			info, err := ks.ImportPEM(os.Args[3], data, true)
			must(err)
			fmt.Printf("Imported %s key %q (%d-bit, fp=%s)\n", info.Type, info.Name, info.Bits, info.Fingerprint)
		case "import-system":
			dir := ""
			if len(os.Args) >= 4 {
				dir = os.Args[3]
			}
			imported, err := ks.ImportFromRealVeyon(dir)
			must(err)
			for _, k := range imported {
				fmt.Printf("Imported %s key %q (%d-bit, fp=%s)\n", k.Type, k.Name, k.Bits, k.Fingerprint[:16]+"...")
			}
		case "export":
			if len(os.Args) < 6 {
				fatalf("usage: authkeys export <name> <private|public> <out-file>")
			}
			data, _, err := ks.ExportPEM(os.Args[3], os.Args[4])
			must(err)
			must(os.WriteFile(os.Args[5], data, 0600))
			fmt.Printf("Exported %s key %q to %s\n", os.Args[4], os.Args[3], os.Args[5])
		case "extract":
			if len(os.Args) < 4 {
				fatalf("usage: authkeys extract <name>")
			}
			priv, err := ks.LoadPrivateKey(os.Args[3])
			must(err)
			pubPEM, err := crypto.EncodePublicKeyPEM(&priv.PublicKey)
			must(err)
			info, err := ks.ImportPEM(os.Args[3], pubPEM, true)
			must(err)
			fmt.Printf("Extracted public key %q -> %s\n", info.Name, info.Path)
		case "delete":
			if len(os.Args) < 4 {
				fatalf("usage: authkeys delete <name> [private|public|both]")
			}
			kt := "both"
			if len(os.Args) >= 5 {
				kt = os.Args[4]
			}
			must(ks.DeleteKey(os.Args[3], kt))
			fmt.Printf("Deleted %s key(s) for %q\n", kt, os.Args[3])
		default:
			usage()
			os.Exit(1)
		}

	case "doc":
		if len(os.Args) < 3 {
			usage()
			os.Exit(1)
		}
		pw := ""
		netMode := "auto"
		transport := "auto"
		veyonCompat := false
		var pos []string
		for i := 3; i < len(os.Args); i++ {
			switch os.Args[i] {
			case "-password", "--password":
				if i+1 < len(os.Args) {
					pw = os.Args[i+1]
					i++
				}
			case "-mode", "--mode":
				if i+1 < len(os.Args) {
					netMode = os.Args[i+1]
					i++
				}
			case "-transport", "--transport":
				if i+1 < len(os.Args) {
					transport = os.Args[i+1]
					i++
				}
			case "-veyon", "--veyon":
				veyonCompat = true
			default:
				pos = append(pos, os.Args[i])
			}
		}
		switch os.Args[2] {
		case "create":
			if len(pos) < 3 {
				fatalf("usage: doc create <key-name> <relay-url> <out.amuranauth> [location] [-password pw] [-mode auto|lan_only] [-transport auto|tailscale|cloudflare] [-veyon]")
			}
			loc := "Classroom"
			if len(pos) >= 4 {
				loc = pos[3]
			}
			if strings.HasSuffix(strings.ToLower(pos[2]), ".veyonauth") {
				veyonCompat = true
			}
			doc, err := ks.CreateOnboardingDocumentWithOptions(crypto.OnboardingOptions{
				KeyName:            pos[0],
				RelayURL:           pos[1],
				MasterPort:         12100,
				Location:           loc,
				NetworkMode:        netMode,
				PreferredTransport: transport,
				ImportPassword:     pw,
				VeyonCompat:        veyonCompat,
			})
			must(err)
			b, err := json.MarshalIndent(doc, "", "  ")
			must(err)
			must(os.WriteFile(pos[2], b, 0644))
			fpShort := doc.Fingerprint
			if len(fpShort) > 16 {
				fpShort = fpShort[:16] + "..."
			} else if fpShort == "" {
				fpShort = "(encrypted)"
			}
			fmt.Printf("Created %s onboarding document %s (key=%s, mode=%s, transport=%s, protected=%v, relay=%s, fp=%s)\n",
				doc.Format, pos[2], doc.KeyName, doc.NetworkMode, doc.PreferredTransport, doc.PasswordProtected, doc.RelayURL, fpShort)
		case "inspect":
			if len(pos) < 1 {
				fatalf("usage: doc inspect <file.amuranauth> [-password pw]")
			}
			b, err := os.ReadFile(pos[0])
			must(err)
			doc, err := crypto.ParseOnboardingDocumentWithPassword(b, pw)
			must(err)
			fmt.Printf("Format:      %s\nKey Name:    %s\nFingerprint: %s\nRoom ID:     %s\nRoom Secret: %v\nMasters:     %d\nNetworkMode: %s\nTransport:   %s\nProtected:   %v\nRelay URL:   %s\nLocation:    %s\nAutoConnect: %v\n",
				doc.Format, doc.KeyName, doc.Fingerprint, doc.RoomID, doc.RoomSecret != "", len(doc.AuthorizedMasters), doc.NetworkMode, doc.PreferredTransport, doc.PasswordProtected, doc.RelayURL, doc.Location, doc.AutoConnect)
		default:
			usage()
			os.Exit(1)
		}

	case "feature":
		features := [][2]string{
			{"MonitoringMode", protocol.FeatureMonitoringMode},
			{"RemoteView", protocol.FeatureRemoteView},
			{"RemoteControl", protocol.FeatureRemoteControl},
			{"ScreenLock", protocol.FeatureScreenLock},
			{"TextMessage", protocol.FeatureTextMessage},
			{"Demo", protocol.FeatureDemo},
			{"ShareOwnScreenFullScreen", protocol.FeatureShareOwnScreenFullScreen},
			{"DistributeFiles", protocol.FeatureDistributeFiles},
			{"FileCollect", protocol.FeatureFileCollect},
			{"StartApp", protocol.FeatureStartApp},
			{"OpenWebsite", protocol.FeatureOpenWebsite},
			{"PowerOn", protocol.FeaturePowerOn},
			{"PowerDown", protocol.FeaturePowerDown},
			{"Reboot", protocol.FeatureReboot},
			{"UserLogoff", protocol.FeatureUserLogoff},
			{"Screenshot", protocol.FeatureScreenshot},
			{"StopAgent", protocol.FeatureStopAgent},
			{"SwitchNetworkMode", protocol.FeatureSwitchNetworkMode},
			{"ApprovePermission", protocol.FeatureApprovePermission},
		}
		for _, f := range features {
			fmt.Printf("%-26s %s\n", f[0], f[1])
		}

	case "power":
		if len(os.Args) >= 4 && os.Args[2] == "on" {
			must(sendWOL(os.Args[3]))
			fmt.Printf("Sent Wake-on-LAN packet to %s\n", os.Args[3])
		} else {
			usage()
		}

	default:
		usage()
		os.Exit(1)
	}
}

func sendWOL(macStr string) error {
	hw, err := net.ParseMAC(strings.ReplaceAll(macStr, "-", ":"))
	if err != nil {
		return err
	}
	var pkt [102]byte
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], hw)
	}
	conn, err := net.Dial("udp", "255.255.255.255:9")
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write(pkt[:])
	return err
}

func must(err error) {
	if err != nil {
		fatalf("%v", err)
	}
}

func fatalf(f string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "ERROR: "+f+"\n", args...)
	os.Exit(1)
}
