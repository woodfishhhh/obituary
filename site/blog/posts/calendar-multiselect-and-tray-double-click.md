---
title: '批量点一天，和双击托盘为什么在 Windows 上打不开窗口'
description: '两个看上去很小的桌面交互需求——日历视图一键全选整天批量操作，以及双击 Windows 托盘图标直接打开面板——动手后却分别撞上了模式降级风险和 Win32 模态菜单消息循环。这篇复盘我们在 11 月 26 到 27 日如何用三态有效模式与无锁 GWLP_WNDPROC 子类化彻底拆掉这两颗雷。'
developmentDate: '2026-11-27'
translationKey: calendar-multiselect-and-tray-double-click
sequence: 33
draft: false
---

讣告（Obituary）的桌面端由两块拼在一起：常驻在系统托盘里的后台进程 `obitd`，以及基于 Wails v2 和 React 的日历小窗口 `obit-gui`。11 月下旬，桌面端收到两条听起来再自然不过的交互需求：

1. 日历视图里某一天落着十几个即将到期或即将火化的文件，不想一张张点卡片，能不能**点一下日期列头全选整天**，一键批量续命、下葬或火化？
2. 在 Windows 上习惯了微信、Steam、Clash 的操作方式——能不能**左键双击托盘图标直接打开主窗口**，不要每次都先右键再点菜单？

表面看，一个是前端多选状态，一个是托盘加一行回调。真正写进代码并放进独立只读审查后，两条「小需求」各自暴露出一连串硬核的系统与安全问题。

<figure>
  <img src="../images/calendar-multiselect-and-tray-double-click/tray-win32-sequence.zh.webp" alt="时序与状态图：上半左右对比修复前 fyne.io/systray 在第一次 WM_LBUTTONUP 同步调用 TrackPopupMenu 吞掉第二次点击导致 WM_LBUTTONDBLCLK 永远不到达，与修复后无锁 GWLP_WNDPROC 子类化消费 WM_LBUTTONUP 放行双击并经缓冲通道唤起单实例窗口；下半展示日历批量下葬的 graveyard、recycle、unknown 三态有效模式安全保护" width="1600" height="1570" loading="lazy" decoding="async">
  <figcaption>11 月 27 日两项桌面核心改造：Win32 托盘消息无锁子类化（上），以及日历整天批量下葬的三态模式守卫（下）。</figcaption>
</figure>

## 一、日历整天多选：当「一键批量下葬」撞上模式漂移和 Undo 丢失

日历整天多选和悬浮平滑圆角胶囊操作条在 11 月 26 日写出初版（[`151ef2c`](https://github.com/woodfishhhh/obituary/commit/151ef2c)），经过两轮深度审查和 12 项定点修复（[`d780e06`](https://github.com/woodfishhhh/obituary/commit/d780e06)、[`de29f9a`](https://github.com/woodfishhhh/obituary/commit/de29f9a)）才正式合入主线。真正决定数据安全的，是藏在多选按钮背后的四处边界：

<figure>
  <img src="../images/calendar-multiselect-and-tray-double-click/calendar-multiselect.zh.webp" alt="讣告桌面日历小窗口实拍：点击明天日期列头一键全选整列两张卡片，底部浮现平滑圆角胶囊操作条，提供立即下葬、延长、不再跟踪与清空按钮" width="1600" height="1067" loading="lazy" decoding="async">
  <figcaption>桌面小窗口日历整天多选真实界面（示例数据）：点日期列头选中整天，底部浮出批量操作胶囊条。</figcaption>
</figure>

### 1. 三态有效模式：宁可禁用按钮，绝不静默降级为无确认回收

小窗口支持墓地模式（`graveyard`）和系统回收站模式（`recycle`）。旧代码里，前端从 `Summary()` 读取模式，而 `Summary()` 又会顺手读一次磁盘 `config.toml`——一旦 `.obitrules` 信任文件损坏导致 `Summary()` 报错，或者磁盘刚改完配置还没同步到运行中的 `Service.Mode`，前端就可能拿错当前有效模式，把原本该弹回收站确认框的批量下葬静默降级成无确认操作！

修复把真源彻底收拢成一处：

- Go 端新增 `(*API).effectiveMode()`，**唯一以实际执行下葬的 `Service.Mode` 为真源**，`Summary()` 与 `Upcoming()` 同步返回有效模式，互不依赖。
- 前端引入 **`"graveyard" | "recycle" | "unknown"` 三态**。一旦处于 `unknown` 态且选中项包含普通文件，**立即禁用「立即下葬」按钮并在执行入口二次拦截**；处于 `recycle` 态时保留清晰的单选与混合批量提示（明确普通文件进系统回收站、无法 `obit resurrect`）。

### 2. 已入墓但带清理告警，绝不能标成「下葬失败」而丢掉 Undo

批量下葬时，一个文件可能已经成功移进墓地并提交账本（`action === "buried"` 且带有效墓地 ID），只是紧随其后的辅助动作（比如刷新资源管理器标签）报了一条非致命警告。

初版代码只要看到回执里有 `error` 字符串，就把它算进 `failedCount` 并踢出 `buriedIds`。结果用户眼前跳出「下葬失败」，点击撤销（Undo）时还把已经真正埋掉的文件漏掉了！

我们将这类条目拆成独立的 `warningCount` 并保留在 `buriedIds` 中，给出准确的清理告警提示，同时保证**一键 Undo 永远能把所有已入墓的条目完整救回**。

### 3. 批量事务与窄视口里的三处细节加固

- **`ExtendGraves` 只解析一次路径**：批量给墓地延期时，必须在 `graveyard.lock` 内对每个引用仅调用一次 `findBurial` 并清理 v1 清单，绝不能在拿锁写账本时二次解析路径绕过清单预检（配有回归测试拦截瞬态 `LongPath` 失败）。
- **手动提前下葬容器区分理由**：批量下葬里包含未到期的 Docker 容器时，`ContainerIntent` 新增持久化字段 `Reason`（写入 `ReasonBury` 以区别于自动到期的 `ReasonExpired`），即使停机途中进程断联，重启恢复后仍准确保留原理由。
- **极矮视口绝不遮挡末张卡片**：悬浮平滑圆角胶囊在常规高度漂浮于底部；一旦窗口高度压进 `@media (max-height: 460px)`（如 `600×400`），胶囊自动以 `position: static` 停靠在日历列区下方，避免挡住最后一张卡片的勾选框。

## 二、为什么双击 Windows 托盘图标以前就是打不开窗口

解决了日历多选，次日我们顺手去修 GitHub Issue #27——Windows 托盘左键双击直接打开主窗口（[`4b583c4`](https://github.com/woodfishhhh/obituary/commit/4b583c4)）。

本以为给托盘库 `fyne.io/systray v1.12.2` 注册一个双击回调就能收工，结果逐行翻开它的 `systray_windows.go`，直接看到了**叠在一起的两个死结**：

1. **库本身根本没实现 Windows 双击**：`systray_windows.go` 的 `wndProc` 收到托盘自定义消息 `WM_USER + 1 (0x0401)` 时，只分支处理了 `WM_LBUTTONUP (0x0202)` 和 `WM_RBUTTONUP (0x0205)`，**压根忽略了 `WM_LBUTTONDBLCLK (0x0203)`**。
2. **第一下单击立刻弹出模态菜单，直接把第二下点击吞掉了**：Windows 资源管理器在用户双击托盘图标时，依次向消息窗口投递四条消息：
   `WM_LBUTTONDOWN (0x0201)` → `WM_LBUTTONUP (0x0202)` → `WM_LBUTTONDBLCLK (0x0203)` → `WM_LBUTTONUP (0x0202)`。
   旧实现在第一下 `WM_LBUTTONUP` 就同步调用了 `TrackPopupMenu(...)`，瞬间切进 Win32 的模态菜单消息循环——用户的第二下点击被 Windows 拿去关闭刚弹出来的菜单，**`WM_LBUTTONDBLCLK` 甚至连到达窗口过程的机会都没有！**

### 零新增依赖解法：无锁 `GWLP_WNDPROC` 窗口子类化

我们既不想为了双击把整个托盘库 fork 一份，也不能破坏现有依赖其隐藏窗口 `SystrayClass` 实现的显隐与通知机制。最终我们在 `internal/tray/click_windows.go` 用不到 150 行纯 Go 零 CGO 代码把问题干净地解掉了：

1. **同进程精准定位与安全挂接**：在 `systray.Run` 的 `onReady` 回调里（此时 `SystrayClass` 已创建完毕），通过 `desktop.OwnWindow("SystrayClass")` 拿到当前进程自己的托盘消息窗口句柄；先读出原窗口过程 `prev`，将 `*trayWindowHook` 原子写入 `atomic.Pointer` 后再经 `SetWindowLongPtrW` 替换 `GWLP_WNDPROC`（386 退回 `SetWindowLongW`），消除安装窗口期空指针竞态。
2. **全程无锁 + 单槽回调防泄漏**：`windows.NewCallback` 经 `sync.Once` 全局只分配一次回调槽；子类化函数 `traySubclassProc` 全程零锁，彻底杜绝 `TrackPopupMenu` 重入消息循环死锁，并在 `WM_NCDESTROY` 时自动清理恢复。
3. **三条消息各归其位**：
   - **`WM_LBUTTONUP (0x0202)`**：直接消费返回 `0`，不再触发阻塞式模态菜单，把路彻底让给第二下点击。
   - **`WM_LBUTTONDBLCLK (0x0203)`**：非阻塞向缓冲容量为 1 的 `m.activate` 通道发信号（疯狂连击自然合并成一次，绝不卡死 Win32 UI 线程），后台协程统一调用既有的 `m.openGUI.open()`，直接复用按 `OBIT_HOME` 路由的 Wails `SingleInstanceLock` 窗口唤起/聚焦，以及缺少 `obit-gui.exe` 时的中英文桌面通知。
   - **`WM_RBUTTONUP (0x0205)` 及 `WM_COMMAND`、`TaskbarCreated` 等所有其他消息**：原样经 `CallWindowProcW` 交给原 `wndProc`，右键单击秒弹完整菜单，资源管理器重启后也照常恢复。

在隔离测试里，我们直接创建了一枚真实的 Win32 `HWND_MESSAGE` 消息窗口，经 `SendMessageW` 完整回放 `LBUTTONDOWN → LBUTTONUP → LBUTTONDBLCLK → LBUTTONUP → RBUTTONUP` 序列与卸载恢复（`TestSubclassWindowDispatchesTrayMessages`），同时确保与早先修掉的 1.6.1 菜单刷新幽灵点击和「空闲零唤醒」规则零冲突。

### 三平台交互不强行对齐，而是尊重各自桌面的习惯

顺带把另外两个平台的托盘交互也梳理了一遍，同步进全部 10 种语言的桌面文档：

| 平台 | 底层机制 | 左键交互 | 右键交互 |
|---|---|---|---|
| **Windows** | Win32 `Shell_NotifyIconW` + `GWLP_WNDPROC` | **左键双击**直接打开或唤起主窗口 | **右键单击**弹出完整托盘菜单 |
| **Linux（desktop）** | D-Bus `StatusNotifierItem` + `dbusmenu` | 在 `systray.Run` 前注册 `SetOnTapped` 导出 `ItemIsMenu=false`，支持 `Activate` 的桌面（如 KDE）**左键单击**直接打开窗口 | **右键单击**展开完整 DBusMenu |
| **macOS（desktop）** | Cocoa `NSStatusItem` | **单击**菜单栏图标展开菜单（顶部即「打开讣告」），严格遵循 macOS 菜单栏惯例 | 单击展开菜单 |

没有盲目把 macOS 强改成违背直觉的双击，也没有在 Linux 上为了抢左键而丢掉右键菜单——每个平台的托盘，终于都像那个系统上土生土长的应用一样顺手。
