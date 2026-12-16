---
title: 'Windows 11 托盘里那个 100% 空白的占格，和静静空转了 22 小时的常驻进程'
description: '一台真机重启登录后，Windows 11 托盘溢出区多出了一个完全空白的占格，而后台守门进程不仅没有崩溃，还静静空转了 22 小时。本文追踪 GetGuiResources USER=4 的僵尸现场，拆解 fyne.io/systray 在开机竞态下的静默卡死、TaskbarCreated 双写者覆写，以及 v2.8.2 的门禁、看门狗与单写者重构。'
developmentDate: '2026-12-16'
translationKey: windows-tray-boot-race-blank-slot-and-v282
sequence: 44
draft: false
---

FileTomb（文件墓碑）是一个纯本地的文件寿命护栏与临时回收系统：到期文件先被移入同一块盘上的隐藏墓地留存 7 天，确认无误后再永久清理。在 Windows 桌面上，系统托盘进程 `obitd.exe --tray` 由用户级计划任务监督运行，同时承担两件事：**向任务栏提供可见图标与右键菜单，以及在后台驱动文件监听、IPC 服务与到期清理主循环。**

问题出在一次普通的 Windows 11 登录重启之后。任务栏右下角溢出区里多出了一个 100% 空白的透明占格，鼠标悬停没有文字、右键没有菜单、双击没有反应；更反直觉的是，打开任务管理器看后台的 `obitd.exe --tray`，进程不仅没有崩溃退出，反而在系统里安安静静地挂了 22 个小时，所有本该到点下葬的临时文件全被跳过，监督器还以为它一直健康在线。

**这不是图标绘制出错，而是一起「开机竞态把 `fyne.io/systray` 打进僵尸消息循环，再由随后的 `TaskbarCreated` 广播把空白槽位写进任务栏」的复合故障。**

<figure>
  <img src="../images/windows-tray-boot-race-blank-slot-and-v282/tray-boot-race-architecture.zh.webp" alt="FileTomb v2.8.2 Windows 托盘开机抢跑修复架构图：顶部对比修复前 fyne.io/systray 首拍失败跳过 onReady 陷入僵尸空转与修复后任务栏就绪门禁和 5 秒看门狗机制，中部展示 traySubclassProc 拦截 TaskbarCreated 并由 traySyncer 单写者原子同步状态，底部说明 obitd.stop 10 秒手递手中断、LockOSThread 线程绑定重试以及超时直返监督器退避三条边界" width="1560" height="1921" loading="lazy" decoding="async">
  <figcaption>v2.8.2 Windows 托盘抢跑修复全景：前置任务栏就绪门禁与 5 秒看门狗（上）、TaskbarCreated 单写者拦截与原子同步（中）、停机手递手与线程退出边界（下）。</figcaption>
</figure>

## 排查证据：一个 `USER=4` 的「活死人」进程

对比异常驻留与正常驻留的两个 `obitd.exe --tray` 进程，最先拉开差距的不是 CPU 或内存，而是 Win32 `GetGuiResources` 返回的句柄计数：

- **正常驻留进程**：`USER = 11`（拥有隐藏窗口、加载好的内存 `HICON`、菜单资源与窗口子类回调）。
- **卡死 22 小时的进程**：`USER = 4`（只有基础的 `SystrayClass` 隐藏窗口与线程消息队列，既没有菜单句柄，也没有托盘图标句柄）。

这个数字把时间点精确钉死在启动交接的一瞬间。在 `internal/tray/desktop_tray.go` 的启动链路上，实际负责文件事件、IPC 与到期下葬的后台主循环 `r.Run(ctx)`，是在 `systray.Run(onReady, onExit)` 的 `onReady` 回调里才启动的。

也就是说，**只要 `onReady` 没有被调用，`obitd.exe --tray` 就会卡死在 `systray.Run` 内部，既不退出让监督器重启，也不启动清理主循环。**

## 为什么 `fyne.io/systray` 既跳过 `onReady()`，又留下一格空白图标

翻开底层依赖 `fyne.io/systray` v1.12.2 的 Windows 启动路径，两条互不设防的行为刚好拼出了完整的故障链：

1. **首拍 `NIM_ADD` 失败时静默跳过 `systrayReady()`，却继续进入 `nativeLoop()`**：Windows 登录同秒启动时，`obitd.exe --tray` 往往比 `explorer.exe` 初始化任务栏更早起跑。此时 `Shell_NotifyIconW(NIM_ADD)` 注册图标会直接返回失败。`fyne.io/systray` 遇到错误后会提前从初始化路径返回，**根本不触发上层传入的 `onReady` 回调，随后却照常进入 `GetMessageW` 阻塞循环（`nativeLoop`）永久等待。** 于是 `r.Run(ctx)` 从未启动，进程拿着单实例互斥锁空转 22 小时，成了监督器眼里的「假活」僵尸。
2. **稍后 `TaskbarCreated` 到达时，`Icon=0` 写入 100% 空白占格**：几秒后 `explorer.exe` 启动完成（或日后用户重启资源管理器），系统广播 `TaskbarCreated` 消息。`fyne.io/systray` 自己的窗口过程在收到这条广播后，会直接用它内部尚未初始化（或为空）的图标字段调用 `NIM_ADD`（`Icon=0`），把一个既没有图标也没有菜单回调的幽灵槽位钉在托盘溢出区。

更隐蔽的隐患出现在正常启动之后：**哪怕启动阶段一切顺利，在 2.6.0 引入内存缓存 `HICON` 和单写者 `traySyncer` 后，窗口子类回调里仍然留着一个「双写者竞态」。**

此前 `traySubclassProc` 收到 `TaskbarCreated` 时，会先调用 `CallWindowProcW(prev, ...)` 把消息转发给 `fyne.io/systray` 的原始窗口过程，再触发 `traySyncer.notifyTaskbarCreated()`。这意味着每次资源管理器重启，`fyne.io/systray` 都会抢先发出一笔 `Icon=0`（且不带隐藏状态控制）的 `NIM_ADD`——轻则把用户选了隐藏托盘的图标闪显出来，重则与 `traySyncer` 的完整 `HICON` 同步发生覆写竞争。

## 根治方案：前置任务栏门禁、5 秒看门狗与单写者拦截

在 [`eda98150`](https://github.com/woodfishhhh/obituary/commit/eda98150) 中，我们在 `internal/tray` 的三层边界上彻底拆掉了这颗定时炸弹：

- **进入 `systray.Run` 前先等任务栏就绪**：新增 `waitForShellTray`（`internal/tray/icon_sync_windows.go`），依次检查 `FindWindowW("Shell_TrayWnd")`、`FindWindowExW(..., "TrayNotifyWnd")` 以及 `SendMessageTimeoutW(..., WM_NULL, SMTO_BLOCK|SMTO_ABORTIFHUNG, 500ms)`。**在已登录的热桌面上，这组检查毫秒级直接通过（零延迟）；冷开机抢跑时按 250 ms 轮询，最多等待 30 秒，任务栏出现后再留 500 ms 稳定缓冲。**
- **5 秒就绪看门狗防止 `nativeLoop` 永久锁死**：`runTrayLoop`（`internal/tray/desktop_tray.go`）在调用 `systray.Run` 之前启动 `trayReadyTimeout = 5s` 倒计时，并用互斥锁保护 `ready` / `aborted` 状态防重入。如果 5 秒内 `onReady` 仍未触发（或外部 `ctx` 已取消），看门狗立即记录日志并调用 `abortUnreadyTray` 强行打断僵局，返回错误退出。
- **`traySubclassProc` 拦截并吞掉 `TaskbarCreated`**：当内存 `HICON` 成功加载（`swallowTaskbar = run.hIcon != 0`）后，`traySubclassProc`（`internal/tray/click_windows.go`）收到 `TaskbarCreated` 会直接唤醒 `traySyncer.notifyTaskbarCreated()` 并返回 `0`，彻底截断 `fyne.io/systray` 的 `Icon=0` 旁路写入。恢复全权交给单写者 `traySyncer`，立即同步一次并在 `1.5 s` 后补发一次 `NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_STATE`（并在每次 `NIM_ADD` 回退前复查 `ctx.Err()`，杜绝退出阶段 `NIM_DELETE` 之后又误重加图标）。

## 独立审稿揪出的 3 个真实边界

这套机制在第一版写完后，独立代码审稿紧接着从生命周期和 Win32 线程模型里挖出了三个不测极难察觉的边界漏洞：

1. **边界一：`obitd.stop` 10 秒停机手递手被等待循环卡死**
   FileTomb 执行 `obit daemon disable` 或自更新 `obit update --apply` 时，调用方 `stopForHandoff`（`internal/app/daemon_windows.go`）写入 `obitd.stop` 后，**最多只等 10 秒**确认常驻进程退出。之前由于 `r.Run(ctx)` 在 `onReady` 之后才启动，如果 `obitd.stop` 恰好在「等待 Explorer 任务栏的 30 秒窗口」或「500 ms 稳定缓冲期」内写入，`obitd --tray` 压根感知不到停机信号，直接把自更新拖成 10 秒超时失败。
   **修复**：新增 `app.StopRequested(home)` 检查，在 `waitForShellTray` 启动前、250 ms 轮询循环以及 `waitShellSettle` 500 ms 缓冲期间每 100 ms 持续检测 `obitd.stop` 与 `ctx.Done()`；一旦命中立即跳过 `systray.Run` 并干净返回 `nil`（`errTrayHostStopped`），绝不卡死手递手。

2. **边界二：仅调 `systray.Quit()` 叫不醒未就绪的 `nativeLoop`，且 Go 协程换核会让 `PostThreadMessageW` 打偏**
   当 `onReady` 根本没执行过、甚至 `SystrayClass` 窗口还没来得及挂好时，单靠 `systray.Quit()` 往往无法退出 `GetMessageW`；而直接向主线程发送 `PostThreadMessageW(WM_QUIT)` 又面临两个坑：一是 Go 调度器可能中途把协程切到另一个 OS 线程，二是目标线程在进入消息循环前还没有创建 Win32 消息队列，首次投递会直接失败。
   **修复**：`prepareTrayRun()` 第一时间调用 `runtime.LockOSThread()` 把当前协程钉死在同一个 OS 线程上（并在幂等 `cleanup` 中 `UnlockOSThread`），进入 `systray.Run` 前采集并原子保存 `mainThreadID`；超时触发 `abortUnreadyTray` 时，在单次调用 `systray.Quit()` 之后，启动**每 100 ms 一次、最多 50 次的有界重试循环**，同时向 `SystrayClass` 发送 `PostMessageW(WM_CLOSE)` 并向 `mainThreadID` 发送 `PostThreadMessageW(WM_QUIT)`，直到 `runTrayLoop` 退出关闭 `stopWatch`。

3. **边界三：30 秒超时后直接返回给监督器退避，绝不硬进注定卡死的消息循环**
   如果在无桌面会话或 Explorer 长时间异常的情况下 30 秒仍未等到任务栏，旧思路容易想着「要不先试着启动看看」。但只要在宿主未就绪时放进 `systray.Run`，哪怕有 5 秒看门狗兜底，也只是白白多绕一圈无效初始化与线程销毁。
   **修复**：`runTraySession` 在 `waitHost` 超时返回错误时**直接跳过 `recordTrayMainThread` 与 `systray.Run`，把错误原样交还给外层监督器**。由监督器按标准的 60 秒退避（15 分钟内最多 3 次预算）有序拉起，把无效消耗降到零。

## 测试与真机门禁验证

我们在 `internal/tray/icon_sync_windows_test.go` 与 `click_windows_test.go` 补充了完整的确定性回归测试，覆盖从像素级图标验证到隔离 Win32 消息线程的每一环：

- **`TestEmbeddedIconHasVisibleNonBlankPixelsAcrossDPISizes`**：直接在内存调用 `CreateIconFromResourceEx` 与 `GetDIBits` 遍历 `16×16` 到 `48×48` 六档 DPI 尺寸的真实 RGBA 像素，确认非零透明与 RGB 像素比例达标，且百次创建销毁后 `GetGuiResources` 的 GDI / USER 句柄计数零增长、`%TEMP%` 零写入。
- **`TestWaitForShellTrayImmediateDelayedTimeoutAndCancel`**：验证热桌面零延迟返回、开机延迟就绪、30 秒有界超时与 `obitd.stop` 在轮询期/缓冲期秒级中断。
- **`TestAbortUnreadyTrayBoundedRetryAndThreadPairing`**：在真实 `runtime.LockOSThread()` 隔离线程上故意让 `PostThreadMessageW` 首次因未建消息队列而失败，验证 100 ms 重试最终精准命中 `GetMessageW` 并以 `WM_QUIT`（返回值 `0`）干净退出。

从 v2.8.2 起，不管是开机同秒抢跑还是中途重启资源管理器，Windows 任务栏上都不会再留下那个空白的幽灵占格，后台守门进程也不会再悄悄停摆在 `USER=4` 的半成品状态里。
