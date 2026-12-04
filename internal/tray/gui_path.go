package tray

import (
	"path/filepath"
	"strings"
)

// darwinAppGUIDir resolves the sibling Contents/MacOS directory when obitd runs
// from the nested macOS menu bar helper bundle (both FileTomb Menu.app and
// legacy Obituary Menu.app).
func darwinAppGUIDir(daemon string) string {
	dir := filepath.Dir(daemon)
	slashed := filepath.ToSlash(dir)
	for _, suffix := range []string{
		"/Helpers/FileTomb Menu.app/Contents/MacOS",
		"/Helpers/Obituary Menu.app/Contents/MacOS",
	} {
		if len(slashed) > len(suffix) && strings.EqualFold(slashed[len(slashed)-len(suffix):], suffix) {
			outer := slashed[:len(slashed)-len(suffix)]
			return filepath.Join(filepath.FromSlash(outer), "MacOS")
		}
	}
	return dir
}
