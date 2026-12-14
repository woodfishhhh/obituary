package app

import "strings"

// ownedWindowsStartup evaluates both standard 6-argument commands and legacy
// unquoted space-containing commands using pure-Go Windows argv parsing so the
// exact ownership gate is directly testable across platforms.
func ownedWindowsStartup(command, daemon, home, config string) bool {
	return ownedWindowsStartupWithArgs(command, daemon, home, config, splitWindowsCommandLine(command))
}

func ownedWindowsStartupWithArgs(command, daemon, home, config string, args []string) bool {
	if len(args) == 6 && isValidWindowsDaemonPath(args[0]) && args[1] == "--tray" &&
		args[2] == "--home" && args[3] == home && args[4] == "--config-dir" && args[5] == config {
		return true
	}
	return ownedUnquotedWindowsStartup(command, daemon, home, config)
}

// ownedUnquotedWindowsStartup recognizes legacy Windows Run values for this
// installation's daemon path when paths containing spaces were stored without
// double quotes. Unquoted executables must pass strict segment validation and
// match the expected daemon path so no "<host> <arg>obitd.exe" wrapper can
// ever masquerade as an owned FileTomb entry.
func ownedUnquotedWindowsStartup(command, daemon, home, config string) bool {
	trimmed := strings.Trim(command, " \t")
	if trimmed == "" || daemon == "" || home == "" || config == "" {
		return false
	}
	if strings.HasPrefix(trimmed, `"`) {
		exePart, rest, ok := splitQuotedExeAndRest(trimmed)
		return ok && isValidWindowsDaemonPath(exePart) && matchStartupFlags(rest, home, config)
	}
	exePart, rest, ok := splitBeforeTrayFlag(trimmed)
	if !ok || !isValidWindowsDaemonPath(exePart) || !sameWindowsExePath(exePart, daemon) {
		return false
	}
	return matchStartupFlags(rest, home, config)
}

func splitQuotedExeAndRest(cmd string) (exePart, rest string, ok bool) {
	end := strings.IndexByte(cmd[1:], '"')
	if end < 0 {
		return "", "", false
	}
	exePart = cmd[1 : 1+end]
	after := cmd[2+end:]
	if len(after) == 0 || !isCommandSpace(after[0]) {
		return "", "", false
	}
	return exePart, strings.TrimLeft(after, " \t"), true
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
	if !hasSafeWindowsPathChars(p) {
		return false
	}
	segs, ok := splitWindowsAbsSegments(p)
	if !ok || len(segs) == 0 || !strings.EqualFold(segs[len(segs)-1], "obitd.exe") {
		return false
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || strings.Trim(seg, " \t") != seg || strings.ContainsAny(seg, "\t") {
			return false
		}
	}
	return true
}

func splitWindowsAbsSegments(p string) ([]string, bool) {
	if len(p) >= 3 && isASCIIAlpha(p[0]) && p[1] == ':' && p[2] == '\\' {
		if strings.Contains(p[2:], ":") {
			return nil, false
		}
		return strings.Split(p[3:], `\`), true
	}
	if strings.HasPrefix(p, `\\`) && len(p) > 2 && p[2] != '\\' && !strings.Contains(p, ":") {
		segs := strings.Split(p[2:], `\`)
		if len(segs) < 3 || strings.ContainsAny(segs[0], " \t") || strings.ContainsAny(segs[1], " \t") {
			return nil, false
		}
		return segs, true
	}
	return nil, false
}

func hasSafeWindowsPathChars(p string) bool {
	if p == "" || strings.ContainsAny(p, `"/<>|?*`) {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < ' ' {
			return false
		}
	}
	return true
}

func sameWindowsExePath(exePart, daemon string) bool {
	normDaemon := normalizeWindowsExePath(daemon)
	return isValidWindowsDaemonPath(normDaemon) && strings.EqualFold(exePart, normDaemon)
}

func normalizeWindowsExePath(p string) string {
	p = strings.Trim(p, " \t")
	if strings.Contains(p, "/") {
		return ""
	}
	prefix := ""
	rest := ""
	switch {
	case len(p) >= 3 && isASCIIAlpha(p[0]) && p[1] == ':' && p[2] == '\\':
		prefix = p[:3]
		rest = p[3:]
	case strings.HasPrefix(p, `\\`):
		prefix = `\\`
		rest = p[2:]
	default:
		return ""
	}
	var clean []string
	for _, seg := range strings.Split(rest, `\`) {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			if len(clean) == 0 {
				return ""
			}
			clean = clean[:len(clean)-1]
			continue
		}
		clean = append(clean, seg)
	}
	return prefix + strings.Join(clean, `\`)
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
