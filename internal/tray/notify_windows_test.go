//go:build windows

package tray

import (
	"context"
	"errors"
	"io"
	"log"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

func TestBalloonIconDataIsSilent(t *testing.T) {
	const (
		nifInfo       = 0x10
		niifUser      = 0x04
		niifNoSound   = 0x10
		niifLargeIcon = 0x20
	)
	data := balloonIconData("FileTomb · Expiring soon", "2 items (1.0 MiB)")
	if data.Flags != nifInfo {
		t.Fatalf("Flags = %#x, want %#x", data.Flags, nifInfo)
	}
	if data.InfoFlags != (niifUser | niifNoSound | niifLargeIcon) {
		t.Fatalf("InfoFlags = %#x, want NIIF_USER|NIIF_NOSOUND|NIIF_LARGE_ICON", data.InfoFlags)
	}
}

func TestBalloonNotificationAllowlistAndErrorClearsPage(t *testing.T) {
	t.Cleanup(func() { recordNotificationPage("") })

	// Invalid page is rejected by allowlist.
	if err := sendBalloonNotification(
		app.Notification{Kind: app.NotifyUpcoming, Title: "t", Body: "b", Page: "../evil"},
		func(string, string) error { return nil },
	); err != nil {
		t.Fatal(err)
	}
	if got := latestNotificationPage(); got != "" {
		t.Fatalf("disallowed page %q recorded", got)
	}

	// Valid page is recorded on success.
	if err := sendBalloonNotification(
		app.Notification{Kind: app.NotifyAttention, Title: "t", Body: "b", Page: "decisions"},
		func(string, string) error { return nil },
	); err != nil {
		t.Fatal(err)
	}
	if got := latestNotificationPage(); got != "decisions" {
		t.Fatalf("latestNotificationPage = %q, want decisions", got)
	}

	// Delivery failure clears stale target page.
	wantErr := errors.New("tray unavailable")
	if err := sendBalloonNotification(
		app.Notification{Kind: app.NotifyMilestone, Title: "t", Body: "b", Page: "graveyard"},
		func(string, string) error { return wantErr },
	); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if got := latestNotificationPage(); got != "" {
		t.Fatalf("failed send kept page %q", got)
	}
}

func TestBalloonUserClickOpensNotificationPage(t *testing.T) {
	t.Cleanup(func() { recordNotificationPage("") })

	opened := make(chan []string, 1)
	gui := guiAction{
		enabled: true,
		path:    "fixture-gui.exe",
		start: func(path string, args ...string) error {
			opened <- append([]string{path}, args...)
			return nil
		},
	}
	items := &fakeItem{}
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
	m := makeMenu(r, gui, menuUI{
		addItem:      items.AddSubMenuItem,
		addSeparator: func() {},
		tooltip:      func(string) {},
		notify:       func(string, string) error { return nil },
	}, func() i18n.Language { return i18n.English })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	defer func() { cancel(); <-done }()

	var sentTitle, sentBody string
	notifier := newTrayNotifier(func(n app.Notification) error {
		return sendBalloonNotification(n, func(title, body string) error {
			sentTitle, sentBody = title, body
			return nil
		})
	})
	if err := notifier.Notify(app.Notification{
		Kind:  app.NotifyUpcoming,
		Title: "FileTomb · Expiring soon",
		Body:  "2 items (4.0 MiB) will move to the graveyard within 24 hours. Click to review or extend.",
		Page:  "upcoming",
	}); err != nil {
		t.Fatal(err)
	}
	if sentTitle == "" || sentBody == "" {
		t.Fatal("notification was not delivered through balloon sender")
	}

	if !dispatchTrayMessageWithBalloon(wmSystrayMessage, ninBalloonUserClick, nil, m.triggerBalloonClick) {
		t.Fatal("NIN_BALLOONUSERCLICK was not handled")
	}
	select {
	case got := <-opened:
		if len(got) != 3 || got[0] != "fixture-gui.exe" || got[1] != "--page" || got[2] != "upcoming" {
			t.Fatalf("opened %v, want --page upcoming", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for balloon click to open upcoming page")
	}
}
