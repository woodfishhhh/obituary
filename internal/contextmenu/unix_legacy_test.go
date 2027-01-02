package contextmenu

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/i18n"
)

type memoryMenuRegistry struct {
	trees map[string]Tree
}

func (m *memoryMenuRegistry) ReadTree(path string) (Tree, error) { return m.trees[path], nil }
func (m *memoryMenuRegistry) Lock() (func(), error)              { return func() {}, nil }
func (m *memoryMenuRegistry) CompareAndSwap(c Change) error {
	if c.After == nil {
		delete(m.trees, c.Path)
	} else {
		m.trees[c.Path] = c.After
	}
	return nil
}

func TestUnixLegacy1xMenuMigration(t *testing.T) {
	t.Run("darwin_removes_owned_legacy_workflows_and_preserves_edited", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "user")
		legacy := legacyDarwinMenuPaths(home)
		// 6 1.x mark workflows + 12 v2.0 mark workflows + 16 unprefixed action workflows = 34 workflows (68 files).
		if len(legacy) != 68 {
			t.Fatalf("expected 68 legacy darwin files (34 workflows x 2), got %d", len(legacy))
		}
		reg := &memoryMenuRegistry{trees: map[string]Tree{}}
		ownedPlist := legacy[0]
		ownedWflow := legacy[1]
		editedPlist := legacy[2]
		editedWflow := legacy[3]
		// Also include a v2.0-v2.8 unprefixed action workflow to prove v2.9 brand-prefix migration cleans it up.
		v20UnprefixedPlist := filepath.Join(home, "Library", "Services", i18n.English.Text(i18n.BuryNow)+".workflow", "Contents", "Info.plist")
		v20UnprefixedWflow := filepath.Join(home, "Library", "Services", i18n.English.Text(i18n.BuryNow)+".workflow", "Contents", "document.wflow")
		reg.trees[ownedPlist] = Tree{"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><plist/>", 0600), "mode": "600"}}
		reg.trees[ownedWflow] = Tree{"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><wflow/>", 0600), "mode": "600"}}
		reg.trees[v20UnprefixedPlist] = Tree{"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><plist/>", 0600), "mode": "600"}}
		reg.trees[v20UnprefixedWflow] = Tree{"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><wflow/>", 0600), "mode": "600"}}
		reg.trees[editedPlist] = Tree{"": {"data": "<?xml version=\"1.0\"?><user-edited/>", "mode": "600"}}
		reg.trees[editedWflow] = Tree{"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><wflow/>", 0600), "mode": "600"}}

		wantPath := filepath.Join(home, "Library", "Services", darwinMenuLabel(i18n.OneDay, i18n.English)+".workflow", "Contents", "Info.plist")
		want := map[string]Tree{
			wantPath: {"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><new/>", 0600), "mode": "600"}},
		}
		all := maps.Clone(want)
		for _, p := range legacy {
			all[p] = nil
		}
		changes, err := planUnixMenuChanges("darwin", reg, all, want, false)
		if err != nil {
			t.Fatalf("plan darwin migration: %v", err)
		}
		if _, err := ApplyWithReceipt(reg, changes); err != nil {
			t.Fatalf("apply darwin migration: %v", err)
		}
		if reg.trees[ownedPlist] != nil || reg.trees[ownedWflow] != nil || reg.trees[v20UnprefixedPlist] != nil || reg.trees[v20UnprefixedWflow] != nil {
			t.Fatalf("owned legacy/v2.0 workflow survived upgrade: %v", reg.trees)
		}
		if reg.trees[wantPath] == nil {
			t.Fatalf("new Quick Action workflow was not installed")
		}
		if reg.trees[editedPlist] == nil || reg.trees[editedWflow] == nil {
			t.Fatalf("user-edited legacy workflow bundle was not preserved")
		}
	})

	t.Run("darwin_migrates_owned_obituary_app_workflow_to_filetomb_app", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "user")
		wflowPath := filepath.Join(home, "Library", "Services", i18n.English.Text(i18n.Mark)+" · "+i18n.English.Text(i18n.OneDay)+".workflow", "Contents", "document.wflow")
		oldXML := `<?xml version="1.0"?><dict><string>'/Applications/Obituary.app/Contents/MacOS/obit' mark -- "$@" 1d</string></dict>`
		newXML := `<?xml version="1.0"?><dict><string>'/Applications/FileTomb.app/Contents/MacOS/obit' mark -- "$@" 1d</string></dict>`
		reg := &memoryMenuRegistry{trees: map[string]Tree{
			wflowPath: {"": {"data": stampedUnixMenu(oldXML, 0600), "mode": "600"}},
		}}
		want := map[string]Tree{
			wflowPath: {"": {"data": stampedUnixMenu(newXML, 0600), "mode": "600"}},
		}
		changes, err := planUnixMenuChanges("darwin", reg, maps.Clone(want), want, false)
		if err != nil || len(changes) != 1 {
			t.Fatalf("plan Obituary.app -> FileTomb.app workflow migration: changes=%d err=%v", len(changes), err)
		}
		if _, err := ApplyWithReceipt(reg, changes); err != nil {
			t.Fatalf("apply workflow migration: %v", err)
		}
		if got := reg.trees[wflowPath][""]["data"]; got != stampedUnixMenu(newXML, 0600) {
			t.Fatalf("workflow was not updated to FileTomb.app: %q", got)
		}
	})

	t.Run("linux_removes_owned_obituary_scripts_and_recognizes_container", func(t *testing.T) {
		base := filepath.Join(t.TempDir(), "xdg-data")
		legacy := legacyLinuxMenuPaths(base)
		if len(legacy) != 12 {
			t.Fatalf("expected 12 legacy linux scripts (6 actions x 2 languages), got %d", len(legacy))
		}
		for _, p := range legacy {
			wantDir := filepath.Join(base, "nautilus", "scripts", "Obituary")
			if got := unixContainerFor("linux", p); got != wantDir {
				t.Fatalf("unixContainerFor(%q) = %q, want %q", p, got, wantDir)
			}
		}
		newScript := filepath.Join(base, "nautilus", "scripts", "FileTomb", i18n.English.Text(i18n.Mark)+" · "+i18n.English.Text(i18n.SevenDays))
		if got := unixContainerFor("linux", newScript); got != filepath.Join(base, "nautilus", "scripts", "FileTomb") {
			t.Fatalf("new linux container = %q", got)
		}

		reg := &memoryMenuRegistry{trees: map[string]Tree{}}
		ownedOld := legacy[0]
		editedOld := legacy[1]
		reg.trees[ownedOld] = Tree{"": {"data": stampedUnixMenu("#!/bin/sh\necho old", 0700), "mode": "700"}}
		reg.trees[editedOld] = Tree{"": {"data": "#!/bin/sh\n# user custom script\n", "mode": "700"}}

		want := map[string]Tree{
			newScript: {"": {"data": stampedUnixMenu("#!/bin/sh\necho new", 0700), "mode": "700"}},
		}
		all := maps.Clone(want)
		for _, p := range legacy {
			all[p] = nil
		}
		changes, err := planUnixMenuChanges("linux", reg, all, want, false)
		if err != nil {
			t.Fatalf("plan linux migration: %v", err)
		}
		if _, err := ApplyWithReceipt(reg, changes); err != nil {
			t.Fatalf("apply linux migration: %v", err)
		}
		if reg.trees[ownedOld] != nil {
			t.Fatalf("owned 1.x linux script survived upgrade")
		}
		if reg.trees[editedOld] == nil {
			t.Fatalf("user-edited 1.x linux script was removed")
		}
		if reg.trees[newScript] == nil {
			t.Fatalf("new 2.0 linux script was not installed")
		}
	})
}

func TestUnixMenuFourLanguageSwitchAndUninstall(t *testing.T) {
	home := filepath.Join(t.TempDir(), "user")
	darwinMenus := func(lang i18n.Language) (map[string]Tree, error) {
		label := lang.Text(i18n.Mark) + " · " + lang.Text(i18n.OneDay)
		dir := filepath.Join(home, "Library", "Services", label+".workflow", "Contents")
		return map[string]Tree{
			filepath.Join(dir, "Info.plist"):     {"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><plist>"+string(lang)+"</plist>", 0600), "mode": "600"}},
			filepath.Join(dir, "document.wflow"): {"": {"data": stampedUnixMenu("<?xml version=\"1.0\"?><wflow>"+string(lang)+"</wflow>", 0600), "mode": "600"}},
		}, nil
	}
	linuxMenus := func(lang i18n.Language) (map[string]Tree, error) {
		label := lang.Text(i18n.Mark) + " · " + lang.Text(i18n.OneDay)
		return map[string]Tree{
			filepath.Join(home, "nautilus", "scripts", "FileTomb", label):     {"": {"data": stampedUnixMenu("#!/bin/sh\n# "+string(lang), 0700), "mode": "700"}},
			filepath.Join(home, "kio", "servicemenus", "obituary-1d.desktop"): {"": {"data": stampedUnixMenu("[Desktop Entry]\nName="+label, 0700), "mode": "700"}},
		}, nil
	}
	for _, tc := range []struct {
		name     string
		goos     string
		menusFor func(i18n.Language) (map[string]Tree, error)
	}{
		{"darwin", "darwin", darwinMenus},
		{"linux", "linux", linuxMenus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := &memoryMenuRegistry{trees: map[string]Tree{}}
			sequence := []i18n.Language{i18n.English, i18n.TraditionalChinese, i18n.Japanese, i18n.Chinese, i18n.TraditionalChinese}
			for i, target := range sequence {
				if i > 0 {
					st, err := inspectUnixMenuLanguage(reg, target, tc.menusFor, nil)
					if err != nil || !st.Installed || st.Current {
						t.Fatalf("inspect before switching %s -> %s: %+v %v", sequence[i-1], target, st, err)
					}
				}
				changes, err := planUnixMenuLanguage(tc.goos, reg, false, target, tc.menusFor, nil)
				if err != nil || len(changes) == 0 {
					t.Fatalf("plan switch to %s: %d %v", target, len(changes), err)
				}
				if _, err := ApplyWithReceipt(reg, changes); err != nil {
					t.Fatalf("apply switch to %s: %v", target, err)
				}
				want, _ := tc.menusFor(target)
				if len(reg.trees) != len(want) {
					t.Fatalf("after switching to %s, expected %d files, got %d: %v", target, len(want), len(reg.trees), reg.trees)
				}
				st, err := inspectUnixMenuLanguage(reg, target, tc.menusFor, nil)
				if err != nil || !st.Installed || !st.Current {
					t.Fatalf("inspect after switching to %s: %+v %v", target, st, err)
				}
			}
			// Uninstall while UI language differs (ja installed in zh-TW, uninstall with en) leaves zero leftovers.
			uninstall, err := planUnixMenuLanguage(tc.goos, reg, true, i18n.English, tc.menusFor, nil)
			if err != nil || len(uninstall) == 0 {
				t.Fatalf("plan uninstall: %d %v", len(uninstall), err)
			}
			if _, err := ApplyWithReceipt(reg, uninstall); err != nil {
				t.Fatalf("apply uninstall: %v", err)
			}
			if len(reg.trees) != 0 {
				t.Fatalf("leftover files after uninstall: %v", reg.trees)
			}
			for _, lang := range i18n.SupportedLanguages() {
				st, err := inspectUnixMenuLanguage(reg, lang, tc.menusFor, nil)
				if err != nil || st.Installed {
					t.Fatalf("expected uninstalled for %s: %+v %v", lang, st, err)
				}
			}
		})
	}
}
