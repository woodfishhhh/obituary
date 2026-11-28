---
title: 'macOS 和 Linux：没有按句柄改名，怎么办'
description: 'Windows 下葬能在同一个打开的句柄上核对身份并原子改名，但 macOS 和 Linux 的 rename 系统调用只认父目录和名字，而且 POSIX 删文件再重建还会复用同一个 inode。这篇讲我们为什么从最初拒绝支持，改成「先不覆盖移动、再核对、不对就回滚」，如何靠文件句柄哈希加创建时间挡住 inode 复用，以及把全套测试搬上双平台 CI 挖出的真实缺陷。'
developmentDate: '2026-11-12'
translationKey: macos-linux-move
sequence: 13
draft: false
---

讣告（Obituary）把到期文件移进私有墓地时，在 Windows 上有一道极硬的防线：先打开文件句柄，核对卷序列号与 128 位文件 ID，再**直接在同一个打开的句柄上改名**。从核对到移走，编辑器压根没有空档把路径换成一个同名新文件。

等到把这套能力搬上 macOS 和 Linux 时，我们迎头撞上了操作系统的底层差异：

**POSIX 没有按打开的文件描述符改名的系统调用。无论是 `rename`、Linux 的 `renameat2` 还是 macOS 的 `renameatx_np`，全都只认「父目录描述符 + 文件名」。** 核对完身份、调用改名前的几微秒里，只要外部进程恰好换上了一个新文件，按名字改名就会把新文件移进墓地。

## 先守底线：宁可返回「暂不支持」，也不放水

11 月 10 日初版跨平台评估时，我们拒绝放宽「核对后原子移动」的承诺：做不到单句柄改名的平台，下葬、复活和回收站一律直接返回不支持，保留记录不动。

我们也推演过一个看似聪明的 Linux 变通：先经 `/proc/self/fd` 把已核对的 inode 硬链接进墓地，再按名字移除源路径、核对不对就放回。这套招数虽然能把普通文件的窗口压得很小，对目录却完全无能为力。因此被否决了。

代价同样赤裸：**在 macOS 和 Linux 上，用户只能登记、列表和用 hook，最核心的到期下葬与复活彻底不可用。**

## 两天后转向务实：先不覆盖移动，再核对，不对就回滚

面对大量使用 macOS 和 Linux 终端的开发者，让核心功能长期不可用并不现实。11 月 12 日，我们把 POSIX 的下葬协议改写成了「先移、再核对、不符即安全撤回」的五步流程：

1. 先固定源和目标的父目录描述符，使用绝不覆盖的原子改名移动对象：Linux 调 `renameat2(RENAME_NOREPLACE)`，macOS 调 `renameatx_np(RENAME_EXCL)`。
2. 移动前另外通过 `openat` 把源对象固定成一个打开的描述符（Linux 用 `O_PATH`，macOS 用 `O_EVTONLY`）并全程持有，确保移动途中原 inode 绝不会被内核释放复用。
3. 移进坟墓后，立刻在新位置核对设备号、inode、文件类型与链接数。
4. 一旦身份不符，立刻用同样的不覆盖改名放回原处，并返回可重试错误。
5. 如果原路径在这瞬间又被别的程序占了、放不回去，就把该对象留在墓地里并打上「身份不符」冻结标记——**永久禁止自动火化**，由 `obit graveyard` 和 `obit doctor` 明确提示路径交给人手工核对。

这套保证比 Windows 弱的那一截，我们在架构文档里直白写明：极端并发下若文件恰好在核对后被替换，新文件会被短暂移走再放回，或被冻结保存在墓地等待人工处理，**但绝不会被覆盖或误删。**

### 连 `RENAME_NOREPLACE` 都不支持的文件系统，直接拒绝

在 WSL Ubuntu 里对两种文件系统跑了同一条不覆盖改名测试：

- 在原生 `ext4` 上，目标不存在则成功，目标已存在则准确返回 `EEXIST`。
- 在 `/mnt/c`（Windows 磁盘经 9p 挂载进 WSL）上，哪怕目标压根不存在，内核也直接返回 `EINVAL`（无效参数）。

碰到不支持不覆盖改名的文件系统，讣告直接返回不支持，绝不退回可能静默覆盖文件的普通 `rename`。

<figure>
  <img src="../images/macos-linux-move/renameat2.webp" alt="终端截图：在 WSL 里对 ext4 和 9p 文件系统各调用一次 renameat2 的 RENAME_NOREPLACE，ext4 上目标存在时报文件已存在、目标不存在时成功，9p 的 /mnt/c 上目标不存在时返回无效参数" width="1600" height="372" loading="lazy" decoding="async">
  <figcaption>WSL 中实测 renameat2(RENAME_NOREPLACE)：ext4 语义完整，9p 挂载的 /mnt/c 直接返回无效参数，讣告在此类位置拒绝下葬。</figcaption>
</figure>

## 第二个 POSIX 陷阱：删掉重建的文件拿到了一模一样的 inode

下葬打通当晚，我们又迎头撞上了 POSIX 身份校验的第二个暗礁：

**在 Linux 上删掉一个文件、紧接着在同路径新建一个文件，新文件极容易分到完全相同的 inode 编号。** 只凭「设备号 + inode」认人，几天前登记的旧倒计时就会把刚写的新文件错当成旧文件埋掉。

当天傍晚的修复往文件 ID 的高 8 字节嵌进了创建代际标识：

- **Linux**：取内核导出文件句柄（内置 inode generation）的哈希，结合 `statx` 提供的创建时间。
- **macOS**：取文件系统记录的创建时间（btime）。
- 拿不到可信代际标识的文件系统（如未开启 `nfs_export` 的容器 `overlayfs`），直接拒绝登记定时寿命；显式执行的立即 `obit bury` 仍可使用，因为它全程固定了源描述符。
- 旧账本里只存了裸 inode 的历史条目到期时原地保留，`list` 和 `doctor` 会提醒重新 `obit mark`。

下面是在 WSL 原生 `ext4` 上实跑 Linux 版的复现结果：给 `a.txt` 设 6 秒寿命后立刻删除并新建同名文件，两次 `stat` 打印出的 inode 都是 `703107`；到期清理果断识破新旧不同，保留新文件 `new`，墓地保持为空。

<figure>
  <img src="../images/macos-linux-move/inode-reuse.webp" alt="终端截图：在 Linux 上给 a.txt 登记 6 秒寿命，删除后重建，两次 stat 的 inode 编号都是 703107，到期清理报告保留条目、稍后重试，a.txt 的内容仍是 new，墓地是空的" width="1600" height="587" loading="lazy" decoding="async">
  <figcaption>WSL ext4 上实跑 Linux 版复现 inode 复用：两次 stat 拿到相同的 inode 703107，到期清理识破身份变化，保住了新文件内容。</figcaption>
</figure>

## 全套测试搬上 Linux 与 macOS CI，当天挖出四处真缺陷

当晚近九点，全量测试与原生安全变异套件正式在 Linux（含 `-race` 数据竞争检测）和 macOS CI 跑通。原本依赖 Windows 盘符、junction 和快捷方式的测试夹具全部改成跨平台抽象，Windows 专属特性在 POSIX 上附带原因跳过，POSIX 缺失能力（如整卷按 inode 扫描）则明确断言保守行为。

把测试真跑在双平台上，立刻揪出了四处藏在编译通过背后的真问题（且零影响 Windows）：

- 删除护栏把所有 POSIX 当前目录都误当成 WSL 互操作路径，导致原生 Linux 和 macOS 终端里的删除命令漏拦。
- 卸载流程改走 `obitd` 并跳过 Windows 专属的 `Run` 键、资源管理器与右键菜单。
- 登记与观察查重改成扫描已知跟踪路径，不再因缺少整卷 ID 反查而失败。
- 文件名带冒号的对象恢复了正常复活；首轮 macOS CI 还顺手扫清了 APFS 大小写不敏感、`~/Library/Application Support` 路径以及 `/var` 符号链接解析差异。

**11 月 13 日中午 12 点 17 分，支持三平台的 1.1.0 正式发布**：macOS 接入 `launchd` 与 Homebrew Cask，Linux 接入 `systemd` 用户定时器，两平台同步提供强制校验 SHA-256 的安装脚本与完整的终端删除护栏。
