---
title: '在 macOS 全绿的 Windows 路径校验，一上 CI 就被 \\nas01\\obitd.exe 穿堂而过'
description: 'v2.8.0 上线真机后连续撞出三处高隐蔽度边界故障：一个只有 6 个参数的畸形 UNC 命令穿过了 Windows 自启校验快路径，单项检查报错把桌面设置页锁死在骨架屏上，拔掉外置硬盘后「待你决定」留下一张没有按钮的死卡片，矮屏窗口下的空间雷达还裁掉了底部动作栏。本文记录这四笔排查与 v2.8.1 的根治过程。'
developmentDate: '2026-12-15'
translationKey: windows-run-path-trap-and-v281-fixes
sequence: 43
draft: false
---

FileTomb（文件墓碑）是一个纯本地的文件寿命护栏与临时回收系统：到期文件先移入同一块盘上的墓地留存 7 天，确认无误再永久火化，同时配有桌面端小窗口与系统托盘来管理文件夹策略、开机自启和恢复异常记录。

为了绝不误改用户自己改过或第三方程序写入的 Windows `Run` 注册表启动项，`PlanAutostart` 在读写注册表前必须先确认现有值确实归 FileTomb 所有。就在我们修复一条「早期安装路径含空格却未加双引号导致自启校验失败」的真机问题时，测试在 macOS 上一路全绿，合入推送到 Windows CI 后却立刻栽在了一行看起来不起眼的恶意样本上：

```text
\\nas01\\obitd.exe --tray --home C:\Users\demo\Data --config-dir C:\Users\demo\Cfg
```

这个路径的共享名位置是空的（`nas01` 后面紧跟着两个反斜杠和 `obitd.exe`），按理应该被直接拒之门外。**真正的原因出在分支分裂：旧代码把「恰好拆成 6 个参数的快路径」和「未引号路径回退分支」交给了两套不同的检查逻辑，结果这条没有空格的畸形 UNC 命令刚好凑齐 6 个参数，直接从快路径穿过去了。**

顺着这条线往下查，我们在 v2.8.1 里一并收口了 v2.8.0 上线真机后暴露的另外三处高隐蔽度边界问题：设置页被单项检查拖成永久骨架屏、外置移动硬盘拔出后留下的无操作死卡片，以及空间雷达弹窗在矮屏下的底部裁切与状态回归。

<figure>
  <img src="../images/windows-run-path-trap-and-v281-fixes/run-path-and-v281-fixes.zh.webp" alt="FileTomb v2.8.1 三项真机与 CI 修复总览：顶部对比 Windows Run 自启校验 6 参数快路径与未引号回退分支分裂漏洞及统一纯 Go 校验闸门，中部展示 Go 端与 React 端设置页故障隔离机制，底部展示缺失盘符与墓地目录的实时核验清理以及 SpaceRadarModal 矮屏滚动适配" width="1560" height="1838" loading="lazy" decoding="async">
  <figcaption>v2.8.1 三项修复全景：Windows 自启路径统一收口（上）、桌面设置页故障隔离（中）、失效移动盘清理与空间雷达视口适配（下）。</figcaption>
</figure>

## 为什么 `\\nas01\\obitd.exe` 在 macOS 过得了，上了 Windows CI 就翻车

**根因是 `ownedStartup` 依赖平台相关的 `DecomposeCommandLine` 与 `filepath.IsAbs`，且 6 参数快路径只核对了「是不是绝对路径、末尾是不是 `obitd.exe`」，漏掉了 UNC 结构与路径段遍历校验。**

最早的 Windows `Run` 归属判断只认标准 6 参数形式：`"<daemon>" --tray --home "<home>" --config-dir "<cfg>"`。当早年版本在注册表里写了不带引号的含空格路径（例如 `C:\Program Files\FileTomb\obitd.exe`），系统按空格拆分后参数个数一定不等于 6，于是 FileTomb 干脆报错 `preserving unowned Run value`，导致用户连自启开关都切不动。

在 [`857c5ed`](https://github.com/woodfishhhh/obituary/commit/857c5ed) 和 [`baa8272`](https://github.com/woodfishhhh/obituary/commit/baa8272) 里，我们为未加引号的旧命令补上了 `ownedUnquotedWindowsStartup`，并在里面写了一套严格的 Windows 路径分段检查：

- 必须匹配当前安装的规范守护路径 `sameWindowsExePath(exePart, daemon)`，挡住 `C:\Tools\launcher.js FileTomb\obitd.exe` 或 `powershell ... obitd.exe` 这类多可执行文件包装宿主。
- 盘符路径禁止多出冒号或非法字符，禁止空路径段、`.` 与 `..` 目录穿越（例如 `C:\Program Files\Evil\..\..\obitd.exe`）。
- UNC 路径必须至少具备主机、共享名、文件名三段，且主机名与共享名均不得包含空白字符。

这套逻辑写好后，在 macOS 本机运行单元测试全部通过。但一上 Windows CI，400 轮随机属性测试里的 `\\nas01\\obitd.exe` 和 `C:\Evil\..\..\obitd.exe` 立刻把校验击穿。对照两边行为，原因很快浮出水面：

1. **无空格畸形路径照样凑满 6 个参数**：`\\nas01\\obitd.exe --tray --home ...` 整条命令的可执行文件部分没有空格，`windows.DecomposeCommandLine`（底层调 Win32 API）直接按 6 个参数成功返回，压根没有走进我们的未引号回退分支。
2. **macOS 与 Windows 的 `filepath` 语义不一致**：旧快路径当时检查的是 `filepath.IsAbs(args[0])`。在 macOS 上，`filepath.IsAbs("\\\\nas01\\\\obitd.exe")` 返回 `false`，测试被迫落进严格的回退函数从而凑巧拦截成功；到了 Windows 上，`filepath.IsAbs` 返回 `true`，直接从快路径放行。

我们在 [`f7f567b`](https://github.com/woodfishhhh/obituary/commit/f7f567b) 用三步彻底堵死这个裂口：

- **用纯 Go 实现跨平台 Windows 命令行拆解**：在 `internal/app/autostart_windows_match.go` 写出 `splitWindowsCommandLine`，按 Windows 引号与反斜杠转义规则解析参数，让 macOS、Linux 与 Windows 测试跑在同一套词法器上，消除平台盲区。
- **合并两条判定路径为同一道闸门**：`ownedWindowsStartupWithArgs` 在 6 参数分支与未引号回退分支里统一调用 `isValidWindowsDaemonPath(args[0])`，不再信任裸的 `filepath.IsAbs`。
- **补齐双分支 400 轮属性测试**：在 `autostart_windows_match_test.go` 用固定随机种子生成无空格 6 参数畸形 UNC、带引号的含空格 UNC 主机名、`..` 穿越与各类脚本宿主（`.js`、`.wsf`、`.hta`、`powershell`、`rundll32`），保证任意平台跑同一组测试都抓得到回归。

## 为什么一条损坏的自启项，能把整页「设置」拖成永久骨架屏

**把所有桌面系统探针串在一个请求里并把报错吞进加载态，等于让最脆弱的那项外部状态决定整页设置能不能用。**

前面那个 Windows `Run` 校验一旦返回错误，用户打开桌面端的「设置」页面后，屏幕上连报错都没有，只剩一块永远转不完的灰色骨架屏，连带把常规外观、墓地容量上限和 AI 接入开关也一并锁在门外。

拆开前端 `Settings.tsx` 与后端 `internal/gui/settings.go`（[`857c5ed`](https://github.com/woodfishhhh/obituary/commit/857c5ed)），问题出在两层耦合：

1. **后端全有或全无**：`(*API).Settings()` 在一次调用里顺序探测右键菜单、`PlanAutostart`、开始菜单快捷方式、桌面快捷方式与 `app.Paused`。只要其中任意一项返回非预期错误，整个函数就提前 `return Settings{}, err`，把配置路径、语言和墓地统计一并丢弃。
2. **前端把出错当成加载中**：`Settings.tsx` 之前只从 `useLoad` 解构出 `{ data }` 而忽略了 `error` 和 `loading`，并直接写了 `if (!data) return <Skeleton />`。请求一旦失败，`data` 永远是 `undefined`，界面就一直停在骨架占位里。

在 [`857c5ed`](https://github.com/woodfishhhh/obituary/commit/857c5ed) 和 [`baa8272`](https://github.com/woodfishhhh/obituary/commit/baa8272) 里，我们把整页容错和状态表达重写了一遍：

- **后端逐项隔离降级**：把右键菜单、自启、开始菜单快捷方式、桌面快捷方式与暂停状态拆成五个独立探针（`inspectContextMenuSetting` 等），单项失败只填回各自的可选 `*Error` 字段，其余设置继续正常返回（仅 `corefs.ErrUnsupported` 保持静默不支持）。
- **前端区分「加载中」「读不到」和「状态未知」**：改为解构 `{ data, error, loading }`，只在 `loading && !data` 时渲染 `<Skeleton />`；如果整页配置读取失败，直接显示错误提示和「重试」按钮。
- **防止出错时把开关误报成开启**：检查时我们发现一个细微但危险的边界：当 `pausedError` 存在时，旧 UI 会把暂停开关的文案落到默认的「到期的东西按时进墓地」，让人误以为自动清理确认开启。现在只要 `pausedError` 非空，开关强制设为关闭且禁用，文案明确提示「当前自动清理状态未知」；系统集成标签上的小圆点也会严格区分「状态异常（`set.inspectWarnBadge`）」和「旧版菜单升级提示」。

## 拔掉移动硬盘后，「待你决定」里那张没按钮的死卡片

**真机上外置磁盘拔出或分区删除后，诊断流程产出了「不能复活也不能清理」的悬空条目，导致界面挂着一张空动作栏卡片，角标永远清不掉。**

FileTomb 会在每个非系统盘根目录的隐藏 `.obituary` 文件夹里存放该盘的墓地文件。在安全原则里，「盘符不见了」属于不确定状态，后台绝不会悄悄丢弃账本记录（否则用户只是临时拔掉 U 盘，文件记录就没了）。

但在界面层的 `DiagnosePendingGraves` 里，旧逻辑只分了三类诊断：`internal_hardlink`（墓地内互链）、`external_hardlink`（存在外部硬链接）和默认的 `purging_stuck`。当一块外置移动硬盘被彻底格式化、盘符消失，或者某个墓地目录被外部手段直接删掉时，系统把这条记录标成无法强制火化也无法复活，**前端 `RecoveryDiagnosticsCard` 渲染出来的卡片下面空空如也，没有任何按钮可以处理，托盘和「待你决定」角标一直挂着一个消不掉的数字。**

我们在 [`b015633`](https://github.com/woodfishhhh/obituary/commit/b015633) 和 [`22178e4`](https://github.com/woodfishhhh/obituary/commit/22178e4) 里把「不确定暂缓」和「用户主动清理失效记录」拆成两条受锁保护的路径：

- **精确区分整卷消失与单条墓地缺失**：跨平台汇总 `os.ErrNotExist`、`corefs.ErrNotFound` 以及 Windows 的四个驱动器与路径错误码（`ERROR_FILE_NOT_FOUND`、`ERROR_PATH_NOT_FOUND`、`ERROR_INVALID_DRIVE`、`ERROR_DEV_NOT_EXIST`），但严格排除 `ERROR_ACCESS_DENIED` 等权限或占用错误。系统据此给出 `kind="missing"` 与 `missingScope`（`volume` 或 `grave`），卡片直接告诉用户：如果是临时拔出的外置移动硬盘，插回后点「重新检查状态」即可自动恢复。
- **在 `graveyard.lock` 下先证伪再清理**：只有用户确认磁盘或目录已永久移除并点击「确认磁盘已移除，移除此失效记录」，后端 `DismissMissingGrave` 才会在 `graveyard.lock` 锁内重新执行三道实查（`os.Lstat`、`FS.RealPath`、`FS.Identify`）。**只要检查那一微秒盘符突然插回、目录重新出现，或者卷下还有任何一条存活记录，操作立刻返回 `ErrUnsafe` 拒绝**；如果该墓地位于已消失的整块外置盘上，则会按卷校验所有关联墓地与残留待清理项均已缺失，再一并从本地账本摘除，同时让 `HasPendingManifests` 与在线卷的判断口径保持一致，让角标当场归零。
- **给无专属动作的异常卡补上兜底栏**：即使未来遇到其他暂不能自动处理的异常状态，卡片也不再留白动作区，而是展示明确的检查提示与「重新检查状态」按钮。

## 矮屏窗口下被裁掉的「空间雷达」按钮，以及修布局顺手带出的回归

**在弹窗样式里把内容区固定 `min-height: 160px`，在矮屏或系统高缩放比例下会直接把底部的操作按钮顶出窗口可视边界。**

桌面端 2.4.0 上线的「空间雷达（Space Radar）」用来只读扫描下载、桌面、截图与常见应用接收目录。在 125% 到 150% DPI 缩放的笔记本小屏上实测时，弹窗高度一压到 `560px` 以下，底部「设 7 天寿命 / 立即下葬」操作栏就被整个裁到了对话框外部，滚也滚不到。

在 [`7c64584`](https://github.com/woodfishhhh/obituary/commit/7c64584) 里我们把顶部大标题栏压成单行紧凑布局、去掉多余副标题，把弹窗高度上限放宽到 `min(90vh, 760px)`，并清理了矮屏媒体查询里强制把列表最小高度锁死在 `160px` 的规则，让中间列表通过 `min-height: 0` 独立滚动，底部动作栏稳稳贴住窗口底边。

但紧接着的自查和审查又揪出三处顺手改坏的小回归，我们在 [`8dd70c7`](https://github.com/woodfishhhh/obituary/commit/8dd70c7) 当场补齐：

- 紧凑改版时给顶栏刷新与关闭图标按钮加了自定义的 `.radar-icon-btn`，反而把通用组件 `Button` 上 `kind="ghost"` 的透明悬停样式盖没了；恢复 `kind="ghost"` 并统一图标按钮尺寸后样式回归一致。
- 「扫描系统临时目录」旁的信息图标缺少屏幕阅读器语义，用 `useId()` 和 `aria-describedby` 把隐藏提示挂回原生复选框。
- 扫描一旦报错（`scanError`），顶栏右侧原本还留着一个「0 项」的灰白胶囊，改成错误态下彻底隐藏摘要胶囊与耗时元数据，免得用户误以为扫描真的完成且一切正常。

回头看这四笔修复，共同点比表面上看起来近得多。跨平台校验靠系统 API 凑巧放过、单点异常没有隔离、弹窗把按钮顶出边界，或者离线磁盘留下一张点不动的卡片，本质上都是「局部边界没有在正确的位置收敛，结果外溢成了整个界面的故障」。把每一层的边界各自关回自己的函数和组件里，这类只在真机和特定平台上冒头的幽灵故障自然就少了一大半。
