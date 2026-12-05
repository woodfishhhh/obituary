//go:build !windows

package userdirs

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

func isLinkOrReparse(info fs.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0
}

func platformSuggestedCandidates(ctx context.Context) ([]probeCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	home, err := Home()
	if err != nil {
		return nil, nil
	}
	downloads, err := Downloads()
	if err != nil {
		downloads = filepath.Join(home, "Downloads")
	}
	docs := filepath.Join(home, "Documents")
	var out []probeCandidate
	if runtime.GOOS == "darwin" {
		out = appendDarwinAppCandidates(out, home)
	} else {
		out = addFixedCandidate(out, "captures", "captures", 30, "first-seen", filepath.Join(home, "Videos"), "Captures")
	}
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", docs, 1, "WeChat Files", "*", "FileStorage", "File")
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", docs, 1, "xwechat_files", "*", "msg", "file")
	out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", docs, 1, "Tencent Files", "*", "FileRecv")
	out = addFixedCandidate(out, "telegram", "telegram", 30, "first-seen", downloads, "Telegram Desktop")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Feishu")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Lark")
	return out, nil
}

func appendDarwinAppCandidates(out []probeCandidate, home string) []probeCandidate {
	wechatDocs := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents")
	qqDocs := filepath.Join(home, "Library", "Containers", "com.tencent.qq", "Data", "Documents")
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", wechatDocs, 1, "xwechat_files", "*", "msg", "file")
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", wechatDocs, 1, "WeChat Files", "*", "FileStorage", "File")
	out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", qqDocs, 1, "Tencent Files", "*", "FileRecv")
	out = addFixedCandidate(out, "captures", "captures", 30, "first-seen", filepath.Join(home, "Movies"), "Screen Recordings")
	return out
}
