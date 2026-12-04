//go:build windows

// Package contextmenu owns the opt-in classic Explorer verbs, not background notifications.
package contextmenu

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"golang.org/x/sys/windows"
)

const (
	AppID        = "FileTomb.ContextMenu"
	ownerName    = "FileTombOwner"
	manifestName = "FileTombManifest"
	owner        = "filetomb-context-menu-v2"

	legacyAppID        = "Obituary.ContextMenu"
	legacyOwnerName    = "ObituaryOwner"
	legacyManifestName = "ObituaryManifest"
	legacyOwner        = "obituary-context-menu-v1"
)

// Tree contains relative key paths and REG_SZ values. A nil Tree means absent.
type Tree map[string]map[string]string

// Registry is rooted at HKCU\Software\Classes in production, a disposable key in tests.
type Registry interface {
	ReadTree(path string) (Tree, error)
	// CompareAndSwap rechecks Before and mutates through the same native boundary.
	CompareAndSwap(change Change) error
	Lock() (func(), error)
}

type Change struct {
	Path          string
	Before, After Tree
}

// Plan inspects existing registration before proposing installation changes.
// The registry manifest proves the whole owned subtree; foreign edits are preserved.
func Plan(reg Registry, executable string, uninstall bool) ([]Change, error) {
	return PlanLanguage(reg, executable, uninstall, config.UILanguage())
}

// PlanLanguage previews the requested language without changing config or keys.
// It also plans atomic removal of owned 1.x Obituary.* keys to prevent duplicates.
func PlanLanguage(reg Registry, executable string, uninstall bool, language i18n.Language) ([]Change, error) {
	wanted, err := registration(executable, language)
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, path := range sortedKeys(wanted) {
		before, err := reg.ReadTree(path)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", path, err)
		}
		if before != nil && !owned(before) {
			return nil, fmt.Errorf("preserved %s: not owned by FileTomb or changed since installation", path)
		}
		after := wanted[path]
		if uninstall {
			after = nil
		}
		if !reflect.DeepEqual(before, after) {
			changes = append(changes, Change{path, before, after})
		}
	}
	legacyChanges, err := planOwnedRemovals(reg, legacyClassicPaths())
	if err != nil {
		return nil, err
	}
	return append(changes, legacyChanges...), nil
}

func planOwnedRemovals(reg Registry, paths []string) ([]Change, error) {
	var changes []Change
	for _, path := range paths {
		before, err := reg.ReadTree(path)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", path, err)
		}
		if before == nil {
			continue
		}
		if !owned(before) {
			return nil, fmt.Errorf("preserved %s: not owned by FileTomb or changed since installation", path)
		}
		changes = append(changes, Change{Path: path, Before: before, After: nil})
	}
	return changes, nil
}

func Apply(reg Registry, changes []Change) error {
	_, err := ApplyWithReceipt(reg, changes)
	return err
}

type Status struct {
	Installed, Current    bool
	LabelLanguageMismatch bool // The complete registration matches another supported UI language.
	Detail                string
}

func Inspect(reg Registry, executable string) (Status, error) {
	return InspectLanguage(reg, executable, config.UILanguage())
}

func InspectLanguage(reg Registry, executable string, language i18n.Language) (Status, error) {
	return InspectDisplay(reg, executable, language, nil)
}

func InspectDisplay(reg Registry, executable string, language i18n.Language, l *i18n.Localizer) (Status, error) {
	wanted, err := registration(executable, language)
	if err != nil {
		return Status{}, err
	}
	var st Status
	actual := make(map[string]Tree, len(wanted))
	for _, path := range sortedKeys(wanted) {
		tree, err := reg.ReadTree(path)
		if err != nil {
			return st, err
		}
		st.Installed = st.Installed || tree != nil
		actual[path] = tree
	}
	legacyFound, err := existingPaths(reg, legacyClassicPaths())
	if err != nil {
		return st, err
	}
	if len(legacyFound) > 0 {
		st.Installed = true
	}
	st.Current = len(legacyFound) == 0 && reflect.DeepEqual(actual, wanted)
	switch {
	case !st.Installed:
		st.Detail = l.HostText("not installed; obit init --context-menu --yes")
	case st.Current:
		st.Detail = l.HostText("classic context menu installed; commands use current executable: ") + executable
	default:
		if len(legacyFound) == 0 {
			other, alternate, matched, err := matchAlternateRegistration(executable, language, actual)
			if err != nil {
				return st, err
			}
			if matched {
				st.LabelLanguageMismatch = true
				wanted = alternate
				st.Detail = labelLanguageMismatchNote(l, other, language)
			}
		}
		if !st.LabelLanguageMismatch {
			st.Detail = l.HostText("incomplete, modified or commands do not use current executable (") + executable + "): "
		}
	}
	var entries []string
	for _, path := range legacyFound {
		st.Detail += path + "; "
	}
	for _, path := range sortedKeys(wanted) {
		if st.Installed && !reflect.DeepEqual(actual[path], wanted[path]) {
			st.Detail += path + "; "
		}
		entries = append(entries, registrationDetails(l, path, actual[path], wanted[path])...)
	}
	st.Detail += "\n" + strings.Join(entries, "\n")
	return st, nil
}

func matchAlternateRegistration(executable string, current i18n.Language, actual map[string]Tree) (i18n.Language, map[string]Tree, bool, error) {
	for _, other := range i18n.SupportedLanguages() {
		if other == current {
			continue
		}
		alternate, err := registration(executable, other)
		if err != nil {
			return "", nil, false, err
		}
		if reflect.DeepEqual(actual, alternate) {
			return other, alternate, true, nil
		}
	}
	return "", nil, false, nil
}

func labelLanguageMismatchNote(l *i18n.Localizer, installed, current i18n.Language) string {
	if l == nil {
		l = i18n.NewLocalizer(i18n.English)
	}
	if installed == i18n.Chinese && current == i18n.English {
		return l.Text("cli.host.registry.chinese_labels", nil)
	}
	if installed == i18n.English && current == i18n.Chinese {
		return l.Text("cli.host.registry.english_labels", nil)
	}
	return l.Text("cli.host.registry.language_mismatch", map[string]any{
		"MenuLanguage":      registryLanguageName(l, installed),
		"InterfaceLanguage": registryLanguageName(l, current),
	})
}

func registryLanguageName(l *i18n.Localizer, lang i18n.Language) string {
	switch lang {
	case i18n.Chinese:
		return l.Text("cli.host.registry.lang.zh_cn", nil)
	case i18n.TraditionalChinese:
		return l.Text("cli.host.registry.lang.zh_tw", nil)
	case i18n.Japanese:
		return l.Text("cli.host.registry.lang.ja", nil)
	default:
		return l.Text("cli.host.registry.lang.en", nil)
	}
}

func existingPaths(reg Registry, paths []string) ([]string, error) {
	var found []string
	for _, path := range paths {
		tree, err := reg.ReadTree(path)
		if err != nil {
			return nil, err
		}
		if tree != nil {
			found = append(found, path)
		}
	}
	return found, nil
}

func registrationDetails(l *i18n.Localizer, path string, actual, wanted Tree) []string {
	var details []string
	for _, key := range sortedKeys(wanted) {
		label := wanted[key]["MUIVerb"]
		if label == "" {
			label = wanted[key]["DisplayName"]
		}
		if label == "" {
			continue
		}
		status := "PASS"
		for child, values := range wanted {
			if (key == "" || child == key || strings.HasPrefix(child, key+`\`)) && !reflect.DeepEqual(actual[child], values) {
				status = "WARN"
			}
		}
		if actual == nil {
			status = l.HostText("INFO (missing)")
		}
		if l != nil {
			status = l.Label(status)
		}
		details = append(details, fmt.Sprintf("%s %s [%s] %s", status, path, key, label))
	}
	return details
}

func owned(tree Tree) bool {
	return ownedBy(tree, ownerName, manifestName, owner) ||
		ownedBy(tree, legacyOwnerName, legacyManifestName, legacyOwner)
}

func ownedBy(tree Tree, keyName, manName, expectedOwner string) bool {
	root := tree[""]
	if root[keyName] != expectedOwner {
		return false
	}
	var saved Tree
	if json.Unmarshal([]byte(root[manName]), &saved) != nil {
		return false
	}
	actual := maps.Clone(tree)
	actual[""] = maps.Clone(root)
	delete(actual[""], keyName)
	delete(actual[""], manName)
	return reflect.DeepEqual(actual, saved)
}

func legacyClassicPaths() []string {
	return []string{
		legacyAppID,
		`AppUserModelId\` + legacyAppID,
		`*\shell\Obituary.Mark`,
		`*\shell\Obituary.Bury`,
		`*\shell\Obituary.Resurrect`,
		`Directory\shell\Obituary.Mark`,
		`Directory\shell\Obituary.Bury`,
		`Directory\shell\Obituary.Resurrect`,
		`Directory\Background\shell\Obituary.Policy`,
	}
}

func classicVerbPaths() []string {
	paths := []string{
		AppID,
		`*\shell\FileTomb.Mark`,
		`*\shell\FileTomb.Spare`,
		`*\shell\FileTomb.Bury`,
		`*\shell\FileTomb.Resurrect`,
		`Directory\shell\FileTomb.Mark`,
		`Directory\shell\FileTomb.Spare`,
		`Directory\shell\FileTomb.Bury`,
		`Directory\shell\FileTomb.Resurrect`,
		`Directory\Background\shell\FileTomb.Policy`,
	}
	for _, action := range []string{"1d", "7d", "30d", "bury", "spare"} {
		paths = append(paths, `CLSID\`+dropClasses[action])
	}
	return paths
}

func appUserModelTree(language i18n.Language) (Tree, error) {
	tree := Tree{"": {"DisplayName": language.Text(i18n.AppName)}}
	return signTree(tree)
}

func signTree(tree Tree) (Tree, error) {
	data, err := json.Marshal(tree)
	if err != nil {
		return nil, err
	}
	tree[""][ownerName], tree[""][manifestName] = owner, string(data)
	return tree, nil
}

func registration(executable string, language i18n.Language) (map[string]Tree, error) {
	abs, err := pathutil.Abs(executable)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(executable) || strings.ContainsAny(executable, "\x00\"") {
		return nil, errors.New("context menu requires an absolute executable path without quotes")
	}
	daemon := filepath.Join(filepath.Dir(abs), "obitd.exe")
	icon := daemon + ",-3"
	command := func(action, operand string) string {
		// No shell: Explorer -> GUI obitd -> CreateProcess(obit.exe). Quote even
		// placeholder arguments with no spaces; Explorer substitutes them later.
		return windows.ComposeCommandLine([]string{daemon, "--context-menu", abs, action}) + " \"" + operand + "\""
	}
	wanted := map[string]Tree{AppID: markTree(language)}
	for action, clsid := range dropClasses {
		wanted[`CLSID\`+clsid] = Tree{
			"":              {"DisplayName": language.Text(i18n.AppName)},
			"LocalServer32": {"": windows.ComposeCommandLine([]string{daemon, "--context-menu-server", abs, action})},
		}
	}
	for _, association := range []string{"*", "Directory"} {
		wanted[association+`\shell\FileTomb.Mark`] = Tree{"": {
			"MUIVerb": language.Text(i18n.Mark), "Icon": icon, "ExtendedSubCommandsKey": AppID, "MultiSelectModel": "Player",
		}}
		wanted[association+`\shell\FileTomb.Spare`] = Tree{
			"":           {"MUIVerb": language.Text(i18n.SpareForever), "Icon": icon, "MultiSelectModel": "Player"},
			"DropTarget": {"CLSID": dropClasses["spare"]},
		}
		wanted[association+`\shell\FileTomb.Bury`] = Tree{
			"":           {"MUIVerb": language.Text(i18n.BuryNow), "Icon": icon, "MultiSelectModel": "Player"},
			"DropTarget": {"CLSID": dropClasses["bury"]},
		}
		wanted[association+`\shell\FileTomb.Resurrect`] = Tree{
			"":        {"MUIVerb": language.Text(i18n.ResurrectLatest), "Icon": icon, "MultiSelectModel": "Single"},
			"command": {"": command("resurrect", "%1")},
		}
	}
	wanted[`Directory\Background\shell\FileTomb.Policy`] = Tree{
		// A volume root ends in a backslash, which would escape the closing
		// argv quote. The directory's \. suffix preserves its meaning.
		"": {"MUIVerb": language.Text(i18n.FolderPolicy), "Icon": icon}, "command": {"": command("policy", `%V\.`)},
	}
	wanted[`AppUserModelId\`+AppID] = Tree{"": {"DisplayName": language.Text(i18n.AppName)}}
	for path, tree := range wanted {
		signed, err := signTree(tree)
		if err != nil {
			return nil, err
		}
		wanted[path] = signed
	}
	return wanted, nil
}

func markTree(language i18n.Language) Tree {
	// Microsoft Learn: "Creating Cascading Menus with ExtendedSubCommandsKey".
	// A shared verb set under HKCU\Software\Classes avoids HKLM CommandStore.
	tree := Tree{"": {}, "shell": {}}
	for i, p := range []struct {
		key      i18n.Key
		duration string
	}{{i18n.OneDay, "1d"}, {i18n.SevenDays, "7d"}, {i18n.ThirtyDays, "30d"}} {
		key := fmt.Sprintf(`shell\%02d`, i+1)
		tree[key] = map[string]string{"MUIVerb": language.Text(p.key), "MultiSelectModel": "Player"}
		tree[key+`\DropTarget`] = map[string]string{"CLSID": dropClasses[p.duration]}
	}
	return tree
}
