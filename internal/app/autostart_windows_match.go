package app

import "strings"

// ownedUnquotedWindowsStartup checks legacy Windows Run values whose
// executable path (or home/config path) contains spaces without double quotes.
// It rejects any ambiguous multi-executable or extra-flag command line so
// third-party Run entries are never claimed or overwritten.
func ownedUnquotedWindowsStartup(command, home, config string) bool {
	trimmed := strings.Trim(command, " \t")
	if trimmed == "" || home == "" || config == "" || strings.HasPrefix(trimmed, `"`) {
		return false
	}
	exePart, rest, ok := splitBeforeTrayFlag(trimmed)
	if !ok || !isValidWindowsDaemonPath(exePart) {
		return false
	}
	return matchStartupFlags(rest, home, config)
}

func splitBeforeTrayFlag(cmd string) (exePart, rest string, ok bool) {
	for i := 0; i < len(cmd); i++ {
		if !isCommandSpace(cmd[i]) {
			continue
		}
		j := i
		for j < len(cmd) && isCommandSpace(cmd[j]) {
			j++
		}
		if strings.HasPrefix(cmd[j:], "--tray") {
			after := j + len("--tray")
			if after < len(cmd) && isCommandSpace(cmd[after]) {
				return strings.TrimRight(cmd[:i], " \t"), cmd[j:], true
			}
		}
		i = j - 1
	}
	return "", "", false
}

func isValidWindowsDaemonPath(p string) bool {
	if !hasSafeWindowsPathChars(p) || !isWindowsAbsPath(p) {
		return false
	}
	lastSlash := strings.LastIndexByte(p, '\\')
	if lastSlash < 2 || !strings.EqualFold(p[lastSlash+1:], "obitd.exe") {
		return false
	}
	if strings.HasPrefix(p, `\\`) && strings.Count(p, `\`) < 4 {
		return false
	}
	return !hasEmbeddedExecutableOrFlag(p[:lastSlash])
}

func hasSafeWindowsPathChars(p string) bool {
	if p == "" || strings.ContainsAny(p, `"/<>|?*`) {
		return false
	}
	if strings.Contains(p, " \\") || strings.Contains(p, "\t\\") || strings.Contains(p, " --") || strings.Contains(p, "\t--") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < ' ' {
			return false
		}
	}
	return true
}

func isWindowsAbsPath(p string) bool {
	if len(p) >= 3 && isASCIIAlpha(p[0]) && p[1] == ':' && p[2] == '\\' {
		return !strings.Contains(p[2:], ":")
	}
	if strings.HasPrefix(p, `\\`) && len(p) > 2 && p[2] != '\\' {
		return !strings.Contains(p, ":")
	}
	return false
}

func hasEmbeddedExecutableOrFlag(dirPart string) bool {
	for _, tok := range strings.Fields(dirPart) {
		if len(tok) > 1 && tok[0] == '-' {
			return true
		}
		lower := strings.ToLower(tok)
		for _, ext := range []string{".exe", ".cmd", ".bat", ".com", ".ps1", ".vbs", ".msi"} {
			if strings.HasSuffix(lower, ext) {
				return true
			}
		}
	}
	return false
}

func matchStartupFlags(rest, home, config string) bool {
	args := splitWindowsCommandLine(rest)
	if len(args) == 5 && args[0] == "--tray" && args[1] == "--home" && args[2] == home && args[3] == "--config-dir" && args[4] == config {
		return true
	}
	return matchUnquotedStartupFlags(rest, home, config)
}

func matchUnquotedStartupFlags(rest, home, config string) bool {
	afterTray, ok := cutCommandToken(rest, "--tray")
	if !ok {
		return false
	}
	afterHomeFlag, ok := cutCommandToken(afterTray, "--home")
	if !ok || !strings.HasPrefix(afterHomeFlag, home) {
		return false
	}
	rem := afterHomeFlag[len(home):]
	if len(rem) == 0 || !isCommandSpace(rem[0]) {
		return false
	}
	afterCfgFlag, ok := cutCommandToken(strings.TrimLeft(rem, " \t"), "--config-dir")
	return ok && afterCfgFlag == config
}

func cutCommandToken(s, token string) (string, bool) {
	if !strings.HasPrefix(s, token) {
		return "", false
	}
	rem := s[len(token):]
	if len(rem) == 0 || !isCommandSpace(rem[0]) {
		return "", false
	}
	return strings.TrimLeft(rem, " \t"), true
}

func splitWindowsCommandLine(cmdLine string) []string {
	var args []string
	i := 0
	for i < len(cmdLine) {
		for i < len(cmdLine) && isCommandSpace(cmdLine[i]) {
			i++
		}
		if i >= len(cmdLine) {
			break
		}
		var arg string
		arg, i = readWindowsArg(cmdLine, i)
		args = append(args, arg)
	}
	return args
}

func readWindowsArg(cmdLine string, i int) (string, int) {
	var b strings.Builder
	inQuotes, slashes := false, 0
	for i < len(cmdLine) {
		c := cmdLine[i]
		if c == '\\' {
			slashes++
			i++
			continue
		}
		if c == '"' {
			inQuotes, i = handleWindowsQuote(&b, cmdLine, i, slashes, inQuotes)
			slashes = 0
			continue
		}
		if slashes > 0 {
			b.WriteString(strings.Repeat(`\`, slashes))
			slashes = 0
		}
		if !inQuotes && isCommandSpace(c) {
			break
		}
		b.WriteByte(c)
		i++
	}
	if slashes > 0 {
		b.WriteString(strings.Repeat(`\`, slashes))
	}
	return b.String(), i
}

func handleWindowsQuote(b *strings.Builder, cmdLine string, i, slashes int, inQuotes bool) (bool, int) {
	b.WriteString(strings.Repeat(`\`, slashes/2))
	if slashes%2 == 1 {
		b.WriteByte('"')
		return inQuotes, i + 1
	}
	if inQuotes && i+1 < len(cmdLine) && cmdLine[i+1] == '"' {
		b.WriteByte('"')
		return true, i + 2
	}
	return !inQuotes, i + 1
}

func isCommandSpace(c byte) bool { return c == ' ' || c == '\t' }
func isASCIIAlpha(c byte) bool   { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
