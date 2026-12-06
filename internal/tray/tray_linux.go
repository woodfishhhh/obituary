//go:build linux && desktop

// Package tray is the Linux presentation layer. Actions live in app and can
// be exercised without creating an icon or starting a desktop application.
package tray

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/buildinfo"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/update"
)

// Embedded Linux PNG icon from docs/assets/brand/obituary-icon-128.png.
//
//go:embed obituary.png
var icon []byte

type menu struct {
	resident                        *app.Resident
	gui                             menuItem
	update                          menuItem
	radar                           menuItem
	decisions                       menuItem
	openGUI                         guiAction
	status, recent, upcoming, pause menuItem
	open, quit                      menuItem
	rows                            []menuItem
	ui                              menuUI
	language                        i18n.Language
	loadLanguage                    func() i18n.Language
	rowCancel                       context.CancelFunc
	actions                         chan func() error
	activate                        chan struct{}
}

// Run keeps the native loop on the main thread to meet its threading contract;
// menu callbacks and the background service use Go goroutines.
func Run(svc *lifecycle.Service, logger *log.Logger) error {
	if !watcherAvailable() {
		return app.Serve(svc, logger)
	}
	r, err := app.NewResident(svc, logger)
	if err != nil || r == nil {
		return err
	}
	defer r.Close()
	app.SetNotifier(newTrayNotifier(deliverNotification))
	defer app.SetNotifier(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tuner := NewMemoryTuner()
	tuner.ApplyDefaults()
	changed := make(chan struct{}, 1)
	r.Changed = func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	// Register Activate before systray.Run so ItemIsMenu is exported as false
	// without racing nativeStart while Menu stays available for right-click.
	activate := make(chan struct{}, 1)
	systray.SetOnTapped(func() {
		select {
		case activate <- struct{}{}:
		default:
		}
	})
	defer systray.SetOnTapped(nil)
	done := make(chan error, 1)
	systray.Run(func() {
		m := newMenu(r)
		m.activate = activate
		// systray drops clicks with no receiver. Quit must work during a menu refresh.
		go func() {
			select {
			case <-ctx.Done():
			case <-m.quit.clicks():
				cancel()
			}
		}()
		tuner.StartIdleLoop(ctx, defaultFreeOSInterval)
		go func() { done <- r.Run(ctx); systray.Quit() }()
		go m.run(ctx, changed, logger)
	}, cancel)
	cancel()
	return <-done
}

func watcherAvailable() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	return conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").Call("org.freedesktop.DBus.Peer.Ping", 0).Err == nil
}

func newMenu(r *app.Resident) *menu {
	systray.SetIcon(icon)
	exe, err := os.Executable()
	gui := newGUIAction(exe, startGUI)
	if err != nil {
		gui.enabled, gui.detail = false, err.Error()
	}
	return makeMenu(r, gui, menuUI{
		addItem:      func(title, tooltip string) menuItem { return nativeItem{systray.AddMenuItem(title, tooltip)} },
		addSeparator: systray.AddSeparator,
		tooltip:      systray.SetTooltip,
		notify:       showBalloon,
	}, config.UILanguage)
}

func (m *menu) triggerOpenGUI() {
	select {
	case m.activate <- struct{}{}:
	default:
	}
}

func (m *menu) run(ctx context.Context, changed <-chan struct{}, logger *log.Logger) {
	m.refresh(ctx)
	defer m.rowCancel()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-m.open.clicks():
			err = openDirectory(m.resident.Service.Store.Home)
		case <-m.gui.clicks():
			err = m.openGUI.open()
		case <-m.activate:
			err = m.openGUI.open()
		case <-m.update.clicks():
			err = m.openGUI.open()
		case <-m.radar.clicks():
			err = m.openGUI.openPage("radar")
		case <-m.decisions.clicks():
			err = m.openGUI.openPage("decisions")
		case <-m.pause.clicks():
			err = m.togglePause()
			m.refresh(ctx)
		case action := <-m.actions:
			err = action()
			m.refresh(ctx)
		case <-changed:
			m.refresh(ctx)
		}
		if err != nil {
			text := fmt.Sprintf(m.language.Text(i18n.Incomplete), err)
			m.status.SetTitle(label(text))
			logger.Printf("tray: %v", err)
			m.tell(i18n.NotCompleted, err.Error())
		}
	}
}

func (m *menu) togglePause() error {
	home := m.resident.Service.Store.Home
	paused, err := app.Paused(home)
	if err != nil {
		return err
	}
	return app.SetPaused(home, !paused)
}

func (m *menu) refresh(ctx context.Context) {
	m.localize()
	m.refreshUpdate()
	m.refreshDecisions()
	if m.rowCancel != nil {
		m.rowCancel()
	}
	for _, row := range m.rows {
		row.Remove()
	}
	m.rows = nil
	ctx, m.rowCancel = context.WithCancel(ctx)
	m.status.SetTitle(label(m.summary()))
	if err := m.recentRows(ctx); err != nil {
		m.status.SetTitle(label(fmt.Sprintf(m.language.Text(i18n.ReadGravesFailed), err)))
	}
	if err := m.upcomingRows(ctx); err != nil {
		m.status.SetTitle(label(fmt.Sprintf(m.language.Text(i18n.ReadUpcomingFailed), err)))
	}
}

// summary is the status row: what happens next and what can be resurrected.
func (m *menu) summary() string {
	paused, err := app.Paused(m.resident.Service.Store.Home)
	if err != nil {
		return err.Error()
	}
	m.showPaused(paused)
	due, graves, err := m.resident.Counts(time.Now())
	if err != nil {
		return fmt.Sprintf(m.language.Text(i18n.ReadGravesFailed), err)
	}
	if paused {
		return fmt.Sprintf(m.language.Text(i18n.SummaryPaused), graves)
	}
	return fmt.Sprintf(m.language.Text(i18n.Summary), due, graves)
}

func (m *menu) refreshUpdate() {
	state, err := update.Read(m.resident.Service.Store.Home)
	if err != nil || !update.Newer(buildinfo.Version, state.Latest.Version) {
		m.update.Hide()
		return
	}
	m.update.SetTitle(fmt.Sprintf(m.language.Text(i18n.UpdateAvailable), state.Latest.Version))
	m.update.SetTooltip(m.openGUI.tooltip)
	m.update.Show()
}

func (m *menu) recentRows(ctx context.Context) error {
	rows, err := m.resident.RecentBurials()
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		m.addInfo(m.recent, m.language.Text(i18n.NoGraves))
	}
	now := time.Now()
	for _, burial := range rows {
		row := m.recent.AddSubMenuItem(label(rowTitle(m.language, burial.Path, burial.BuriedAt, now)), burial.Path)
		m.rows = append(m.rows, row)
		id := burial.ID
		go m.listen(ctx, row, func() error {
			result, err := m.resident.Restore(id)
			if result.Action == ledger.ActionResurrected {
				m.tell(i18n.Resurrected, strings.TrimSpace(result.Path+" "+result.Warning))
			}
			return err
		})
	}
	m.addOpenPageSubItem(ctx, m.recent, openGraveyardLabel(m.language), "graveyard")
	return nil
}

// tell shows a click's outcome after the menu has closed. It is best effort:
// a failure also stays in the status row until the next refresh. The
// notification's header already names Obituary, so the title is the outcome.
func (m *menu) tell(outcome i18n.Key, detail string) {
	_ = m.ui.notify(m.language.Text(outcome), detail)
}

func (m *menu) upcomingRows(ctx context.Context) error {
	now := time.Now()
	rows, err := m.resident.Upcoming(now)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		m.addInfo(m.upcoming, m.language.Text(i18n.NoUpcoming))
	}
	for _, item := range rows {
		// A row opens the window, where it can be extended or spared.
		row := m.upcoming.AddSubMenuItem(label(rowTitle(m.language, item.Path, item.ExpiresAt, now)), item.Path)
		m.rows = append(m.rows, row)
		if !m.openGUI.enabled {
			row.Disable()
			continue
		}
		go m.listen(ctx, row, func() error { return m.openGUI.openPage("upcoming") })
	}
	m.addOpenPageSubItem(ctx, m.upcoming, openUpcomingLabel(m.language), "upcoming")
	return nil
}

// rowTitle reads as a day and time, the name, then the folder it is in.
func rowTitle(language i18n.Language, path string, at, now time.Time) string {
	title := dayTime(language, at.Local(), now.Local()) + "   " + filepath.Base(path)
	if dir := filepath.Dir(path); dir != "." && dir != path {
		title += "  ·  " + filepath.Base(dir)
	}
	return title
}

func dayTime(language i18n.Language, at, now time.Time) string {
	clock := at.Format("15:04")
	day := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 0, 0, 0, 0, t.Location()) }
	// Rounding keeps a 23- or 25-hour daylight-saving day a whole day.
	switch day(at).Sub(day(now)).Round(24*time.Hour) / (24 * time.Hour) {
	case -1:
		return fmt.Sprintf(language.Text(i18n.YesterdayAt), clock)
	case 0:
		return fmt.Sprintf(language.Text(i18n.TodayAt), clock)
	case 1:
		return fmt.Sprintf(language.Text(i18n.TomorrowAt), clock)
	}
	return at.Format("01-02 15:04")
}

func (m *menu) addInfo(parent menuItem, title string) {
	row := parent.AddSubMenuItem(label(title), "")
	row.Disable()
	m.rows = append(m.rows, row)
}

func label(value string) string {
	return strings.NewReplacer("&", "&&", "\r", " ", "\n", " ", "\t", " ").Replace(value)
}

func openDirectory(path string) error {
	cmd, err := directoryCommand(path)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func directoryCommand(path string) (*exec.Cmd, error) {
	return exec.Command("xdg-open", path), nil
}

func showBalloon(title, text string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	hints := map[string]dbus.Variant{
		"suppress-sound": dbus.MakeVariant(true),
		"urgency":        dbus.MakeVariant(byte(0)),
	}
	var id uint32
	return conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").Call(
		"org.freedesktop.Notifications.Notify", 0, "obituary", uint32(0), "obituary", title, text, []string{}, hints, int32(5000),
	).Store(&id)
}

func deliverNotification(n app.Notification) error {
	return showBalloon(n.Title, n.Body)
}
