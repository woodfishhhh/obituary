---
title: '走出文件之后：为什么我们拒绝自动删 WSL 和镜像，却用 os.Root 锁死了 Docker 卷墓地'
description: '当讣告从普通文件走向 Docker 容器、本地卷、镜像和 WSL 发行版时，最危险的诱惑就是「全都能自动清理」。11 月 25 到 28 日，我们用四条准入铁律拦下了自动删 WSL 与镜像的冲动，打了三轮 Windows cmd /c 引号攻防封死 wsl --unregister，用 Go os.Root 锁死了 Docker 卷墓地的路径隔离，并落地了零循环依赖的 extres.Provider 契约。'
developmentDate: '2026-11-28'
translationKey: beyond-files-docker-wsl-extres
sequence: 34
draft: false
---

讣告（Obituary）最初只给本地文件和文件夹设定寿命，到期移进可复活墓地。但在日常开发机上，真正动辄吞掉几十 GB 磁盘的，往往是 **Docker 容器、本地卷、镜像、构建缓存和 WSL 发行版**。

把自动清理往「文件之外」推进时，最容易踩空的一步就是把任何占空间的对象都塞进自动下葬流程。一旦碰到无法无损复活的对象，自动清理就变成了定时炸弹。

11 月 25 到 28 日，我们围绕外部资源一口气做了四件事：立下四条不可妥协的准入红线、给 Docker 容器补上真引擎 E2E 与 `StartedAt` 漂移保护、在 Windows `cmd /c` 引号迷宫里打三轮攻防拦住 `wsl --unregister`，并用 Go 的 `os.Root` 彻底锁死了 Docker 卷墓地，最终收口到零外部依赖的 `extres.Provider` 抽象。

<figure>
  <img src="../images/beyond-files-docker-wsl-extres/admission-and-osroot.zh.webp" alt="系统架构图：上半展示外部资源四条准入铁律下的三档边界（Docker 容器与未来 Podman 允许自动生命周期、Docker 本地卷与 Compose 显式加护栏、WSL 发行版与镜像等严禁自动删除）；下半展示 volume_archive.go 的 os.Root 三跳路径隔离与零依赖 extres.Provider 契约" width="1600" height="1976" loading="lazy" decoding="async">
  <figcaption>外部资源准入三档边界（上），以及 Docker 卷墓地的 os.Root 三跳隔离与 extres.Provider 统一契约（下）。</figcaption>
</figure>

## 四条准入铁律：为什么 WSL 发行版和 Docker 镜像严禁自动删除

任何文件之外的对象，想要进入讣告的自动下葬与火化流程，必须同时通过四道门：**可核对的不可变身份、可靠的无覆盖恢复闭环、失败后证明原物完好，以及不碰宿主机状态的隔离自动化测试。**

拿这四把尺子一量，答案毫无含糊：

- **Docker 容器通过**：完整 64 位 ID + 固定 `DaemonID` + 创建时间构成不可变身份；到期 `docker stop` 保留可写层、复活 `docker start`、期满后无 `-v`/`-f` 才 `docker rm`。11 月 25 日我们还补上了一条关键的 `StartedAt` 漂移保护（[`2bfbba6`](https://github.com/woodfishhhh/obituary/commit/2bfbba6)）：**过去如果容器在下葬保留期内被人手动 `docker start` 过、随后又手动停掉，到期检查光看 `Running=false` 仍会把它误删；现在下葬时记下当次运行的 `StartedAt`，一旦发现时间变新就判定已被人重新接管、按复活保留。** 11 月 27 日，我们在真机 Docker Engine `29.10.0` 和 CI 上补齐了 5 组真引擎 E2E 契约测试（`TestDockerContainerRealEngine`，[`4744adf`](https://github.com/woodfishhhh/obituary/commit/4744adf)、[`9185071`](https://github.com/woodfishhhh/obituary/commit/9185071)），端到端验证会话归属、`AutoRemove` 拒绝、手动提前下葬 `ReasonBury`、`StartedAt` 漂移、同名替换与火化保卷保镜像。后续计划引入的第一个非 Docker 提供者也锁定在同构的 **Podman 独立非 Pod 容器**。
- **Docker 本地卷仅显式 + 护栏**：必须用户显式传 `--docker-volume` 才登记，归档通过固定摘要 `debian` 只读无网容器打包并校验 SHA-256 与事件流，复活绝不覆盖同名卷。
- **Docker 镜像、构建缓存、VHDX、本地 VM 与 k8s 严禁自动删除**：本地 `docker build` 产物或私有库失效 tag 根本没有轻量无损离线恢复闭环，只做只读诊断、手册引导与 `docker system prune --volumes` 删除护栏。
- **WSL 发行版严禁自动下葬和自动注销**：表面上 WSL 有 `wsl --export` 和 `wsl --import`，实测却远不是无损恢复——**`wsl --import` 会生成全新 GUID、丢失原有 `DefaultUid`、Microsoft Store 包关联和 Windows Terminal 配置，动辄几十 GB 的导出还极易写爆系统盘；而且任何真跑 WSL 的自动化测试都会改写宿主机真实的 `HKCU\...\Lxss` 注册表，直接违背隔离红线。**

## 拦住 `wsl --unregister`：三轮审查与 Windows `cmd /c` 规则 2 的攻防实战

既然绝不自动删 WSL，保护用户和防 agent 手滑的正确手段就是把 `wsl --unregister` 接进删除护栏——纯静态语法解析（零外部进程、零注册表读取），一旦识破直接拒绝，并提示先手工执行 `wsl --export <distro> <backup.tar>` 备份（发行版名严格匹配 `^[a-zA-Z0-9][a-zA-Z0-9_.-]*$` 且 ≤ 128 字符，否则退回安全占位符 `<distro>`；遇到 `--`、`-e`、`--exec` 立刻停止选项解析，确保 `wsl -d Ubuntu -- echo --unregister` 零误报）。

看起来直观的需求，却在连续三轮只读代码审查里演变成了一场硬核的 Windows shell 解析攻防（[`c4604c5`](https://github.com/woodfishhhh/obituary/commit/c4604c5)、[`36b8a43`](https://github.com/woodfishhhh/obituary/commit/36b8a43)、[`8b22ca5`](https://github.com/woodfishhhh/obituary/commit/8b22ca5)），接连堵死了四处凶险绕过与隐患：

1. **PowerShell 嵌套包装的 `128×` 指数放大**：初版 `psCommandTailWSLDeletion` 对同一段剩余参数同时递归调两条路径，8 层嵌套 `powershell -c` 就触发 **`2^7` 级爆炸（实测内存分配放大 63.1 倍）**。消除双重递归后压缩回严格线性 `O(depth · N)`，回归测试 `TestWSLWrapperDeepNestingLinear` 0.02 秒通过。
2. **Windows `cmd.exe /c` 规则 2 的尾随重定向绕过**：Windows `cmd /c` 有一条著名的剥引号规则——只要命令串以 `"` 开头，就会剥掉**第一个和最后一个** `"`，并原样保留最后一个引号之后的文本。我们第二版只检查了「首尾字符都是 `"`」，结果审查员构造出 `cmd /c "wsl --unregister Ubuntu" 2>&1`、`> nul` 和 `""C:\Program Files\WSL\wsl.exe" --unregister Ubuntu" 2>&1` 当场绕过！第三版改为定位最后一个 `"`，拼出 `trimmed[1:last] + trimmed[last+1:]` 再扫一遍，彻底堵死尾随重定向与链式拼接，同时保住 `echo "a && wsl --unregister Ubuntu"` 零误报。
3. **空白分隔的 `@` 与粘连开关**：在 CMD 里，`@wsl`、`@ wsl --unregister Ubuntu`（`@` 后带空格或制表符）、`@ @ cmd /c "..."`、以及无空格粘连的 `/c"wsl..."`、`/cwsl` 全部合法可执行。我们在 `internal/guardrm/wsl.go` 新增 `cmdStripAtWords` 和 `splitCmdExecFlag` 统一处理，并特意把 `strings.ToLower` 换成 `strings.EqualFold`，避免 Unicode 开尔文符号 `K` 引发 UTF-8 字节截断。
4. **两条新编译级变异锁死不变量**：新增 `detect-wsl-unregister` 与 `hook-wsl-unregister-guidance` 变异锚点，26/26 全量含变异 CI 全绿放行。

## 25 处散落判断暴露的四个卷缺陷，和 `os.Root` 三跳路径锁死

盘点代码库里的外部资源耦合时，我们发现 `Kind == KindContainer` 的分支散落在 `ledger`、`lifecycle`、`auto` 和 `gui` 的 **25 处以上**。这种到处写死枚举值的做法，竟然在默认墓地模式下埋出了四个针对 `KindDockerVolume` 的真实缺陷：

1. **默认墓地模式到期卷收割漏判**：`sweepBurials` 只踢出了 `KindContainer`，漏掉了 `KindDockerVolume`，导致到期卷一头扎进普通文件结算逻辑，因为 `Identity == nil` 被拒绝并被误删跟踪记录。
2. **后台 `Tick()` 到期火化漏判**：`purgeContainerRequests` 同样只分离了容器，把到期卷塞进了文件批处理火化。
3. **`sameBurial` 导致全部卷火化必报 `ErrUnsafe`**：旧版 `sameBurial` 无条件要求 `GraveID != nil && Identity != nil`，导致任何路径的 Docker 卷火化在 `beginPurge` 当场失败。
4. **追踪卷破坏普通文件 `OnlyNew` 登记**：`RegistrationScope` 与位置诊断只跳过了容器，账本里只要有一条追踪中的卷，普通文件登记就因 `nil Identity` 报错并刷出虚假 `identity-error`。

我们在 `ledger` 对象上统一新增 `IsFile()` / `IsExternal()` 收口全部 20 余处二分判断（零账本格式改动，[`908eaa0`](https://github.com/woodfishhhh/obituary/commit/908eaa0)），四个缺陷一并根治。

### R1 审查抓出的关键安全漏洞：跨 `OBIT_HOME` 账本复制与符号链接逃逸

刚修完上面四处，独立代码审查立刻在 `purgeDockerVolume` 里亮出一张 BLOCKER：**如果有人把另一个 `OBIT_HOME` 的账本复制过来（或篡改账本里 `b.Grave` 路径、把归档目录换成符号链接），卷火化直接按记录里的路径删 `volume.tar`，会不会把当前墓地之外的文件删掉？**

答案是会。为此我们新增 `internal/core/lifecycle/volume_archive.go`（[`0f4e097`](https://github.com/woodfishhhh/obituary/commit/0f4e097)），用 Go 标准库的 `os.Root` 把 Docker 卷墓地彻底焊死在当前 `OBIT_HOME` 里：

- **路径形态硬校验**：拒绝任何含 `..` 的路径段，要求文件名精确为 `volume.tar`、父目录严格符合 `<ID>-<16位十六进制>`，并经规范路径比对确认落在当前 `<OBIT_HOME>/graveyard/docker-volumes/<dir>/volume.tar`。
- **三跳 `os.Root` 逐层 `Lstat`**：经 `os.OpenRoot(s.Store.Home)` 逐层 `Lstat` 核实 `graveyard` → `graveyard/docker-volumes` → `<dir>` 全部是普通目录（发现符号链接或重解析点立刻拒退 `ErrUnsafe`）。
- **受限子根内核验与清理**：`openRegularInRoot` 对 `volume.tar` 和 `volume.tar.json` 同时做 `Lstat` 和句柄 `Stat` 确认普通文件，校验归档 SHA-256，并用 `io.LimitReader` 把清单上限卡死在 1 MiB，严格核对 `Version == 1`、`VolumePhase == "removed"` 及 ID/Kind/Grave/Digest 全一致；删除全程经受限子根 `sub.Remove` 执行，且特意先关闭子根句柄再删空目录以兼容 Windows 文件锁。
- **复活互斥与防时钟回拨**：`resurrectDockerVolume` 发现 `PurgeIntent != nil` 立刻拒绝（不绕过进行中火化）；已带 `PurgeIntent` 的断点续火化允许在系统时钟回拨后仍完成核验与收尾。14 条新增负向测试先红后绿，全量含变异 CI 26/26 通过。

## 最终收口：纯标准库、零循环依赖的 `extres.Provider`

11 月 28 日，我们在彻底稳住文件与 Docker 边界之后，才迈出接口抽象这一步——新增仅依赖 Go 标准库（`context`、`encoding/json`、`time`）、绝不导入 `internal/docker` 的 `internal/core/extres` 包（[`a19d1ef`](https://github.com/woodfishhhh/obituary/commit/a19d1ef)）：

- **最小 6 方法 `Provider`**：只围绕讣告的安全状态机定义 `Validate`、`Inspect`、`Verify`、`Bury`、`Resurrect`、`Purge`（外加 `Kind()`），拒绝臃肿 CRUD 抽象和跨平台脆弱的运行时动态插件。
- **按需组合的可选能力**：`RetentionPolicy`、`Doctor`、`Discoverer` 拆成独立小接口。
- **零破坏性升级**：既有的 `docker.ContainerProvider` 与 `docker.VolumeProvider` 完整保留 `noNameCollision`、`StartedAt` 漂移、固定摘要归档和 `os.Root` 隔离，v14–v18 账本格式原样不变，所有外部资源统一强制遵守「**锁外外部调用 + 事前持久意图 + 事后回读核验**」。

走出文件并不意味着扩大盲目删除的权限。恰恰相反，管得越宽，准入红线和路径隔离就必须锁得越死。
