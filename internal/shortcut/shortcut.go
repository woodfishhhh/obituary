// Package shortcut plans user-owned desktop entry points using integration receipts.
package shortcut

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const Name = "文件墓碑 FileTomb.lnk"

var legacyNames = []string{"讣告 Obituary.lnk", "Obituary.lnk"}

type Location string

const (
	StartMenu Location = "start-menu"
	Desktop   Location = "desktop"
)

// Codec separates Shell Link serialization from ownership and installation.
type Codec interface {
	Encode(target string) ([]byte, error)
	Target(data []byte) (string, error)
}

type descriptionReader interface {
	Description(data []byte) (string, error)
}

func locationDir(place Location) (string, error) {
	switch place {
	case Desktop:
		return userdirs.Desktop()
	case StartMenu:
		return userdirs.Programs()
	default:
		return "", fmt.Errorf("unknown shortcut location %q", place)
	}
}

func Paths(place Location) ([]string, error) {
	dir, err := locationDir(place)
	if err != nil {
		return nil, err
	}
	if place == Desktop {
		return []string{filepath.Join(dir, Name)}, nil
	}
	names := []string{Name, "FileTomb.lnk", "讣告 Obituary.lnk", "Obituary.lnk"}
	out := make([]string, 0, len(names)*2)
	for _, name := range names {
		out = append(out, filepath.Join(dir, name))
	}
	for _, name := range names {
		out = append(out, filepath.Join(dir, "Scoop Apps", name))
	}
	return out, nil
}

func legacyPaths(place Location) ([]string, error) {
	dir, err := locationDir(place)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(legacyNames))
	for _, name := range legacyNames {
		out = append(out, filepath.Join(dir, name))
	}
	return out, nil
}

func Target(executable string) string { return filepath.Join(filepath.Dir(executable), "obit-gui.exe") }

// Inspect includes installer and package-manager entries without claiming them.
func Inspect(codec Codec, executable string, place Location) (string, error) {
	paths, err := Paths(place)
	if err != nil {
		return "", err
	}
	return firstMatchingShortcut(codec, executable, paths)
}

func inspectCurrent(codec Codec, executable string, place Location) (string, error) {
	paths, err := Paths(place)
	if err != nil {
		return "", err
	}
	legacy, err := legacyPaths(place)
	if err != nil {
		return "", err
	}
	filtered := make([]string, 0, len(paths))
	for _, p := range paths {
		if !containsPath(legacy, p) {
			filtered = append(filtered, p)
		}
	}
	return firstMatchingShortcut(codec, executable, filtered)
}

func firstMatchingShortcut(codec Codec, executable string, paths []string) (string, error) {
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		got, err := codec.Target(data)
		if err != nil {
			return "", err
		}
		if strings.EqualFold(filepath.Clean(got), filepath.Clean(Target(executable))) {
			return path, nil
		}
	}
	return "", nil
}

func containsPath(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(filepath.Clean(item), filepath.Clean(target)) {
			return true
		}
	}
	return false
}

func Plan(codec Codec, executable string, place Location, enabled bool) ([]integrate.Change, error) {
	paths, err := Paths(place)
	if err != nil {
		return nil, err
	}
	legacyChanges, err := planLegacyCleanup(codec, executable, place)
	if err != nil {
		return nil, err
	}
	if enabled {
		present, err := inspectCurrent(codec, executable, place)
		if err != nil {
			return nil, err
		}
		if present != "" {
			existing, err := planExistingShortcut(executable, paths[0], present)
			return append(existing, legacyChanges...), err
		}
	}
	content, err := shortcutContent(codec, executable, enabled)
	if err != nil {
		return nil, err
	}
	changes, err := planReceipt(executable, paths[0], content, !enabled)
	return append(changes, legacyChanges...), err
}

func planLegacyCleanup(codec Codec, executable string, place Location) ([]integrate.Change, error) {
	legacy, err := legacyPaths(place)
	if err != nil {
		return nil, err
	}
	var out []integrate.Change
	for _, path := range legacy {
		changes, err := planLegacyFile(codec, executable, path)
		if err != nil {
			return nil, err
		}
		out = append(out, changes...)
	}
	return out, nil
}

func planLegacyFile(codec Codec, executable, path string) ([]integrate.Change, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	got, err := codec.Target(data)
	if err != nil || !strings.EqualFold(filepath.Clean(got), filepath.Clean(Target(executable))) {
		return nil, nil
	}
	has, err := hasReceipt(path)
	if err != nil {
		return nil, err
	}
	if has {
		return planReceipt(executable, path, nil, true)
	}
	if !legacyDescriptionOwned(codec, data) {
		return nil, nil
	}
	ch, err := integrate.PlanVerifiedRemoval(integrate.Scope{Global: true}, path, "remove legacy 1.x shortcut")
	if err != nil || ch.Action == "unchanged" {
		return nil, err
	}
	return []integrate.Change{ch}, nil
}

func legacyDescriptionOwned(codec Codec, data []byte) bool {
	reader, ok := codec.(descriptionReader)
	if !ok {
		return true
	}
	desc, err := reader.Description(data)
	if err != nil {
		return false
	}
	switch desc {
	case "", "Obituary init shortcut", "Obituary installer shortcut", "FileTomb init shortcut", "FileTomb installer shortcut":
		return true
	default:
		return false
	}
}

func shortcutContent(codec Codec, executable string, enabled bool) ([]byte, error) {
	if !enabled {
		return nil, nil
	}
	info, err := os.Stat(Target(executable))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("shortcut target is not a regular executable")
	}
	return codec.Encode(Target(executable))
}

func ReadTarget(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Native{}.Target(data)
}
