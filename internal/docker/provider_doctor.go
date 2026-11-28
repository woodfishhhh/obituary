package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	// BlockedDockerUnavailable is the proposal-view blocked code when Docker cannot be reached.
	BlockedDockerUnavailable = "docker-unavailable"
	// CheckDocker is the doctor check ID for Docker engine reachability and policy.
	CheckDocker = "docker"
	// CheckDockerTargets is the doctor check ID for pinned Docker endpoint/daemon metadata.
	CheckDockerTargets = "docker-targets"
	// CheckVolumeRecovery is the doctor check ID for unconfirmed Docker volume archives.
	CheckVolumeRecovery = "docker-volume-recovery"
)

var (
	_ extres.Doctor = (*ContainerProvider)(nil)
	_ extres.Doctor = (*VolumeProvider)(nil)
)

type availabilityChecker interface {
	Available(context.Context) error
}

// Available checks Docker daemon reachability on the selected (or context-pinned) target.
func (p *ContainerProvider) Available(ctx context.Context) (string, error) {
	if p == nil || p.client == nil {
		return BlockedDockerUnavailable, ErrUnavailable
	}
	var err error
	if checker, ok := p.client.(availabilityChecker); ok {
		err = checker.Available(ctx)
	} else {
		_, err = p.client.ListIDs(ctx)
	}
	if errors.Is(err, ErrUnavailable) {
		return BlockedDockerUnavailable, err
	}
	return "", err
}

// Diagnose checks Docker target pinning metadata and Docker engine reachability.
func (p *ContainerProvider) Diagnose(ctx context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	return []extres.DoctorCheck{
		diagnoseContainerTargets(req),
		p.diagnoseContainerEngine(ctx),
	}
}

func diagnoseContainerTargets(req extres.DiagnoseRequest) extres.DoctorCheck {
	if req.HomeError != "" {
		return extres.DoctorCheck{Code: CheckDockerTargets, Status: "FAIL", Summary: "home-error", Detail: req.HomeError}
	}
	if req.StoreError != "" {
		return extres.DoctorCheck{Code: CheckDockerTargets, Status: "WARN", Summary: "store-error", Detail: req.StoreError}
	}
	legacy := countLegacyContainerTargets(req.Records)
	if legacy > 0 {
		return extres.DoctorCheck{
			Code:    CheckDockerTargets,
			Status:  "WARN",
			Summary: "docker-targets-legacy",
			Detail:  fmt.Sprintf("%d legacy v14 container references have no Docker endpoint or daemon identity", legacy),
			Data:    map[string]string{"count": strconv.Itoa(legacy)},
		}
	}
	return extres.DoctorCheck{
		Code:    CheckDockerTargets,
		Status:  "PASS",
		Summary: "docker-targets-ok",
		Detail:  "Container Docker endpoints and daemon identities are recorded.",
	}
}

func countLegacyContainerTargets(records []extres.ResourceRecord) int {
	count := 0
	for _, rec := range records {
		if rec.Kind != KindContainer {
			continue
		}
		id, err := DecodeContainerCredential(rec.Credential)
		if err == nil && id.Target == nil {
			count++
		}
	}
	return count
}

func (p *ContainerProvider) diagnoseContainerEngine(ctx context.Context) extres.DoctorCheck {
	_, err := p.Available(ctx)
	if err != nil {
		diag := Diagnostic(err)
		return extres.DoctorCheck{
			Code:    CheckDocker,
			Status:  "INFO",
			Summary: "docker-unavailable",
			Detail:  "Docker unavailable; container discovery skipped: " + diag,
			Data:    map[string]string{"diagnostic": diag},
		}
	}
	return extres.DoctorCheck{
		Code:    CheckDocker,
		Status:  "PASS",
		Summary: "docker-available",
		Detail:  "Containers stop at expiry and retain their writable layers; recycle mode and named volumes are untouched.",
	}
}

// Available checks Docker daemon reachability for volume operations.
func (p *VolumeProvider) Available(ctx context.Context) (string, error) {
	if p == nil || p.client == nil {
		return BlockedDockerUnavailable, ErrVolumeUnavailable
	}
	if checker, ok := p.client.(availabilityChecker); ok {
		err := checker.Available(ctx)
		if errors.Is(err, ErrUnavailable) {
			return BlockedDockerUnavailable, err
		}
		return "", err
	}
	return "", nil
}

// Diagnose performs read-only inspection of graveyard/docker-volumes under
// req.Home via os.OpenRoot, reporting any unconfirmed or incomplete archives.
func (p *VolumeProvider) Diagnose(_ context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	if req.Home == "" || req.HomeError != "" {
		return nil
	}
	root, err := os.OpenRoot(req.Home)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []extres.DoctorCheck{{Code: CheckVolumeRecovery, Status: "WARN", Summary: "volume-error", Detail: err.Error()}}
	}
	defer root.Close()
	dir := req.VolumeDir
	if dir == "" {
		dir = "graveyard/docker-volumes"
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return []extres.DoctorCheck{{Code: CheckVolumeRecovery, Status: "WARN", Summary: "volume-error", Detail: err.Error()}}
	}
	burials, itemNames := indexVolumeRecords(req.Records)
	var rows []extres.DoctorCheck
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if check, ok := diagnoseVolumeEntry(root, req.Home, filepath.Join(dir, entry.Name(), "volume.tar"), burials, itemNames); ok {
			rows = append(rows, check)
		}
	}
	return rows
}

func indexVolumeRecords(records []extres.ResourceRecord) (map[int64]string, map[int64]string) {
	burials := map[int64]string{}
	itemNames := map[int64]string{}
	for _, rec := range records {
		if rec.Kind != KindDockerVolume {
			continue
		}
		switch rec.Scope {
		case "burial":
			burials[rec.ID] = rec.Grave
		case "item":
			if rec.Credential.Display != "" {
				itemNames[rec.ID] = rec.Credential.Display
			}
		}
	}
	return burials, itemNames
}

func diagnoseVolumeEntry(root *os.Root, home, archive string, burials, itemNames map[int64]string) (extres.DoctorCheck, bool) {
	entryDir := filepath.Dir(archive)
	fullDir := filepath.Join(home, entryDir)
	prefix, _, _ := strings.Cut(filepath.Base(entryDir), "-")
	id, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil || id < 1 {
		return volumeWarning("volume-entry-invalid", fmt.Sprintf("%s: invalid Docker volume entry %q", fullDir, prefix), map[string]string{"dir": fullDir, "prefix": prefix}), true
	}
	full := filepath.Join(root.Name(), archive)
	if recorded, ok := burials[id]; ok && recorded == full {
		return extres.DoctorCheck{}, false
	}
	return diagnoseVolumeManifest(root, fullDir, archive, id, itemNames)
}

func diagnoseVolumeManifest(root *os.Root, fullDir, archive string, id int64, itemNames map[int64]string) (extres.DoctorCheck, bool) {
	full := filepath.Join(root.Name(), archive)
	manifest := archive + ".json"
	info, err := root.Lstat(manifest)
	if errors.Is(err, fs.ErrNotExist) {
		return diagnoseIncompleteVolume(root, fullDir, archive, id, itemNames)
	}
	if err != nil {
		return volumeWarning("volume-error", fmt.Sprintf("%s: %v", fullDir, err), map[string]string{"dir": fullDir, "err": err.Error()}), true
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return volumeWarning("volume-manifest-invalid", fmt.Sprintf("%s: invalid volume manifest: %s", fullDir, manifest), map[string]string{"dir": fullDir, "manifest": manifest}), true
	}
	data, err := root.ReadFile(manifest)
	if err != nil {
		return volumeWarning("volume-error", fmt.Sprintf("%s: %v", fullDir, err), map[string]string{"dir": fullDir, "err": err.Error()}), true
	}
	return parseVolumeManifest(fullDir, full, id, data), true
}

func parseVolumeManifest(fullDir, full string, id int64, data []byte) extres.DoctorCheck {
	var m struct {
		Version int     `json:"version"`
		ID      int64   `json:"id"`
		Kind    string  `json:"kind"`
		Path    string  `json:"path"`
		Grave   string  `json:"grave"`
		Volume  *Volume `json:"volume"`
		Phase   string  `json:"volumePhase"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return volumeWarning("volume-error", fmt.Sprintf("%s: %v", fullDir, err), map[string]string{"dir": fullDir, "err": err.Error()})
	}
	if m.Version != 1 || m.ID != id || m.Kind != KindDockerVolume || m.Grave != full || m.Volume == nil || m.Volume.Check() != nil || m.Volume.Name != m.Path {
		return volumeWarning("volume-manifest-mismatch", fmt.Sprintf("%s: volume manifest does not match archive %s", fullDir, full), map[string]string{"dir": fullDir, "archive": full})
	}
	summary, headline := volumePhaseText(m.Phase)
	if summary == "" {
		return volumeWarning("volume-phase-unknown", fmt.Sprintf("%s: unknown volume manifest phase %q", fullDir, m.Phase), map[string]string{"dir": fullDir, "phase": m.Phase})
	}
	detail := fmt.Sprintf("%s; On the original Docker daemon (%s), run docker volume inspect -- %s. Keep %s and its manifest; only committed burials appear in obit graveyard.",
		headline, m.Volume.Target.DaemonID, m.Volume.Name, full)
	return volumeWarning(summary, detail, map[string]string{
		"daemon":  m.Volume.Target.DaemonID,
		"volume":  m.Volume.Name,
		"archive": full,
	})
}

func volumePhaseText(phase string) (summary, headline string) {
	switch phase {
	case "":
		return "volume-unconfirmed", "Archive verified, removal unconfirmed"
	case "events-incomplete":
		return "volume-events", "Archive verified, removal event evidence incomplete"
	case "removed":
		return "volume-commit", "Removal confirmed, ledger commit unconfirmed"
	default:
		return "", ""
	}
}

func diagnoseIncompleteVolume(root *os.Root, fullDir, archive string, id int64, itemNames map[int64]string) (extres.DoctorCheck, bool) {
	for _, file := range []string{archive + ".partial", archive} {
		if _, err := root.Lstat(file); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return volumeWarning("volume-error", fmt.Sprintf("%s: %v", fullDir, err), map[string]string{"dir": fullDir, "err": err.Error()}), true
		}
		name := fmt.Sprintf("#%d", id)
		if volName := itemNames[id]; volName != "" {
			name += " " + volName
		}
		fullPath := filepath.Join(root.Name(), file)
		detail := fmt.Sprintf("%s: archive incomplete or missing its manifest. Check obit list on this installation; keep %s and do not restore from an unverified archive.", name, fullPath)
		return volumeWarning("volume-incomplete", detail, map[string]string{"name": name, "path": fullPath}), true
	}
	return extres.DoctorCheck{}, false
}

func volumeWarning(summary, detail string, data map[string]string) extres.DoctorCheck {
	return extres.DoctorCheck{
		Code:    CheckVolumeRecovery,
		Status:  "WARN",
		Summary: summary,
		Detail:  detail,
		Data:    data,
	}
}
