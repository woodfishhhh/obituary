package app

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestOwnedUnquotedWindowsStartupCases(t *testing.T) {
	home := `C:\Users\Alice\AppData\Local\obituary`
	cfg := `C:\Users\Alice\AppData\Roaming\obituary`
	spaceHome := `C:\Users\Alice Bob\AppData\Local\obituary`
	spaceCfg := `C:\Users\Alice Bob\AppData\Roaming\obituary`

	owned := []struct {
		name string
		cmd  string
		h, c string
	}{
		{"unquoted exe with spaces", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"unquoted exe with parens and case", `C:\Program Files (x86)\FileTomb - Portable\OBITD.EXE --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"unquoted exe with quoted space home", `C:\Program Files\FileTomb\obitd.exe --tray --home "` + spaceHome + `" --config-dir "` + spaceCfg + `"`, spaceHome, spaceCfg},
		{"unquoted exe and unquoted space home", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + spaceHome + ` --config-dir ` + spaceCfg, spaceHome, spaceCfg},
		{"unquoted UNC path with spaces", `\\nas01\Team Tools\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
	}
	for _, tc := range owned {
		if !ownedUnquotedWindowsStartup(tc.cmd, tc.h, tc.c) {
			t.Errorf("%s: expected owned=true for %q", tc.name, tc.cmd)
		}
	}

	foreign := []struct {
		name string
		cmd  string
		h, c string
	}{
		{"other exe", `C:\Program Files\Other\other.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"wrapper exe before obitd", `C:\Program Files\Other\app.exe C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"cmd /c wrapper", `C:\Windows\System32\cmd.exe /c C:\bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"quoted other exe before obitd", `"C:\Program Files\Other\app.exe" C:\bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"wrapper flag before root-rel obitd", `C:\Tools\wrapper --run \bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"wrapper single dash before obitd", `C:\Tools\wrapper -f obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"relative obitd", `obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"different flag", `C:\Program Files\FileTomb\obitd.exe --once --home ` + home + ` --config-dir ` + cfg, home, cfg},
		{"different home", `C:\Program Files\FileTomb\obitd.exe --tray --home C:\other --config-dir ` + cfg, home, cfg},
		{"different config", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir C:\other`, home, cfg},
		{"extra trailing arg", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg + ` --extra`, home, cfg},
		{"already quoted exe with extra arg", `"C:\Program Files\FileTomb\obitd.exe" --tray --home ` + home + ` --config-dir ` + cfg + ` --extra`, home, cfg},
	}
	for _, tc := range foreign {
		if ownedUnquotedWindowsStartup(tc.cmd, tc.h, tc.c) {
			t.Errorf("%s: MUST NOT claim foreign command %q", tc.name, tc.cmd)
		}
	}
}

func TestOwnedUnquotedWindowsStartupProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(20261214))
	dirs := []string{"Program Files", "Program Files (x86)", "My Tools", "FileTomb - Portable", "Local App", "User Data"}
	for i := 0; i < 400; i++ {
		d1, d2 := dirs[rng.Intn(len(dirs))], dirs[rng.Intn(len(dirs))]
		root := `C:\`
		if i%5 == 0 {
			root = `\\fileserver\tools\`
		}
		exe := fmt.Sprintf(`%s%s\%s\obitd.exe`, root, d1, d2)
		home := fmt.Sprintf(`C:\Users\%s\obituary`, dirs[rng.Intn(len(dirs))])
		cfg := fmt.Sprintf(`C:\Users\%s\config`, dirs[rng.Intn(len(dirs))])
		if i%3 == 0 {
			home += `\`
			cfg += `\`
		}

		// Property 1: unquoted legacy commands for (home, cfg) are recognized.
		unquoted := fmt.Sprintf(`%s --tray --home %s --config-dir %s`, exe, home, cfg)
		if !ownedUnquotedWindowsStartup(unquoted, home, cfg) {
			t.Fatalf("trial %d: failed to recognize unquoted owned command %q", i, unquoted)
		}

		// Property 2: third-party / wrapper / mismatched commands are NEVER recognized.
		adversarial := []string{
			strings.Replace(unquoted, "obitd.exe", "other.exe", 1),
			fmt.Sprintf(`C:\Other\helper.exe %s`, unquoted),
			fmt.Sprintf(`"C:\Other\helper.exe" %s`, unquoted),
			fmt.Sprintf(`C:\Tools\launch /c %s`, unquoted),
			fmt.Sprintf(`C:\Tools\launch --target %s`, unquoted),
			fmt.Sprintf(`%s --extra`, unquoted),
			fmt.Sprintf(`%s --tray --home %s\other --config-dir %s`, exe, home, cfg),
			fmt.Sprintf(`%s --tray --home %s --config-dir %s\other`, exe, home, cfg),
		}
		for j, bad := range adversarial {
			if ownedUnquotedWindowsStartup(bad, home, cfg) {
				t.Fatalf("trial %d case %d: falsely claimed foreign command %q", i, j, bad)
			}
		}
	}
}
