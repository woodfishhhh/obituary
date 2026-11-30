---
title: '把 25 处 Docker 特判收进一套接口后，独立审查又揪出两个硬坑'
description: '当 Docker 容器和本地卷的分支散落到四个包的 25 处以上，任何新外部资源都会被硬编码锁死。11 月 29 日我们用纯标准库 6 方法 extres.Provider 加上可选的 Doctor 与 Discoverer 能力，把 obit doctor、提议视图与后台自动发现彻底统一；合入前，独立只读审查又实实在在抓出了 volume.go 破 500 行、装饰器漏根火化，以及 auto 二次兜底漏判零时间戳与相对路径两个硬坑。'
developmentDate: '2026-11-29'
translationKey: extres-unified-dispatch
sequence: 35
draft: false
---

讣告（Obituary）最初只管本地文件和目录，到期送进可复活墓地。后来为了解决开发机上最占空间的容器和本地卷，我们陆续接进了 Docker 容器寿命与显式归档的 Docker 卷。

最开始，在核心路径里写一句 `if item.Kind == KindContainer` 看起来又快又省事。可等 `obit doctor`、待审阅提议列表、后台自动发现和墓地火化都各自长出一条 Docker 分支后，坏味道藏不住了：**`Kind == KindContainer` 的硬编码不知不觉膨胀到了 25 处以上，横跨账本、生命周期、自动登记、应用层和诊断命令。**

这种写法最先伤到的是我们自己。接入 Docker 本地卷时，就有四处清理和登记逻辑因为只判断了容器而把卷漏掉。如果以后再接 Podman 独立容器，难道要在全仓库里翻一遍所有 `switch` 赌自己一处不漏？

11 月 29 日，我们彻底收口了外部资源分发（[`5bbee23`](https://github.com/woodfishhhh/obituary/commit/5bbee23)、[`5125530`](https://github.com/woodfishhhh/obituary/commit/5125530)、[`2135cbe`](https://github.com/woodfishhhh/obituary/commit/2135cbe)、[`e684c40`](https://github.com/woodfishhhh/obituary/commit/e684c40)）：把散落的 Docker 逻辑收拢到一套纯标准库、零循环依赖的接口体系里，并在合入前的独立只读审查中，顺藤摸瓜堵死了两个真刀真枪的安全与架构硬坑。

<figure>
  <img src="../images/extres-unified-dispatch/provider-dispatch.zh.webp" alt="架构与修复对比图：上半展示 app.ProposalViews、obit doctor 与 auto.Engine.Finish 三处调用方通过零依赖 extres.Registry 按能力分发到 ContainerProvider、刻意不实现 Discoverer 的 VolumeProvider 及未来新提供者；下半展示合入前独立审查抓出的 auto 二次兜底漏判和 volume.go 超 500 行与装饰器火化陷阱" width="1600" height="2100" loading="lazy" decoding="async">
  <figcaption>三处调用方经 extres.Registry 统一按能力分发（上），以及合入前独立只读审查挖出的两个硬坑与定点封堵（下）。</figcaption>
</figure>

## 为什么接口只要 6 个方法，而且绝不导入 `internal/docker`

抽象外部资源最容易犯的错，是照着常规 CRUD 造一个大而全的万能基类，或者让接口包顺手依赖 Docker 类型。结果往往是接口绑死具体实现，新资源还没接进来，先撞上一堆循环导入。

`internal/core/extres` 只导入四个 Go 标准库包（`context`、`encoding/json`、`io`、`time`），把契约切成**最小核心 + 可选能力**：

- **核心 `Provider` 只有 6 个生命周期方法（外加 `Kind()`）**：`Validate`、`Inspect`、`Verify`、`Bury`、`Resurrect`、`Purge`。这套切分直接对应讣告的安全状态机：**锁外调用外部引擎、事前写持久意图、事后回读核验**。其中 `Validate` 明确约定只做纯内存校验，因为生命周期引擎会在持有 `store.lock` 时调用它，绝不能碰外部进程或阻塞 I/O。
- **三组按需组合的可选能力**：`RetentionPolicy`（保留期与回收站豁免规则）、`Doctor`（可用性探活与诊断检查）以及 `Discoverer`（会话结束后的自动发现）。

**把 `Discoverer` 拆成可选能力，直接用类型系统锁住了一条产品红线：** `docker.ContainerProvider` 实现了 `Provider + RetentionPolicy + Doctor + Discoverer`，而 `docker.VolumeProvider` 刻意**不实现 `Discoverer`**。Docker 本地卷只允许用户显式传 `--docker-volume` 登记，绝不允许后台静默扫出来提议。我们在 `TestVolumeProviderDoctorDiagnoseAndNoDiscoverer` 里直接用类型断言钉死这一点，谁要是顺手给卷挂上自动发现，单测立刻变红。

## 三处 Docker 特判，全部改成经 `extres` 注册表分发

接口抽出来之后，真正决定架构成败的是把上层所有硬编码的 Docker 调用全部替换掉：

1. **`app.ProposalViews` 不再手写 Docker 探活**：过去渲染待审阅提议时，代码专门检查候选里有没有容器，再调 Docker 客户端探活。现在 `internal/app/proposals.go` 直接按 `c.IsExternal()` 挑出外部候选，查注册表拿到 `extres.Doctor`，按 `(kind, target)` 缓存后调用 `Available(ctx)` 填回 `Blocked` 状态码。新增测试 `TestProposalViewsDispatchesCustomNonDockerDoctorProvider` 塞入了一个虚构的 `podman-container` 提供者，整条链路不改一行代码就能吐出 `podman-unavailable`。
2. **`obit doctor` 用只读快照隔离账本**：`internal/cli/doctor` 以前直接拿着 `ledger.State` 在本地拼 Docker 连通性、旧版 v14 目标元数据和卷归档恢复检查。现在 `lifecycle.ExternalResourceRecords(st)` 先把账本里的跟踪项、墓地、提议和意图投影成纯标准库的只读 `extres.ResourceRecord`，`doctor` 按排序后的 `kind` 依次调用每个 `extres.Doctor` 的 `Diagnose`，再根据结构化的 `Summary` 和 `Data` 字段在 CLI 侧做中英本地化。
   这里还撞上了一个容易忽视的细节（[`5125530`](https://github.com/woodfishhhh/obituary/commit/5125530)）：把卷恢复扫描搬进 `VolumeProvider.Diagnose` 后，原本位于 `internal/cli/doctor/volume.go` 的 `volume-recovery` 变异锚点找不到目录常量了。我们把 `VolumeDir` 字段显式串进 `DiagnoseRequest` 并从 `volumeArchiveRelDir()` 传入，既保留统一分发，又保住了既有变异测试能抓错。
3. **`auto.Engine.Finish` 改走通用 `Discoverer` 分发**：后台结束流程的 `ExternalLeftovers` 不再只认 Docker，而是遍历注册表里所有实现 `extres.Discoverer` 的提供者，传入包含 `Started`/`Ended` 窗口与项目查找函数的 `SessionWindow`。所有 hook 入口仍然只记时间戳，绝不在前台工具调用里启动外部引擎进程。

同步收紧的还有五处边界细节：

- **`VolumeProvider.Resurrect` 禁止裸 `os.Open`**：必须经调用方注入的 `hooks.OpenGrave` 打开经 `os.Root` 限制的归档句柄，哪怕外层套了装饰器也绝不绕过路径隔离。
- **`VolumeProvider.Purge` 拒绝空的 `BeforeSend` 钩子**：并在落盘写入 `PurgeIntent` 之前先验卷身份，避免坏记录留下半截意图。
- **混合覆盖语义不再误用陈旧默认卷提供者**：当测试或调用方只给 `Service.Docker` 换上仅支持容器的客户端时，`adaptOverriddenDockerProvider` 只替换零值默认占位 `docker.CLI{}`，同时主动屏蔽原本挂在默认表里的 `VolumeProvider`，不再偷偷落回宿主机真实 `docker` 命令（`TestAdaptOverriddenDockerProviderMixedOverrides`）。
- **回收站模式检查挪到 `dryRun` 之前**：`settleDockerVolume` 先校验 `ExcludeFromRecycleMode()`，保证预演结果与真实执行一致。
- **无 `error` 的 `Verify` 结论照样精准映射**：`ApproveContainer` 完整处理 `VerdictNotFound`、`VerdictIdentity` 和 `VerdictUnavailable`，即使提供者只返回了判定枚举而没带 `err` 也不会放行（`TestApproveContainerMapsVerdictWithoutError`）。

## 合入前独立审查挖出的两个硬坑

做完上面这些，全量测试已经绿了。但在合并进 `main` 之前，一轮独立只读审查对照源码和边界条件逐行过了一遍，立刻抓出两个非常扎实的真问题（[`2135cbe`](https://github.com/woodfishhhh/obituary/commit/2135cbe)）。

### 硬坑一：`auto` 的二次兜底漏掉了零 `CreatedAt` 与相对路径 `Project`

就算一个 `Discoverer` 自己声称「只返回本会话窗口内、且带绝对项目路径的候选」，`internal/auto/container.go` 里的 `externalCandidate` 依然是核心层的**最后一道闸门**——未来只要有一个新提供者写得不够严谨，这道闸门就得把它拦在提议队列外面。

审查读到旧版的这两行判断时，直接构造出了两组绕过用例：

```go
if cand.Project == "" || cand.Reason == "" {
    return "", ledger.Candidate{}, false
}
if !cand.CreatedAt.IsZero() && (cand.CreatedAt.Before(window.Started) || cand.CreatedAt.After(window.Ended)) {
    return "", ledger.Candidate{}, false
}
```

问题一针见血：

- **相对路径 `Project: "."` 直接滑了过去**：空串检查拦不住 `"."`，后面的 `pathutil.LongAbs(".")` 会把相对点号展开成后台进程当时碰巧所在的任意当前目录，把容器错误归属到一个毫不相干的项目。
- **零 `CreatedAt` 直接跳过了整道时间窗口检查**：如果提供者忘了填 `Candidate.CreatedAt`（保留零值），哪怕它编码在凭证里的 `id.Created` 明明是会话开始两小时前建的老容器，甚至两个时间戳全是零，`!cand.CreatedAt.IsZero()` 直接短路放行，老容器瞬间混进了本会话提议！

我们没有急着直接改代码，而是先把三条探针塞进 `TestFinishDispatchesCustomDiscovererAndRequiresEvidence`——`zeroCreatedAtOldID`（外层时间零值、凭证时间为两小时前）、`bothZeroID`（两处时间皆为零）和 `relProjectID`（`Project: "."`）——亲眼看着测试当场失败复现，然后再收紧 `externalCandidate`：

- 入口直接改判 `!filepath.IsAbs(cand.Project)`，拒绝一切非绝对路径；
- 先解码凭证拿到 `id`，当 `cand.CreatedAt.IsZero()` 时回退取 `id.Created`；
- 抽出 `withinExternalWindow`，只要最终时间仍是零值或落在 `[window.Started, window.Ended]` 之外一律拒退。

### 硬坑二：`volume.go` 涨到 505 行踩破护栏，还顺带露出一处装饰器火化陷阱

第二个发现同样直接打在关键点上：

- **文件长度踩线**：统一接口接线之后，`internal/core/lifecycle/volume.go` 不知不觉长到了 **505 行**，超过了仓库定下的「约 500 行按职责拆分」护栏。
- **未声明能力的装饰器会把卷卡死在半途**：审查顺着 `purgeDockerVolume` 往下看时，发现了一处更隐蔽的故障链——如果有人用一个只实现了标准 6 方法 `extres.Provider` 的普通装饰器包住 `docker.VolumeProvider`（比如加日志或指标），而没有额外转发内部方法 `UsesLocalGraveArchive()`，旧版 `usesLocalGraveArchive` 会返回 `false`。结果卷火化误走非受限根的 `purgeCustomVolumeProvider`：先落盘写上了 `PurgeIntent`，紧接着传入空 `MutateHooks{}` 调 `VolumeProvider.Purge`，因为 `BeforeSend == nil` 当场报错返回——**墓地既没清掉，账本里又留下了一枚无法自动消掉的 `PurgeIntent`，导致后续连 `obit resurrect` 都被永久挡死！**

修复把两件事一并解决得干干净净：

- 把卷火化职责整体拆进 `internal/core/lifecycle/volume_purge.go`（**105 行**），`volume.go` 回到清爽的 **407 行**；
- `usesLocalGraveArchive` 改为对 `KindDockerVolume` 默认返回 `true`，只有提供者显式实现接口并返回 `false` 时才走自定义无本地归档火化。无论外面套几层普通装饰器，Docker 卷的复活和火化都自动守住 `os.Root` 隔离，绝不留下卡死的 `PurgeIntent`（由 `TestWrappedVolumeProviderKeepsRootedResurrectAndPurge` 端到端锁定）。

<figure>
  <img src="../images/extres-unified-dispatch/contract-tests.webp" alt="终端实测输出：运行覆盖 auto、lifecycle、app、doctor 与 docker 五个包的 10 项 extres 统一分发与审查回归契约测试，全部 PASS 通过" width="1600" height="1098" loading="lazy" decoding="async">
  <figcaption>覆盖五个包的 10 项统一分发与审查回归契约测试实跑结果：包括零时间戳与相对路径拦截、未声明能力装饰器受限根火化，以及自定义非 Docker 提供者分发。</figcaption>
</figure>

收口完这套统一分发之后，所有现有 Docker 容器与卷的行为、v14–v18 账本格式和变异护栏都原样不动，而 `doctor`、`auto` 和提议视图已经真正不再认识任何具体容器引擎的名字。下一次接入第二个外部资源时，我们要写的只剩下那个资源自己的适配器，不再需要满仓库找漏网的 `if` 分支。
