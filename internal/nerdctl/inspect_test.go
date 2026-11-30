package nerdctl_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestNerdctlFlexibleJSONParsingAcrossVersions(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	// Write raw inspect JSON simulating older nerdctl quirks: Go time.String Created,
	// empty StartedAt "", top-level Labels + HostConfig.Binds, array ps format, and omitted Client.Namespace.
	id := strings.Repeat("8", 64)
	raw := []map[string]any{{
		"ID":      id,
		"Created": "2026-11-30 10:00:00.123456 +0000 UTC",
		"Name":    "",
		"Labels":  map[string]string{"nerdctl/name": "legacy-app"},
		"State":   map[string]any{"Status": "running", "Running": false, "StartedAt": ""},
		"HostConfig": map[string]any{
			"AutoRemove": false,
			"Binds": []string{
				`C:\work\repo:/workspace:ro`,
				`C:/work/alt:/alt`,
				`/srv/app:/app`,
				`C:relpath:/bad-rel`,
				`D::/bad-empty`,
				`named-vol:/data`,
			},
		},
	}}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OBIT_FAKE_NERDCTL_EMPTY_STARTED_AT", "1")
	t.Setenv("OBIT_FAKE_NERDCTL_PS_FORMAT", "array")
	t.Setenv("OBIT_FAKE_NERDCTL_OMIT_CLIENT_NS", "1")
	t.Setenv("OBIT_FAKE_NERDCTL_INSPECT_SINGLE", "1")

	got, err := cli.Inspect(context.Background(), id)
	if err != nil {
		t.Fatalf("Inspect legacy JSON: %v", err)
	}
	if got.Name != "legacy-app" || !got.Running || got.StartedAt != "" || got.Target.Namespace != "default" {
		t.Fatalf("unexpected decoded legacy container: %+v", got)
	}
	if len(got.Binds) != 3 || got.Binds[0] != `C:\work\repo` || got.Binds[1] != `C:/work/alt` || got.Binds[2] != "/srv/app" {
		t.Fatalf("unexpected HostConfig.Binds parsing: %+v", got.Binds)
	}
	ids, err := cli.ListIDs(context.Background())
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("ListIDs array format: %v %v", ids, err)
	}
}
