<p align="center"><a href="README.md"><img src="docs/assets/flags/us.svg" height="14" align="absmiddle" alt="">&nbsp;English</a> | <a href="README.zh-CN.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;简体中文</a> | <a href="README.zh-TW.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;繁體中文</a> | <a href="README.ja.md"><img src="docs/assets/flags/jp.svg" height="14" align="absmiddle" alt="">&nbsp;日本語</a> | <a href="README.ko.md"><img src="docs/assets/flags/kr.svg" height="14" align="absmiddle" alt="">&nbsp;한국어</a> | <a href="README.es.md"><img src="docs/assets/flags/es.svg" height="14" align="absmiddle" alt="">&nbsp;Español</a> | <a href="README.fr.md"><img src="docs/assets/flags/fr.svg" height="14" align="absmiddle" alt="">&nbsp;Français</a> | <a href="README.de.md"><img src="docs/assets/flags/de.svg" height="14" align="absmiddle" alt="">&nbsp;Deutsch</a> | <a href="README.pt-BR.md"><img src="docs/assets/flags/br.svg" height="14" align="absmiddle" alt="">&nbsp;Português (Brasil)</a> | <a href="README.ru.md"><img src="docs/assets/flags/ru.svg" height="14" align="absmiddle" alt="">&nbsp;Русский</a></p>

<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/obituary-horizontal-dark.png">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/obituary-horizontal-light.png">
      <img alt="文件墓碑 FileTomb" src="docs/assets/brand/obituary-horizontal-light.png" width="520">
    </picture>
  </h1>
  <p>
    <strong>文件墓碑 FileTomb · 给电脑里的临时文件加上保质期</strong><br>
    下载包、截图、临时文档到期自动进墓地，七天内随时一键找回——不担心误删，也不用手动大扫除。<br>
    <sub>开源免费、纯本地运行 · FileTomb（原 Obituary）CLI 仍为 <code>obit</code>，完全兼容 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>直接下载（Windows .exe / macOS .dmg / Linux）</strong></a> ·
    <a href="https://filetomb.woodfish.site">官网直达</a> ·
    <a href="#日常文件整理">日常整理</a> ·
    <a href="#开发者与-ai-agent-专区">开发者与 AI</a> ·
    <a href="#安装">安装</a> ·
    <a href="#快速上手">快速上手</a> ·
    <a href="docs/usage.md">使用手册</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-light.gif">
    <img alt="文件墓碑演示：agent 执行 rm -rf build 被删除护栏拦下，改用 obit rm -rf build 后东西进墓地，obit resurrect --last 一条命令原样复活" src="docs/assets/demo/demo-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/zh-CN/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/zh-CN/lifecycle-light.svg">
    <img alt="文件墓碑生命周期：登记（obit add debug.log 2h，或右键放进文件墓碑）→ 到期（obit list 看谁还剩多久，到期之前可以 obit extend 续命、obit spare 饶命）→ 收割，下葬进墓地（obit graveyard，默认保留 7 天）→ 复活（obit resurrect 3，放回原处，绝不覆盖已有文件），或保留期过后火化（obit purge，真正删除）" src="docs/assets/readme/i18n/zh-CN/lifecycle-light.svg" width="100%">
  </picture>
</p>

文件墓碑（FileTomb）给文件和文件夹设一个保质期。右键选中安装包或截图、直接拖进小窗口、用只读空间雷达体检，或者给下载、桌面、截图与自动识别的高频应用接收目录（微信、QQ、录屏、Telegram、飞书）定好带白名单和体积筛选的自动清理规则：到期后文件先挪进同一块盘上的本地墓地留足 7 天，期间随时一键原样找回，绝不覆盖同名新文件。在桌面体验之下，它同样是面向开发者与 30+ AI Agent 的开源命令行工具 `obit`，提供寿命追踪、删除护栏与容器清理。内部怎么运作见 [docs/architecture.md](docs/architecture.md)。

## 日常文件整理

- **右键 1 秒设保质期，重要文件一键「饶命」**：在 Windows 资源管理器（Windows 11 开启开发者模式时免管理员权限直接显示一级顶层「文件墓碑」菜单，未开时自动降级经典菜单）、macOS Finder「快速操作」或 Linux Nautilus / Dolphin 中右键文件或文件夹（支持多选），选 1 天、7 天、30 天、立即下葬，或直接点「饶命」永久保留。已登记文件在资源管理器、Finder 和 Dolphin 中显示下葬日期标签，不改真实文件名。
- **高频应用接收目录识别 + 受保护子文件夹、可选递归与空目录安全清理**：除下载、桌面、截图外，支持只读识别微信（`FileStorage/File`、`xwechat_files/*/msg/file`）、QQ `FileRecv`、系统录屏（`Captures`）、Telegram Desktop 与飞书等高频接收目录并一键托管（硬排除所有聊天数据库与配置）。策略默认仅跟踪顶层条目，也支持显式开启可选递归模式（`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`，默认深度 8、活跃上限 500 项、最旧修改时间优先滑动窗口，跳过 `.git`、符号链接/Junction 与墓地目录，并在递归模式下关闭深层文件管理器标签避免写盘风暴）；附加 `--clean-empty-dirs` 时，仅当叶子空子目录持续为空满一个周期（严格保护自定义 `desktop.ini` 与非空树）才会提议下葬。支持按子文件夹路径/通配规则（`.gitignore` 语义，如 `deps`、`android/ndk/deps`、`**/vendor`，祖先目录透明下钻、兄弟目录正常清理）、扩展名白名单/限定类型与文件大小筛选（命令行 `obit watch --ignore-dir / --ignore-ext / --only-ext / --min-size / --max-size`，按字段局部合并、传 `0` 或 `""` 定向清空；小窗口支持弹窗点选子文件夹与快捷预设）。首次自动清理或放宽清理范围前都会先请你确认，到期子文件夹（含微信按月目录）也等你点头后再下葬。
- **空间雷达深度体检、小窗口拖拽与纯本地月度回顾**：可从首页、新手引导、墓地成就条或系统托盘菜单直达严格只读、限流扫描的**空间雷达**：除下载、桌面、截图与可选 `%TEMP%` 7 天未占用陈旧项外，还体检微信、QQ、录屏、Telegram、飞书等应用接收目录（硬排除聊天数据库），并自动识别旁有同名解压目录的「疑似已解压大压缩包」，遵循已批准策略白名单，支持一键设 7 天保质期或安全移入 7 天可复活墓地；小窗口支持拖拽设寿命、搜索筛选、日历按天多选批量操作与拖拽调整列宽（双击复原、按住 `Shift` 同步全部列），以及零联网的纯本地脱敏**月度整理回顾**（导出 SVG/PNG 战绩卡或复制纯文本，绝不泄露文件名与路径）。提醒克制可静音，支持简体中文、繁體中文、English 与日本語，提供八种外观。
- **先下葬、再火化，默认留 7 天后悔药**：到期文件先移入同一块盘上的墓地保留 7 天，小窗口、托盘或 `obit resurrect` 一键原样放回，绝不覆盖同名新文件；递归策略下葬的记录还可在 Windows、macOS 与 Linux 上凭已核验的策略根锚点安全重建缺失父目录并按拓扑序批量复活。可在设置或通过 `obit config --max-size` 可选配置 `[graveyard] max_size` 墓地容量上限：超限时按最早下葬顺序自动火化最旧墓地，单个超限条目安全留在原处等你决定。
- **认文件，不认文件名**：每条记录存着卷序列号和 128 位文件 ID，文件改名或移动了照样找得到；原路径上换成了别的文件，就不碰它。
- **轻快冷启动、守护自愈与纯本地运行**：老用户冷启动更快，常驻托盘在空闲时温和控制内存占用（100% 尊重显式 `GOGC` / `GOMEMLIMIT`）。内置守护自愈诊断：一切正常时首屏零干扰，一旦出现守护进程停止、开机自启或托盘未驻留、托管目录失效或墓地告警，即在小窗口弹出紧凑横幅提供一键安全修复。安静待在系统托盘（Windows 双击、Linux KDE 单击 Activate 打开小窗口，右键可直达空间体检、复活最近下葬或暂停清理），所有文件与记录均留在本地。

## 开发者与 AI Agent 专区

文件墓碑最初是被 AI coding agent 逼出来的：多个 agent 轮着用，项目里很快堆满调试脚本、日志、截图和 `test-results/`。从 0.0.1 起，之后的每个版本都是 agent 在文件墓碑看着的仓库里写出来的。

- **让 AI 自己给临时产出设寿命**：`obit init` 支持接入 30+ 家 AI Agent（写入 `OBIT.md`、Agent Skill，MCP 可选）。agent 写下调试脚本、日志、截图时顺手用 `obit mark` 给它寿命，用 `obit mktemp` 要临时目录，拿不准的东西先 `obit bury`，编辑留下的 `*.bak` 也顺手登记。7 天内 agent 若再次访问已下葬文件，文件墓碑会当场告知墓地编号，一条 `obit resurrect` 放回原处。
- **删除护栏，拦住一句高危 `rm -rf`**：打开删除护栏后，agent 的 `rm -rf`、`git clean`、`Remove-Item`、`find -delete`、`xargs rm` 会被拦下并换成等价的 `obit` 命令，东西进墓地而不是永久消失；不可逆销毁数据的 `wsl --unregister` 以及 Podman / Docker / Compose 删卷命令（`podman volume rm`、`podman system reset`、`docker compose down -v`、`docker rm -v`）也会被拦下，提示先安全备份。
- **按真实路径核对，不怕命令在路上变样**：shell 引号、转义或命令代理吃掉一个符号，就可能把 `rm -rf "$OUT"/` 变成 `rm -rf /`。`obit rm` 动手前按磁盘上的真实路径再核对一遍，盘符根、系统目录和用户目录本身一律拒绝，其余均为可复活的下葬；Windows 上 Codex 命令里反引号和 `$(…)` 中的删除，写在引号里也一样拦下。
- **自动登记按需打开与收工整理**：默认关闭，什么都不会自己进来。在设置中打开后，可按规则（`.playwright-mcp/`、`test-results/`、`*.log`、`*.bak`、`*.orig`、`*~` 等）分级、全自动或全部询问登记；依赖、构建产物与缓存永不自动登记，Git 跟踪的文件永远不碰。会话快结束时可提醒 agent 整理本次新建的未归类文件，留下正式成果（每会话最多一次）。
- **Docker、Podman、nerdctl 容器与 Docker 本地卷**：用 `obit docker add <容器> 3d`、`obit podman add <容器> 3d` 或 `obit nerdctl add <容器> 3d` 给临时容器设寿命（到期先停止，可 `obit resurrect` 重启，保留期后才删除）。用 `obit mark --docker-volume cache 3d` 或 `obit bury --docker-volume -- cache` 显式管理 Docker 本地卷（不自动登记，不碰镜像和网络）。
- **1.x 完全兼容**：命令行仍为 `obit` / `obitd`，完整兼容 1.x 配置、账本、`.obitrules`、环境变量与 MCP 工具，老用户可直接 `obit update` 零断链升级。

## 安装

支持 Windows 10 / 11、macOS 和 Linux（x64 和 ARM64）。

- **桌面用户（推荐）**：直接前往 [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) 或官网 [filetomb.woodfish.site](https://filetomb.woodfish.site)（提供国内镜像加速）下载对应安装包：
  - **Windows**：双击图形安装包 `FileTomb-Setup-<版本>-windows-amd64.exe`（免管理员权限，附带 30 秒新手引导）。
  - **macOS**：下载通用 `.dmg`（内置 `Applications` 替身拖入即装），含小窗口、带待处理角标的菜单栏托盘、可点击跳转通知、Finder 快速操作、日期标签，以及「设置 → 关于」一键复制 `obit` CLI 软链引导。
  - **Linux**：Ubuntu 24.04 amd64 可直接安装 `.deb`（含小窗口、托盘与 Nautilus / Dolphin 菜单），其他发行版使用 `install.sh` 脚本。
- **包管理器与脚本**：支持 WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、Homebrew（`woodfishhhh/tap/obituary`）、`install.ps1` / `install.sh`——详细命令、手动安装、更新和卸载见[安装文档](docs/install.md)。
- **让 AI Agent 帮你装并接入**：把这句话发给你正在用的 agent，它会装好文件墓碑、接到自己身上，需要你拍板的地方会停下来问你：

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="文件墓碑能接入的 agent：Claude Code、Codex、Cursor、GitHub Copilot、Gemini CLI、Windsurf、Trae、Qoder、CodeBuddy、Kimi、DeepSeek Harness、WorkBuddy、OpenCode、Cline、Roo Code、Kilo Code、OpenClaw、Hermes、MiniMax Code、灵码、Google Antigravity、Mistral Vibe、Factory Droid、ZCode、Pi、Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

各平台的装法和功能：

| | Windows | macOS | Linux |
|---|---|---|---|
| 怎么装 | 图形安装包 `FileTomb-Setup-<版本>-windows-amd64.exe`（免管理员、30 秒引导）、WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、`install.ps1` | 通用 `.dmg`、Homebrew（`woodfishhhh/tap/obituary`）、`install.sh` | Ubuntu 24.04 amd64 `.deb`、`install.sh` |
| 到期检查 | 托盘常驻进程，任务计划程序兜底 | launchd 用户代理 | `systemd --user` 定时器；没有 systemd 时用用户 crontab |
| 命令行、墓地与复活、自动登记（可选）、删除护栏、agent 集成（Skill、MCP、CLI 协作）、Docker / Podman / nerdctl 容器、文件夹策略 | 有 | 有 | 有 |
| 托盘、小窗口、右键菜单、文件管理器下葬日期 | 有（Win11 开发者模式免管理员一级顶层菜单；未开自动降级经典菜单） | 通用 DMG 提供小窗口和菜单栏托盘 · Finder: 快速操作、日期标签 | Ubuntu 24.04 amd64 桌面包（deb）提供小窗口和托盘 · Nautilus: 脚本 · Dolphin: 菜单、日期标签 |
| 回收站模式 | 有 | 有（系统废纸篓） | 有 |

桌面版启用监督后，托盘常驻进程在到期时处理，另有独立任务每小时兜底一次。无托盘版本仍每 5 分钟检查一次。

## 切换语言

文件墓碑支持 English（`en`）、简体中文（`zh-CN`）、繁體中文（`zh-TW`）与日本語（`ja`），命令行、托盘、小窗口和文件管理器菜单共用一个语言设置。

- 临时切换：在运行命令前设置 `OBIT_LANG=en`、`OBIT_LANG=zh-CN`、`OBIT_LANG=zh-TW` 或 `OBIT_LANG=ja`。
- 保存设置：运行 `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`，或直接在设置页切换。
- 自动选择：删除 `OBIT_LANG` 并保持 `ui.language = auto`；文件墓碑会依次检查配置、`LC_ALL`、`LC_MESSAGES`、`LANG` 和操作系统界面语言。
- 适用范围：给人看的命令行输出、托盘、小窗口和资源管理器菜单均跟随该语言设置；Hook 和 MCP 协议文字保持英文且稳定。
- 大小单位：命令行、小窗口与桌面通知默认使用十进制 `MB`（1000 进制）显示文件大小；运行 `obit config --size-unit mib`、设置 `OBIT_SIZE_UNIT=mib` 或在设置页切换即可改用二进制 `MiB`（1024 进制）。

## 快速上手

常用命令（`<编号>` 换成 `obit add`、`obit bury` 回执里或 `obit list`、`obit graveyard` 列出的编号）：

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
obit watch Downloads 30d --ignore-ext .pdf,.docx --max-size 500MB # folder policy with extension & size filters (--ignore-dir / --only-ext / --min-size; 0 or "" clears a field)
obit watch SDKCache 14d --ignore-dir android/ndk/deps,**/vendor    # protect nested subfolders (.gitignore rules); sibling folders still expire normally
obit watch Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive file + safe empty-dir cleanup (skips .git, links & desktop.ini; labels off)
obit list                                   # what is left and for how long
obit extend <id> 1d                         # one more day
obit spare <id>                             # stop tracking, keep the file (alias: cancel)
obit reap                                   # bury everything that is due now (alias: sweep; --dry-run previews)
obit bury old-build                         # bury right away
obit graveyard                              # what is in the graveyard and when it will be purged (--here: this folder only)
obit resurrect <id>                         # put it back; if the name is taken, it comes back renamed, never overwriting
obit resurrect --last                       # undo the last deletion: everything one obit bury / obit rm buried comes back
obit purge                                  # purge what is past retention (--all for everything, after confirming; --dry-run previews)
obit purge <id>                             # purge this grave now (permanent; asks first, --yes outside a terminal); also abandons an unverifiable interrupted resurrect
obit stats                                  # eulogy: how much was buried, space freed, resurrections (alias: eulogy)
obit log                                    # the full record of everything done
```

后台运行、接入各家 agent、删除护栏、MCP 和 Skill 的详细用法见[使用手册](docs/usage.md)。

## 文档

- [使用手册](docs/usage.md)：每项功能的详细用法
- [安装文档](docs/install.md)：自己装、更新和卸载
- [agent 覆盖表](docs/agents.md)：30 家 agent 各自接到哪一步
- [文档索引](docs/README.md)：全部文档，包括架构和代码约定
- [代码签名政策](https://filetomb.woodfish.site/docs/code-signing)：Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/)
- [隐私政策](https://filetomb.woodfish.site/docs/privacy)

## 一起做文件墓碑

欢迎提 issue 和 PR。最欢迎的是带着修复来的 issue：发现问题，顺手修好，合进去之后你的头像就会出现在这里。怎么开始见 [CONTRIBUTING.md](CONTRIBUTING.md)；可能误删文件的问题请按 [SECURITY.md](SECURITY.md) 私下报告。

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="贡献者" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

用着有问题、有想法，也可以来 QQ 用户群聊：**1135603207**，或者到 [LINUX DO](https://linux.do) 社区找我们。

<img alt="文件墓碑用户群二维码，群号 1135603207" src="docs/assets/community/qq-group.png" width="220">

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="star 增长曲线" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## 许可证

[MIT](LICENSE)
