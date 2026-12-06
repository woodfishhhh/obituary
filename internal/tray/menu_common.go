//go:build windows || ((darwin || linux) && desktop)

package tray

import (
	"context"
	"fmt"

	"github.com/woodfishhhh/obituary/internal/i18n"
)

func (m *menu) localizeRadar() {
	m.radar.SetTitle(m.language.Text(i18n.SpaceRadar))
	if m.openGUI.enabled {
		m.radar.SetTooltip(m.language.Text(i18n.SpaceRadarHint))
		return
	}
	m.radar.SetTooltip(m.openGUI.tooltip)
}

func (m *menu) refreshDecisions() {
	decisions, diagnostics, err := m.resident.AttentionCounts()
	if err != nil || decisions+diagnostics == 0 {
		m.decisions.Hide()
		return
	}
	title, tooltip := decisionsBadgeTitle(m.language, decisions, diagnostics)
	m.decisions.SetTitle(label(title))
	m.decisions.SetTooltip(tooltip)
	m.decisions.Show()
}

func (m *menu) addOpenPageSubItem(ctx context.Context, parent menuItem, title, page string) {
	if !m.openGUI.enabled {
		return
	}
	row := parent.AddSubMenuItem(label(title), m.openGUI.tooltip)
	m.rows = append(m.rows, row)
	go m.listen(ctx, row, func() error { return m.openGUI.openPage(page) })
}

func decisionsBadgeTitle(language i18n.Language, decisions, diagnostics int) (title, tooltip string) {
	total := decisions + diagnostics
	switch language {
	case i18n.Chinese:
		tooltip = "打开「待你决定」处理审批、超大文件或恢复异常"
		if diagnostics > 0 {
			return fmt.Sprintf("⚠ 待你决定 (%d · 含 %d 项异常)", total, diagnostics), tooltip
		}
		return fmt.Sprintf("待你决定 (%d)", total), tooltip
	case i18n.TraditionalChinese:
		tooltip = "開啟「待你決定」處理核准、大型檔案或復原異常"
		if diagnostics > 0 {
			return fmt.Sprintf("⚠ 待你決定 (%d · 含 %d 項異常)", total, diagnostics), tooltip
		}
		return fmt.Sprintf("待你決定 (%d)", total), tooltip
	case i18n.Japanese:
		tooltip = "「確認待ち」を開いて承認・大容量ファイル・復元異常を確認"
		if diagnostics > 0 {
			return fmt.Sprintf("⚠ 確認待ち (%d · 異常 %d 件)", total, diagnostics), tooltip
		}
		return fmt.Sprintf("確認待ち (%d)", total), tooltip
	default:
		tooltip = "Open Decisions to review pending items and recovery alerts"
		if diagnostics > 0 {
			return fmt.Sprintf("⚠ Needs attention (%d · %d recovery)", total, diagnostics), tooltip
		}
		return fmt.Sprintf("Needs attention (%d)", total), tooltip
	}
}

func openGraveyardLabel(language i18n.Language) string {
	switch language {
	case i18n.Chinese:
		return "在窗口中打开墓地 →"
	case i18n.TraditionalChinese:
		return "在視窗中開啟墓地 →"
	case i18n.Japanese:
		return "ウィンドウで墓地を開く →"
	default:
		return "Open graveyard in window…"
	}
}

func openUpcomingLabel(language i18n.Language) string {
	switch language {
	case i18n.Chinese:
		return "在窗口中查看即将下葬 →"
	case i18n.TraditionalChinese:
		return "在視窗中檢視即將下葬 →"
	case i18n.Japanese:
		return "ウィンドウで期限間近を見る →"
	default:
		return "Open upcoming in window…"
	}
}
