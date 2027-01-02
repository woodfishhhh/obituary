//go:build darwin

package gui

import (
	"fmt"
	"os/exec"
)

const (
	PrivacyFilesAndFoldersURI = "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders"
	PrivacyAllFilesURI        = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
	LoginItemsURI             = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"
)

var (
	allowedPrivacySettingsURIs = map[string]bool{
		PrivacyFilesAndFoldersURI: true,
		PrivacyAllFilesURI:        true,
		LoginItemsURI:             true,
	}
	darwinOpenPrivacyURI = openPrivacyURIWithOpen
)

// OpenPrivacySettings opens macOS Privacy & Security settings using a strict
// URI allowlist without accepting arbitrary caller-supplied URLs.
func (a *API) OpenPrivacySettings(target string) error {
	var uri string
	switch target {
	case "", "files", "Privacy_FilesAndFolders", PrivacyFilesAndFoldersURI:
		uri = PrivacyFilesAndFoldersURI
	case "all", "full_disk", "Privacy_AllFiles", PrivacyAllFilesURI:
		uri = PrivacyAllFilesURI
	case "login_items", LoginItemsURI:
		uri = LoginItemsURI
	default:
		return fmt.Errorf("privacy settings target %q is not allowed", target)
	}
	if !allowedPrivacySettingsURIs[uri] {
		return fmt.Errorf("privacy settings URI %q is not allowed", uri)
	}
	return darwinOpenPrivacyURI(uri)
}

func openPrivacyURIWithOpen(uri string) error {
	cmd := exec.Command("/usr/bin/open", uri)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
