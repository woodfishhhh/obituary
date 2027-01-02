//go:build windows

package gui

func platformCapabilities() Capabilities {
	return Capabilities{Platform: "windows", Recycle: true, TrayVisibility: true, ContextMenu: true, Taskbar: true, StartMenu: true, DesktopShortcut: true}
}
