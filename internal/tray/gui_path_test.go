package tray

import (
	"path/filepath"
	"testing"
)

func TestDarwinAppGUIDirSupportsFileTombAndLegacyObituaryHelpers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		daemon string
		want   string
	}{
		{
			name:   "FileTomb Menu helper",
			daemon: "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd",
			want:   filepath.FromSlash("/Applications/FileTomb.app/Contents/MacOS"),
		},
		{
			name:   "legacy Obituary Menu helper",
			daemon: "/Applications/Obituary.app/Contents/Helpers/Obituary Menu.app/Contents/MacOS/obitd",
			want:   filepath.FromSlash("/Applications/Obituary.app/Contents/MacOS"),
		},
		{
			name:   "user Applications FileTomb helper",
			daemon: "/Users/alice/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd",
			want:   filepath.FromSlash("/Users/alice/Applications/FileTomb.app/Contents/MacOS"),
		},
		{
			name:   "plain directory binary",
			daemon: "/usr/local/bin/obitd",
			want:   filepath.FromSlash("/usr/local/bin"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := darwinAppGUIDir(tc.daemon); got != tc.want {
				t.Fatalf("darwinAppGUIDir(%q) = %q, want %q", tc.daemon, got, tc.want)
			}
		})
	}
}
