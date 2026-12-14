package app

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestOwnedWindowsStartupCases(t *testing.T) {
	daemon := `C:\Program Files\FileTomb\obitd.exe`
	uncDaemon := `\\nas01\TeamTools\FileTomb\obitd.exe`
	home := `C:\Users\Alice\AppData\Local\obituary`
	cfg := `C:\Users\Alice\AppData\Roaming\obituary`
	spaceHome := `C:\Users\Alice Bob\AppData\Local\obituary`
	spaceCfg := `C:\Users\Alice Bob\AppData\Roaming\obituary`

	owned := []struct {
		name string
		cmd  string
		d, h string
		c    string
	}{
		{"quoted exe and space home", `"C:\Program Files\FileTomb\obitd.exe" --tray --home "` + spaceHome + `" --config-dir "` + spaceCfg + `"`, daemon, spaceHome, spaceCfg},
		{"relocated quoted exe", `"C:\Program Files\Old\obitd.exe" --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"relocated unspaced exe", `C:\old\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"unquoted exe with spaces", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"unquoted exe case-insensitive", `c:\program files\filetomb\OBITD.EXE --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"unquoted exe with quoted space home", `C:\Program Files\FileTomb\obitd.exe --tray --home "` + spaceHome + `" --config-dir "` + spaceCfg + `"`, daemon, spaceHome, spaceCfg},
		{"unquoted exe and unquoted space home", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + spaceHome + ` --config-dir ` + spaceCfg, daemon, spaceHome, spaceCfg},
		{"quoted exe and unquoted space home", `"C:\Program Files\FileTomb\obitd.exe" --tray --home ` + spaceHome + ` --config-dir ` + spaceCfg, daemon, spaceHome, spaceCfg},
		{"unquoted UNC path", `\\nas01\TeamTools\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, uncDaemon, home, cfg},
	}
	for _, tc := range owned {
		if !ownedWindowsStartup(tc.cmd, tc.d, tc.h, tc.c) {
			t.Errorf("%s: expected owned=true for %q", tc.name, tc.cmd)
		}
	}

	foreign := []struct {
		name string
		cmd  string
		d    string
		h, c string
	}{
		{"other exe", `C:\Program Files\Other\other.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"quoted other exe", `"C:\Program Files\Other\other.exe" --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"wrapper exe before obitd", `C:\Program Files\Other\app.exe C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"cmd /c wrapper", `C:\Windows\System32\cmd.exe /c C:\bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"quoted other exe before obitd", `"C:\Program Files\Other\app.exe" C:\bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"powershell dot-relative obitd", `C:\Windows\System32\WindowsPowerShell\v1.0\powershell .\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"wrapper parent-relative obitd", `C:\Tools\wrapper ..\bin\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"unspaced dot traversal 6-arg", `C:\Evil\..\..\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, `C:\Evil\..\..\obitd.exe`, home, cfg},
		{"unspaced dot segment 6-arg", `C:\Tools\.\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, `C:\Tools\.\obitd.exe`, home, cfg},
		{"dot-dot traversal segments", `C:\Program Files\Evil\..\..\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, `C:\Program Files\Evil\..\..\obitd.exe`, home, cfg},
		{"quoted UNC host with space 6-arg", `"\\my wrapper\share\obitd.exe" --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"UNC host with space", `\\my wrapper\share\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, `\\my wrapper\share\obitd.exe`, home, cfg},
		{"UNC empty share 6-arg", `\\nas01\\obitd.exe --tray --home "` + spaceHome + `" --config-dir "` + spaceCfg + `"`, daemon, spaceHome, spaceCfg},
		{"UNC empty share matching daemon", `\\nas01\\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, `\\nas01\\obitd.exe`, home, cfg},
		{"script extension wrapper", `C:\Tools\launcher.js FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"wsf extension wrapper", `C:\Tools\launcher.wsf FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"hta extension wrapper", `C:\Tools\launcher.hta FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"py extension wrapper", `C:\Tools\launcher.py FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"lnk extension wrapper", `C:\Tools\launcher.lnk FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"scr extension wrapper", `C:\Tools\launcher.scr FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"dll extension wrapper", `C:\Tools\launcher.dll FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless powershell host", `C:\Windows\System32\WindowsPowerShell\v1.0\powershell FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless pwsh host", `C:\Program Files\PowerShell\7\pwsh FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless conhost", `C:\Windows\System32\conhost FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless rundll32", `C:\Windows\System32\rundll32 FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless wscript", `C:\Windows\System32\wscript FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"extensionless cscript", `C:\Windows\System32\cscript FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"relative obitd", `obitd.exe --tray --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"different flag", `C:\Program Files\FileTomb\obitd.exe --once --home ` + home + ` --config-dir ` + cfg, daemon, home, cfg},
		{"different home", `C:\Program Files\FileTomb\obitd.exe --tray --home C:\other --config-dir ` + cfg, daemon, home, cfg},
		{"different config", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir C:\other`, daemon, home, cfg},
		{"extra trailing arg", `C:\Program Files\FileTomb\obitd.exe --tray --home ` + home + ` --config-dir ` + cfg + ` --extra`, daemon, home, cfg},
		{"already quoted exe with extra arg", `"C:\Program Files\FileTomb\obitd.exe" --tray --home ` + home + ` --config-dir ` + cfg + ` --extra`, daemon, home, cfg},
	}
	for _, tc := range foreign {
		if ownedWindowsStartup(tc.cmd, tc.d, tc.h, tc.c) {
			t.Errorf("%s: MUST NOT claim foreign command %q", tc.name, tc.cmd)
		}
	}
}

func TestOwnedWindowsStartupProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(20261214))
	dirs := []string{"Program Files", "Program Files (x86)", "My Tools", "FileTomb - Portable", "Local App", "User Data"}
	hosts := []string{
		`C:\Windows\System32\WindowsPowerShell\v1.0\powershell`,
		`C:\Program Files\PowerShell\7\pwsh`,
		`C:\Windows\System32\conhost`,
		`C:\Windows\System32\rundll32`,
		`C:\Windows\System32\wscript`,
		`C:\Windows\System32\cscript`,
		`C:\Tools\runner.js`,
		`C:\Tools\runner.wsf`,
		`C:\Tools\runner.hta`,
		`C:\Tools\runner.py`,
		`C:\Tools\runner.lnk`,
		`C:\Tools\runner.scr`,
		`C:\Tools\runner.dll`,
	}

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

		// Property 1: both unquoted legacy commands matching (exe, home, cfg) and quoted 6-arg commands are recognized.
		unquoted := fmt.Sprintf(`%s --tray --home %s --config-dir %s`, exe, home, cfg)
		if !ownedWindowsStartup(unquoted, exe, home, cfg) {
			t.Fatalf("trial %d: failed to recognize unquoted owned command %q", i, unquoted)
		}
		quotedHome := home
		if strings.HasSuffix(home, `\`) {
			quotedHome += `\`
		}
		quotedCfg := cfg
		if strings.HasSuffix(cfg, `\`) {
			quotedCfg += `\`
		}
		quoted := fmt.Sprintf(`"%s" --tray --home "%s" --config-dir "%s"`, exe, quotedHome, quotedCfg)
		if !ownedWindowsStartup(quoted, exe, home, cfg) {
			t.Fatalf("trial %d: failed to recognize quoted owned command %q", i, quoted)
		}

		// Property 2: arbitrary wrapper hosts, relative/traversal paths, malformed UNC, and mutated args are NEVER recognized.
		host := hosts[rng.Intn(len(hosts))]
		adversarial := []string{
			strings.Replace(unquoted, "obitd.exe", "other.exe", 1),
			fmt.Sprintf(`%s .\obitd.exe --tray --home %s --config-dir %s`, host, home, cfg),
			fmt.Sprintf(`%s ..\bin\obitd.exe --tray --home %s --config-dir %s`, host, home, cfg),
			fmt.Sprintf(`%s FileTomb\obitd.exe --tray --home %s --config-dir %s`, host, home, cfg),
			fmt.Sprintf(`C:\Evil\..\..\obitd.exe --tray --home "%s" --config-dir "%s"`, quotedHome, quotedCfg),
			fmt.Sprintf(`C:\Program Files\Evil\..\..\obitd.exe --tray --home %s --config-dir %s`, home, cfg),
			fmt.Sprintf(`"\\my wrapper\share\obitd.exe" --tray --home "%s" --config-dir "%s"`, quotedHome, quotedCfg),
			fmt.Sprintf(`\\my wrapper\share\obitd.exe --tray --home %s --config-dir %s`, home, cfg),
			fmt.Sprintf(`\\nas01\\obitd.exe --tray --home "%s" --config-dir "%s"`, quotedHome, quotedCfg),
			fmt.Sprintf(`\\nas01\\obitd.exe --tray --home %s --config-dir %s`, home, cfg),
			fmt.Sprintf(`"%s" %s`, host, unquoted),
			fmt.Sprintf(`%s --extra`, unquoted),
			fmt.Sprintf(`%s --tray --home %s\other --config-dir %s`, exe, home, cfg),
			fmt.Sprintf(`%s --tray --home %s --config-dir %s\other`, exe, home, cfg),
		}
		for j, bad := range adversarial {
			if ownedWindowsStartup(bad, exe, home, cfg) {
				t.Fatalf("trial %d case %d: falsely claimed foreign command %q", i, j, bad)
			}
		}
	}
}
