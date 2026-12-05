//go:build windows

package userdirs

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/woodfishhhh/obituary/internal/pathutil"
	"golang.org/x/sys/windows"
)

func isLinkOrReparse(info fs.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
		return true
	}
	if sys, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return sys.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

func platformSuggestedCandidates(ctx context.Context) ([]probeCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	docs, videos, downloads, roaming := windowsAppProbeRoots()
	var out []probeCandidate
	out = appendWeChatWindowsCandidates(out, docs, roaming)
	out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", docs, 1, "Tencent Files", "*", "FileRecv")
	out = addFixedCandidate(out, "captures", "captures", 30, "first-seen", videos, "Captures")
	out = addFixedCandidate(out, "telegram", "telegram", 30, "first-seen", downloads, "Telegram Desktop")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Feishu")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Lark")
	return out, nil
}

func appendWeChatWindowsCandidates(out []probeCandidate, docs, roaming string) []probeCandidate {
	for _, root := range weChatParentRoots(docs, roaming) {
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", root, 1, "WeChat Files", "*", "FileStorage", "File")
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", root, 1, "xwechat_files", "*", "msg", "file")
	}
	return out
}

func weChatParentRoots(docs, roaming string) []string {
	var roots []string
	if docs != "" {
		roots = append(roots, docs)
	}
	if custom := readWeChatCustomParent(roaming); custom != "" {
		roots = append(roots, custom)
	}
	return roots
}

func readWeChatCustomParent(roaming string) string {
	if roaming == "" {
		return ""
	}
	iniPath := filepath.Join(roaming, "Tencent", "WeChat", "All Users", "config", "3ebffe94.ini")
	info, err := os.Lstat(iniPath)
	if err != nil || !info.Mode().IsRegular() || isLinkOrReparse(info) {
		return ""
	}
	f, err := os.Open(iniPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return ""
	}
	val := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	val = strings.Trim(val, " \t\r\n\x00")
	if !isLocalDriveAbsPath(val) {
		return ""
	}
	abs, err := pathutil.Abs(val)
	if err != nil {
		return ""
	}
	abs = filepath.Clean(abs)
	base := filepath.Base(abs)
	if strings.EqualFold(base, "WeChat Files") || strings.EqualFold(base, "xwechat_files") {
		return filepath.Dir(abs)
	}
	return abs
}

func isLocalDriveAbsPath(path string) bool {
	if len(path) < 3 || strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, `//`) {
		return false
	}
	drive := path[0]
	isAlpha := (drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')
	return isAlpha && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

func windowsAppProbeRoots() (docs, videos, downloads, roaming string) {
	if os.Getenv("OBIT_USER_HOME") != "" {
		home, err := Home()
		if err != nil {
			return "", "", "", ""
		}
		return filepath.Join(home, "Documents"), filepath.Join(home, "Videos"), filepath.Join(home, "Downloads"), filepath.Join(home, "AppData", "Roaming")
	}
	docs, _ = windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DEFAULT)
	videos, _ = windows.KnownFolderPath(windows.FOLDERID_Videos, windows.KF_FLAG_DEFAULT)
	downloads, _ = Downloads()
	roaming, _ = windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, windows.KF_FLAG_DEFAULT)
	return docs, videos, downloads, roaming
}
