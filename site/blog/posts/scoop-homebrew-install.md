---
title: 'Scoop 和 Homebrew 的真装验收：卸载时才暴露的两个问题'
description: '包管理器清单语法全对，不代表用户装得上、卸得掉。11 月 22 日我们用真实的 Scoop 和 Homebrew 客户端把刚发布的 1.6.2 完整走了一遍安装、下葬、复活到卸载，结果第一轮两个渠道全挂在卸载和信任校验上——这篇复盘这两个只会在真实客户端里冒出来的问题和根治修法。'
developmentDate: '2026-11-22'
translationKey: scoop-homebrew-install
sequence: 24
draft: false
---

给命令行工具写完 Scoop JSON 清单和 Homebrew Ruby Cask，过完静态语法检查、打上标签发完版，很容易产生一种「安装渠道已经稳了」的错觉。

11 月 22 日，我们不再只看静态清单，而是专门拉起一次性 GitHub runner，用真实的 Scoop 和 Homebrew 客户端把已发布的讣告（Obituary）`1.6.2` 从头到尾真装了一遍：安装、登记寿命、下葬进墓地、复活校验逐字节一致、再让包管理器把软件卸载干净、核对用户的账本和非空墓地丝毫无损。

**第一次跑这套真装验收，Windows 的 Scoop 和 macOS 的 Homebrew 双双失败了。**

## 真装验收怎么跑：三条独立流水线

每次发完正式版、两个渠道索引同步后，我们手动触发 `channel-acceptance.yml`，在全新机器上跑完三个作业：

| 验收作业 | 运行系统 | 卸载路径覆盖 |
|---|---|---|
| Scoop（文档推荐路径） | Windows | 先 `obit uninstall --yes` 再 `scoop uninstall obituary`，进程经 `current` 符号链接启动 |
| Scoop（直接卸载路径） | Windows | 直接执行 `scoop uninstall obituary`，进程从带版本号的目录启动 |
| Homebrew | macOS 15 | 启动 `launchd` 用户代理 → `obit uninstall --yes` → `brew uninstall --cask obituary` |

三条作业严格执行同一份闭环验证：

1. 先核对渠道索引里的版本号与目标发布版一致。
2. 用真实包管理器安装，验证 `obit --version` 与 `obitd --help`。
3. 对样本文件执行登记、列表、下葬和复活，用 `cmp` 校验复活内容逐字节相同。
4. 再次下葬一份文件，确保墓地非空，同时保持后台常驻进程 `obitd`（Windows 另含小窗口）在运行。
5. 执行卸载，断言 `obit` 和 `obitd` 已彻底从 `PATH` 消失，**且隔离目录里的 `store.json` 与非空墓地与卸载前逐字节一致。**

## 坑一（Windows）：常驻后台进程还在跑，Scoop 直接拒绝卸载

第一轮运行里，文档推荐路径没问题，直接 `scoop uninstall obituary` 却当场报错退出：

**Scoop 打印「仍有 obituary 的实例在运行」，进程表里赫然挂着 `obitd`，直接拒绝继续卸载。**

<figure>
  <img src="../images/scoop-homebrew-install/scoop-fail.webp" alt="终端截图：第一次渠道验收运行里 Scoop 作业的卸载步骤，Scoop 输出 Uninstalling obituary 1.6.2，随后报错说仍有 obituary 的实例在运行，请关闭后重试，进程表里是一个叫 obitd 的进程，步骤以退出码 1 结束" width="1600" height="524" loading="lazy" decoding="async">
  <figcaption>首次真装验收的原始日志：下葬与复活完成后常驻进程 obitd 仍在运行，Scoop 拒绝直接卸载并报退出码 1。</figcaption>
</figure>

这正是真实用户一定会撞上的死胡同——装好讣告用上几天，托盘进程 `obitd` 一直在后台静默守着到期文件，这时用户想用 `scoop uninstall obituary` 卸载，立刻被拦在门外。

我们最先试过在验收脚本卸载前补一句 `obit daemon stop`，跑完确实全绿。但立刻反应过来这是掩耳盗铃：**脚本替用户绕过去了，真实用户照样卸不掉。**

正确的修法是从根上改 `packaging/scoop/obituary.json`，加上 `pre_uninstall` 卸载前钩子：

- 先静默调用 `obit.exe daemon stop`，让后台进程优雅退出。
- 再扫描残留的 `obitd` 与 `obit-gui` 进程，**严格只结束可执行路径落在当前版本目录或 `current` 目录下的进程**（绝不误杀用户其他目录里的同名进程），等待最多 5 秒，若仍未退出则输出清晰警告。

正因为 Scoop 下进程可能经 `current` 链接启动，也可能从具体版本号目录启动，验收特意保留了两条路径同时校验。唯一局限是已按旧清单装好 `1.6.2` 的存量用户不会自动获得这个钩子，新安装及后续全部版本都会自带。

<figure>
  <img src="../images/scoop-homebrew-install/scoop-hook.webp" alt="终端截图：packaging/scoop/obituary.json 里新加的 pre_uninstall 钩子，先静默运行 obit.exe daemon stop，再遍历 obitd 和 obit-gui 进程，路径落在版本目录或 current 目录下的就结束它，等待 5 秒，失败时给出警告" width="1600" height="668" loading="lazy" decoding="async">
  <figcaption>合入 Scoop 清单的 pre_uninstall 钩子：优雅停止后台后，仅清理路径归属于本次安装的 obitd 与 obit-gui 进程。</figcaption>
</figure>

## 坑二（macOS）：新版 Homebrew 拒绝在信任前加载第三方 tap

同一轮验收里，Homebrew 作业刚走到「读索引核对版本」就停了：报错 `Refusing to load cask ... from untrusted tap ...`，要求先执行 `brew trust`。

查明原因后反而松了一口气：我们的安装文档写的是带 tap 名的完整命令：

```bash
brew install --cask <tap>/obituary
```

真实用户执行完整命令安装时，Homebrew 会自动信任该 tap；验收脚本之所以撞枪口，是因为它在安装**之前**先调了一次 `brew info` 去加载未信任 tap 里的 Ruby 配方。

因此 Cask 和文档一行都不用改，只需把验收脚本的安装前检查改为直接 `git show HEAD:Casks/obituary.rb` 读取配方原文，装完后再用 `brew info` 校验版本。macOS 卸载段同步拉满真实度：先 `obit daemon enable` 装上 `launchd` 代理并用 `launchctl kickstart` 真正拉起，再 `obit uninstall --yes` 验证 plist 与服务双双清除（`launchctl print` 返回 `113`），最后 `brew uninstall --cask obituary` 确认进程清零。

## 复测结果：全绿通过，用户数据逐字节完整

两处修完后复跑，`1.6.2`（以及次日发布的 `1.7.0`）在 Scoop（Windows x64）与 Homebrew（macOS arm64）的三项作业全部绿灯：命令全部从 `PATH` 干净退场，账本与非空墓地字节一模一样。唯一留给后续补测的是 Windows arm64、Intel Mac、DMG 与个人电脑上的首次 Gatekeeper 放行。
