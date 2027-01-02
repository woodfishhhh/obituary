# 代码签名政策

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

文件墓碑的 Windows 程序由 [SignPath.io](https://about.signpath.io/) 免费签名，证书来自 [SignPath Foundation](https://signpath.org/)。

## 签名的是什么

- 发布压缩包里的 `obit.exe`、`obitd.exe` 和 `obit-gui.exe`。
- 它们只从本仓库打了版本标签的提交构建，由 GitHub Actions 上的发布流程（[`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)）自动完成，构建脚本和 CI 配置都在仓库里。
- 每一次签名请求都由下面的批准人逐个人工批准。
- 程序里写有产品名「FileTomb 文件墓碑」和版本号，可以在文件属性的「详细信息」里看到。

## macOS 签名边界与 SHA-256 核验

- macOS 通用 DMG（`FileTomb-<版本>-darwin-universal.dmg`）和 `FileTomb.app` 目前使用本地 ad-hoc 签名（`codesign --sign -`），尚未附带 Apple Developer ID 签名与公证（Notarization）。
- 打开或升级前，请从同一发布页下载 `checksums.txt` 并用 `shasum -a 256 -c` 校验 DMG 的 SHA-256 摘要；应用内原子自更新也会自动执行同等 SHA-256 校验。
- 首次打开如被 Gatekeeper 拦截，请在「系统设置 → 隐私与安全性」点「仍要打开」放行（详见[桌面端说明](desktop#第一次打开未签名-app)）。由于每次新版本的 ad-hoc 签名哈希会变化，自更新后 macOS 可能会再次询问桌面、下载或外置宗卷的 TCC 文件夹访问权限。

## 团队和角色

| 角色 | 成员 |
| --- | --- |
| 提交者和审阅者（Committers and reviewers） | [woodfishhhh](https://github.com/woodfishhhh) |
| 批准人（Approvers） | [woodfishhhh](https://github.com/woodfishhhh) |

维护者以外的人提交的每一处改动，都要由维护者审阅后才会合并。所有成员的 GitHub 账号都开启了两步验证。

## 隐私

使用统计和自动检查更新可以分别关闭。详见[隐私政策](privacy)。
