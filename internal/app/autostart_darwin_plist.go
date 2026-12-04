package app

import (
	"bytes"
	"encoding/xml"
	"errors"
	"path/filepath"
)

const legacyTrayName = "site.woodfish.obituary.tray"
const trayTaskName = legacyTrayName + ".supervised"
const trayLaunchdOwner = "<!-- obituary tray user agent v1 -->\n"

func trayLaunchdContent(daemon, home, config string) ([]byte, error) {
	return trayDefinition(daemon, home, config, trayTaskName)
}

func trayDefinition(daemon, home, config, label string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(xml.Header + trayLaunchdOwner + "<plist version=\"1.0\"><dict>\n<key>Label</key><string>" + label + "</string>\n<key>ProgramArguments</key><array>\n")
	args := []string{daemon, "--tray", "--home", home, "--config-dir", config}
	if label == trayTaskName {
		args = append(args, "--managed")
	}
	for _, arg := range args {
		b.WriteString("<string>")
		if err := xml.EscapeText(&b, []byte(arg)); err != nil {
			return nil, err
		}
		b.WriteString("</string>\n")
	}
	b.WriteString("</array>\n<key>RunAtLoad</key><true/>\n")
	if label == trayTaskName {
		b.WriteString("<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>\n<key>ThrottleInterval</key><integer>60</integer>\n")
	}
	b.WriteString("<key>ProcessType</key><string>Interactive</string>\n</dict></plist>\n")
	return b.Bytes(), nil
}

// parseTrayLaunchd verifies that data is an unmodified FileTomb/Obituary tray
// launchd plist and returns its daemon path, home directory and config directory.
func parseTrayLaunchd(data []byte) (daemon, home, config string, err error) {
	var plist struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(data, &plist); err != nil {
		return "", "", "", err
	}
	if len(plist.Args) != 7 || plist.Args[1] != "--tray" || plist.Args[2] != "--home" || plist.Args[4] != "--config-dir" || plist.Args[6] != "--managed" {
		return "", "", "", errors.New("unowned launchd tray agent")
	}
	want, err := trayLaunchdContent(plist.Args[0], plist.Args[3], plist.Args[5])
	if err != nil {
		return "", "", "", err
	}
	if !bytes.Equal(data, want) {
		return "", "", "", errors.New("preserving edited or unowned launchd tray agent")
	}
	return plist.Args[0], plist.Args[3], plist.Args[5], nil
}

func verifyTrayLaunchd(data []byte) error {
	_, _, _, err := parseTrayLaunchd(data)
	return err
}

// trayLaunchdOwnedFor reports whether an existing launchd plist is an owned
// FileTomb/Obituary tray agent for the same home and config directories,
// allowing seamless migration from legacy Obituary.app to FileTomb.app.
func trayLaunchdOwnedFor(data, home, config string) bool {
	daemon, gotHome, gotConfig, err := parseTrayLaunchd([]byte(data))
	if err != nil {
		return false
	}
	return filepath.Base(daemon) == "obitd" &&
		filepath.Clean(gotHome) == filepath.Clean(home) &&
		filepath.Clean(gotConfig) == filepath.Clean(config)
}
