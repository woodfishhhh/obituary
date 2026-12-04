//go:build windows

package tray

import (
	"bytes"
	"encoding/xml"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/contextmenu"
)

// buildToastXML builds a Windows Toast payload with audio explicitly muted.
func buildToastXML(title, message string) string {
	var buf bytes.Buffer
	buf.WriteString(`<toast duration="short"><visual><binding template="ToastGeneric"><text>`)
	_ = xml.EscapeText(&buf, []byte(truncateToastText(title)))
	buf.WriteString(`</text><text>`)
	_ = xml.EscapeText(&buf, []byte(truncateToastText(message)))
	buf.WriteString(`</text></binding></visual><audio silent="true"/></toast>`)
	return buf.String()
}

func truncateToastText(value string) string {
	runes := []rune(value)
	if len(runes) > 400 {
		return string(runes[:400]) + "…"
	}
	return value
}

func deliverNotification(n app.Notification) error {
	// contextmenu.Notify sends a silent WinRT Toast (<audio silent="true"/>).
	// If the AppUserModelID is not registered yet, fall back to a silent tray balloon.
	if err := contextmenu.Notify(n.Title, n.Body); err == nil {
		return nil
	}
	return showBalloon(n.Title, n.Body)
}
