---
title: 'Linux 和 macOS 的小窗口：没有 Mac，怎么在 CI 里验证菜单栏图标'
description: '手头没有实体 Mac，却要给 Linux 和 macOS 发布带托盘的桌面小窗口。这篇讲我们如何在 GitHub Actions 的 Linux Xvfb 私有显示环境与 macOS runner 上用前后对照证明菜单栏里真画出了墓碑图标，以及 1.6.0 发布后对真 DMG 验收时抓出的 macOS 15 闪退元凶——minos 26.0 与 Info.plist 12.0 错位。'
developmentDate: '2026-11-21'
translationKey: linux-mac-window
sequence: 21
draft: false
---

讣告（Obituary）的 Windows 桌面版已经稳定运行了一套「常驻托盘进程 `obitd` + Wails 日历小窗口」。等到 11 月 21 日准备在 `1.6.0` 里把这套桌面体验带到 Linux 和 macOS 时，我们面临一个很现实的工程难题：

**手头没有一台实体 Mac，全部打包与验收都只能跑在 GitHub Actions 的 macOS runner 上。怎么证明菜单栏里真的画出了那个墓碑图标？又怎么防止打出来的 DMG 在旧版 macOS 上直接打不开？**

从凌晨 3 点写下第一行 Linux 窗口代码，到下午 1 点 22 分发出 `1.6.0`，再到当晚 6 点 16 分紧急补发修掉 macOS 15 启动报错的 `1.6.1`，这十几个小时几乎都在围绕「拿硬证据验收无头桌面构建」打转。

## 复用同一套前端与双进程架构，把边界诚实写进预览标记

如果为三套系统各写一套原生界面，很快就会出现同一个设置在三个平台上表现各异的维护噩梦。我们决定沿用 Windows 的成功架构：**窗口和托盘仍是两个独立进程，共用 Wails v2、systray 和同一份 React 日历前端。**

发布切分为两项预览包（既有六个命令行归档保持不变）：

- **Linux**：面向 Ubuntu 24.04 `amd64` 的 `.deb` 包，即便桌面环境没有托盘宿主也能从应用列表打开小窗口。
- **macOS**：通用 DMG，内含同时支持 Intel 与 Apple 芯片的 `Obituary.app`；未经 Developer ID 签名公证，在文档里直接写清首次放行步骤。

## Linux：用私有 Xvfb 和会话总线在 CI 里跑完端到端桌面验收

为了在无头 CI 机器上真测桌面交互而不碰宿主显示器，我们写了独立验收脚本：拉起一个私有的 `Xvfb` 显示服务器、私有 D-Bus 会话总线和隔离用户目录，依次验证小窗口启动、托盘注册、复活条目和系统通知。

凌晨 3 点补齐了 Linux 托盘、XDG 开机自启、隐藏 Windows 专属设置项，并确保在没有托盘宿主的极简桌面里进程不会异常退出；清晨 5 点 49 分，`.deb` 打包与校验流程合进主线。

<figure>
  <img src="../images/linux-mac-window/linux-window.webp" alt="Linux 上小窗口的截图：日历外观的即将到期页，一个名为 calendar-note 的条目落在明天那一列，顶部有即将到期、墓地、待你决定、设置和日志五个页签，界面是英文" width="1040" height="700" loading="lazy" decoding="async">
  <figcaption>在 Linux 私有 Xvfb 显示环境中运行的小窗口：复用与 Windows 完全一致的 React 日历前端。</figcaption>
</figure>

## macOS：没有 Mac，靠同一区域前后对照证明菜单栏图标真的出现了

上午 7 点 47 分提交首批 macOS app 与托盘代码后，连续十几个提交都在打通 CI 里的原生打包细节：链接 `UniformTypeIdentifiers`、从 `.app` 父目录打包、按包目录核对校验和、运行 `plutil`、`lipo`、ad-hoc `codesign`、`hdiutil` 和 `--smoke` 冒烟测试。

验收菜单栏图标时我们给自己定了一条铁规矩：**进程活着、日志打印 `ready`、甚至孤零零裁一张图标截图，都不足以证明用户真在菜单栏里看到了它。**

唯一站得住脚的做法是同位置前后对照：

1. 在原生 macOS runner 上完成包结构、双架构、签名与启动检查。
2. 先停掉所有托盘进程，截取右上角菜单栏固定坐标区域（确认没有墓碑图标）。
3. 重新启动托盘进程，对完全相同的坐标区域再截一张图，并同时保留前后的 readiness 信号与进程列表。

**最终对照图清晰显示：停掉进程时搜索图标左侧空空如也，重启之后墓碑图标准时出现。**

<figure>
  <img src="../images/linux-mac-window/mac-menubar-ab.webp" alt="macOS 菜单栏同一块区域的前后对比：上面一条没有讣告图标，只有搜索和控制中心图标和时间 4:24；下面一条在搜索图标左边多出一个黑色的墓碑图标，时间 4:25" width="1260" height="200" loading="lazy" decoding="async">
  <figcaption>macOS runner 同一菜单栏区域的前后对照：上方为停掉所有托盘进程后，下方为重启后，搜索图标左侧出现黑色墓碑。</figcaption>
</figure>

<figure>
  <img src="../images/linux-mac-window/mac-window.webp" alt="macOS 上小窗口的截图：日历外观的即将到期页，一个名为 macos-example.txt 的条目落在 11 月 28 日那一列，窗口下面是 macOS 的 Dock，界面是英文" width="1024" height="768" loading="lazy" decoding="async">
  <figcaption>同一轮 CI 图形会话里截取的 macOS 桌面日历小窗口。</figcaption>
</figure>

我们也明确划清 CI 图形会话的边界：它能证明打包与渲染成立，但替代不了真机上的 Gatekeeper 首次放行、深浅色切换、登录自启、通知授权弹窗与卸载复测——这些单列成真机验收清单。

## 发布后拿真 DMG 验收：macOS 15 全线报 `-10825` 打不开

`1.6.0` 中午发布后，下午我们没有从分支重编，而是直接下载 GitHub Release 上那个正式 DMG 文件，不清除隔离属性、不关 Gatekeeper，在 Apple 芯片与 Intel、macOS 15 与 macOS 26 上真跑了一遍安装验收。

- **macOS 26 全部过关**：从 `/Applications` 冷启动、重复打开单实例、托盘菜单打开有数据的日历窗口、卸载 app 后账本和墓地 SHA-256 逐字节一致。
- **macOS 15 两台机器当场翻车**：校验 DMG、拖进 `/Applications`、执行 `open` 后，系统直接返回错误 **`-10825`**，窗口压根弹不出来。

对 app 包内每个二进制跑了一遍 `vtool -show-build`，真相立刻水落石出：

**构建脚本忘了给 GUI 与托盘进程设置部署目标——`Info.plist` 里声明最低支持 macOS `12.0`，但编译出来的两个桌面二进制实际把最低系统版本写成了 `26.0`！**

| 包内可执行文件 | 实际 `minos` 最低系统版本 | 构建 SDK |
|---|---|---|
| `obit-gui`（双架构切片） | **26.0** | 26.5 |
| `obitd`（双架构切片） | **26.0** | 26.5 |
| 命令行 `obit` | 12.0 | — |
| `Info.plist` `LSMinimumSystemVersion` | 12.0 | — |

<figure>
  <img src="../images/linux-mac-window/minos-log.webp" alt="终端截图：CI 会话日志的摘录，macOS 15 上 open 返回错误 -10825；在 macOS 26 的同一个 DMG 里，Info.plist 的 LSMinimumSystemVersion 是 12.0，命令行 obit 两个架构的 minos 都是 12.0，而 obit-gui 两个架构的 minos 是 26.0、sdk 是 26.5" width="1600" height="739" loading="lazy" decoding="async">
  <figcaption>CI 验收原始日志摘录：macOS 15 返回 -10825；vtool 揭露 obit-gui 的 minos 竟是 26.0，与 Info.plist 声明的 12.0 矛盾。</figcaption>
</figure>

同一轮验收还顺带挖出了另外五处真缺陷：

- 首次打开 `.app` 后菜单栏没自动出图标，必须手动运行包内 `obitd --tray` 才出现。
- 空日历提示语硬编码了 Windows 资源管理器右键菜单。
- **幽灵点击**：刷新「最近下葬」菜单列表移除旧菜单项时，被移除的行可能被误判成点击事件，意外复活用户没选中的条目。
- 托盘通知在 runner 上缺少独立通知身份，文档也缺移除 DMG 后保留数据的确切路径。
- 登录自启 LaunchAgent 与 arm64 卸载保留样本在 CI 环境下需补真机核对。

<figure>
  <img src="../images/linux-mac-window/mac-tray-menu.webp" alt="macOS 菜单栏里讣告图标展开的菜单：Open Obituary、下一个 24 小时 0 个要埋 2 个在墓地、Recently buried、Expiring soon、Pause、Open data directory 和 Quit" width="464" height="260" loading="lazy" decoding="async">
  <figcaption>macOS 26 验收时展开的菜单栏托盘菜单。</figcaption>
</figure>

## 当晚 1.6.1 补发：8 个跨版本跨架构作业全部转绿

我们先在 `1.6.0` 的发布说明里如实标出 macOS 15 已知问题，随后在下午 4 点 16 分合入整套修复：

- CI 强制锁定 macOS 部署目标为 `12.0`，并在发布前校验同一份候选 DMG 的 `vtool` 元数据。
- 首次打开窗口时自动拉起常驻托盘进程，并为菜单栏辅助进程分配独立通知身份。
- 三平台统一修复托盘菜单刷新时的幽灵点击误复活问题。
- 文档补齐卸载保留路径与发版前 DMG 校验项。

**傍晚 6 点 16 分 `1.6.1` 正式发布。** 无论发版前的候选 DMG 还是发版后直接下载的正式 Release DMG，在 macOS 15 与 macOS 26、Apple 芯片与 Intel 的 Gatekeeper 与桌面共 **8 个验收作业里全部通过**，macOS 15 上曾经致命的 `-10825` 彻底消失。至于浏览器下载后的 Gatekeeper 手动放行、真实开关登录自启、系统通知弹窗与 Apple 芯片实机保留复测四项，则继续按真机清单跟进。
