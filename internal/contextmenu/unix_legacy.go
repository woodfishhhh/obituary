package contextmenu

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/i18n"
)

// legacyUnixMarkLabels are the 1.x Mark labels used to construct Finder
// workflow bundle names and Nautilus script filenames before v2.0.0.
var legacyUnixMarkLabels = map[i18n.Language]string{
	i18n.English: "Add to Obituary",
	i18n.Chinese: "放进讣告",
}

type unixLegacyAction struct {
	id  string
	key i18n.Key
}

var unixLegacyActions = []unixLegacyAction{
	{"1d", i18n.OneDay},
	{"7d", i18n.SevenDays},
	{"30d", i18n.ThirtyDays},
	{"bury", i18n.BuryNow},
	{"resurrect", i18n.ResurrectLatest},
	{"policy", i18n.FolderPolicy},
}

var darwinAllActions = []unixLegacyAction{
	{"1d", i18n.OneDay},
	{"7d", i18n.SevenDays},
	{"30d", i18n.ThirtyDays},
	{"spare", i18n.SpareForever},
	{"bury", i18n.BuryNow},
	{"resurrect", i18n.ResurrectLatest},
	{"policy", i18n.FolderPolicy},
}

func darwinMenuPrefix(lang i18n.Language) string {
	switch lang {
	case i18n.Chinese, i18n.TraditionalChinese:
		return "文件墓碑"
	default:
		return "FileTomb"
	}
}

func darwinMenuLabel(key i18n.Key, lang i18n.Language) string {
	return darwinMenuPrefix(lang) + " · " + lang.Text(key)
}

func (a unixLegacyAction) legacyLabel(lang i18n.Language) string {
	if strings.HasSuffix(a.id, "d") {
		return legacyUnixMarkLabels[lang] + " · " + lang.Text(a.key)
	}
	return lang.Text(a.key)
}

func (a unixLegacyAction) v20Label(lang i18n.Language) string {
	if strings.HasSuffix(a.id, "d") {
		return lang.Text(i18n.Mark) + " · " + lang.Text(a.key)
	}
	return lang.Text(a.key)
}

// legacyDarwinMenuPaths enumerates owned 1.x and v2.0-v2.8 Finder .workflow
// paths whose labels changed when Quick Actions adopted unified brand prefixes.
func legacyDarwinMenuPaths(home string) []string {
	current := map[string]bool{}
	for _, lang := range i18n.SupportedLanguages() {
		for _, a := range darwinAllActions {
			current[darwinMenuLabel(a.key, lang)] = true
		}
	}
	seen := map[string]bool{}
	var paths []string
	addLabel := func(label string) {
		if label == "" || current[label] || seen[label] {
			return
		}
		seen[label] = true
		dir := filepath.Join(home, "Library", "Services", label+".workflow", "Contents")
		paths = append(paths, filepath.Join(dir, "Info.plist"), filepath.Join(dir, "document.wflow"))
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, a := range unixLegacyActions {
			addLabel(a.legacyLabel(lang))
		}
	}
	for _, lang := range i18n.SupportedLanguages() {
		for _, a := range darwinAllActions {
			addLabel(a.v20Label(lang))
		}
	}
	return paths
}

// legacyLinuxMenuPaths enumerates all 1.x Nautilus scripts under
// nautilus/scripts/Obituary/ (both English and Chinese, all 6 actions) so
// upgrades remove owned scripts and prune the empty legacy Obituary folder.
func legacyLinuxMenuPaths(base string) []string {
	var paths []string
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, a := range unixLegacyActions {
			paths = append(paths, filepath.Join(base, "nautilus", "scripts", "Obituary", a.legacyLabel(lang)))
		}
	}
	return paths
}

// unixContainerFor returns the private container directory owned by FileTomb
// (or 1.x Obituary) that may be pruned once empty.
func unixContainerFor(goos, path string) string {
	p := filepath.Dir(path)
	if goos == "darwin" {
		return filepath.Dir(p)
	}
	if base := filepath.Base(p); base == "FileTomb" || base == "Obituary" {
		return p
	}
	return ""
}

// stampedUnixMenu appends the v1 self-checking hash comment (kept for 1.x compatibility).
func stampedUnixMenu(data string, mode os.FileMode) string {
	marker := fmt.Sprintf("obituary-menu-v1 %x", sha256.Sum256([]byte(fmt.Sprintf("%o:%s", mode, data))))
	if strings.HasPrefix(data, "<?xml") {
		return data + "\n<!-- " + marker + " -->\n"
	}
	return data + "\n# " + marker + "\n"
}

func ownedUnixMenu(t Tree) bool {
	if t == nil {
		return false
	}
	data := t[""]["data"]
	sep := "\n# obituary-menu-v1 "
	if strings.HasPrefix(data, "<?xml") {
		sep = "\n<!-- obituary-menu-v1 "
	}
	i := strings.LastIndex(data, sep)
	mode := os.FileMode(0600)
	if t[""]["mode"] == "700" {
		mode = 0700
	} else if t[""]["mode"] != "600" {
		return false
	}
	return i >= 0 && stampedUnixMenu(data[:i], mode) == data
}

// planUnixMenuChanges diffs installed Unix menu files against wanted ones,
// removing owned obsolete/1.x entries while preserving user-modified files.
func planUnixMenuChanges(goos string, reg Registry, all, want map[string]Tree, remove bool) ([]Change, error) {
	beforeSet := map[string]Tree{}
	preservedBundle := map[string]bool{}
	for path := range all {
		before, err := reg.ReadTree(path)
		if err != nil {
			return nil, err
		}
		beforeSet[path] = before
		if goos == "darwin" && before != nil && !ownedUnixMenu(before) {
			preservedBundle[unixContainerFor(goos, path)] = true
		}
	}
	var changes []Change
	for _, path := range slices.Sorted(maps.Keys(all)) {
		before := beforeSet[path]
		after := want[path]
		if remove {
			after = nil
		}
		if reflect.DeepEqual(before, after) {
			continue
		}
		if preservedBundle[unixContainerFor(goos, path)] {
			if after == nil {
				continue
			}
			return nil, fmt.Errorf("preserved modified workflow: %s", unixContainerFor(goos, path))
		}
		if before != nil && !ownedUnixMenu(before) {
			if remove || after == nil {
				continue
			}
			return nil, fmt.Errorf("preserved modified menu: %s", path)
		}
		changes = append(changes, Change{path, before, after})
	}
	return changes, nil
}

// inspectUnixMenuLanguage checks the requested language's native menus and
// scans every other supported language plus 1.x legacy paths so language
// switches never miss installed menus or duplicate leftover files.
func inspectUnixMenuLanguage(reg Registry, lang i18n.Language, menusFor func(i18n.Language) (map[string]Tree, error), legacyFn func() ([]string, error)) (Status, error) {
	want, err := menusFor(lang)
	if err != nil {
		return Status{}, err
	}
	var s Status
	matches := 0
	for path, expected := range want {
		before, err := reg.ReadTree(path)
		if err != nil {
			return s, err
		}
		s.Installed = s.Installed || before != nil
		if reflect.DeepEqual(before, expected) {
			matches++
		}
	}
	s.Current = matches == len(want)
	s.Detail = fmt.Sprintf("%d/%d", matches, len(want))
	otherPresent, err := hasOtherLanguageUnixMenus(reg, lang, want, menusFor)
	if err != nil {
		return s, err
	}
	if otherPresent {
		s.Installed = true
		s.Current = false
	}
	if !s.Installed && legacyFn != nil {
		legacy, err := legacyFn()
		if err != nil {
			return s, err
		}
		for _, path := range legacy {
			v, err := reg.ReadTree(path)
			if err != nil {
				return s, err
			}
			s.Installed = s.Installed || v != nil
		}
	}
	return s, nil
}

func hasOtherLanguageUnixMenus(reg Registry, lang i18n.Language, want map[string]Tree, menusFor func(i18n.Language) (map[string]Tree, error)) (bool, error) {
	for _, other := range i18n.SupportedLanguages() {
		if other == lang {
			continue
		}
		old, err := menusFor(other)
		if err != nil {
			return false, err
		}
		for path := range old {
			if _, shared := want[path]; shared {
				continue
			}
			v, err := reg.ReadTree(path)
			if err != nil {
				return false, err
			}
			if v != nil {
				return true, nil
			}
		}
	}
	return false, nil
}

// planUnixMenuLanguage unions every supported language's native menu paths
// alongside 1.x legacy paths so switching languages or uninstalling removes
// every owned old workflow or Nautilus script without leftovers.
func planUnixMenuLanguage(goos string, reg Registry, remove bool, lang i18n.Language, menusFor func(i18n.Language) (map[string]Tree, error), legacy []string) ([]Change, error) {
	want, err := menusFor(lang)
	if err != nil {
		return nil, err
	}
	all := map[string]Tree{}
	for _, other := range i18n.SupportedLanguages() {
		if other == lang {
			continue
		}
		alt, err := menusFor(other)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, alt)
	}
	maps.Copy(all, want)
	for _, path := range legacy {
		if _, exists := all[path]; !exists {
			all[path] = nil
		}
	}
	return planUnixMenuChanges(goos, reg, all, want, remove)
}
