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
	out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, docs, 1, "Tencent Files", "*", "FileRecv")
	out = addFixedCandidate(out, "captures", "captures", 30, videos, "Captures")
	out = addFixedCandidate(out, "telegram", "telegram", 30, downloads, "Telegram Desktop")
	out = addFixedCandidate(out, "feishu", "feishu", 30, downloads, "Feishu")
	out = addFixedCandidate(out, "feishu", "feishu", 30, downloads, "Lark")
	return out, nil
}

func appendWeChatWindowsCandidates(out []probeCandidate, docs, roaming string) []probeCandidate {
	for _, root := range weChatParentRoots(docs, roaming) {
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, root, 1, "WeChat Files", "*", "FileStorage", "File")
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, root, 1, "xwechat_files", "*", "msg", "file")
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
	if val == "" || strings.EqualFold(val, "MyDocument:") || !filepath.IsAbs(val) {
		return ""
	}
	abs, err := pathutil.Abs(val)
	if err != nil {
		return ""
	}
	abs = filepath.Clean(abs)
	if strings.EqualFold(filepath.Base(abs), "WeChat Files") {
		return filepath.Dir(abs)
	}
	return abs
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
