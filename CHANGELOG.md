# Changelog / 更新日志

## 2.2.0 - 2026-12-05

- 新增：桌面与截图文件夹策略、开箱一步生效与全平台右键「饶命」。支持为「桌面（`Desktop`）」和「截图（`Pictures/Screenshots`）」设置保质期策略（目录本身仍由 Guard 绝对保护，桌面策略自动豁免 `.lnk`、`.url`、`.desktop`、`.appref-ms` 快捷方式及 `desktop.ini`、`.DS_Store`、`Thumbs.db` 系统元数据）；首次启动 30 秒引导默认勾选右键菜单、开机自启托盘和下载目录 30 天策略（可选桌面 14 天策略），点击「开始使用」一步直接生效；Windows 11 一级顶层菜单、Windows 经典菜单、macOS Finder 快速操作与 Linux Nautilus/Dolphin 右键菜单全部新增「饶命（永久保留）」，对已追踪项取消倒计时、对未追踪文件加入免清理保护；「设置 → 文件夹策略」新增下载 / 桌面 / 截图预设卡片并支持原地调整保质期。
- New: Desktop & Screenshots folder policies, one-step onboarding, and cross-platform "Spare" context menu. `Desktop` and `Pictures/Screenshots` can now use folder policies while the folders themselves remain strictly protected by Guard, with Desktop policies automatically exempting shortcuts (`.lnk`, `.url`, `.desktop`, `.appref-ms`) and OS metadata (`desktop.ini`, `.DS_Store`, `Thumbs.db`); the 30-second first-run wizard pre-checks the right-click menu, login tray autostart, and a 30-day Downloads policy (plus optional 14-day Desktop policy) and activates confirmed policies in one step; added "Spare (Keep forever)" across the Windows 11 top-level shell extension, Windows classic menu, macOS Finder Quick Actions, and Linux Nautilus/Dolphin menus; Settings adds Downloads/Desktop/Screenshots preset cards and in-place duration editing.
- 新增：小窗口日常交互全面升级。支持向窗口拖拽文件/文件夹或通过文件与文件夹选择器批量投喂，快速设定 1 天 / 7 天 / 30 天 / 自定义保质期或立即下葬（带撤销提示与受保护路径分类说明）；「即将下葬」与「墓地」新增搜索与筛选，并支持「最近下葬（24 小时内）」视图与排序切换；顶部新增空间成就条，并将「设置」拆分为日常设置与可折叠的 AI Agent 接入高级区域。
- New: daily UX revamp in the desktop window. Drag and drop files or folders onto the window—or use the file/folder pickers—to set 1d / 7d / 30d / custom lifespans or bury immediately (with undo support and protected-path outcome summaries); added search and filtering in Upcoming and Graveyard alongside a "Recently buried" (24h) filter and sort toggle, a local Space Achievement bar, and a layered Settings view separating daily preferences from collapsible AI Agent controls.
- 新增：Windows 图形安装器静默自更新闭环。自动将 Inno Setup 安装回执识别为独立 `installer` 渠道，支持通过小窗口一键更新或 `obit update --apply` 下载 `FileTomb-Setup-*-windows-amd64.exe`（遵循 GitHub / 国内镜像来源偏好与回退），校验 `checksums.txt` 的 SHA-256 后在非重解析点隔离目录静默完成原地升级并自动拉起托盘与小窗口，同时与 `install.ps1` 及 1.x 目录结构保持兼容。
- New: silent self-update loop for the Windows graphical installer. Detects Inno Setup receipts as the dedicated `installer` channel so one-click GUI updates and `obit update --apply` stream `FileTomb-Setup-*-windows-amd64.exe` (honoring GitHub / China mirror preference and fallback), verify SHA-256 against `checksums.txt`, and run a silent in-place upgrade from a non-reparse temp directory before relaunching the tray and window, staying fully compatible with `install.ps1` and 1.x layouts.
- 新增：温和低打扰提醒、托盘角标与 `--page` 窗口直达。引入 `[notifications]` 配置块（总开关、24 小时到期汇总、需关注事项提醒、累计释放空间里程碑及自定义 MB 阈值），以限频、防重复且不泄露文件名的静默通知提醒用户；托盘图标新增轻角标提示需关注条目，小窗口支持 `--page <tab>` 启动参数与单实例页面跳转（Windows 点击提醒可直接跳转至对应页面）。
- New: gentle rate-limited reminders, tray attention badge, and `--page` deep links. Added `[notifications]` configuration (`enabled`, `upcoming_digest`, `attention_alerts`, `space_milestones`, and `space_milestone_mb`) with deduplicated, privacy-preserving silent reminders; added a subtle tray attention badge for items needing review, plus `--page <tab>` launch flags and single-instance tab navigation in `obit-gui` (including click-to-open navigation from Windows reminders).
- 新增：macOS `FileTomb.app` 品牌包、应用内原子自更新与系统废纸篓。macOS 桌面应用更名为 `FileTomb.app`（支持从旧 `Obituary.app` 与旧 LaunchAgent 监督标签平滑迁移），新增 `appbundle` 渠道与应用内原子自更新（校验 SHA-256、安全挂载 DMG、核验包内符号链接，失败自动回滚保留原应用），并为 `[graveyard] mode = "recycle"` 接入 macOS 原生系统废纸篓（`NSFileManager`）。
- New: macOS `FileTomb.app` branding, atomic in-app self-update, and native system Trash. Rebranded the macOS bundle to `FileTomb.app` with migration from legacy `Obituary.app` and legacy LaunchAgent supervision labels, added the `appbundle` channel with atomic DMG self-updates (SHA-256 verification, bounded mounts, symlink validation, and rollback on failure), and implemented native macOS Trash support (`NSFileManager`) for `[graveyard] mode = "recycle"`.
- 新增：10 语 README 改版、纯本地脱敏空间战绩卡与繁中/日语全栈支持。同步更新 10 语 README 的桌面直装入口与日常使用说明；在空间成就条中新增 100% 本地 Canvas 渲染的「空间战绩卡」（不泄露文件名或路径、零网络请求，支持保存 PNG 与复制文字摘要）；命令行、托盘、文件管理器右键菜单（含 Windows 11 原生 C++20 扩展）与小窗口全面新增繁体中文（`zh-TW`）与日语（`ja`）支持。
- New: refreshed 10-language READMEs, pure-local redacted Space Freed card, and full `zh-TW`/`ja` localization. Updated all 10 READMEs with direct desktop downloads and daily-use highlights while keeping full developer and AI Agent sections; added a 100% local HTML5 Canvas "Space Freed" summary card (zero file names, paths, or network requests, with Save PNG and Copy summary); added full Traditional Chinese (`zh-TW`) and Japanese (`ja`) support across the CLI, tray, file manager menus (including the Windows 11 C++20 shell extension), and desktop window.

## 2.1.0 - 2026-12-04

- 新增：Windows 图形安装向导（`FileTomb-Setup-*-windows-amd64.exe`）。基于 Inno Setup 6 提供免管理员 UAC 的每用户安装（默认装至 `%LOCALAPPDATA%\Programs\obituary`，与 `install.ps1` 及 1.x 完全兼容），内置简中/英文向导、安全的当前用户 `PATH` 读写、UTF-8 安装回执（`.obituary-install.json`）、卸载时安全保留墓地与账本数据，以及 LF 规范 `checksums.txt` 与国内镜像分发支持。
- New: Windows graphical installer (`FileTomb-Setup-*-windows-amd64.exe`). Built with Inno Setup 6 for per-user installation without UAC elevation (defaulting to `%LOCALAPPDATA%\Programs\obituary`, 100% compatible with `install.ps1` and 1.x), featuring Simplified Chinese / English wizard UI, safe user `PATH` management, UTF-8 install receipt (`.obituary-install.json`), graveyard/ledger preservation on uninstall, LF-only `checksums.txt`, and mainland China mirror distribution.
- 新增：首次启动 30 秒新手引导向导（`obit-gui --onboarding` / `--start-tray`）。全新安装首次进入桌面小窗口时自动打开向导，默认勾选开机启动与「下载」文件夹 30 天自动过期策略，并直观展示 Windows 11 开发者模式/右键菜单状态与引导；已有配置、账本、策略或自启项的老用户自动跳过不打扰。
- New: 30-second first-run onboarding wizard (`obit-gui --onboarding` / `--start-tray`). Automatically opens on first launch for fresh installs with pre-checked autostart and 30-day Downloads folder policy defaults, plus Windows 11 Developer Mode / context menu readiness guidance; existing users with prior config, ledger entries, watches, or autostart are skipped quietly.
- 改进：官网（`filetomb.woodfish.site`）面向普通用户全面改版。首屏按系统自适应推荐下载方式（Windows 优先指向图形安装器并支持国内镜像加速）、新增可折叠 10 秒未签名首次运行安全提示指引（覆盖 Windows SmartScreen 与 macOS 隐私与安全性），并将开发者与 30+ AI Agent 接入介绍整合至 `#developers` 专区。
- Improvement: consumer-focused landing page revamp (`filetomb.woodfish.site`). Reframed around 3-second comprehension with OS auto-detection, adaptive `FileTomb-Setup-*.exe` downloads and mainland China mirror acceleration, a collapsible 10-second first-run security prompt guide (Windows SmartScreen and macOS Privacy & Security), and a consolidated `#developers` section for AI Agent integrations.
- 加固与修复：升级后托盘自拉起加固与小窗口异常一键处理。升级重启后台时优先经由受监督登录任务与健康探针（互斥锁、进程存续、IPC 与短时稳定驻留）恢复，失败时自动降级并重试独立 `--tray` 拉起；在「待你决定」与「墓地」新增异常诊断卡片，支持对仅剩墓地内部硬链接的阻塞条目安全一键清理或捞回、对无 FileTomb 标签的 Explorer `desktop.ini` 权限冲突指数退避并一键忽略，并进一步收口 `internal/winfs` 句柄固定与重解析点安全校验。
- Reliability & fixes: hardened post-update tray restart and added one-click GUI recovery. Post-update tray startup clears stale stop markers, prefers the supervised login task with active health probing (mutex, live process receipt, IPC, and stability dwell), and falls back cleanly with retry to detached `--tray` launch; added Recovery Diagnostics cards in For you and Graveyard for one-click safe purge/restore of internal-only hardlinked burials and exponential-backoff dismissal of Explorer `desktop.ini` permission conflicts, alongside tighter `internal/winfs` handle-pinned security and reparse checks.
- 依赖与修复：升级 `github.com/modelcontextprotocol/go-sdk` 至 v1.9.0 并补齐 MCP 错误内容与 `structuredContent` 填充；同步更新前端依赖（`lucide-react`、`vite`、`postcss`、`@types/node`、`@types/react`、`@lobehub/icons-static-svg`）并重编 GUI 静态资源。
- Dependencies & fixes: upgraded `github.com/modelcontextprotocol/go-sdk` to v1.9.0 and populated MCP error content and `structuredContent`; updated frontend dependencies (`lucide-react`, `vite`, `postcss`, `@types/node`, `@types/react`, `@lobehub/icons-static-svg`) and rebuilt GUI static assets.

## 2.0.0 - 2026-12-01

> **FileTomb（文件墓碑，原 Obituary）**— CLI 命令仍为 `obit`，完全兼容 1.x。  
> **FileTomb (formerly Obituary)** — CLI stays `obit`, 100% compatible with 1.x.

- 品牌升级：项目正式更名为 **FileTomb（文件墓碑，原 Obituary）**，定位升级为「AI Agent 的文件回收站与寿命护栏 / The trash bin & lifespan guard for AI coding agents」；官网启用 `https://filetomb.woodfish.site`，WinGet 包名更新为 `woodfishhhh.FileTomb`。为确保 1.x 老用户零断链无缝升级，CLI 命令 `obit` / `obitd`、全部子命令与参数、`.obitrules`、`.obit/`、本地数据与配置目录（`%LOCALAPPDATA%\obituary` / `%APPDATA%\obituary`）、`OBIT_*` 环境变量、`obit_*` MCP 工具、Scoop / Homebrew 包名 `obituary`、GitHub 仓库路径（`woodfishhhh/obituary`）以及国内镜像下载端点（`cn.obituary.woodfish.site`）全部保持 100% 向后兼容；1.x 用户可直接通过 `obit update` 原地升级，并在刷新桌面集成时自动清理旧快捷方式与旧 `Obituary.*` 右键菜单。
- Rebrand: renamed to **FileTomb (formerly Obituary)** with the positioning "The trash bin & lifespan guard for AI coding agents", new website `https://filetomb.woodfish.site`, and WinGet package ID `woodfishhhh.FileTomb`. To guarantee zero-breakage upgrades from 1.x, the `obit` / `obitd` CLI, subcommands, flags, `.obitrules`, `.obit/`, local data and config directories (`%LOCALAPPDATA%\obituary` / `%APPDATA%\obituary`), `OBIT_*` variables, `obit_*` MCP tools, Scoop / Homebrew `obituary` packages, GitHub repository URL (`woodfishhhh/obituary`), and mainland China mirror endpoint (`cn.obituary.woodfish.site`) stay 100% backward compatible; 1.x users can upgrade in place with `obit update` and automatically clean up legacy shortcuts and `Obituary.*` context menu entries.
- 新增：Windows 11 一级顶层右键菜单。引入小型原生 C++20 COM DLL（`windows/shell-ext`，`filetomb-shell.dll`，纯 Win32/COM 无外部依赖，支持 x64 与 arm64），通过 `com:SurrogateServer` 与松散清单 Sparse Package 注册：在 Windows 11 开启开发者模式时**免管理员 UAC 权限**直接显示一级顶层 `[文件墓碑]` / `[FileTomb]` 菜单（覆盖选中文件/文件夹与文件夹空白处，空白处同时支持「设置文件夹策略」与「复活最近下葬的」，并自动清理经典菜单及 1.x `Obituary.*` 防止重复）；未开开发者模式或 Windows 10 自动降级为经典菜单并在终端、`obit doctor` 和小窗口「设置」提供 `ms-settings:developers` 引导。多选路径经匿名管道以 UTF-8 NUL 分隔传给 `obitd --context-menu-stdin` 绕开 32 KB 命令行上限，并配合反虚拟化清单声明与 Breakaway 进程策略防止账本分裂。
- New: Windows 11 top-level right-click context menu. Added a small native C++20 COM DLL (`windows/shell-ext`, `filetomb-shell.dll`, pure Win32/COM with zero external dependencies, built for x64 and arm64) registered via `com:SurrogateServer` and a loose-manifest Sparse Package: when Windows 11 Developer Mode is enabled, the top-level `[FileTomb]` menu appears directly **without administrator/UAC privileges** on both selected items and folder backgrounds (adding "Resurrect the most recent burial" to folder backgrounds and automatically deduplicating classic and legacy 1.x `Obituary.*` verbs); without Developer Mode (or on Windows 10), it falls back cleanly to the classic menu with an `ms-settings:developers` Settings guide. Multi-select paths pass over an anonymous pipe (UTF-8 NUL-delimited) to `obitd --context-menu-stdin` to bypass the 32 KB command-line limit, with MSIX write virtualization disabled and Breakaway process policy preventing ledger splits.
- 新增：多容器运行时支持与外部资源统一扩展架构（M9.1）。抽象 `internal/core/extres` Provider 契约并统一 `doctor`、提议可用性检查与自动发现调度；新增独立 **Podman** 容器 Provider（`obit podman add` / `obit podman list`，仅限独立非 Pod 容器，兼容 Podman 5+ 本地连接与 Podman Machine 命名连接固定）；新增独立 **nerdctl** 容器 Provider（`obit nerdctl add` / `obit nerdctl list`，面向 containerd / Rancher Desktop，显式拒绝 `k8s.io` Kubernetes、Compose 与 `--rm` 容器并固定引擎与命名空间）；加固 Docker 卷归档的 `sweep` / `purge` / `resurrect` 根路径收口，确保归档操作严格限定在墓地根目录内。
- New: multi-container runtimes and unified external resource provider architecture (M9.1). Introduced the `internal/core/extres` Provider contract with unified `doctor`, proposal availability, and auto-discovery dispatch; added a standalone **Podman** container provider (`obit podman add` / `obit podman list`, standalone non-Pod containers only, with Podman 5+ local mode and Podman Machine named-connection pinning); added a standalone **nerdctl** container provider (`obit nerdctl add` / `obit nerdctl list` for containerd / Rancher Desktop, rejecting `k8s.io` Kubernetes, Compose, and `--rm` containers with pinned engine and namespace verification); hardened Docker volume archive `sweep`, `purge`, and `resurrect` to remain strictly confined within the graveyard root.
- 新增：删除护栏扩展至 WSL 与 Podman / Docker Compose（M9.3 + #28）。拦截会永久销毁发行版及 `ext4.vhdx` 的 `wsl --unregister`（封堵 `cmd /c` 尾引号、`@` 空格与 PowerShell 包装绕过）并提示先执行 `wsl --export <distro> <backup.tar>` 备份；拦截 Podman 删数据命令（`podman volume rm/prune`、`podman compose down -v`、`podman-compose down -v`、`podman system prune --volumes`、`podman rm -v`、`podman system reset`）并提示先用 `podman volume export` 备份；补齐 `docker rm -v`、`docker container rm -v` 与独立 `docker-compose down -v` 等 Docker / Compose 删数据漏判。
- New: expanded delete guard coverage for WSL, Podman, and Docker / Compose (M9.3 + #28). Denies `wsl --unregister` (hardened against `cmd /c` trailing-quote, spaced-`@`, and PowerShell wrapper bypasses) with `wsl --export <distro> <backup.tar>` backup guidance; denies Podman data-deletion commands (`podman volume rm/prune`, `podman compose down -v`, `podman-compose down -v`, `podman system prune --volumes`, `podman rm -v`, `podman system reset`) with `podman volume export` backup guidance; closes Docker / Compose gaps including `docker rm -v`, `docker container rm -v`, and standalone `docker-compose down -v`.
- 改进：桌面托盘交互与文档博客体验。Windows 上左键双击托盘图标、Linux 上触发 StatusNotifierItem `Activate` 可直接打开或唤起小窗口（#27）；同步更新 10 语 README 与文档，重组双语开发博客为独立可读结构，锐化架构图并新增真实报告/GUI 截图与高清图片灯箱。
- Improvement: desktop tray interaction and docs/blog experience. Double-clicking the tray icon on Windows and activating StatusNotifierItem `Activate` on Linux now open or focus the main window directly (#27); refreshed 10-locale READMEs and docs, restructured the bilingual development blog for standalone readability, sharpened diagrams, and added real report/GUI captures with a high-resolution image lightbox.

## 1.8.0 - 2026-11-27

- 新增：墓地支持可选容量上限（`[graveyard] max_size` 或 `obit config --max-size`，默认不限制），按墓地内本地文件与目录的实际字节占用统计（不跟随符号链接，不含 Docker 容器与卷）。正常下葬导致总占用超限时，按最早下葬顺序自动火化最旧墓地并记入审计日志；调低上限前会先预览受影响条目并请求确认（支持 `--dry-run` 与 `--yes`）。单个条目本身大于上限时不移入墓地也不清空已有墓地，而是留在原处并转入「待你决定」队列，由你选择永久删除、延长寿命、不再跟踪或调高上限；小窗口「墓地」顶栏显示占用条，「设置」新增容量上限卡片。
- New: optional graveyard capacity limit (`[graveyard] max_size` or `obit config --max-size`, unlimited by default), counting actual disk bytes of local file and directory burials without following symbolic links (Docker containers and volumes excluded). When a normal burial pushes total usage above the limit, the oldest graves are purged first in burial order and recorded in the audit log; lowering the limit previews affected graves and asks for confirmation first (`--dry-run` and `--yes` supported). An item larger than the limit on its own stays untouched in place without clearing older graves and moves to the For you queue so you can permanently delete, extend, stop tracking, or raise the limit; the desktop window adds a usage bar in Graveyard and a capacity card in Settings.
- 新增：小窗口「日历」外观支持按天多选和批量操作。点击某一天列头即可全选或取消当天全部条目，底部胶囊操作栏支持批量续命、下葬、复活和永久火化；下葬与永久火化使用不同的安全确认（回收站模式下明确提示普通文件进入系统回收站，含 Docker 容器的混合火化会标出容器大小未知），撤销与结果提示按实际状态反馈。
- New: calendar day-header multiselect and batch actions in the desktop window. Click any day column header to select or clear every item for that day, and use the bottom capsule bar to extend, bury, resurrect, or permanently purge in batches; burial and permanent purge use distinct confirmations (stating when plain files go to the system Recycle Bin and flagging unknown Docker container sizes in mixed purges), with accurate undo and outcome feedback.
- 新增：跨平台文件管理器右键操作与日期标签扩展到 macOS Finder（快速操作与日期标签）以及 Linux Nautilus（脚本）和 Dolphin（菜单与日期标签）；Windows 资源管理器里的下葬日期标签现在会随界面语言自动刷新。
- New: file manager actions and date tags now cover macOS Finder (Quick Actions and date tags) and Linux Nautilus (Scripts) and Dolphin (menu and date tags); Windows File Explorer burial date labels now refresh automatically in the current interface language.
- 新增：macOS 和 Linux 的文件夹策略支持静置后自动下葬（默认 `[watch] file_expiry = "quiet"`，到期静置 10 分钟并核查打开句柄后下葬）或逐项批准（`propose`），并允许为下载目录设置策略同时继续保护目录本身；Linux 现支持系统回收站模式（`[graveyard] mode = "recycle"`，遵循 freedesktop Trash 规范）。
- New: folder policies on macOS and Linux now support automatic burial after a quiet window (default `[watch] file_expiry = "quiet"`, waiting 10 minutes after expiry with open-file checks) or individual approval (`propose`), and allow policies on Downloads while keeping the folder itself protected; Linux now supports system Trash mode (`[graveyard] mode = "recycle"`, following freedesktop Trash).
- 改进：`obit doctor` 默认只给精简结论：第一行说一切正常还是发现了几个问题，每个方面（安装、后台运行、agent 接入、右键菜单、数据等）一行，出问题的方面下面写原因和一条能直接复制的修复命令。完整内容存成自包含的 HTML 报告（放在数据目录的 `reports` 文件夹，只在本机，1 天后自动下葬），`obit doctor --open` 用浏览器打开，`obit doctor --verbose` 在终端打印原来的完整文字版，`--json` 和退出码不变。
- Improvement: `obit doctor` now prints a short summary: a first line saying everything is fine or how many problems it found, one line per area (installation, background runner, agents, right-click menu, data and so on), and under an area that needs attention the reason and a fix you can copy. The full details go into a self-contained HTML report (in the `reports` folder of the data directory, kept on your computer only and buried after 1 day); `obit doctor --open` opens it in your browser, `obit doctor --verbose` prints the full text of earlier versions in the terminal, and `--json` and the exit code are unchanged.
- 改进：`obit init --show` 默认只列简短摘要（没装的 agent 合成一行）；每个 agent 的能力明细用 `--agent <名称>` 看，或加 `--verbose` 全部列出。
- Improvement: `obit init --show` now prints a short summary (agents that are not installed share one line); see one agent's capability details with `--agent <name>`, or all of them with `--verbose`.
- 改进：常驻后台进程直接基于 JSON 账本响应 `obit list`（未运行常驻进程时本地读取输出完全一致），显著降低高并发 hook 场景下的列表延迟；小窗口现在按数据目录路由（重复打开会唤起同一目录窗口，不同 `OBIT_HOME` 独立开窗并在标题标出非默认路径），并准确反馈部分批准结果。
- Improvement: the resident daemon now serves `obit list` directly from the JSON ledger (falling back to local reads with byte-identical output when no resident is running), keeping list latency low under concurrent hooks; the desktop window now routes instances by data directory (reopening focuses the matching window, a different `OBIT_HOME` opens a separate window showing the path in its title) and reports partial proposal approvals accurately.
- 修复：Docker 容器在墓地保留期内被手动重启后，即使随后再次停止，讣告也会比对运行启动时间将其视为已收回并保留，不再在保留期满后误删；同步补充容器创建时登记寿命与保留期内检查捞回的文档示例。
- Fix: if a Docker container is started manually during graveyard retention, Obituary now detects the newer run start time and keeps it as resurrected instead of removing it at purge time, even if it was stopped again; docs also add creation-time lifespan and retention inspection examples.
- 修复：Linux / WSL 下识别 DrvFS 挂载并在登记/下葬前拒绝接管，提示改用 Windows 版讣告处理（仅作用于受管对象，不影响项目目录查找）；加固慢 Git 仓库并发下葬与子项寿命预检、目录火化期间对活跃登记的身份保护，以及复活时父目录变更核验与提示（含 macOS 仅执行权限父目录的遍历支持）。
- Fix: on Linux and WSL, DrvFS mounts are detected and refused before burial with guidance to use the Windows edition of Obituary (applied to managed objects only, without affecting project lookups); hardened concurrent burial and child lifespan preflight in slow Git repositories, active-entry identity protection during directory purge, and restore ancestor verification with changed-parent diagnostics (including execute-only restore parents on macOS).

## 1.7.0 - 2026-11-23

- 新增：Docker 本地卷可以用 `obit mark --docker-volume` 设寿命，也可以用 `obit bury --docker-volume` 立即下葬；讣告先归档并校验，再删除未被使用的卷，复活时不覆盖同名卷。
- New: give a local Docker volume a lifespan with `obit mark --docker-volume` or bury it now with `obit bury --docker-volume`; Obituary archives and verifies an unused volume before removing it and never overwrites a volume of the same name on restore.
- 改进：桌面版托盘异常退出后由系统自动重启，15 分钟内第三次异常退出就不再重试，并在 `obit doctor` 里报告；启用监督以后，独立的兜底任务改为每小时运行一次，没有托盘的版本仍每 5 分钟检查一次。
- Improvement: the system now restarts the desktop tray after a crash and stops after the third crash within 15 minutes, which `obit doctor` reports; with supervision enabled, the independent fallback runs hourly, while editions without a tray still check every five minutes.
- 修复：从旧版升级、界面语言和右键菜单标签的语言不一样时，`obit doctor` 不再把右键菜单报成「不完整或被改过」，而是说明菜单能正常用，并给出换成当前语言的命令。
- Fix: when the Explorer context menu's labels are in a different language from the interface (after upgrading from an older version, for example), `obit doctor` no longer reports the menu as incomplete or modified. It says the menu works and shows the command that switches its labels to the current language.
- 改进：删除护栏只在真要拒绝一条删除命令时才去查找 `obit` 的路径，`git status` 这类普通工具调用不再查 PATH，hook 在进程内的耗时从毫秒级降到二十微秒左右。
- Improvement: the delete guard looks up the path to `obit` only when it is about to deny a deletion, so ordinary tool calls such as `git status` no longer search PATH, and the hook's in-process time for them drops from milliseconds to about 20 microseconds.
- 改进：hook 只加载自己的命令、用到时才解析词库，`obit list` 和摘要只读展示所需的数据；在一台 Windows 机器上，普通 PreToolUse 中位数约从 53 降到 48 毫秒，1 万条活动记录加 1 万条墓地记录时 `obit list` 中位数约从 372 降到 243 毫秒，95 分位约从 428 降到 265 毫秒。
- Improvement: hooks load only their own commands and parse messages on first use, while `obit list` and its summary read only what they display; on one Windows machine, median ordinary PreToolUse time fell from about 53 to 48 ms, and with 10,000 active entries and 10,000 graves, median `obit list` time fell from about 372 to 243 ms and its 95th percentile from about 428 to 265 ms.

## 1.6.2 - 2026-11-22

- 中文界面下，命令行给人看的输出换成了中文：表头、提示、确认、报错说明和后台进程的提示都译好了，中文表格按显示宽度对齐。给 agent 看的内容和以前完全一样：hook 的回执、`--json`、MCP 和 Skill。英文界面里原来夹着中文的几处，比如 `obit init` 的安装状态、资源管理器右键菜单的结果，现在都是英文。
- In the Chinese interface, what the command line prints for people is now in Chinese: table headers, prompts, confirmations, error explanations and background-process notices are translated, and Chinese tables line up by display width. Output meant for agents is exactly as before: hook replies, `--json`, MCP and the skill. A few places that printed Chinese in the English interface, such as `obit init`'s installation status and the results of Explorer context menu actions, now print English.
- 修复：Windows 本地盘上名叫 `NUL`、`con.txt`、`COM1` 等的文件可以正常登记、下葬、复活和火化；`obit rm ./NUL` 只处理当前目录的真实文件，不访问同名设备。
- Fix: files named `NUL`, `con.txt`, `COM1`, and other DOS-reserved names on local Windows drives can be marked, buried, restored, and purged. `obit rm ./NUL` addresses the file in the current directory, never the device.

## 1.6.1 - 2026-11-21

# 讣告 1.6.1

- **手动安装也能一键升级**：直接解压使用的讣告，现在也能在小窗口设置页里点"下载并重启更新"。升级只替换讣告自己的程序，同一目录里的其他文件不受影响；下载的安装包先核对 SHA-256，任何一步失败都会把原来的程序换回去，万一换回也失败，旧程序会原样留着，并告诉你它们在哪里。命令行用 `obit update --apply` 走同一套流程。更新说明只显示当前界面语言的那一段。
- **macOS 小窗口在 macOS 15 上也能打开了**：1.6.0 的 DMG 实际要求 macOS 26，在 macOS 15 及更早的系统上打不开。这一版把最低系统版本改成 macOS 12，并在 macOS 15 和 26 的 Apple 芯片、Intel 机器上都验证过。第一次打开 app，菜单栏图标会一起出现；通知改由单独的菜单栏辅助程序发出，系统会正常向你请求通知权限。app 仍未经 Developer ID 签名或公证，第一次打开请照[文档](https://obituary.woodfish.site/docs/desktop.html#第一次打开未签名-app)放行。
- **托盘菜单刷新时不会再误触发复活**：最近下葬的列表刷新、移除旧菜单行的时候，旧行可能被当成一次点击，复活一个你没有选的条目。Windows、macOS 和 Linux 的托盘都修好了。
- **卸载更稳妥**：`obit uninstall --purge-data` 现在先确认能完整清除才动手，不会再删空墓地以后又因为配置文件停下（macOS 的默认目录布局会碰到这个问题）；`obit init --uninstall` 也会照 `--no-context-menu`、`--no-shortcuts`、`--no-skill` 保留对应的部分。
- **日历每天一列，宽度相同**：卡片多的日子不会再把其他日子挤得看不清，窗口太窄时日历改为横向滚动。
- 小窗口的圆角换成了连续曲率的平滑圆角。

---

# Obituary 1.6.1

- **One-click updates for manual installs**: if you unpacked Obituary by hand, the window's settings page now offers "Download and restart to update" as well. The update replaces only Obituary's own programs and leaves every other file in that folder alone; the download is checked against its SHA-256 first, and if any step fails the previous programs are put back. If putting them back also fails, the old programs are kept as they were and you are told where they are. On the command line, `obit update --apply` follows the same steps. Release notes now show only the section in the window's language.
- **The macOS window opens on macOS 15 again**: the 1.6.0 DMG actually required macOS 26 and would not open on macOS 15 or earlier. This release sets the minimum system to macOS 12 and was checked on macOS 15 and 26, on both Apple silicon and Intel. The menu bar icon now appears the first time you open the app, and notifications come from a separate menu bar helper, so the system asks for notification permission as it should. The app is still not Developer ID signed or notarized; follow the [first-open instructions](https://obituary.woodfish.site/docs/en/desktop.html#first-opening-an-unsigned-app) the first time you open it.
- **Refreshing the tray menu no longer triggers a resurrect by itself**: when the recently buried list refreshed and old menu rows were removed, a removed row could be taken as a click and resurrect an item you had not chosen. Fixed for the tray on Windows, macOS and Linux.
- **Safer uninstall**: `obit uninstall --purge-data` now checks that it can finish before it deletes anything, so it no longer empties the graveyard and then stops over the settings file (the default macOS folder layout ran into this). `obit init --uninstall` also keeps whatever `--no-context-menu`, `--no-shortcuts` or `--no-skill` asks it to keep.
- **One column per day, all the same width**: a busy day no longer squeezes the other days until they cannot be read; when the window is too narrow, the calendar scrolls sideways.
- The window's rounded corners now use continuous-curvature (squircle) corners.

## 1.6.0 - 2026-11-21

- Linux 小窗口预览版：Ubuntu 24.04（amd64）用户可安装 `.deb`，从应用列表或托盘打开小窗口、接收桌面通知，并选择登录时启动托盘。
- Linux desktop preview: install the `.deb` on Ubuntu 24.04 (amd64) to open the window from the application menu or tray, receive desktop notifications, and optionally start the tray at login.
- macOS 小窗口预览版：通用 DMG 内的 `Obituary.app` 支持 Intel 和 Apple 芯片，提供菜单栏图标，可通过 LaunchAgent 随登录启动。应用未经 Developer ID 签名或公证，见[首次打开说明](https://obituary.woodfish.site/docs/desktop.html#第一次打开未签名-app)。
- macOS desktop preview: the universal DMG includes `Obituary.app` for Intel and Apple silicon, with a menu bar icon and optional login startup via LaunchAgent. The app is not Developer ID signed or notarized; see the [first-open instructions](https://obituary.woodfish.site/docs/en/desktop.html#first-opening-an-unsigned-app).
- Windows 安装脚本不再依赖 PowerShell 模块自动加载来校验 SHA-256 和解压安装包。
- The Windows installer can now verify SHA-256 and extract the archive without PowerShell module autoloading.

## 1.5.0 - 2026-11-21

- 命令行、Windows 托盘、小窗口和资源管理器菜单共用同一个语言设置，可选择英文或简体中文。
- The CLI, Windows tray, desktop window and File Explorer menu now share one language setting for English or Simplified Chinese.
- Windows 小窗口以 GB 或 TB 显示大小时保留两位小数；修复了日历弹窗顶部线条在圆角处突出的显示问题。
- The Windows desktop window shows two decimal places for sizes in GB or TB. The top line of the calendar dialog now follows its rounded corners.
- 新增匿名使用统计，默认开启，可用 `obit config telemetry off` 关闭；详情见[隐私政策](https://obituary.woodfish.site/docs/privacy.html)。
- Anonymous usage statistics are on by default. To turn them off, run `obit config telemetry off`. See the [privacy policy](https://obituary.woodfish.site/docs/privacy.html).

## 1.4.3 - 2026-11-20

- 修复：Windows 上的 Codex 命令里，反引号或 `$(…)` 片段即使在引号或带引号的 heredoc 里，只要包含删除，删除护栏也会拦下：Codex 会把命令再交给另一层 shell，引号可能失效。
- Fix: on Windows, the delete guard now denies a Codex command with a deletion inside backticks or `$(…)`, even within quotes or a quoted heredoc, because Codex passes the command through another shell where quoting may fail.

## 1.4.2 - 2026-11-19

- 修复：删除护栏现在会拦下 Bash 的 `find -delete`、`find -exec rm` 和 `xargs rm`，并提示先列出目标，再用 `obit rm` 下葬。
- Fix: the delete guard now denies Bash `find -delete`, `find -exec rm`, and `xargs rm`, and explains how to list the targets first and bury them with `obit rm`.
- 国内镜像：新版本发布后由国内服务器多线程从 GitHub 拉取，几分钟内就能从国内源下载。
- Mainland China mirror: after a release is published, the mirror server pulls it from GitHub over parallel connections, so it is available from the China source within minutes.

## 1.4.1 - 2026-11-19

- 修复：后台进程刚启动时执行 `obit daemon stop`（包括「立即更新」先停后台的那一步），偶尔会误报无法核实进程已退出。
- Fix: stopping the background process right after it started (including the first step of Update now) could wrongly report that its exit could not be verified.

## 1.4.0 - 2026-11-19

- 「关于与更新」支持一键安装正式新版；终端可用 `obit update --apply`，升级结果和日志路径会保留。（#15）
- Install a newer stable release in place from About & Updates, or with `obit update --apply`. The result and its log path are kept. (#15)
