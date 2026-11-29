---
title: '让 obit doctor 一眼看懂：1 天自毁的诊断报告，和跨平台落地的三条硬边界'
description: 'obit doctor 过去一跑就是五十多行刷屏文字，obit init --show 更能吐出五百多行把真正坏掉的那一项淹没。11 月 24 到 25 日，我们把终端输出压成一眼看懂的摘要、把明细放进 1 天自动下葬的本机 HTML 报告，合入三平台常驻 JSON 列表，并在跨平台文件管理器与文件夹策略上守住了三条绝不粉饰的操作系统边界。'
developmentDate: '2026-11-25'
translationKey: doctor-report-and-posix-boundaries
sequence: 31
draft: false
---

当用户怀疑后台进程没跑起来、或者某个 agent 没接上讣告（Obituary）时，第一个敲的命令是 `obit doctor`。但随着我们接通 30 家 AI coding agent、三平台守护进程、右键菜单和 Docker 诊断，这个本该替人排障的命令自己先变成了信息噪音：

**一次 `obit doctor` 动辄刷出 50 多行混合着 `PASS`、`INFO`、`WARN` 的原始检查；`obit init --show` 更会在中英文终端里直接吐出 433 到 553 行能力明细。** 真正坏掉的那一条原因和修法，被埋在几百行正常日志中间。

同一时间，我们正在把「常驻进程直接基于 JSON 账本响应 `obit list`」以及 macOS / Linux 的文件管理器动作与文件夹策略推上主线。11 月 24 到 25 日这两天的工作围绕同一条思路展开：**对终端输出做减法，把明细交回可自毁的本机报告；对跨平台体验讲真话，撞上系统硬边界时绝不假装三端完全一致。**

<figure>
  <img src="../images/doctor-report-and-posix-boundaries/doctor-and-list.zh.webp" alt="信息图：上半对比 obit doctor 从 50 多行压缩为 1 行总结论加 8 个维度和 1 天自毁 HTML 报告、obit init --show 从 433/553 行压缩为 19 行；下半展示 Linux、macOS 与 Windows 三平台常驻 JSON obit list 的 p95 延迟柱状图，全线远低于 250 毫秒门槛" width="1600" height="1672" loading="lazy" decoding="async">
  <figcaption>11 月 24–25 日两项核心交付：终端输出大幅减噪，以及正式合入主线的三平台常驻 JSON 账本 obit list 实测延迟。</figcaption>
</figure>

## 给诊断做减法：1 行结论、8 个维度，明细放进 1 天后自动下葬的 HTML 报告

改造后的 `obit doctor` 默认不再把几十项检查平铺在终端里，而是把所有检查归进 8 个清晰维度（安装、后台运行、agent 接入、右键菜单、数据、hook、文件夹策略、Docker）：

- 首行直接给出总结论：一切正常，或者具体发现了几个问题。
- 每个维度只占一行，状态取该维度最严重等级。
- 只有出问题的维度才展开两行：按终端列宽（100 列、用 `uniseg.StringWidth` 正确计算中文字符宽度）截断的首句原因，加一条**可直接复制执行的修复命令**（如 `obit daemon enable`、`obit init --context-menu --yes`）。

完整明细并没有丢，而是渲染成一份**零脚本、零外链请求、内联 CSS 的自包含本机 HTML 报告**，写进数据目录的 `reports/doctor-YYYYMMDD-HHMMSS.html`（用 `O_CREATE|O_EXCL` 保证同一秒多次运行也不会相互覆盖）。想在浏览器里展开全部检查，直接运行 `obit doctor --open`；需要纯文本全量粘贴到 issue，运行 `obit doctor --verbose`（不落盘报告）；`--json` 与退出码保持完全不变。

同步瘦身的还有 `obit init --show`：把未安装的 agent 合并成一行，各家能力细表挪给 `--agent <名称>` 或 `--verbose`，**终端输出直接从 433 / 553 行压到 19 行。**

<figure>
  <img src="../images/doctor-report-and-posix-boundaries/doctor-report.zh.webp" alt="obit doctor 生成的本机自包含 HTML 诊断报告实拍：顶部显示总结论与元数据，中间按 8 个维度折叠展示检查项及黄色修复命令提示，底部写明仅存本机且生成 1 天后自动下葬" width="1600" height="2438" loading="lazy" decoding="async">
  <figcaption>在隔离示例目录里由 obit doctor 实生成的自包含本机 HTML 诊断报告：展开异常维度可见可直接复制的修复命令，页脚写明 1 天后自动下葬。</figcaption>
</figure>

### 用讣告自己的机制管自己的报告——并补了一道精准豁免

报告每次运行都会新写一份，如果放任不管，`reports/` 很快又会变成一摊没人清的垃圾。最自然的办法就是**让讣告给自己的诊断报告登记寿命，到期像其他文件一样自动下葬**——最初定的是 7 天，紧接着同一天缩短为 **1 天（`app.ReportLifespan = 24 * time.Hour`）**，因为报告随时可以重跑，攒一周旧副本毫无意义。

这里撞上了一个自己立下的安全铁律：讣告的数据目录（`OBIT_HOME`）整体受路径守卫保护，禁止登记或下葬，免得把账本和墓地自己给埋了。为了既不松开数据目录的防线，又能让报告正常到期自毁，我们做了三处精细控制：

- 在 `core/guard` 新增窄范围 `Exempt` 豁免列表，**只豁免 `<data-dir>/reports` 目录内部的文件**，允许它们被登记、下葬和复活，数据目录其余文件继续严防死守。
- **只读诊断绝不凭空建数据目录**：如果 `OBIT_HOME` 本身还不存在，`saveReport` 返回 `missingDataDirectory`，绝不为了写一份 HTML 报告顺手初始化整个数据目录。
- **登记失败就当场撤回**：一旦账本无法接纳这份报告的寿命记录，立刻删除刚写出的 HTML（以及本次顺手建出的空 `reports/` 目录），绝不留下一份永远不会过期的孤儿文件。

## 常驻 JSON 账本正式合入主线：三平台全部跑进百毫秒以内

同样在 11 月 25 日，我们正式放弃了 SQLite 账本迁移，把「保留 v18 JSON 格式 + 常驻进程作为单写者并直答 `obit list`」压缩合进了 `main`（[`d408865`](https://github.com/woodfishhhh/obituary/commit/d408865)）。

为了让结论不仅停留在 Windows 上，我们在 GitHub Actions 的 Linux 和 macOS runner 上跑完了同一套 1,000 活动 + 1,000 真实形态墓地的并发压测（每档 42 波，核对 2 并发 84 次、4 并发 168 次写入零漏零重）：

| 运行平台与环境 | 单跑 p95 | 2 并发 p95 | 4 并发 p95 | 16 并发峰值参考 |
|---|---:|---:|---:|---:|
| Linux x86_64（GitHub Actions） | **25.6 ms** | **24.2 ms** | **24.1 ms** | — |
| macOS arm64（GitHub Actions） | **52.9 ms** | **49.7 ms** | **54.2 ms** | — |
| Windows 11（参考机空闲） | **84.2 ms** | **86.1 ms** | **80.1 ms** | **139.0 ms** |

三端不仅全线远低于 250 毫秒门槛，还完整保住了向后兼容：不运行常驻进程时，`obit list` 本地直读输出与常驻响应逐字节一致，账本零迁移、二进制零新增依赖。

## 跨平台落地不凑齐「假对等」：我们守住的三条系统硬边界

同一天合入主线的还有 macOS / Linux 文件夹策略到期处理（[`e388a5d`](https://github.com/woodfishhhh/obituary/commit/e388a5d)）与三款文件管理器集成（[`fab0e4f`](https://github.com/woodfishhhh/obituary/commit/fab0e4f)）。把桌面体验真正铺到三个操作系统后，最容易犯的错是为了文档好看而硬凑「功能完全一致」——我们反其道而行之，在三处系统能力边界上把限制直接写进实现与十语文档。

### 边界一：POSIX 文件夹策略的「10 分钟静置 + 描述符核查」

Windows 下葬文件夹策略里的文件时，可以靠独占共享模式保证没有别的进程正在写它；Linux 和 macOS 实测证明内核读租约与 `flock` 都挡不住并发写入。

因此 11 月 25 日落地的 POSIX 文件夹策略提供了两种诚实模式（`[watch] file_expiry`）：

- **默认 `quiet` 模式**：文件到期后从首次检查起再额外静置至少 **10 分钟**，期间文件大小或修改时间一变就重新计时；动笔移动前还要扫一遍打开的文件描述符（Linux 遍历 `/proc/<pid>/task/*/fd` 覆盖每条线程的描述符表，macOS 查内核进程与 vnode 信息），确认正被打开就原地保留。
- **不可读进程的务实判定**：普通 Linux 账号天然读不到其他用户或系统进程的 `/proc` 描述符。如果要求「全系统每个 PID 必须可读」才下葬，默认功能几乎永远瘫痪；我们定下的规则是——**文件属主自己的进程必须全部可读，只有当文件属于当前用户且无组写/他人写权限时，才允许略过明确属于其他用户的不可读进程。** 在 WSL 普通进程表实测里，遇到同 UID 进程读描述符报 `permission denied` 时，自动模式两次稳稳保住了文件，没有盲目放行。
- **可选 `propose` 模式**：到期后不自动移动，直接送进待批准队列逐项由人确认（但已确认被打开的文件仍拒绝下葬，关闭占用程序后可再次批准）。

### 边界二：Dolphin 分不清「空白处」和「选中单个文件夹」，我们就绝不硬塞菜单

11 月 25 日我们补齐了 macOS Finder（快速操作与日期标签）、Linux Nautilus（Scripts 脚本）和 KDE Dolphin（服务菜单与日期标签）的桌面集成。

真机验收很快暴露出一个 KDE Dolphin 的底层特性：**无论用户右键点的是文件夹空白处，还是右键选中了单个子文件夹，Dolphin 传给服务菜单的参数都是同一个目录 URL，根本分不清用户想给当前目录设策略，还是想把选中的子文件夹下葬。**

我们没有去赌用户意图，而是直接按「无歧义选择」收窄了 Dolphin 的菜单注册：单选非目录文件或多选条目时提供文件寿命动作，选中多个目录时提供文件夹策略；单目录与空白处干脆不挂菜单，并在全部十种语言的文档里明写使用命令行或 Nautilus。

顺带一提，为了在无头 Ubuntu 24.04 Xvfb 里真测这两款文件管理器，验收脚本也绕开了脆弱的 OCR 文字识别：Nautilus 的弹出项虽然没有可访问名称，但可通过 AT-SPI 无障碍点击动作逐行触发并拿账本寿命反证点对了哪一行；Qt5 版 Dolphin 在无头环境根本不连 AT-SPI，则改为按新弹出的顶层 X 窗口精确定位菜单，每步截图并比对账本，确保不是「看起来点了」。

### 边界三：Linux / WSL 撞上 DrvFS 绝不跨边界接管，用 `WSLENV /p` 清晰交接

在 WSL 里，Linux 版 `obit` 遇到 `/mnt/c` 这类 Windows DrvFS 挂载时坚决拒绝接管（因为缺乏安全不覆盖改名与持久身份），提示交由 Windows 版 `obit.exe` 处理。当天我们把跨边界验证的规范也补齐进了文档（[`bdda6f0`](https://github.com/woodfishhhh/obituary/commit/bdda6f0)）：在 WSL 脚本里调用隔离的 Windows `obit.exe` 时，通过 `WSLENV=OBIT_HOME/p:OBIT_CONFIG_DIR/p` 自动把 Linux 路径转成 Windows 路径，两套账本各守各的文件系统，绝不互相踩脚。
