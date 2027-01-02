//go:build !darwin

package gui

func defaultBundleLocation(string) (string, string)  { return "", "" }
func defaultLoginItemDisabled(string) (bool, string) { return false, "" }
