---
title: '接进第二个容器引擎 Podman：0 改动核心账本，却在真机与跨平台审查里踩出两个硬坑'
description: '把外部资源抽象成纯标准库 extres 接口之后，11 月 30 日我们接进了第一个非 Docker 提供者——Podman 独立非 Pod 容器。核心层零反向导入、v18 账本直接兼容，但在 Ubuntu 26.04 + Podman 5.7.0 真机 CI 与跨平台审查里，实打实抓出了空 CONTAINER_HOST 强制切远端、以及 Podman Machine 把 remoteSocket.path 写进 --url 丢失 SSH 身份两个真实故障。'
developmentDate: '2026-11-30'
translationKey: podman-provider-extres-pilot
sequence: 37
draft: false
---

讣告（Obituary）最初为本地文件和目录加上存活倒计时：到期先收进可复活的墓地，过完默认 7 天保留期才真正删除。后来这套机制延伸到了 Docker 容器和本地卷——容器到期只停不删，保留期内随时可以重启捞回。

可现实里的开发机并不只有 Docker。换到 Linux 无根（rootless）Podman，或者在 Windows、macOS 上跑 Podman Machine，AI agent 调试完顺手留下的临时容器照样会默默躺着占空间。更棘手的是架构账：**如果每多接一个容器引擎，都要把账本、生命周期引擎、`obit doctor` 和后台自动发现全翻出来加一串 `if kind == "podman"`，这套代码很快就会塌。**

11 月 30 日，我们在纯标准库外部资源接口 `internal/core/extres` 之上落地了第一个非 Docker 提供者——Podman 独立容器（[`3d6cafc`](https://github.com/woodfishhhh/obituary/commit/3d6cafc)、[`9e6677b`](https://github.com/woodfishhhh/obituary/commit/9e6677b)、[`92feb4e`](https://github.com/woodfishhhh/obituary/commit/92feb4e)、[`26253ab`](https://github.com/woodfishhhh/obituary/commit/26253ab)、[`b3c0aab`](https://github.com/woodfishhhh/obituary/commit/b3c0aab)）。架构接得非常干净，但真正帮我们挡住线上事故的，是随后跑起来的 Ubuntu 26.04 真机 CI 和一轮按 Windows/macOS 视角逐行过代码的跨平台审查。

<figure>
  <img src="../images/podman-provider-extres-pilot/podman-extres-and-fixes.zh.webp" alt="架构与故障修复图：上半展示 internal/podman 实现 extres 的 7 组可组合接口、核心层零反向导入、仅管理独立非 Pod 容器的准入边界以及锁外安全协议；下半对比合并前抓出的 Podman 5.7 空 CONTAINER_HOST 陷阱和 Podman Machine 写入 --url 丢失 SSH 身份两个真实故障与修复方案" width="1600" height="2144" loading="lazy" decoding="async">
  <figcaption>Podman 独立容器经 extres 接入的边界与安全协议（上），以及 Ubuntu 26.04 真机 CI 与跨平台审查抓出的两个关键故障（下）。</figcaption>
</figure>

## 零反向导入的接口实战：为什么只管「独立非 Pod 容器」

检验一套接口有没有写对，最好的办法就是往里塞第二个差异明显的真实实现。

`internal/podman`（资源类型 `kind: "podman-container"`）实现了 `internal/core/extres` 里的 7 组可组合接口：`Provider`、`RetentionPolicy`、`IdentityMatcher`、`RemovalVerifier`、`AvailabilityScoper`、`Doctor` 和 `Discoverer`。**`core/extres`、`core/ledger`、`core/lifecycle` 和 `auto` 这四个核心包没有一行代码导入 `internal/podman`。**

账本也没升级版本号。v18 账本上的条目、墓地记录、提议候选统一复用可选的 `external` 凭证字段与 `externalIntents` 持久意图，既有 Docker 容器（v14–v18）和 Docker 卷记录原样不动。外部操作继续严守同一条安全线：先写持久意图，在账本锁外调用 `podman stop` / `start` / `rm`，事后再回读核验完整 64 位 ID 和创建时间。

真正需要反复拿捏的是产品边界。Podman 最常见的用法之一是 Pod 和 `podman kube play`，多个容器共享网络和 infra 暂停容器，随便停掉其中一个成员往往会把整组服务拖进半死不活的状态。

**所以我们从第一行代码就划死了硬红线：只接纳独立非 Pod 容器。**

- 只要容器带 `Pod`、`PodName`、`IsInfra` 或 `kube play` 标记的 `IsService`，或者启动时加了 `--rm`（`AutoRemove`，一停就会被引擎直接删掉可写层），在登记、核验、下葬、复活、火化与后台自动发现六个环节一律拒绝。
- Pod、镜像、卷、构建缓存和 Podman Machine 虚拟机，讣告一概不碰。
- 本机没装 `podman` 或者引擎没启动时，后台自动发现静默跳过，`obit doctor` 把 `podman` 记作 `INFO`（不报误告警），已有的 Podman 提议在引擎恢复前由 `app.ProposalViews` 经 `AvailabilityScoper` 标记为 `podman-unavailable` 阻止误批准。

## 真机 CI 第一课：Podman 5.7 把空的 `CONTAINER_HOST=""` 当成远端模式

本地单测用假 Podman 子进程全部跑绿之后，我们把 5 项端到端契约测试推上了 Ubuntu 26.04.1 LTS 的真实 `podman 5.7.0` 运行环境。第一脚踩出来的坑，单靠 mock 永远发现不了。

为了让测试容器完全隔离在临时存储里，不污染宿主机环境，E2E 测试一开始顺手写了 `t.Setenv("CONTAINER_HOST", "")` 和 `t.Setenv("CONTAINER_CONNECTION", "")` 来清空可能继承的远端配置。结果一跑真机就全挂了。

原因很直接：**Podman 5+ 检查这两个变量时看的是「是否存在」，而不是「是否非空」。** 只要进程环境里出现一条 `CONTAINER_HOST=`，哪怕值是空字符串，Podman 也会把自己切进 `--remote` 远端模式，根本不走本地 rootless 存储。

这不只是测试写法的小毛病。任何用户的 shell 配置里只要留过一行 `export CONTAINER_HOST=""`，`obit podman` 就会在本地无根模式下直接罢工。我们在 [`92feb4e`](https://github.com/woodfishhhh/obituary/commit/92feb4e) 里从两端一起封死：

1. **生产代码主动清理空变量**：`internal/podman/target.go` 新增 `cleanEmptyTargetEnv()`，在未绑定远端目标的本地调用前，把值为空的 `CONTAINER_HOST` 和 `CONTAINER_CONNECTION` 从子进程环境里剔除干净。
2. **测试环境真删变量 + 显式存储驱动**：E2E 改用 `os.Unsetenv` 真正移除变量（退出时恢复原状），隔离用的 `storage.conf` 明确写入 `driver = "overlay"`；随后在 [`b3c0aab`](https://github.com/woodfishhhh/obituary/commit/b3c0aab) 里，连假 Podman 测试夹具也改成用 `os.LookupEnv` 检测空变量泄漏，确保单测就能当场抓错。

同一轮真机接入还顺手抓出了两处实在问题：测试环境需要定位真实的 `/usr/bin/podman` 而不能落到隔离 PATH 的假脚本上（[`9e6677b`](https://github.com/woodfishhhh/obituary/commit/9e6677b) 顺带把环境初始化拆进 `podman_env_test.go` 控制文件长度）；契约 1 里把虚拟时钟拨快了 48 小时，却忘了批准后的容器提议沿用的是 3 天寿命（`auto.LeftoverLifespan = "3d"`），结果容器压根没到期，改为推进 8 天后立刻命中停止与保留期拒绝（[`26253ab`](https://github.com/woodfishhhh/obituary/commit/26253ab)）。

## 跨平台审查抓出的真 Bug：Podman Machine 写 `--url` 会丢 SSH 身份

Ubuntu 真机全绿之后，代码离合入只差一步。这时候再按 Windows 和 macOS 的运行方式从头精读 `internal/podman/target.go`，直接撞上一个会在 Podman Machine 上百分之百翻车的硬伤（[`b3c0aab`](https://github.com/woodfishhhh/obituary/commit/b3c0aab)）。

Linux 上，无根 Podman 直接连本地存储（`podman info` 返回 `host.serviceIsRemote: false`）。可在 Windows 和 macOS 上，Podman 跑在后台的 Podman Machine 虚拟机里：用户什么环境变量都没设，`podman info` 返回的却是**隐式远端模式**（`serviceIsRemote: true`），底层通过默认命名连接里配置的 SSH 密钥与端口连进虚拟机。

初版代码为了让目标固定（防止用户切换连接后误操作别处同名容器），在 `targetFromInfo` 里写了一段看似聪明的回退：

```go
if base.URL == "" && base.Connection == "" && mode == "remote" && remoteSocket != "" {
    base.URL = remoteSocket
}
```

**这段回退在 Linux 上完全测不到，一到 Windows / macOS 的 Podman Machine 上就立刻失效。**

`info.Host.RemoteSocket.Path` 给的是虚拟机里的套接字路径（或不含凭据的地址），一旦把它写进 `Target.URL`，后续每一次 `podman stop`、`start`、`rm` 都会带上 `--url <remoteSocket.path>`。Podman 收到 `--url` 之后会直接绕过已保存的命名连接配置，**把对应的 SSH 身份密钥和机器连接参数全丢了**，容器根本停不下来，也救不回来。

修复思路很明确：不再拿 `remoteSocket.path` 拼 `--url`，而是让 Podman 自己告诉我们默认连接叫什么。

- 当 `serviceIsRemote` 为真且用户没有显式设置 `CONTAINER_HOST` / `CONTAINER_CONNECTION` 时，`bind()` 调用 `podman system connection list --format json`（`defaultConnection()`），找到 `Default: true` 的连接名，写入 `Target.Connection`，后续一律走 `--connection <name>`，SSH 密钥与机器配置原封不动保留。
- 如果环境下没有默认命名连接，就保持 `Target.URL` 与 `Target.Connection` 为空，改用 `remote://<graphRoot>`（或 `remote://default`）加 `EngineID` 固定目标身份，绝不伪造一条打不通的 `--url`。

### 同一轮审查顺手收紧的五个边界

沿着状态机继续往深处翻，同一提交 [`b3c0aab`](https://github.com/woodfishhhh/obituary/commit/b3c0aab) 还补上了五处容易被放过的角落：

1. **`kube play` 的 `IsService` 容器全链路拦截**：此前 `InPod()` 只检查 `Pod`、`PodName` 和 `IsInfra`，现在把 `IsService` 也纳入拒绝范围，覆盖 `Inspect`、`Verify`、`Stop`、`Start`、`Remove` 和 `Discover`。
2. **`CLI.Start` 同样拒绝 `--rm` 容器**：补齐复活路径上的准入一致性，避免异常记录绕过限制。
3. **从未启动过的容器允许正常火化**：通过 `podman create` 创建后从未启动过的容器，下葬时 `StartedAt` 为空字符串。旧版 `Reclaimed(stopped)` 只要看到 `stopped.StartedAt == ""` 就报错冻结，导致这类容器永远清不掉。现在明确区分两类情况：下葬时 `StartedAt` 为空、火化时仍停止且 `StartedAt` 仍为空，可以正常移除；只要保留期内启动过一次（正在运行或 `StartedAt` 变为非空），立刻判为人工接管并保留。
4. **发停前在账本锁内复核到期状态**：过去 `BeforeSend` 钩子只把意图标成 `sent`，如果用户在 `Verify` 之后、`podman stop` 启动之前刚好执行了 `obit extend` 或 `obit spare`，还是会先把容器停掉再靠补偿逻辑重启回来。现在 `markExternalStopSent` 在写锁里直接复核 `sameExternalItem` 与 `Due(now)`，一旦续命或取消就直接放弃发停，省掉一次无谓的停机抖动。
5. **自动发现测试接入真实 `Validate`**：不再只用永远返回 `nil` 的空桩函数，直接接上 `podman.ContainerProvider.Validate`，确保非法 64 位 ID 或空载荷在真实链路里都会被挡住。

## 五项真实引擎契约验收：隔离存储里跑满 49 秒

最后落地的 `podman-e2e` 任务与原有测试并行跑在 GitHub Actions 上，每次都在临时目录生成独立的 `storage.conf`、`containers.conf` 与 `XDG_*` 目录，先用 `verifyIsolatedGraphRoot` 确认不会碰宿主机存储，再拉取 `busybox:1.36` 跑完五项契约：

1. **归属判定、完整 ID 固定与到期停止（10.52s）**：同时起带项目 bind mount、带 `compose working_dir` 标签、以及无归属和会话前已存在的容器；会话结束只提议归属本项目的两个，批准到期后只停这两个，保留期内显式 `obit purge` 被拒绝。
2. **保留期内无损复活（7.85s）**：容器内写入 `/tmp/obit-layer.txt` 哨兵文件，到期停机后再 `obit resurrect`，`podman exec` 读回可写层内容完好无损。
3. **到期火化不删卷、不删镜像（10.12s）**：容器挂载命名卷并写入哨兵，保留期满后 `Tick` 执行 `podman rm`（不带 `-v`/`-f`），容器消失，命名卷数据与基础镜像 ID 原样留存。
4. **人工重启、启动时间漂移与同名替换保护（15.77s）**：同时构造保留期内重启仍在跑、重启后又手动停下（`StartedAt` 漂移）、以及外部删掉后用原名新建替代容器三种场景；保留期满后前两个保留并停止跟踪，第三个记为外部移除，新同名容器不受丝毫影响。
5. **拒绝 Pod 成员与 `--rm` 容器（2.94s）**：在项目内起一个 Pod 成员容器和一个 `--rm` 容器，手动 `AddExternal` 分别返回 `ErrPodMember` 与 `ErrAutoRemove`，后台 `Finish` 生成 0 条提议。

<figure>
  <img src="../images/podman-provider-extres-pilot/podman-e2e-contracts.webp" alt="GitHub Actions podman-e2e 任务在 Ubuntu 26.04.1 LTS 与 podman 5.7.0 隔离 rootless 存储中运行五项端到端契约测试的真实终端输出，全部 PASS，总耗时 49.11 秒" width="1600" height="1048" loading="lazy" decoding="async">
  <figcaption>Ubuntu 26.04.1 LTS + Podman 5.7.0 隔离无根存储下五项真实引擎契约测试的实际 CI 输出（总计 49.11 秒，全部通过）。</figcaption>
</figure>

跑完这一整圈，最值钱的收获其实有两件：一是 `extres` 接口经受住了第二个真实容器引擎的检验，核心账本、提议视图和 `doctor` 没有长出新的引擎硬编码；二是单测、Linux 真机 CI 和跨平台视角缺一不可——空 `CONTAINER_HOST=""` 是真机环境教给我们的，Podman Machine 的 `--url` 丢密钥则是对照 Windows/macOS 运行模型读代码揪出来的。每一类测试抓的本来就是不同维度的真问题。
