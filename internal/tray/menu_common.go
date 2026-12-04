//go:build windows || ((darwin || linux) && desktop)

package tray

import (
	"context"
	"fmt"

	"github.com/woodfishhhh/obituary/internal/i18n"
)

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
	if language == i18n.Chinese {
		tooltip = "打开「待你决定」处理审批、超大文件或恢复异常"
		if diagnostics > 0 {
			return fmt.Sprintf("⚠ 待你决定 (%d · 含 %d 项异常)", total, diagnostics), tooltip
		}
		return fmt.Sprintf("待你决定 (%d)", total), tooltip
	}
	tooltip = "Open Decisions to review pending items and recovery alerts"
	if diagnostics > 0 {
		return fmt.Sprintf("⚠ Needs attention (%d · %d recovery)", total, diagnostics), tooltip
	}
	return fmt.Sprintf("Needs attention (%d)", total), tooltip
}

func openGraveyardLabel(language i18n.Language) string {
	if language == i18n.Chinese {
		return "在窗口中打开墓地 →"
	}
	return "Open graveyard in window…"
}

func openUpcomingLabel(language i18n.Language) string {
	if language == i18n.Chinese {
		return "在窗口中查看即将下葬 →"
	}
	return "Open upcoming in window…"
}
