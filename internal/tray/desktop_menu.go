//go:build windows || ((darwin || linux) && desktop)

package tray

import (
	"context"
	"fmt"

	"fyne.io/systray"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

// The presentation boundary lets tests exercise refreshes without a real tray.
type menuItem interface {
	SetTitle(string)
	SetTooltip(string)
	Disable()
	Hide()
	Show()
	Remove()
	AddSubMenuItem(string, string) menuItem
	clicks() <-chan struct{}
}

type nativeItem struct{ *systray.MenuItem }

func (n nativeItem) clicks() <-chan struct{} { return n.ClickedCh }
func (n nativeItem) AddSubMenuItem(title, tooltip string) menuItem {
	return nativeItem{n.MenuItem.AddSubMenuItem(title, tooltip)}
}

type menuUI struct {
	addItem      func(string, string) menuItem
	addSeparator func()
	tooltip      func(string)
	title        func(string)
	notify       func(title, text string) error
}

func makeMenu(r *app.Resident, gui guiAction, ui menuUI, language func() i18n.Language) *menu {
	m := &menu{
		resident:     r,
		openGUI:      gui,
		ui:           ui,
		loadLanguage: language,
		actions:      make(chan func() error, 16),
		activate:     make(chan struct{}, 1),
		activatePage: make(chan string, 1),
	}
	m.gui = ui.addItem("", "")
	// Native menus only append, so the release item waits hidden under the
	// window item instead of landing below Quit when a release appears.
	m.update = ui.addItem("", "")
	m.update.Hide()
	if !gui.enabled {
		m.update.Disable()
	}
	m.radar = ui.addItem("", "")
	m.status = ui.addItem("", "")
	m.status.Disable()
	m.decisions = ui.addItem("", "")
	m.decisions.Hide()
	ui.addSeparator()
	m.recent = ui.addItem("", "")
	m.upcoming = ui.addItem("", "")
	ui.addSeparator()
	m.pause = ui.addItem("", "")
	m.open = ui.addItem("", "")
	ui.addSeparator()
	m.quit = ui.addItem("", "")
	m.localize()
	return m
}

func (m *menu) localize() {
	language := m.loadLanguage()
	m.language = language
	m.openGUI.localize(language)
	m.gui.SetTitle(m.openGUI.title)
	m.gui.SetTooltip(m.openGUI.tooltip)
	m.localizeRadar()
	m.recent.SetTitle(language.Text(i18n.Recent))
	m.recent.SetTooltip(language.Text(i18n.RecentHint))
	m.upcoming.SetTitle(language.Text(i18n.Upcoming))
	m.pause.SetTooltip(language.Text(i18n.PauseHint))
	m.open.SetTitle(language.Text(i18n.OpenData))
	m.quit.SetTitle(language.Text(i18n.Quit))
	m.quit.SetTooltip(language.Text(i18n.QuitHint))
	if localizeSetsPaused {
		m.showPaused(false)
	}
}

func (m *menu) showPaused(paused bool) {
	title, tooltip := i18n.Pause, i18n.AppName
	if paused {
		title, tooltip = i18n.Resume, i18n.PausedTooltip
	}
	m.pause.SetTitle(m.language.Text(title))
	m.ui.tooltip(m.language.Text(tooltip))
}

func (m *menu) localizeRadar() {
	m.radar.SetTitle(m.language.Text(i18n.SpaceRadar))
	if m.openGUI.enabled {
		m.radar.SetTooltip(m.language.Text(i18n.SpaceRadarHint))
		return
	}
	m.radar.SetTooltip(m.openGUI.tooltip)
}

func (m *menu) setTitle(title string) {
	if m.ui.title != nil {
		m.ui.title(title)
	}
}

func formatTrayBadge(total int) string {
	if total <= 0 {
		return ""
	}
	if total > 99 {
		return "· 99+"
	}
	return fmt.Sprintf("· %d", total)
}

func (m *menu) refreshDecisions() {
	decisions, diagnostics, err := m.resident.AttentionCounts()
	if err != nil || decisions+diagnostics == 0 {
		m.decisions.Hide()
		m.setTitle("")
		return
	}
	total := decisions + diagnostics
	title, tooltip := decisionsBadgeTitle(m.language, decisions, diagnostics)
	m.decisions.SetTitle(label(title))
	m.decisions.SetTooltip(tooltip)
	m.decisions.Show()
	m.setTitle(formatTrayBadge(total))
}

func (m *menu) addOpenPageSubItem(ctx context.Context, parent menuItem, title, page string) {
	if !m.openGUI.enabled {
		return
	}
	row := parent.AddSubMenuItem(label(title), m.openGUI.tooltip)
	m.rows = append(m.rows, row)
	go m.listen(ctx, row, func() error { return m.openGUI.openPage(page) })
}

// listen hands a row's clicks to the menu loop until the rows are rebuilt.
func (m *menu) listen(ctx context.Context, row menuItem, action func() error) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, open := <-row.clicks():
			if !open { // Removing a native row closes its click channel.
				return
			}
			select {
			case <-ctx.Done():
				return
			case m.actions <- action:
			}
		}
	}
}

type trayCopy struct {
	decisionsTip  string
	decisionsFmt  string
	decisionsDiag string
	openGraveyard string
	openUpcoming  string
}

var trayCopyByLang = map[i18n.Language]trayCopy{
	i18n.Chinese: {
		decisionsTip:  "打开「待你决定」处理审批、超大文件或恢复异常",
		decisionsFmt:  "待你决定 (%d)",
		decisionsDiag: "⚠ 待你决定 (%d · 含 %d 项异常)",
		openGraveyard: "在窗口中打开墓地 →",
		openUpcoming:  "在窗口中查看即将下葬 →",
	},
	i18n.TraditionalChinese: {
		decisionsTip:  "開啟「待你決定」處理核准、大型檔案或復原異常",
		decisionsFmt:  "待你決定 (%d)",
		decisionsDiag: "⚠ 待你決定 (%d · 含 %d 項異常)",
		openGraveyard: "在視窗中開啟墓地 →",
		openUpcoming:  "在視窗中檢視即將下葬 →",
	},
	i18n.Japanese: {
		decisionsTip:  "「確認待ち」を開いて承認・大容量ファイル・復元異常を確認",
		decisionsFmt:  "確認待ち (%d)",
		decisionsDiag: "⚠ 確認待ち (%d · 異常 %d 件)",
		openGraveyard: "ウィンドウで墓地を開く →",
		openUpcoming:  "ウィンドウで期限間近を見る →",
	},
}

var defaultTrayCopy = trayCopy{
	decisionsTip:  "Open Decisions to review pending items and recovery alerts",
	decisionsFmt:  "Needs attention (%d)",
	decisionsDiag: "⚠ Needs attention (%d · %d recovery)",
	openGraveyard: "Open graveyard in window…",
	openUpcoming:  "Open upcoming in window…",
}

func localizedTrayCopy(language i18n.Language) trayCopy {
	if c, ok := trayCopyByLang[language]; ok {
		return c
	}
	return defaultTrayCopy
}

func decisionsBadgeTitle(language i18n.Language, decisions, diagnostics int) (string, string) {
	c := localizedTrayCopy(language)
	total := decisions + diagnostics
	if diagnostics > 0 {
		return fmt.Sprintf(c.decisionsDiag, total, diagnostics), c.decisionsTip
	}
	return fmt.Sprintf(c.decisionsFmt, total), c.decisionsTip
}

func openGraveyardLabel(language i18n.Language) string {
	return localizedTrayCopy(language).openGraveyard
}
func openUpcomingLabel(language i18n.Language) string {
	return localizedTrayCopy(language).openUpcoming
}
