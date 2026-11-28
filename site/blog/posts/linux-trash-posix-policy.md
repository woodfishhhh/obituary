---
title: 'Linux 回收站，以及 macOS 和 Linux 上到期的文件为什么不能自动下葬'
description: '11 月 23 日我们按 freedesktop 规范补齐了 Linux 系统回收站模式，也让 macOS 和 Linux 支持了「下载」文件夹策略——但文件在 Linux 上到期后却被有意留在原处、拒绝自动下葬。这篇讲为什么 Windows 能靠独占打开排除并发写入者，而 Linux 的读租约和 macOS 的 flock 实测全都拦不住其他进程写入。'
developmentDate: '2026-11-23'
translationKey: linux-trash-posix-policy
sequence: 28
draft: false
---

讣告（Obituary）除了把到期文件移进自己的私有墓地，还允许用户配置系统回收站模式（`graveyard.mode = recycle`），以及给「下载」这类目录设一条文件夹策略——目录里新出现的文件到期自动清理。

11 月 23 日，我们把这两项能力推上了 Linux 和 macOS。Linux 回收站顺利跑通，macOS 与 Linux 也终于能给 `~/Downloads` 设文件夹策略了——但把策略放到 WSL 原生 `ext4` 上做真实到期验收时，一个早已关闭、完全安静的到期文件却没有被下葬，而是返回了一行刻意写死的拒绝：

```text
Action:retry; excluding concurrent writers is unavailable; watch entry retained
```

背后的原因直指操作系统底层的硬边界：**下葬前，我们必须确信此时没有别的程序正在往这个文件里写数据。Windows 靠独占共享模式能做到，Linux 和 macOS 实测都做不到。**

## Linux 回收站：严格按 freedesktop 规范，绝不退化成拷贝或永删

在 Windows 之外，Linux 现在同样支持 `graveyard.mode = recycle`，把到期或手动下葬的对象送进系统自带回收站，交给桌面环境自带工具还原。

为了在遵循 freedesktop Trash 规范的同时不丢掉讣告的崩溃安全底线，实现守住了四条规则：

- 真实内容进 `files/`，元数据写 `info/*.trashinfo`（权限 `0700`，原路径按规范做 URL 转义，删除时间戳取本地时间）。
- 用挂载 ID（mount ID）区分同一块设备上不同的绑定挂载；其他卷优先使用共享 `.Trash/<uid>`，不存在时回退私有 `.Trash-<uid>`。
- 先在桌面环境随时可能清空的 `files/` 之外暂存并核验身份，再用同卷、固定父目录的不覆盖改名发布，失败时同原语回滚。
- **任何失败都绝不跨卷复制，绝不退化成永久删除。**

### 独立客户端真机验收

在 WSL `/tmp` 隔离目录与独立 `XDG_DATA_HOME` 下，我们拿第三方的 `trash-cli 0.26.9.29` 做盲测：

- 对名字包含空格、`#` 和 `%` 的文件执行 `obit bury`，返回 `recycled`，`obit graveyard` 为空；`trash-list` 与 `trash-restore` 准确识别原路径，还原后 `cmp` 逐字节一致。
- 用 `unshare -Urnm` 挂出一块私有 `tmpfs` 新卷，验证 `.Trash-0/info/*.trashinfo` 正确写入相对路径并能还原通过。
- 修复绑定挂载跨设备报错（`invalid cross-device link`）后，同设备号绑定挂载在本挂载内建立 `.Trash-0` 并一致还原。
- 三条安全单测守住重名保留、回收站被符号链接重定向拒绝以及发布失败回滚；把回滚删掉的变异体（能正常编译）当场让测试报红。

需要明确一点：走系统回收站后不会生成讣告墓地条目，一旦清空系统回收站就无法再用 `obit resurrect` 找回。

<figure>
  <img src="../images/linux-trash-posix-policy/trash-and-leases.webp" alt="终端截图：验收记录摘录。Linux 回收站里 obit bury 输出 recycled，obit graveyard 说墓地是空的，trash-restore 还原后内容一致；文件夹策略到期时 Action:retry，提示无法排除并发写入者；Linux 的读租约在 46.7 秒后被另一个进程的写入打破；macOS 上持有 flock 时别的进程仍能写，F_SETLEASE 返回 EPERM" width="1600" height="790" loading="lazy" decoding="async">
  <figcaption>11 月 23 日验收记录摘录：上半是 Linux 回收站配合 trash-restore 逐字节还原；下半是文件夹策略触发并发写入排除拒绝，以及 Linux 读租约与 macOS flock/F_SETLEASE 的实测否证。</figcaption>
</figure>

## macOS 废纸篓暂不开放：文件进目录不等于 Finder 能「放回原处」

在 macOS 15.8.2 与 26.7.2 的一次性普通用户下，我们实测了 `/usr/bin/trash` 和直接 `mv`：两者都能把文件放进该用户的 `.Trash`，且对只读目录失败时保住原物。

但无头 CI 账号没有 Finder 图形会话。**文件躺在 `.Trash` 目录里，不代表 Finder 认得出它，更不代表右键「放回原处」能工作。** 在拿到真机确认前，我们拒绝拿手工 `mv` 冒充系统废纸篓，macOS 继续保持仅开放私有墓地。

## 文件夹策略落地 POSIX——以及为什么到期文件暂时原地不动

文件夹策略沿用现有的 `fsnotify`（非递归监听）加 5 分钟全量对账，不引入 macOS FSEvents、CGO 或新依赖，覆盖首次批准、子目录仅提议、跳过 `.crdownload` 下载临时文件以及禁止上层目录寿命连带埋掉策略目录本身。

验收还顺手抓到一个真实的入口缺陷：早先的 POSIX 用例刻意绕开了 `~/Downloads`（测的是 `Downloads/inbox`），换成真正的 `~/Downloads` 后竟报错 `it is or contains a protected folder`。复用现有的 `WatchAllowed` 放行策略登记、同时保持 `Guard.Check(downloads, true)` 继续拒绝误删之后，两头完美兼容。

### 真正卡住自动下葬的硬骨头：POSIX 排除不了并发写入者

在 Windows 上，下葬文件夹策略里的文件时，讣告可以先以**禁止其他进程写入**的共享模式打开句柄，确认没人正在写后再在同一句柄上原子改名。

要把同一条契约搬到 Linux 和 macOS，我们实测了内核提供的两种候选机制，全军覆没：

- **Linux 读租约（`F_SETLEASE` + `F_RDLCK`）**：普通用户申请租约并始终握住描述符，在默认 `lease-break-time=45` 的 WSL 上，另一个进程的写入只在 **46.7 秒**后就直接击穿租约成功落盘，`F_GETLEASE` 退回 `F_UNLCK`。我们绝不会要求修改全局 `sysctl`。
- **macOS 文件锁**：在 macOS 15.8.2 与 26.7.2 普通账号上，持有 `flock` 时其他进程照常写文件；尝试调用 Darwin 的 `F_SETLEASE` 直接返回 `EPERM`。

因此 `internal/winfs/watch_unix.go` 选择**有意拒绝并保留文件**，而不是在无法防并发写入的情况下偷偷把用户正在下载或编辑的文件移走（手动 `obit bury` 不受影响）。

这也直接催生了后续为 POSIX 单独设计的两档显式策略：默认到期后再静置 10 分钟、确认无进程持有打开描述符后再下葬，或者改走逐项人工批准——把 Windows 与 POSIX 的系统能力差异摊开讲清，绝不假装两边一模一样。
