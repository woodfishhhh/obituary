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
		out = appendDarwinAppCandidates(out, home, docs)
	} else {
		out = addFixedCandidate(out, "captures", "captures", 30, "first-seen", filepath.Join(home, "Videos"), "Captures")
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", docs, 1, "WeChat Files", "*", "FileStorage", "File")
		out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", docs, 1, "xwechat_files", "*", "msg", "file")
		out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", docs, 1, "Tencent Files", "*", "FileRecv")
	}
	out = addFixedCandidate(out, "telegram", "telegram", 30, "first-seen", downloads, "Telegram Desktop")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Feishu")
	out = addFixedCandidate(out, "feishu", "feishu", 30, "first-seen", downloads, "Lark")
	return out, nil
}

func appendDarwinAppCandidates(out []probeCandidate, home, docs string) []probeCandidate {
	containers := filepath.Join(home, "Library", "Containers")
	wechatData := filepath.Join(containers, "com.tencent.xinWeChat", "Data")
	wechatDocs := filepath.Join(wechatData, "Documents")
	wechat3Root := filepath.Join(wechatData, "Library", "Application Support", "com.tencent.xinWeChat", "2.0b4.0.9")

	// WeChat 4.x (sandboxed container and direct ~/Documents/xwechat_files) + WeChat 3.x MessageTemp/*/File.
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", wechatDocs, 1, "xwechat_files", "*", "msg", "file")
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", docs, 1, "xwechat_files", "*", "msg", "file")
	out = addWildcardCandidate(out, "wechat-file", "wechat", 30, "modified", wechat3Root, 0, "*", "Message", "MessageTemp", "*", "File")

	// QQ NT (nt_qq_*/nt_data/File) and legacy QQ (*/FileRecv), both sandboxed and direct Application Support.
	for _, qqRoot := range []string{
		filepath.Join(containers, "com.tencent.qq", "Data", "Library", "Application Support", "QQ"),
		filepath.Join(home, "Library", "Application Support", "QQ"),
	} {
		out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", qqRoot, 0, "*", "nt_data", "File")
		out = addWildcardCandidate(out, "qq-filerecv", "qq", 30, "first-seen", qqRoot, 0, "*", "FileRecv")
	}

	// WeCom / 企业微信 (com.tencent.WeWorkMac).
	weworkDocs := filepath.Join(containers, "com.tencent.WeWorkMac", "Data", "Documents")
	out = addWildcardCandidate(out, "wecom-file", "wecom", 30, "modified", weworkDocs, 1, "Profiles", "*", "Caches", "Files")
	out = addWildcardCandidate(out, "wecom-file", "wecom", 30, "modified", weworkDocs, 1, "Profiles", "*", "Files")
	out = addWildcardCandidate(out, "wecom-file", "wecom", 30, "modified", weworkDocs, 1, "WXWork Files", "*", "FileStorage", "File")

	out = addFixedCandidate(out, "captures", "captures", 30, "first-seen", filepath.Join(home, "Movies"), "Screen Recordings")
	return out
}
