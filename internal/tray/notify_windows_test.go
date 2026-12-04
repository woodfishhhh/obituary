//go:build windows

package tray

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/app"
)

func TestWindowsToastXMLIsSilentAndEscaped(t *testing.T) {
	title := "FileTomb · Expiring soon <1>"
	body := `3 items (12.5 MiB) & more "quotes"`
	raw := buildToastXML(title, body)
	if !strings.Contains(raw, `<audio silent="true"/>`) {
		t.Fatalf("missing silent audio element: %s", raw)
	}
	var parsed struct {
		Duration string   `xml:"duration,attr"`
		Text     []string `xml:"visual>binding>text"`
		Audio    struct {
			Silent string `xml:"silent,attr"`
		} `xml:"audio"`
	}
	if err := xml.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Duration != "short" || parsed.Audio.Silent != "true" || len(parsed.Text) != 2 || parsed.Text[0] != title || parsed.Text[1] != body {
		t.Fatalf("parsed toast mismatch: %+v", parsed)
	}
	if !strings.HasSuffix(truncateToastText(strings.Repeat("a", 500)), "…") {
		t.Fatal("expected long text truncation")
	}
}

func TestTrayNotifierDelegatesOffline(t *testing.T) {
	var got []app.Notification
	n := newTrayNotifier(func(msg app.Notification) error {
		got = append(got, msg)
		return nil
	})
	want := app.Notification{Kind: app.NotifyAttention, Title: "Title", Body: "Body", Page: "decisions"}
	if err := n.Notify(want); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
