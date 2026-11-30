package doctor

import (
	"context"
	"fmt"
	"strconv"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func (lang diagnostics) activeProviders() *extres.Registry {
	src := lang.providers
	if src == nil {
		if svc, err := app.Open(); err == nil && len(svc.Providers) > 0 {
			src = svc.Providers
		} else {
			src = app.DefaultProviders()
		}
	}
	list := make([]extres.Provider, 0, len(src))
	for _, p := range src {
		list = append(list, p)
	}
	return extres.NewRegistry(list...)
}

func (lang diagnostics) diagnoseProviders(ctx context.Context, req extres.DiagnoseRequest) []DoctorCheck {
	reg := lang.activeProviders()
	var checks []DoctorCheck
	for _, kind := range reg.Kinds() {
		prov, ok := reg.Get(kind)
		if !ok {
			continue
		}
		checks = append(checks, lang.diagnoseProvider(ctx, prov, req)...)
	}
	return checks
}

func (lang diagnostics) diagnoseProvider(ctx context.Context, prov extres.Provider, req extres.DiagnoseRequest) []DoctorCheck {
	doc, ok := prov.(extres.Doctor)
	if !ok {
		return nil
	}
	raw := doc.Diagnose(ctx, req)
	out := make([]DoctorCheck, 0, len(raw))
	for _, item := range raw {
		out = append(out, lang.formatProviderCheck(item))
	}
	return out
}

func (lang diagnostics) formatProviderCheck(item extres.DoctorCheck) DoctorCheck {
	if detail, ok := lang.localizeProviderDetail(item); ok {
		return DoctorCheck{Name: item.Code, Status: item.Status, Detail: detail}
	}
	detail := item.Detail
	if detail == "" {
		detail = item.Summary
	}
	return DoctorCheck{Name: item.Code, Status: item.Status, Detail: detail}
}

func (lang diagnostics) localizeProviderDetail(item extres.DoctorCheck) (string, bool) {
	switch item.Summary {
	case "docker-available":
		return lang.Text("cli.doctor.containers_stop_at_expiry_and_retain_their", nil), true
	case "docker-unavailable":
		return lang.Text("cli.doctor.docker_unavailable_container_discovery_skipped", nil) + item.Data["diagnostic"], true
	case "docker-targets-ok":
		return lang.Text("cli.doctor.container_docker_endpoints_and_daemon_identities_are", nil), true
	case "docker-targets-legacy":
		n, _ := strconv.Atoi(item.Data["count"])
		return fmt.Sprintf(lang.Text("cli.doctor.legacy_v14_container_references_have_no_docker", nil), n), true
	case "podman-available":
		return lang.Text("cli.doctor.podman_available", nil), true
	case "podman-unavailable":
		return lang.Text("cli.doctor.podman_unavailable", nil) + item.Data["diagnostic"], true
	case "podman-targets-ok":
		return lang.Text("cli.doctor.podman_targets_ok", nil), true
	case "podman-targets-missing":
		n, _ := strconv.Atoi(item.Data["count"])
		return fmt.Sprintf(lang.Text("cli.doctor.podman_targets_missing", nil), n), true
	case "nerdctl-available":
		return lang.Text("cli.doctor.nerdctl_available", nil), true
	case "nerdctl-unavailable":
		return lang.Text("cli.doctor.nerdctl_unavailable", nil) + item.Data["diagnostic"], true
	case "nerdctl-targets-ok":
		return lang.Text("cli.doctor.nerdctl_targets_ok", nil), true
	case "nerdctl-targets-missing":
		n, _ := strconv.Atoi(item.Data["count"])
		return fmt.Sprintf(lang.Text("cli.doctor.nerdctl_targets_missing", nil), n), true
	}
	return lang.localizeVolumeDetail(item)
}

func (lang diagnostics) diagnoseDockerTargets(st ledger.State) DoctorCheck {
	req := extres.DiagnoseRequest{Records: lifecycle.ExternalResourceRecords(st)}
	for _, c := range lang.diagnoseProvider(context.Background(), app.DefaultProviders()[ledger.KindContainer], req) {
		if c.Name == "docker-targets" {
			return c
		}
	}
	return DoctorCheck{Name: "docker-targets", Status: "PASS"}
}

func (lang diagnostics) diagnoseDocker() DoctorCheck {
	for _, c := range lang.diagnoseProvider(context.Background(), app.DefaultProviders()[ledger.KindContainer], extres.DiagnoseRequest{}) {
		if c.Name == "docker" {
			return c
		}
	}
	return DoctorCheck{Name: "docker", Status: "INFO"}
}
