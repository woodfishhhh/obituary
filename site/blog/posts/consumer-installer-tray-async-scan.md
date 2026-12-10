---
title: '转向普通桌面用户之后：安装器占锁、Windows 11 托盘抢跑与异步扫描'
description: 'FileTomb 面向普通桌面用户推出免管理员 Windows .exe 安装器后，在真实机器上连续暴露出三个只有装机量上来才会遇到的并发与系统问题：COM 扩展 DLL 占锁、Windows 11 开机同秒托盘图标空白占格，以及大目录加策略持锁白屏假死。我们把这三道关一起拆开了。'
developmentDate: '2026-12-06'
translationKey: consumer-installer-tray-async-scan
sequence: 39
draft: false
---

FileTomb（文件墓碑）给文件和文件夹设上过期倒计时：到期后先移入可恢复的墓地保留 7 天，确认不需要才彻底清理；对不想挨个挑文件的人，也可以直接给整个「下载」或「截图」文件夹挂一条保质期策略。

之前靠命令行、Scoop 和 `install.ps1` 安装时，使用者大多习惯自己开终端、看日志。从 2.1.0 起，我们开始给普通桌面用户做图形安装包和首次启动引导（[`ec3be1d`](https://github.com/woodfishhhh/obituary/commit/ec3be1d)），装机路径一下子变杂了：很多用户双击 `.exe` 安装完重启电脑，根本不会打开终端。

真机运行很快暴露出三个在开发机单元测试里完全抓不到的桌面端故障：升级时右键扩展 DLL 被系统代理死锁、Windows 11 开机登录那一秒托盘图标变空白占格、以及在设置里给一个几万文件的目录加策略时窗口直接白屏假死。

<figure>
  <img src="../images/consumer-installer-tray-async-scan/installer-tray-async.zh.webp" alt="桌面端稳定性三道关示意图：顶部对比 Windows 11 开机托盘抢跑前后的内存 HICON 与单写者 traySyncer 方案，中部对比持有 API.mu 同步扫描大目录与 INV-16 异步非阻塞 watchScanner，底部总结免 UAC 安装器与 DllHost.exe 定向释放" width="1600" height="1658" loading="lazy" decoding="async">
  <figcaption>面向普通桌面端连续补上的三道关：Win11 托盘单写者同步（上）、INV-16 异步扫描（中）以及免 UAC 安装器与 COM 代理精准释放（下）。</figcaption>
</figure>

## 第一关：免管理员安装器与升级时的 `filetomb-shell.dll` 占锁

为了让普通用户双击就能装上、又不需要弹管理员 UAC 窗口，我们基于 Inno Setup 6 做了 `FileTomb-Setup-*-windows-amd64.exe`（[`ec3be1d`](https://github.com/woodfishhhh/obituary/commit/ec3be1d)、[`2e0b873`](https://github.com/woodfishhhh/obituary/commit/2e0b873)、[`fc82966`](https://github.com/woodfishhhh/obituary/commit/fc82966)）：

- 沿用每用户安装目录 `%LOCALAPPDATA%\Programs\obituary`，写入 UTF-8 编码的 `.obituary-install.json` 回执（照顾带中文或非 ASCII 用户名的系统），和 `install.ps1` 及 1.x 目录结构完全互通，卸载时保留用户的墓地与账本数据。
- 修改当前用户 `PATH` 前先用 `RegValueExists` 检查注册表键是否存在，防止读取失败时把用户原本的 `PATH` 覆盖清空；应用内自更新把 Inno Setup 识别成独立的 `installer` 渠道，校验 `checksums.txt` 的 SHA-256 后从非重解析点临时目录静默拉起升级。

升级测试一跑，很快撞上第一个真机卡点：**用户只要在资源管理器里右键过一次文件，Windows 就会把 `filetomb-shell.dll` 挂载到系统 COM 代理进程 `DllHost.exe` 里；即使关掉了 FileTomb 托盘，这个 `DllHost.exe` 依然占着 DLL 文件句柄不放，覆盖升级就会报文件正在使用。**

全杀 `DllHost.exe` 肯定不行，系统里同时跑着好几个负责缩略图、设备接口的 `DllHost.exe`。我们在 Inno Setup、`install.ps1`、Scoop `pre_uninstall` 和应用内手动升级（`internal/update`）四个渠道统一了同一套精准过滤逻辑（[`9a46ef7`](https://github.com/woodfishhhh/obituary/commit/9a46ef7)、[`e3c483a`](https://github.com/woodfishhhh/obituary/commit/e3c483a)）：按大小写不敏感匹配命令行里带 `/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}` 或 `/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}`（正是 FileTomb 选中项和空白处两个扩展 CLSID）的 `DllHost.exe`，只释放自己的代理宿主，不碰任何无关系统进程，且全程不需要管理员权限。

同时，[`e3c483a`](https://github.com/woodfishhhh/obituary/commit/e3c483a) 还修掉一个联动误报：安装器升级前会先主动停掉旧托盘，旧代码在 `obitd` 重启成功之后没有清理上次的主动停止原因标记（`Reason`），导致用户升级完跑 `obit doctor` 会误报一条 `tray-startup` 警告。现在受监督重启打开新尝试时（加 `obitd.attempt.lock` 锁保护）和 Windows 直启托盘就绪时都会清理陈旧的主动停止原因，只保留真正的崩溃预算耗尽诊断。

## 第二关：Windows 11 开机同秒抢跑，为什么托盘图标会变成空白占格

第二个问题只在真机重启登录那一瞬间出现：右下角系统托盘多了一个 FileTomb 的位置，鼠标悬停甚至能看到提示文字，**图标本身却是一块透明空白**。

拆开托盘模块（`internal/tray`）看时间线，根因有两层（[`9b51ba1`](https://github.com/woodfishhhh/obituary/commit/9b51ba1)、[`16069d7`](https://github.com/woodfishhhh/obituary/commit/16069d7)）：

1. **开机登录竞态**：Windows 11 登录进桌面的那一两秒，Explorer 任务栏外壳还在初始化，托盘进程在任务栏尚未完全就绪时调用注册，部分图标位图状态会被系统丢掉，只剩下一个空占位。
2. **多写者竞争与 `%TEMP%` 临时文件**：旧实现依赖 `systray` 库写临时 `.ico` 文件到 `%TEMP%` 并加载，同时初始化图标、热重载可见性配置、刷新 tooltip 三条路径各自直接调 `Shell_NotifyIconW`，在任务栏重启或开机瞬间互相覆盖状态。

我们把 Windows 托盘图标同步重写成一套零落盘、单写者的状态机（`internal/tray/icon_sync_windows.go`）：

- **内存单例 `HICON`**：程序启动时直接从内嵌 ICO 资源解析出适配系统小图标尺寸（`SM_CXSMICON` / `SM_CYSMICON`，回退到 `SM_CXICON` 或 16 px）的位图，调用 `CreateIconFromResourceEx` 在内存创建并缓存唯一 `HICON`，退出时统一销毁，彻底告别 `%TEMP%` 临时文件和图标句柄泄漏。
- **严格单写者 `traySyncer`**：所有操作（开机初始同步、配置文件可见性变更、`TaskbarCreated` 广播重注册、tooltip 文案更新）全部汇总到一个后台事件循环，每次原子下发完整的 `NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_STATE` 标志；如果任务栏重启导致 `NIM_MODIFY` 失效，在确认 `ctx.Err() == nil`（未进入退出或 `NIM_DELETE` 流程）的前提下受控回退到 `NIM_ADD`。
- **有界重试替代死轮询**：登录抢跑期只安排 `2s`、`6s`、`15s` 三次有界重试，配合 `TaskbarCreated` 广播事件和退出防竞态检查，稳态下零后台轮询、零 CPU 空转。

## 第三关：给大目录加策略不再卡死窗口（`INV-16` 异步扫描）

第三个故障来自真实反馈（Issue #31）：用户在桌面窗口「设置」里选了一个包含数万文件的旧工作目录加策略，点完添加后窗口当场白屏卡死；用户以为没点上又连点了几下，几十秒后界面一次性弹出十几条重复提示。

原因在锁边界。在 [`2b95237`](https://github.com/woodfishhhh/obituary/commit/2b95237) 之前，`API.SetWatch*` 和 `API.UpdateWatch*` 全程持有全局请求锁 `API.mu`，在锁里面同步执行 `watch.Reconcile`。而 `Reconcile` 会调用 `Guard.Check(context.Background())` 递归遍历每个子目录最多 200,000 项来排查 `.git` 仓库。这导致两个后果：只要有一个大目录没扫完，前端所有请求全部堵死在 `API.mu` 外；同时 `SetWatchApproved` 对重复提交缺少幂等判断，连点一次就会递增版本号 `Rev` 并多写一条审计日志。

我们在 [`2b95237`](https://github.com/woodfishhhh/obituary/commit/2b95237) 把整个提交流程拆成了「毫秒落盘 + 异步有界扫描」，并将并发约束固化为 `INV-16` 写进 [不变量文档](https://github.com/woodfishhhh/obituary/blob/main/docs/invariants.md)：

1. **锁偏序与快速返回**：`API.mu` 内只做路径与 Guard 校验、写入热账本（参数未变且已批准时直接幂等返回，不改 `Rev`、不写重复审计）并入队任务，毫秒级释放锁返回界面。锁顺序严格保持 `API.healthMu -> API.mu -> watchScanner.mu`，`watchScanner.mu` 为叶子锁，持锁时不碰磁盘也不回叫 `API.mu`。
2. **有界并发与代际隔离（`watchScanner`）**：后台扫描器用容量为 2 的信号量限制并发，按 `(policyID, rev)` 去重，同一条策略处于 `scanning` 或 `ready` 时绝不启动第二个扫描 goroutine；每次调度分配单调递增的代际号 `gen`。
3. **删后绝不复活**：用户一旦在扫描中途移除策略，`RemoveWatch` 立刻触发该策略的 `context.CancelFunc`，把取消信号一路透传到 `Guard.CheckContext` 的 `filepath.WalkDir` 里中止遍历；即使恰好撞上取消竞态窗口，`RegisterWatchChild` 在 `store.lock` 内还会核对 `(ID, Rev, ConsentApproved)`，后台写回状态前也会核对 `cur.gen == gen`，已删除的策略绝不会在扫描结束后重新冒出来。
4. **消除并发数据竞争**：排查并发时顺带发现 `auto.Engine.RecheckRules` 以前会读写实例上的规则缓存 map，后台扫描与前台收割/配额复核同时触发时存在竞争隐患。我们直接把它改成无状态函数，再用 2,020 文件深目录、12 并发防连点、删除取消与多随机种子 `-race` 属性测试把整套调度锁死。

把安装器、Win11 托盘和异步策略扫描这三块一起补齐之后，桌面端终于能像命令行一样承受住普通用户的日常点按习惯：升级不卡文件、开机不丢图标、选上几万个文件的目录也不会把界面拖死。
