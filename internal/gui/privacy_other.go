//go:build !darwin

package gui

import corefs "github.com/woodfishhhh/obituary/internal/core/fs"

// OpenPrivacySettings is macOS-only.
func (a *API) OpenPrivacySettings(string) error {
	return corefs.ErrUnsupported
}
