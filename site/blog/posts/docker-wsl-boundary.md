---
title: '容器写入层和 WSL 挂载盘：为什么拒绝登记，提示又怎么写'
description: '讣告靠文件的持久身份防止「删掉重建的同名文件被误埋」，但 Docker 容器可写层（overlayfs）和 WSL 的 /mnt/c（9p DrvFS）都给不出可靠的持久身份或安全改名保证。这篇讲我们在真机上核验这两个存储边界时发现的报错陷阱，为什么按设备号加 mountinfo 识别 DrvFS、绝不靠 /mnt/ 前缀猜，以及初版放错位置误拦合法命令的教训。'
developmentDate: '2026-11-23'
translationKey: docker-wsl-boundary
sequence: 27
draft: false
---

讣告（Obituary）为临时文件设定寿命时，最根本的安全前提是「**按文件持久身份认人，绝不按路径字符串认人**」。如果一个带倒计时的文件被用户删掉，随后又在同路径新建了一个同名新文件，旧倒计时绝不能把新文件误埋进墓地。

在 Windows NTFS 上，我们依赖卷序列号加 128 位文件 ID。但到了 Linux 与 macOS，光靠 `(设备号, inode)` 并不安全——POSIX 文件删掉重建后极容易复用一模一样的 inode，所以讣告要求 POSIX 文件系统必须同时提供可信的创建时间或代际号（generation）。

11 月 23 日，我们在真机环境里实测了开发者最常碰到的两处特殊存储：**Docker 容器自己的可写层（`overlayfs`）**，以及 **WSL 里挂载的 Windows 磁盘（`/mnt/c`，9p DrvFS）**。

**在这两类给不出可靠身份与原子改名保证的存储上，讣告明确拒绝登记、保持文件原地不动，并给出可直接照做的替代路径。**

## Docker 容器可写层：拒绝定寿命，但绑定挂载原生磁盘一切正常

容器默认的可写层通常是 `overlayfs`，拿不到持久创建时间或代际号。

我们在本地从 `ubuntu:24.04` 起了一个无网络、普通用户、零额外权限的隔离容器（`docker run --rm --network none`），先用 `stat -f` 确认 `/tmp` 是 `overlayfs`，随后实测：

- 执行 `obit mark /tmp/weak 1d`：直接返回非零错误 `POSIX identity lacks a persistent creation time/generation`，回读原文件毫发无损，`obit list --json` 为 `[]`，墓地为空——**登记失败绝不悄悄退化成移动。**
- 单独执行显式 `obit bury weak`：因为立即下葬全程固定了打开的文件描述符，文件会移进墓地，但命令会明确警示 `preserve the grave and recover it manually`，紧接着执行 `obit resurrect 1` 被拒绝。因此这类写入层上的手动下葬只能手工取回，绝不能宣传成「自动可复活」。
- **换成原生文件系统挂载立刻恢复正常**：在同一个容器里把 WSL 原生 `ext4` 目录绑定挂载到 `/work`（数据目录也在其中），`mark bind 1d`、`bury bind`、`resurrect 1` 连续畅通，下葬后源路径消失，复活后原字节一模一样。

<figure>
  <img src="../images/docker-wsl-boundary/boundaries.webp" alt="终端截图：验收记录摘录。Docker 容器的写入层上 obit mark 返回非零并报缺少持久的创建时间，list 是空的，obit bury 提示要手动取回，obit resurrect 被拒绝；绑定挂载进来的目录 mark、bury、resurrect 依次成功；WSL 的 /mnt/c 上 mark 和 bury 都返回非零，提示改用讣告的 Windows 版" width="1600" height="870" loading="lazy" decoding="async">
  <figcaption>真机验收记录摘录：Docker overlayfs 可写层拒绝 mark、绑定挂载 ext4 全链路正常、WSL DrvFS 明确拒绝并指引改用 Windows 版。</figcaption>
</figure>

## WSL 的 Windows 挂载盘：把看不懂的 `EINVAL` 变成一句清晰的交接

在 WSL 里访问 `/mnt/c` 这类 Windows 磁盘时，`findmnt` 显示它本质上是一个带 `aname=drvfs` 选项的 `9p` 挂载。

旧版 Linux 讣告在这里给出了极其分裂的报错：执行 `obit mark` 失败，却顺口建议用户改用 `obit bury`；用户老实照敲 `obit bury`，又因为 DrvFS 不支持不覆盖改名 `renameat2(RENAME_NOREPLACE)`，直接撞出一句让人一头雾水的 `retry ... nothing was overwritten (invalid argument)`。

修改后，Linux 版讣告在这类路径上不再含糊，无论 `mark` 还是 `bury` 一律拒绝并直指正确入口：

```text
WSL DrvFS: use the Windows edition of Obituary for this path
```

我们用双账本交叉验证了两边绝不会打架：Windows 版把测试文件登记成 `#2`；Linux 进程在独立挂载命名空间里把同一 Windows 目录挂成 `/mnt/c`，执行 `mark` 和 `bury` 全部拒绝并返回上述提示，Linux 侧账本与墓地保持空白；随后 Windows 版顺利完成下葬与复活，7 字节内容原样保留。**两本账本井水不犯河水，彻底杜绝各管一半。**

## 怎么识别 DrvFS——以及第一版放错位置的坑

检测逻辑落在 Linux 文件操作入口，但我们**坚决拒绝用「路径是否以 `/mnt/` 开头」来猜**：DrvFS 可以被管理员挂在任何目录，也可以被重新绑定挂载到别处；按前缀猜既会漏掉别名挂载，也会误杀其他合法的 9p 共享。

正确的判法查内核真实挂载表：先取目标文件所在设备的主次设备号，再到 `/proc/self/mountinfo` 里匹配对应的 `9p` 挂载项，确认挂载选项包含 `aname=drvfs` 才拒绝。

### 初版陷阱：把检查放进通用路径解析，误杀了原生 `/tmp` 文件

第一版实现随手把 DrvFS 检测写进了通用路径解析里。测试立刻暴露出副作用：**当用户的当前工作目录位于 `/mnt/c` 上的某个项目，却只是想用 Linux 版 `obit mark /tmp/scratch.log 1d` 管理原生 Linux 临时文件时，合法命令竟因为查找项目上下文经过了 DrvFS 而被误拒！**

最终版本把 DrvFS 判定严格收窄在 `Guard` 对**受管目标路径**的校验里，项目目录查找彻底不受影响——在 DrvFS 项目目录里操作原生 `/tmp` 文件流畅通过，同时操作 DrvFS 文件精确拒绝。配套测试 `TestDrvFSOwnershipAppliesOnlyToManagedPaths` 与 `Test9pDeviceOwnership` 覆盖了别名挂载、普通 9p 与未知设备，把最终守卫删掉后测试立刻以 `missing Windows handoff: <nil>` 精准报红。

修复于 11 月 23 日 15:11 合入主线，十种语言的用户文档同步写明 WSL 原生路径与 Docker 卷/绑定挂载建议（WSL1、显式开启导出的特殊 overlayfs 与任意第三方卷驱动留作未测范围）。
