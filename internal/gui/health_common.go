package gui

import "github.com/woodfishhhh/obituary/internal/app"

func platformHealthHooks() HealthHooks {
	return HealthHooks{
		DaemonSupported:   app.DesktopSession,
		DaemonRunning:     app.Running,
		StartDaemon:       app.Start,
		StopDaemon:        app.Stop,
		SupervisorProblem: app.SupervisorProblem,
		ResidentAutostart: app.ResidentEnabled,
		TraySupported:     app.DesktopSession,
		TrayRunning:       defaultTrayRunning,
		BundleLocation:    defaultBundleLocation,
		LoginItemDisabled: defaultLoginItemDisabled,
		ProbeVault:        defaultProbeVault,
		OpenDir:           openDirectoryOS,
	}
}

func defaultProbeVault(home, graveyard string) VaultHealth {
	target, display, err := resolveVaultProbeTarget(home, graveyard)
	res := VaultHealth{Path: display, Writable: true}
	if err != nil {
		res.Writable = false
		res.Error = err.Error()
		return res
	}
	if err := checkPlatformVaultWritable(home, graveyard, target); err != nil {
		res.Writable = false
		res.Error = err.Error()
		return res
	}
	if free, total, err := queryPlatformDiskSpace(target); err == nil {
		res.FreeBytes = free
		res.TotalBytes = total
	}
	return res
}
