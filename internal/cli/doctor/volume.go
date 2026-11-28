package doctor

import (
	"context"
	"fmt"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func (lang diagnostics) localizeVolumeDetail(item extres.DoctorCheck) (string, bool) {
	switch item.Summary {
	case "volume-entry-invalid":
		return fmt.Sprintf("%s: "+lang.Text("cli.doctor.volume_entry_invalid", nil), item.Data["dir"], item.Data["prefix"]), true
	case "volume-manifest-invalid":
		return fmt.Sprintf("%s: "+lang.Text("cli.doctor.volume_manifest_invalid", nil), item.Data["dir"], item.Data["manifest"]), true
	case "volume-manifest-mismatch":
		return fmt.Sprintf("%s: "+lang.Text("cli.doctor.volume_manifest_mismatch", nil), item.Data["dir"], item.Data["archive"]), true
	case "volume-phase-unknown":
		return fmt.Sprintf("%s: "+lang.Text("cli.doctor.volume_phase_unknown", nil), item.Data["dir"], item.Data["phase"]), true
	case "volume-unconfirmed", "volume-events", "volume-commit":
		key := map[string]string{
			"volume-unconfirmed": "cli.doctor.volume_unconfirmed",
			"volume-events":      "cli.doctor.volume_events",
			"volume-commit":      "cli.doctor.volume_commit",
		}[item.Summary]
		inspect := fmt.Sprintf(lang.Text("cli.doctor.volume_inspect", nil), item.Data["daemon"], item.Data["volume"], item.Data["archive"])
		return lang.Text(key, nil) + "; " + inspect, true
	case "volume-incomplete":
		return fmt.Sprintf(lang.Text("cli.doctor.volume_incomplete", nil), item.Data["name"], item.Data["path"]), true
	}
	return "", false
}

func volumeArchiveRelDir() string {
	const dir = "graveyard/docker-volumes"
	return dir
}

func (lang diagnostics) diagnoseVolumeRecovery(home string, st ledger.State) []DoctorCheck {
	req := extres.DiagnoseRequest{
		Home:      home,
		VolumeDir: volumeArchiveRelDir(),
		Records:   lifecycle.ExternalResourceRecords(st),
	}
	return lang.diagnoseProvider(context.Background(), app.DefaultProviders()[ledger.KindDockerVolume], req)
}
