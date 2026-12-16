# 排障

出了问题，先运行 `obit doctor`。它先给一个简短的结论：第一行说明一切正常还是发现了几个问题，下面每个方面（安装、后台运行、agent 接入、右键菜单、数据、hook 等）占一行，标着 `通过`、`警告` 或 `失败`（英文界面是 `PASS`、`WARN`、`FAIL`）；哪个方面有问题，就在它下面写出原因和一条可以直接复制的修复命令。每次运行还会把完整报告存成一个自包含的 HTML 文件，放在数据目录的 `reports` 文件夹里，只留在你的电脑上，1 天后自动下葬；最后几行会告诉你它在哪。`obit doctor --open` 用浏览器打开它；`obit doctor --verbose` 在终端里打印完整文字版：逐项检查，每行以 `通过`、`信息`、`警告` 或 `失败` 开头，后面是原因和该怎么做，再加上每个 agent 具体接上了哪些能力。有 `失败` 时命令以非零退出码结束。要把结果发给别人看，加 `--json`（格式没有变）。本页下面提到的 `path`、`obitd` 这样的行，指的是 `--verbose` 和报告里的单项检查。

下面每一条按同样的顺序写：你会看到什么，为什么，怎么办，怎么确认已经好了。

如果升级后资源管理器的整套右键菜单标签用了另一种受支持的语言，菜单仍能正常使用。`obit doctor` 只给信息提示（JSON 中为 `installation: label-language-mismatch`）。运行 `obit init --context-menu --yes` 可把标签换成当前界面语言。

## 终端里找不到 `obit`

终端提示 `command not found`，PowerShell 说无法识别 `obit`，原因是程序在磁盘上，但它所在的文件夹不在 PATH 里。Windows 的安装脚本会把 `%LOCALAPPDATA%\Programs\obituary` 加进用户 PATH，不过已经打开的终端读不到新的 PATH。`install.sh` 把程序放进 `~/.local/bin`，从来不改 PATH，有的系统默认也没有这个文件夹。Ubuntu 的 `.deb` 把程序放在 `/usr/libexec/obituary/`，同样不在 PATH 里。

Windows 上关掉终端重新打开就行。macOS 和 Linux 要把 `~/.local/bin` 加进 shell 配置，比如 zsh 在 `~/.zshrc` 里加一行 `export PATH="$HOME/.local/bin:$PATH"`，再开一个新终端。只装了 `.deb` 的话，用完整路径 `/usr/libexec/obituary/obit`，或者另外用安装脚本装一份命令行。

`obit --version` 能打印版本号，`obit doctor` 里的 `path` 一行不再是 `警告`，就是好了。

## `obit doctor` 说找不到 `obitd`

`obit doctor` 里出现 `失败 obitd`，说明 `obit` 旁边没有后台程序 `obitd`。文件墓碑到同一个文件夹里找它，所以只拷走 `obit` 一个文件是不够的。把 `obit` 和 `obitd` 放在一起，或者重新运行安装方式对应的安装；之后再运行 `obit doctor`，这一行变成 `通过` 就是好了。

## 下载的文件校验不通过

用安装脚本时，这一步由脚本自己做，哈希对不上它就停下，什么都不会装。只有手动下载 `.exe` 安装器、压缩包、DMG 或 `.deb` 时，才需要自己核对。对不上的原因通常是下载不完整、文件在路上被改了，或者 `checksums.txt` 取自另一个版本，因为哈希是按版本算的。

从同一个发布页重新下载安装包和 `checksums.txt`（在国内可以从镜像下载），再核对一次，仍然对不上就不要运行它。把下面的 `VERSION` 和文件名换成你下载的那个（Windows 安装器为 `FileTomb-Setup-VERSION-windows-amd64.exe`，macOS 为 `FileTomb-VERSION-darwin-universal.dmg`）。Linux：

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict -
```

macOS 把最后一行里的 `sha256sum --check --strict -` 换成 `shasum -a 256 -c -`。Windows PowerShell：

```powershell
$file = "obituary_VERSION_windows_amd64.zip"
(Get-FileHash $file -Algorithm SHA256).Hash -eq ((Select-String -Path checksums.txt -SimpleMatch $file).Line -split '\s+')[0]
```

Linux 和 macOS 打印文件名加 `OK`，PowerShell 打印 `True`，就是对上了。

## Windows 弹出「已保护你的电脑」

用浏览器手动下载的 `.exe` 安装器或压缩包，Windows SmartScreen 可能拦一下。用 Scoop、winget 或安装脚本装一般遇不到。先按上一条核对 SHA-256，对上了再点「更多信息」，然后点「仍要运行」。核对不了，或者系统报告的是恶意软件，而不只是「未知发布者」，就不要运行。

## Windows 的小窗口打不开

从开始菜单或托盘点「文件墓碑」没有反应，或者提示缺少运行时，是因为窗口靠 Microsoft Edge WebView2 运行时绘制。Windows 11 自带它，Windows 10 多数已经装好，没有的机器窗口就起不来。去 Microsoft 官网下载并安装 WebView2 运行时（选常青版），再点一次「文件墓碑」，窗口打开就是好了。

窗口目前只有 x64 版，ARM64 的 Windows 压缩包里没有 `obit-gui.exe`，只能用命令行。托盘菜单里的「打开文件墓碑」弹出通知、说找不到窗口程序，是因为 `obit-gui.exe` 不在 `obitd.exe` 旁边，ARM64 压缩包就是这样；x64 的把它们放进同一个文件夹即可。

## macOS：app 提示与当前系统版本不兼容

1.6.0 的 macOS 小窗口（DMG 里的 `Obituary.app`）需要 macOS 26。在 macOS 15 及更早的系统上，双击它时系统会提示这个 app 与当前版本不兼容，打不开。这是 1.6.0 打包时留下的问题，1.6.1 修复。在那之前，要用这个窗口就得升级到 macOS 26。问题只出在 DMG 里的小窗口上。装上 1.6.1 或更新的版本，app 能正常打开，就是好了。

## macOS：「无法验证开发者」

DMG 里的 app 没有 Developer ID 签名，也没有公证，所以第一次打开会被 Gatekeeper 拦下。核对 SHA-256 之后，先正常打开一次；系统说无法验证开发者，就到「系统设置 → 隐私与安全性」，在页面下方找到 FileTomb，点「仍要打开」，再确认一次。步骤在[第一次打开未签名 app](./desktop#第一次打开未签名-app) 里有详细说明。不要为此全局关掉 Gatekeeper。系统如果说 app 已损坏或含有恶意软件，那是另一回事，不要放行。

## 托盘没有随登录启动（macOS、Ubuntu）

登录之后菜单栏或托盘里没有文件墓碑的图标。随登录启动靠一个自启项：macOS 上是用户 LaunchAgent `site.woodfish.obituary.tray.supervised`，Ubuntu 上是 `obituary-tray.service`。小窗口设置里的开关没开，或者 app 挪过位置、是在 DMG 里直接运行时开的，自启项里记的路径就失效了，登录时找不到程序。

打开小窗口，在「设置 → 系统集成」里把「开机启动托盘」关掉再打开，让文件墓碑重写这一项（Windows 上也会识别早期含空格未加引号的 `Run` 自启路径并按带引号格式规范写回；若个别系统状态检查异常，设置页只在对应条目展示内联告警而不影响其余设置）。macOS 上运行 `launchctl list | grep obituary`，能看到 `site.woodfish.obituary.tray.supervised`；Ubuntu 上 `systemctl --user status obituary-tray.service` 可查看服务状态。Windows 10/11 若曾在登录开机或重启资源管理器后遇到托盘空白占格，升级到 2.8.2 及以上即可彻底解决（开机时自动等待任务栏就绪后再注册，资源管理器重启后也会自动补全图标）。

## Ubuntu：小窗口打不开，或没有托盘图标

从应用列表点「文件墓碑」没有反应，一般是缺 GTK 3 或 WebKitGTK 4.1。用 `apt install ./….deb` 安装时它们会自动装上，被后来删掉或者装到一半出错才会缺。Ubuntu 24.04 里 GTK 3 的包叫 `libgtk-3-0t64`，名字里不带 `t64` 的 `libgtk-3-0` 在这个版本里不存在，照着旧教程敲会失败：

```bash
sudo apt update
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0 xdg-utils
```

装完再从应用列表打开，窗口出现就是好了。窗口能开、只是没有托盘图标，是因为托盘要靠桌面提供 StatusNotifierItem，GNOME 默认没有。不装扩展也能从应用列表打开同一个窗口；想要图标，就给 GNOME 装一个支持它的扩展，比如 AppIndicator。

## 到期的东西没有被下葬

运行 `obit daemon status` 查看定时任务。要立即处理已到期的条目，运行 `obit reap`。

桌面版启用监督后，托盘常驻进程在到期时处理，另有独立任务每小时兜底一次。未启用托盘监督的数据目录每 5 分钟检查一次。

`obit doctor` 会列出谁在看管托盘、近期失败次数和上次退出原因，并区分等待重启、已暂停、主动停止，以及监督入口缺失或监督进程已退出。

运行 `obit daemon enable` 装上定时任务（Windows 上同时装登录托盘）；眼前就要清理，运行 `obit sweep`。Linux 上如果没有 systemd 用户服务（有些容器和精简系统是这样），`obit daemon enable` 装不上，就改用 cron，每 5 分钟运行一次 `obitd --once --home <数据目录> --config-dir <配置目录>`，这两个目录 `obit config` 都会告诉你。`obit daemon status` 里 `runner` 不再是 `off`，就是好了；Linux 上还可以用 `systemctl --user list-timers | grep obituary` 看到它。

## 到期了，但没有下葬成功

小窗口「待你决定」页的「没埋成的」里有这一项，旁边写着原因，常见的是文件正被编辑器、同步盘或别的程序占着，文件还留在原处。下葬要把文件挪走，被占用或没有权限时挪不动。文件墓碑不会硬来，原文件保持原样，过一阵再试，间隔越来越长，多次失败后停下，等你决定。

先关掉占用文件的程序，再点「重试」，或者运行 `obit sweep`。不想再管它，就点「不再跟踪」，文件留在原处，不再计时。这一项从「没埋成的」里消失，并且出现在 `obit graveyard` 里，就是下葬成功了。

## 复活之后文件名变了

`obit resurrect` 没有报错，放回来的文件却叫 `report (resurrected).txt`，是因为原位置已经有同名的东西了。复活从不覆盖，名字被占时就在同一个文件夹里换个名字放回来，两份内容都完好。自己比较一下，留下要的那份，把名字改回去。如果你是先单独复活了内层文件（自动重建了父目录），再复活原先由递归策略清理的纯空目录，文件墓碑会直接复用当前普通目录并清掉墓地里的空壳，不会多建 `(resurrected)` 空文件夹；只有墓地目录内含真实文件或自定义 `desktop.ini` 时才会保留防覆盖改名。

## 配置文件写错了

`obit config` 报「配置文件有错误」（英文界面是 `config file has errors`），后面跟着文件路径、行号和键名，是因为 `config.toml` 里有文件墓碑不认识的键，或者取值不合法。文件墓碑不会悄悄忽略它们，否则 `retention = 30` 会让 7 天的保留期照旧生效，你却以为已经改了。按提示里的行号改正拼写、引号或时长，再运行 `obit config`；不再报错，`obit doctor` 里的 `config` 一行是 `通过`，就是好了。各项的写法见[配置参考](./config)。

## hook 没有生效

`obit init` 装完，agent 删文件时没有被拦下，或者什么提示都没出现。常见的原因有三个：agent 没有重启，还在用旧配置；这个 agent 的集成装在了另一个范围（全局还是项目）；agent 的环境里设了 `OBIT_DISABLED=1`（关掉所有 hook）或 `OBIT_GUARD_RM=0`（关掉删除护栏）。

先看装了什么：

```bash
obit init -g --show        # 全局装了什么
obit init --show           # 当前项目装了什么
obit doctor --verbose      # 每个 agent 的接入情况
```

没有装，就用 `obit init -g --agent <名字>` 装上，想先看计划就加 `--dry-run`。装完重启 agent；Codex 还要在里面运行 `/hooks`，信任文件墓碑的 hook。想知道 hook 到底收到了什么，在启动 agent 的终端里先设 `OBIT_HOOK_AUDIT=1`，用一阵之后运行 `obit hook audit`。被拦下的删除命令不需要这个开关，本来就会记录。hook 自己的报错写在数据目录的 `hook.log` 里，`obit doctor` 的 `hook-log` 一行会数最近 24 小时的错误。

`obit doctor` 里这个 agent 的那一行（比如 `claude`）是 `通过`、写着「已安装」（英文界面是 `PASS` 和 `integration is current`），就是装好了；用删除护栏的话，`claude-guard-rm` 这样的行要写「已注册：是」（英文界面是 `registered: yes`）。在启动 agent 的同一个终端里运行 `obit doctor`，如果环境变量把 hook 关了，这一行会变成 `警告`，并写出是哪个变量。

## Docker 或 Podman 容器的提议批准不了

小窗口里容器提议的「批准」点不了，卡片上写着「Docker 没有运行」或「Podman 没有运行」（对应引擎不可用）。登记容器要向原引擎确认它完整的 ID 和创建时间，引擎没运行就确认不了。启动 Docker Desktop / Docker Engine，或启动本机 Podman / Podman Machine 后再批准；「批准」可以点了，`obit docker list` 或 `obit podman list` 里列出这个容器，就是好了。本机未装或未运行 Podman 时，`obit doctor` 会把 `podman` 记成 `信息`（`INFO`）并静默跳过独立容器发现。

容器到期时文件墓碑只是把它停掉，可写层留着，复活时重新启动；保留期过后才删除已停止的容器，不删除卷和镜像。

## 无法确认 Docker 卷已下葬

文件墓碑在删除前后核对 Docker 事件。如果无法确认卷已删除，请保留已校验的归档，查看 `obit doctor` 的诊断，不要当作下葬成功。 `docker-volume-recovery` 的每条 WARN 对应一个待核实条目。按提示在原 Docker 守护进程上检查卷；未提交的归档不能用 `obit resurrect` 或 `obit purge` 处理。 [Docker 容器和卷](./docker)

## 更新失败，或国内下载很慢

`obit update --check` 报错，或安装脚本下载很慢、失败，多半是这台电脑连不上 GitHub。`obit update --check` 和安装脚本在 GitHub 迟迟没有回应时，会自己改走国内镜像。想一开始就走镜像，macOS 和 Linux 运行 `bash install.sh --mirror cn`，Windows 运行 `.\install.ps1 -Mirror cn`。手动下载的话，压缩包和 `checksums.txt` 要取自同一个版本、同一个来源。`obit update --check` 能打印出 `Latest:` 一行，就是好了。

## 到期文件仍在原处

关闭占用文件的程序后再试。如果只有进程信息不全，可以在 `propose` 模式逐项批准。 自动模式必须能检查文件属主的所有进程。只有文件属于当前用户、组和其他人都没有写权限时，才忽略其他用户（包括 root）不可读的进程。想逐项确认时请选择 `propose`。批准可以覆盖进程信息不全，只要发现文件仍被打开，就会保留并显示原因。 `obit doctor --verbose` · `obit watch --list`

## 删除了含 `.obitrules` 的目录后，托盘角标一直不归零

如果之前信任过某个项目的 `.obitrules`，后来直接把整个文件夹或 `.obitrules` 删掉了，桌面端「待你决定」和信任列表里会标成「原文件已删除」（`missing-trusted`）。直接在条目前点击「移除记录」，或运行 `obit untrust <目录>`，即可清理失效信任条目，托盘提醒和角标计数也会同步清零。

## 递归文件夹策略达到上限，或看不到资源管理器标签

递归策略（`--scope recursive`）默认最多同时活跃追踪 `500` 条（可调至 `1000`），深度不超过 `8` 层，并按最旧修改时间优先滑动接入后续文件。如果 `obit doctor` 或设置页提示策略达到条目上限（`atCap`）或深度截断，建议用 `--ignore-dir` 排除不需要的子树或用 `--only-ext` 缩小范围。

另外，递归策略会刻意关闭资源管理器 `desktop.ini` 与 Finder / Dolphin 日期标签，以防深层目录写入风暴和干扰空文件夹判定；请在小窗口日历、`obit list` 或 `obit watch --list` 查看各文件的到期时间。

## 拔出外置盘或删掉墓地目录后，「待你决定」一直有失效提示

当移动硬盘被拔出、分区被删除或某处墓地目录从磁盘移除时，文件墓碑不会悄悄丢弃账本记录，而是在「待你决定」（以及墓地页）显示一张标有「磁盘或目录已失效」的诊断卡片，并计入待办角标。

如果只是临时拔出了外置移动硬盘，请先插回磁盘并点击卡片上的「重新检查状态」，系统会自动恢复识别，不会删除墓地里的任何文件。只有确认该磁盘、分区或墓地目录已永久移除时，才点击「确认磁盘已移除，移除此失效记录」；文件墓碑会在墓地锁保护下再次实时核验目标路径与盘符确实不在磁盘上后再清理该记录（若此时发现磁盘已重新插回或仍有存活文件，会立刻拒绝清理），随后「待你决定」与托盘角标计数同步归零。
