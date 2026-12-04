# 安装文件墓碑（FileTomb）

[English](install.en.md) · [首页](../README.zh-CN.md) · [官网](https://filetomb.woodfish.site)

> **兼容说明**：FileTomb（文件墓碑，原 Obituary）保持 `obit` / `obitd` CLI 命令、参数、`.obitrules`、`.obit/`、数据与配置目录（`%LOCALAPPDATA%\obituary` / `%APPDATA%\obituary`）、`OBIT_*` 环境变量及 `obit_*` MCP 工具 100% 向后兼容 1.x。Scoop 与 Homebrew 继续沿用 `obituary` 包名，WinGet 采用 `woodfishhhh.FileTomb`。

最省事的办法是让 agent 帮你装：把 README 里那句话发给它就行。这一页写给想自己动手的人。

文件墓碑支持 Windows 10 / 11、macOS 和 Linux（x64、ARM64）。Windows 的小窗口使用 WebView2 运行时。

| | Windows | macOS | Linux |
|---|---|---|---|
| 怎么装 | 双击图形安装包 `FileTomb-Setup-<版本>-windows-amd64.exe`（免管理员）、Scoop（`obituary`）、WinGet（`winget install woodfishhhh.FileTomb`）、安装脚本 `install.ps1` | 通用 DMG `FileTomb-<版本>-darwin-universal.dmg`（内含 `FileTomb.app`）、Homebrew（`woodfishhhh/tap/obituary`）、安装脚本 `install.sh` | 安装脚本 `install.sh` |
| 到期检查 | 托盘常驻进程，任务计划程序兜底 | launchd 用户代理 | `systemd --user` 定时器；没有 systemd 时用用户 crontab |
| 命令行、墓地与复活、自动登记（可选）、删除护栏、agent 集成（hook、Skill、MCP）、Docker / Podman / nerdctl 容器、文件夹策略 | 有 | 有 | 有 |
| 托盘、小窗口、开始菜单和桌面快捷方式 | 有 | macOS 通用 DMG 提供小窗口和菜单栏托盘 | Ubuntu 24.04 amd64 桌面包（`.deb`）提供小窗口和托盘；其他发行版用命令行 |
| 文件管理器里的右键菜单和下葬日期 | 资源管理器（Win11 开发者模式免 UAC 一级顶层菜单；未开自动降级经典菜单） | Finder：快速操作、日期标签 | Nautilus：脚本 · Dolphin：菜单、日期标签 |
| 回收站模式 | 有 | 有（系统废纸篓） | 有 |

桌面版启用监督后，托盘常驻进程在到期时处理，另有独立任务每小时兜底一次。无托盘版本仍每 5 分钟检查一次。

## 1. 装程序

macOS 可以用 Homebrew：`brew install --cask woodfishhhh/tap/obituary`。

macOS / Linux 也可以下载并阅读安装脚本后运行：

```bash
curl -fsSL https://raw.githubusercontent.com/woodfishhhh/obituary/main/install.sh -o install.sh
bash install.sh
```

脚本默认安装最新正式版（指定版本用 `--version <版本号>`），压缩包分 4 段同时下载（有的线路限制单个连接的速度），不行就自动改用一个连接；核对 SHA-256 后把 `obit` 和 `obitd` 安装到 `~/.local/bin`，并提示如何加入 PATH。可用 `--install-dir` 指定目录、`--dry-run` 预览；国内使用 `https://cn.obituary.woodfish.site/install.sh` 并加 `--mirror cn`。

macOS 首次使用先运行 `obit --version` 和 `obitd --help`。若系统要求确认开发者，在「系统设置 → 隐私与安全性」为已核对来源的两个程序分别点「仍要打开」，再重试命令。

在 WSL 中，把项目和 agent 配置放在 Linux 原生目录（如 `~/projects`）。`/mnt/c` 等 DrvFS 挂载盘可能不支持安装所需的安全改名。盘上的文件只用 Windows 版文件墓碑设寿命、下葬和复活，不要交给两个账本。

在 Docker 中，若容器的 overlayfs 无法提供持久文件身份，`obit mark` 会拒绝登记，文件留在原处。要让文件到期下葬后还能复活，请把文件和文件墓碑数据目录放在支持持久身份的卷或绑定挂载中，例如由 ext4 提供的目录。

Windows 四种方式任选一种：

1. **双击图形安装向导（推荐普通用户）**：从 [GitHub Releases](https://github.com/woodfishhhh/obituary/releases) 下载 `FileTomb-Setup-<版本>-windows-amd64.exe`，双击按中英双语向导完成安装。默认免管理员权限装到 `%LOCALAPPDATA%\Programs\obituary`（与 `install.ps1` 及 1.x 完全兼容，覆盖升级零分裂），自动加入用户 `PATH`、创建开始菜单快捷方式、写入标准「应用和功能」卸载项；安装完成会自动启动托盘并打开首次 30 秒新手引导（已有配置、条目或文件夹策略的老用户自动跳过不打扰）。卸载时可在 Windows「设置 → 应用」操作，默认保留墓地里待复活的文件。

2. **命令行包管理器或安装脚本**：

```powershell
# Scoop（保持 obituary 包名兼容 1.x）
scoop bucket add obituary https://github.com/woodfishhhh/scoop-bucket
scoop install obituary

# WinGet
winget install woodfishhhh.FileTomb

# 安装脚本：先下载、看一眼，再运行
# 装到 %LOCALAPPDATA%\Programs\obituary（兼容 1.x），加进用户 PATH，建开始菜单快捷方式
irm https://raw.githubusercontent.com/woodfishhhh/obituary/main/packaging/install.ps1 -OutFile install.ps1
.\install.ps1          # 默认装最新正式版；-WhatIf 只预览，-NoPath 不改 PATH
```

在中国大陆，安装脚本从国内镜像下载：

```powershell
irm https://cn.obituary.woodfish.site/install.ps1 -OutFile install.ps1
.\install.ps1 -Mirror cn
```

- 以上方式都分发同一套 Windows 程序（包含 `obit.exe`、`obitd.exe`、`obit-gui.exe` 与 Win11 原生右键菜单扩展 `filetomb-shell.dll`），发布页的 `checksums.txt` 同时提供 `.exe` 安装包与 `.zip` 压缩包的 SHA-256 校验和。安装脚本把压缩包分 4 段同时下载，不行就自动改用一个连接。
- 用浏览器手动下载 `.exe` 安装包或 `.zip` 压缩包时，Windows 可能弹出「Windows 已保护你的电脑」，点「更多信息 → 仍要运行」。用 Scoop、WinGet 或安装脚本装不会弹出。

装完新开一个终端，确认 `obit --version` 能运行。

## 2. 接到你用的 agent 上

```powershell
obit init --show                          # 列出能接的 agent 和它们的名字
obit init -g --agent claude --dry-run     # 先看会改什么
obit init -g --agent claude,codex --yes   # 确认后执行，一次可以接好几家
obit init -g --agent claude --guard-rm --yes   # 同时打开删除护栏：rm -rf 改成能复活的 obit rm -rf
```

`-g` 对所有项目生效；去掉 `-g` 只接当前项目。接好后重启 agent。Codex 要在里面运行一次 `/hooks`，信任文件墓碑的 hook。

Windows 11 右键菜单说明：`obit init` 默认安装右键菜单。若系统已开启「开发者模式」（Windows 设置 → 系统 → 开发者选项），会自动注册轻量级 Sparse Package（配合 `filetomb-shell.dll`），**免管理员 UAC 权限**直接显示一级顶层「文件墓碑」菜单，并自动清理经典菜单与 1.x 旧 `Obituary.*` 项防止重复；若未开启开发者模式（或为 Windows 10），会自动降级安装经典「文件墓碑」菜单（Win11 下位于「显示更多选项」），同时在终端、`obit doctor` 和小窗口「设置」里给出直达系统开发者选项（`ms-settings:developers`）的升级引导。

macOS / Linux 上使用相同的 `obit init` 命令。Claude Code 的目录是 `~/.claude`，Codex 是 `~/.codex`，共享 Skill 是 `~/.agents/skills`；`CLAUDE_CONFIG_DIR` / `CODEX_HOME` 可覆盖配置位置。

运行 `obit daemon enable --dry-run` 查看后台计划，再用 `obit daemon enable` 启用到期检查：macOS 用用户级 launchd，Linux 用 `systemd --user`。没有 systemd 时，可在用户 crontab 中每 5 分钟运行一次绝对路径的 `obitd --once --home <数据目录> --config-dir <配置目录>`。agent hook 也会按需触发后台检查。

## 3. 体检

```powershell
obit doctor              # 简短结论，每个方面一行；完整明细存成本机 HTML 报告（--open 打开，--verbose 看全文，--json）
```

检查 PATH、后台进程、各家 agent 的接入、右键菜单（含 Win11 顶层菜单 / 经典降级状态）、数据目录和配置，出问题的方面会写出原因和可直接复制的修复命令。

## 更新

文件墓碑每天最多自动检查一次正式版。查更新不发送使用数据；连不上 GitHub 时会改从国内镜像检查。安装更新仍要你主动确认。

1.x（Obituary）老用户可直接通过 `obit update --apply`、小窗口「设置 → 关于与更新」或原包管理器渠道无缝升级到 `v2.0.0`：所有账本、墓地、配置与 CLI 命令 100% 沿用，重新运行 `obit init` 或在小窗口里刷新菜单/快捷方式时会自动清理旧快捷方式和旧 `Obituary.*` 右键菜单，避免新旧重复。

有新版时，在 Windows 或 macOS 小窗口的「设置 → 关于与更新」点击安装。文件墓碑会关闭窗口和正在运行的托盘，通过原安装渠道升级，然后尝试恢复托盘并重新打开窗口。支持 Windows 图形安装包、Scoop、WinGet、Homebrew（macOS）、文件墓碑安装脚本，以及放在当前用户可写目录（如 `~/Applications/FileTomb.app` 或用户有写权限的 `/Applications/FileTomb.app`，兼容旧版 `Obituary.app` 平滑迁移）中的 macOS 应用包（强制校验 `checksums.txt` 的 SHA-256 并在同目录原子替换，失败自动回滚）。若 `.app` 所在目录无写权限或位于只读 DMG 中，页面会明确提示原因并给出发布页下载入口。

自己解压的版本也能原地升级，按钮写着「下载并重启更新」：文件墓碑先从 GitHub 下载发布包（GitHub 十秒内没有响应就改用国内镜像），核对 SHA-256 无误后才关闭窗口，只替换这个文件夹里文件墓碑自己的程序（Windows amd64 为 `obit.exe`、`obitd.exe`、`obit-gui.exe`、`filetomb-shell.dll`，arm64 无 `obit-gui.exe`；macOS / Linux 是 `obit`、`obitd`），其他文件一概不动，不写安装回执，也不改 PATH 和开始菜单。旧程序留在同一位置的隐藏文件夹 `.obituary-update-…` 里，一天后进墓地，仍可复活；任何一步失败（包括新的 `obit` 起不来）都会把旧版本放回去，页面写明失败在哪一步和日志位置。条件是：运行的是正式发布版（不是开发版或本地构建）、文件夹里有发布包里文件墓碑自己的全部程序且都是普通文件、当前用户不需要管理员权限就能写入；哪一条不满足，页面会写明，仍可到发布页下载替换。「这一版改了什么」只显示窗口所用语言的那一段，没有对应语言就显示英文。

终端里用 `obit update` 查看版本和上次升级结果，`obit update --check` 立即检查，`obit update --apply` 安装已查到的新版；也可以用 `obit update --check --apply` 先查再装。Windows 下从终端升级前请先关闭小窗口。命令交接给后台后就会返回，最终结果和日志路径见「关于与更新」或再次运行 `obit update`。手动解压的版本不是 Scoop、WinGet 或脚本装的，不显示升级命令，直接用 `obit update --apply`；macOS / Linux 上它在当前进程里完成，不需要小窗口。

不想让它自动联网：在设置页关掉「自动检查更新」，或者在 `config.toml` 里写：

```toml
[update]
check = false
```

关掉后，手动检查照样可以用。更新检查的联网说明见[隐私政策](https://filetomb.woodfish.site/docs/privacy)。

## 卸载

```powershell
obit uninstall --dry-run      # 先看会撤掉什么
obit uninstall                # 撤掉文件墓碑装过的所有东西，确认后执行
.\install.ps1 -Uninstall      # 用安装脚本装的：再删掉程序文件、PATH 和开始菜单快捷方式
```

`obit uninstall` 会撤掉文件墓碑装过的所有东西，而且只撤文件墓碑自己加的：
- 用户级和当前 Git 项目里各家 agent 的 hook、MCP 和 Skill；
- 登录自启、定时任务、常驻进程；
- 右键菜单（包括注销 Win11 Sparse Package 与清理经典菜单及 1.x 旧项）、资源管理器里的日期标签和文件夹策略。

墓地和账本默认保留，它会告诉你墓地里还有多少东西、放在哪里。确实不要了，再加 `--purge-data`，它会先列出墓地里的东西，再跟你确认一次。

在别的项目里也装过项目级 hook 的，先到那些项目里各运行一次 `obit uninstall`，再删程序。用图形安装包（`.exe`）装的，可直接在 Windows「设置 → 应用 → 已安装的应用」里卸载 FileTomb（会自动清理右键菜单、自启项与 PATH，并默认保留墓地数据）。用 Scoop 或 WinGet 装的，先运行 `obit uninstall`，再用它们各自的卸载命令。
