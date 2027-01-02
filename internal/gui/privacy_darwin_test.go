//go:build darwin

package gui

import "testing"

func TestOpenPrivacySettingsUsesStrictAllowlist(t *testing.T) {
	a := &API{}
	var opened []string
	old := darwinOpenPrivacyURI
	t.Cleanup(func() { darwinOpenPrivacyURI = old })
	darwinOpenPrivacyURI = func(uri string) error {
		opened = append(opened, uri)
		return nil
	}

	if err := a.OpenPrivacySettings(""); err != nil {
		t.Fatalf("default Privacy_FilesAndFolders failed: %v", err)
	}
	if err := a.OpenPrivacySettings("Privacy_AllFiles"); err != nil {
		t.Fatalf("Privacy_AllFiles failed: %v", err)
	}
	if len(opened) != 2 || opened[0] != PrivacyFilesAndFoldersURI || opened[1] != PrivacyAllFilesURI {
		t.Fatalf("opened URIs = %v", opened)
	}

	for _, blocked := range []string{
		"https://example.com",
		"file:///Applications/Calculator.app",
		"-a Calculator",
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Camera",
	} {
		if err := a.OpenPrivacySettings(blocked); err == nil {
			t.Fatalf("OpenPrivacySettings accepted non-allowlisted input %q", blocked)
		}
	}
	if len(opened) != 2 {
		t.Fatalf("blocked inputs reached launcher: %v", opened)
	}
}
