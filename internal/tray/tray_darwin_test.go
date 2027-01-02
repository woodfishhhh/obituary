//go:build darwin && desktop

package tray

import (
	"os"
	"testing"
)

func TestDarwinDataDirectoryLauncherOpensFolderDirectly(t *testing.T) {
	path := "/Users/example/Library/Application Support/obituary"
	cmd, err := directoryCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cmd.Path); err != nil {
		t.Fatalf("open launcher missing: %v", err)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "/usr/bin/open" || cmd.Args[1] != path {
		t.Fatalf("directoryCommand args = %q, want [/usr/bin/open %s]", cmd.Args, path)
	}
}
