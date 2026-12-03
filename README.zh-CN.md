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
    <strong>文件墓碑 FileTomb · AI Agent 的文件回收站与寿命护栏</strong><br>
    AI 写下的垃圾到期自己走，AI 删掉的东西七天内都能找回。<br>
    <sub>FileTomb（文件墓碑，原 Obituary）— CLI 命令仍为 <code>obit</code>，完全兼容 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="#为什么有文件墓碑">为什么有文件墓碑</a> ·
    <a href="#安装">安装</a> ·
    <a href="#快速上手">快速上手</a> ·
    <a href="docs/usage.md">使用手册</a> ·
    <a href="docs/README.md">文档</a>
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

文件墓碑（FileTomb）是 AI Agent 的文件回收站与寿命护栏：什么进文件墓碑，由 AI 和你自己决定。agent 写下调试脚本、日志、截图时顺手给它一个寿命，你在资源管理器里右键也能放进来；进来的东西到期自动下葬，7 天内都能原样恢复，用不着谁「记得清理」，也不会被 `rm -rf` 误删。内部怎么运作见 [docs/architecture.md](docs/architecture.md)。

## 为什么有文件墓碑

文件墓碑是被 agent 逼出来的。版本 0.0.1 一能跑，我们就装在自己的机器上，之后的每个版本都是 agent 在它看着的仓库里写出来的。

- **agent 产垃圾的速度，比人清理的速度快。** Claude Code、Codex、DeepSeek、WorkBuddy 轮着用，项目里很快堆满调试脚本、日志、截图和 `test-results/`。哪些还有用，谁也说不清，所以谁都不敢删。文件墓碑把判断交给最清楚的人：agent 知道哪些是自己写的调试脚本和日志，写下时就 `obit mark` 给它寿命；你自己的文件，右键放进文件墓碑。进来以后到期自动埋，谁都不用再记着清理。
- **拿不准有没有用？先下葬。** `obit bury` 把它挪进墓地，七天之内原样放得回来，过了保留期才真正删除。七天里 agent 要是又用到它，文件墓碑会当场告诉它：这个东西在墓地里，编号多少，`obit resurrect` 一条命令放回原处。平时不打扰：agent 开工时只知道有文件墓碑在，不用先读一遍清单。
- **怕 agent 一句 `rm -rf`。** agent 删光用户目录、删空整块盘，这样的事故已经有人贴出来过不止一次。打开删除护栏后，agent 的 `rm -rf`、`git clean`、`Remove-Item` 会被拦下，换成等价的 `obit` 命令：东西进墓地，不会消失。`find -delete`、`xargs rm` 这类绕路的删除，以及不可逆销毁数据的 `wsl --unregister` 和 Podman / Docker / Compose 删数据命令，也一样会被拦下。
- **怕命令在路上变了样。** agent 想的命令和真正执行的命令之间，隔着 shell 的引号和转义，还可能隔着一层改写命令的代理。一个符号被吃掉，`rm -rf "$OUT"/` 就成了 `rm -rf /`。所以文件墓碑不只看命令文本：`obit rm` 动手前按磁盘上的真实路径再核对一遍，盘符根、系统目录、用户目录本身一律拒绝，其余的都是可以复活的下葬。Windows 上的 Codex 会把命令再交给另一层 shell，引号可能在那里失效，所以它的命令里反引号和 `$(…)` 中的删除，写在引号里也一样拦下。

## 它能做什么

- **给文件和文件夹设寿命**：`obit add debug.log 2h`，寿命一到就下葬进墓地；也可以指定时刻（`--at`），随时续命（`extend`）或饶它一命（`spare`）。
- **AI 自己决定什么进文件墓碑**：`obit init` 把文件墓碑写进 agent 的说明（`OBIT.md`、Agent Skill，MCP 可选）。agent 写调试脚本、日志、截图时自己 `obit mark` 给它寿命，要临时目录用 `obit mktemp`，拿不准的东西 `obit bury`；编辑时留下的 `*.bak` 也由它顺手登记。
- **你自己放进来**：在 Windows 资源管理器（Windows 11 开启开发者模式时免管理员权限直接显示一级顶层「文件墓碑」菜单）、macOS Finder「快速操作」或 Linux Nautilus / Dolphin 里右键文件或文件夹（可以多选），设 1 天、7 天、30 天或「现在埋掉（可恢复）」；也可以给下载这类文件夹设策略。
- **自动登记按需打开**：默认关闭，什么都不会自己进文件墓碑。在设置里打开后，按规则（`.playwright-mcp/`、`test-results/`、`*.log`、编辑时留下的 `*.bak`、`*.orig`、`*~` 等）和 hook 看到的写入自动登记，可选分级（agent 这次会话新建的直接进，会话前就在的先问你）、全自动或全部都问。依赖、构建产物和缓存在任何模式下都不自动登记；被 Git 跟踪的文件永远不碰。常驻进程会在写入后处理自动登记，刚写的文件可能要稍等片刻才会出现在 `obit list` 中。
- **收工整理**：会话快结束时，文件墓碑把 agent 这次新建、还没归类的文件列给它，请它自己把调试脚本、日志、截图登记寿命或下葬，正式成果留下。每个会话最多一次。
- **agent 删掉的东西都能复活**：开启删除护栏后，agent 的 `rm -rf`、`git clean`、`Remove-Item`、`wsl --unregister` 以及 Podman / Docker / Compose 删数据命令（`podman volume rm`、`podman system reset`、`docker compose down -v`、`docker rm -v`）都会被拦下：文件删除会给出等价的 `obit` 命令让东西进墓地而不是消失，WSL 与 Podman 删数据命令会提示先安全备份。
- **先下葬，再火化**：墓地默认保留 7 天，期间随时 `obit resurrect` 放回原处，绝不覆盖已有文件。可选设置 `[graveyard] max_size`（`obit config --max-size`）限制墓地容量：超限时按最早下葬顺序自动火化最旧墓地，单个超限条目则安全留在原处等你决定。
- **认文件，不认文件名**：每条记录都存着卷序列号和 128 位文件 ID，文件改名或移动了照样找得到；原路径上换成了别的文件，就不碰它。
- **接入 Claude Code 和 Codex**：`obit init` 注册 hook 和 Agent Skill，MCP 服务可选；`--uninstall` 只删文件墓碑加的东西。
- **托盘常驻，像 Everything**（Windows）：`obit init` 让托盘图标随登录启动。Windows 上双击托盘图标（Linux 如 KDE 上单击 Activate）可直接打开小窗口，右键菜单能看最近下葬的、点一下复活、暂停自动清理或打开设置；Windows 任务计划留作兜底。
- **一个小窗口**（Windows / macOS / Ubuntu 24.04 amd64）：即将下葬、即将火化（墓地）、待你决定、设置、日志五页，不用命令行也能复活文件、批准提议、在日历里按天多选批量操作和改设置。中英文界面，八种外观。
- **右键菜单和下葬日期**：Windows 11 开启开发者模式时通过原生扩展直接显示一级顶层「文件墓碑」菜单（同时支持选中项与文件夹空白处、免 UAC 且自动去重经典菜单）；未开开发者模式时自动降级到「显示更多选项」并提供设置引导。同样支持 macOS Finder「快速操作」和 Linux Nautilus 脚本 / Dolphin 菜单；资源管理器（随界面语言刷新）以及 Finder、Dolphin 均支持显示下葬日期标签，不改真实文件名。
- **Docker、Podman 与 nerdctl 容器**：`obit docker add <容器> 3d`、`obit podman add <容器> 3d`、`obit nerdctl add <容器> 3d`（containerd / Rancher Desktop）给容器设寿命；到期先停下（`obit resurrect` 重新启动），保留期过后才删除。打开自动登记后，agent 会话里为这个项目新起的独立 Docker、Podman 与 nerdctl 容器也会登记，事后告诉你。
- **Docker 本地卷**：运行 `obit mark --docker-volume cache 3d`（也可用 `add`）让 `cache` 三天后下葬；要立即下葬，运行 `obit bury --docker-volume -- cache`。卷不会自动登记。文件墓碑只处理你明确登记或下葬的卷，不删除镜像和网络。
- **文件夹策略**：`obit watch 下载目录 2w`，放进来的文件各自两周后进墓地；子文件夹到期时只生成提议，等你批准才下葬（策略本身也要你批准）。

## 安装

支持 Windows 10 / 11、macOS 和 Linux（x64 和 ARM64）。把这句话发给你正在用的 agent，它会装好文件墓碑、接到自己身上，要你拍板的地方会停下来问你：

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
| 怎么装 | 双击图形安装包 `FileTomb-Setup-<版本>-windows-amd64.exe`（免管理员、含首次 30 秒新手引导）、Scoop（`obituary`）、WinGet（`winget install woodfishhhh.FileTomb`）、安装脚本 `install.ps1` | Homebrew（`woodfishhhh/tap/obituary`）、安装脚本 `install.sh` | 安装脚本 `install.sh` |
| 到期检查 | 托盘常驻进程，任务计划程序兜底 | launchd 用户代理 | `systemd --user` 定时器；没有 systemd 时用用户 crontab |
| 命令行、墓地与复活、自动登记（可选）、删除护栏、agent 集成（hook、Skill、MCP）、Docker / Podman / nerdctl 容器、文件夹策略 | 有 | 有 | 有 |
| 托盘、小窗口、右键菜单、资源管理器里的下葬日期、开始菜单和桌面快捷方式 | 有（Win11 开发者模式免管理员一级顶层菜单；未开自动降级经典菜单） | macOS 通用 DMG 提供小窗口和菜单栏托盘 · Finder: 快速操作, 日期标签 | Ubuntu 24.04 amd64 桌面包（deb）提供小窗口和托盘 · Nautilus: 脚本 · Dolphin: 菜单、日期标签 |
| 回收站模式 | 有 | 只用墓地 | 有 |

桌面版启用监督后，托盘常驻进程在到期时处理，另有独立任务每小时兜底一次。无托盘版本仍每 5 分钟检查一次。

自己装、更新和卸载见[安装文档](docs/install.md)。

## 切换语言

文件墓碑目前支持 English 和简体中文，命令行、托盘、小窗口和资源管理器菜单共用一个语言设置。

- 临时切换：在运行命令前设置 OBIT_LANG=en 或 OBIT_LANG=zh-CN。
- 保存设置：运行 obit config --language en、obit config --language zh-CN 或 obit config --language auto。
- 自动选择：删除 OBIT_LANG，并保持 ui.language = auto；文件墓碑会依次检查配置、LC_ALL、LC_MESSAGES、LANG 和操作系统界面语言。
- 适用范围：给人看的命令行输出、托盘、小窗口和资源管理器菜单均跟随该语言设置；Hook 和 MCP 协议文字保持英文且稳定。

## 快速上手

常用命令（`<编号>` 换成 `obit add`、`obit bury` 回执里或 `obit list`、`obit graveyard` 列出的编号）：

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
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
