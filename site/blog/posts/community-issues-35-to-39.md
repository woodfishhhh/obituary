---
title: '一天内连解 4 个社区 Issue（#35–#39）：从 atime 陷阱到无锁标签同步'
description: '12 月 10 日我们连续处理了 4 个直击文件夹策略核心边界的社区反馈：#35 受保护子目录与透明下钻（IgnoreDirs）、#36 修改策略期限不强行回溯旧条目（opt-in --apply-existing）、#37 为什么现代系统上不能拿 atime 做清理依据，以及 #39 删除策略后资源管理器 desktop.ini 提示残留的锁外 AfterChange 修复。'
developmentDate: '2026-12-10'
translationKey: community-issues-35-to-39
sequence: 41
draft: false
---

FileTomb（文件墓碑）的文件夹策略原本遵循一条极简原则：你托管一个目录（比如「下载」），放进来的每个直接子文件或直接子文件夹按顶层单元各自倒计时，文件到期且安静 10 分钟后进墓地，子文件夹到期则弹提议等你批准。

规则简单的时候边界也清楚，可一旦真实用户拿它去管几层深的 SDK 缓存、工作区和下载目录，真实需求马上就撞在了这组简化假设上。12 月 10 日这一天，社区连着提了 4 个环环相扣的真实 Issue（#35、#36、#37、#39），逼着我们把文件夹策略的扫描边界、重算护栏、计龄语义和事件刷新全部重新梳理了一遍。

<figure>
  <img src="../images/community-issues-35-to-39/issues-35-to-39-pipeline.zh.webp" alt="社区 Issue #35 至 #39 机制图：上半展示 IgnoreDirs 命中保护、祖先透明下钻、顶层单元的三路判定与禁用 atime 及 v19 条件升级的原因；下半对比 #36 修改策略可选重算的四重护栏与 #39 锁外批量触发 AfterChange 同步资源管理器提示的修复" width="1600" height="1430" loading="lazy" decoding="async">
  <figcaption>12 月 10 日连解 #35–#39 的核心机制：受保护子目录的三路判定与拒用 atime 原则（上），以及 opt-in 重算护栏与锁外 AfterChange 同步（下）。</figcaption>
</figure>

## #35：只想豁免某几级子目录，为什么不能简单写个过滤条件

社区提出的第一个需求（#35）很实际：用户托管了一个大缓存目录，里面大多数东西按天清理，唯独 `android/ndk/deps` 或者任意深度的 `**/vendor` 这几个核心依赖子目录绝不能动。

难点不在匹配文件名，而在**顶层单元模型和祖先目录的矛盾**：如果策略按顶层单元追踪，`android` 作为直接子目录会被整体登记；到期以后，整棵 `android` 都会进到期提议，里面的 `deps` 要么跟着遭殃，要么为了保住 `deps` 导致同级的临时包 `android/tmp-sdk` 永远清不掉。

我们在 [`a107ee1`](https://github.com/woodfishhhh/obituary/commit/a107ee1) 和 [`000a015`](https://github.com/woodfishhhh/obituary/commit/000a015)（v2.7.0）中，把原先 `internal/rules` 里的 `.gitignore` 编译器拆出来做成共享的 `internal/globmatch`，让 `.obitrules` 和文件夹策略 `IgnoreDirs` 共用同一套经过属性测试验证的匹配器，并在 `internal/watch/reconcile.go` 的 `classifyDirChild` 里落成三路判定：

1. **命中 `IgnoreDirs` 规则**：遇到即剪枝跳过（`SkipDir`），同时撤回此前已经登记的旧条目或待处理提议。
2. **属于受保护子孙的祖先目录**：无论是静态模式直接可推的祖先（`IsStaticAncestor`），还是有界探针（受 `WatchIgnoreWalkLimit` 与 64 层深度上限保护）探测到内部含有受保护子孙，祖先目录本身不再作为待清理单元登记，而是**透明下钻**进去，继续按同级子文件、子目录正常登记到期，确保同级兄弟文件照常清理。
3. **下方没有任何受保护后代**：保持原有行为不变，整目录作为一个顶层单元追踪与到期提议。

同时，我们在 `checkWatchScope` 和 `ApproveWatchBurial` 内置了 TOCTOU 二次强校验，连带空间雷达也尊重这套豁免列表。账本兼容也留了一手：**只有当用户真的持久化了非空的 `IgnoreDirs` 规则时，账本才升到 v19 并保留一份 v18 回滚备份**，防止旧版本二进制打开新账本时静默丢掉保护规则；没用 `IgnoreDirs` 的用户账本继续停在 v18。

## #37：为什么我们明确拒绝「按最后访问时间（`atime`）计龄」

紧接着 #35 之后的 #37，也是同一个真实场景引出的追问：既然依赖包平时会一直被编译器读取，能不能加一个「按文件最后访问时间（`atime`）计龄」的模式，只要最近读过就不清理？

**我们在 [`af0499b`](https://github.com/woodfishhhh/obituary/commit/af0499b) 里明确写了「不做」，而且在 4 语种 UI 与 10 语种文档里专门辟出一节把原因讲透：**

- **Windows 默认关闭了 `LastAccessTime` 更新**：Windows 10/11 在大容量 NTFS 卷上默认禁用了读取更新访问时间，意味着你每天都在用的依赖包，时间戳依然停在半年前下载的那一天，拿它做清理依据必然误删。
- **Linux 与 macOS 同样不可靠**：Linux 主流发行版默认挂 `relatime` 或 `noatime`，macOS APFS 采用懒更新，都不会在每次读取时同步写盘；反过来，Windows Defender 等杀毒软件、系统搜索索引和缩略图生成又会在后台偷偷扫描刷新 `atime`。

`atime` 既可能把天天用的文件判成半年没动，也可能把垃圾文件误续命。出于安全第一的原则，FileTomb 坚持只提供「从发现时算（`first-seen`，后续修改不顺延，并在桌面表单加了明确提示）」和「从最后修改时算（`modified`）」，遇到工具链缓存建议用 `modified` 配合 `#35` 的 `--ignore-dir` 豁免核心子目录。顺着 #37，我们也把前面这组「命中保护 / 祖先透明下钻 / 顶层单元」的三路递归边界写进了全部 10 语种文件夹策略文档。

## #36：改策略时长该不该顺带改掉旧文件的到期日

第三个问题（#36）关于策略编辑的默认行为：用户把「下载」目录的策略从 30 天改成 7 天（或者把 `first-seen` 换成 `modified`），之前已经在倒计时里的旧文件，到底该不该跟着重算到期日？

如果默认强制重算，一个两周前放进下载目录的大包原本还剩半个月寿命，策略刚一改成 7 天就会瞬间变成「已过期 7 天」，下一秒直接被收进墓地。而反过来完全不支持重算，用户清理积压旧目录时又只能把策略删了重建。

我们在 [`4ed0b1b`](https://github.com/woodfishhhh/obituary/commit/4ed0b1b) 和 [`58c8fd8`](https://github.com/woodfishhhh/obituary/commit/58c8fd8) 里选择了**「默认只管新文件，显式勾选 / `--apply-existing` 才重算旧条目」**，并在重算路径上挂了四道护栏：

1. **跳过手动改过寿命的条目**：凡是用户用 `obit extend` 或 `obit mark` 手动延过期的条目（`ExpiresAt` 偏离 `Watch.Automatic`），重算一律绕开，绝不覆盖人的明确决定。
2. **强制重置 10 分钟安静缓冲**：只要重算结果缩短了剩余寿命，或者把到期日推到了 10 分钟之内，一律把 `Watch.StableSince` 重置为当前时刻，保证老文件绝对不会绕过 10 分钟静置期在保存完的瞬间被埋掉；子文件夹仍走人工审批，不直接入墓。
3. **只读预演 + 原子二次确认**：调用 `PreviewWatchReapply` 先算出受影响条目数、缩短数与立即到期数，会导致提前到期时必须经过前端弹窗或命令行确认（且把 `ReapplyConfirmed` 和过滤放宽的 `Confirmed` 彻底隔离，防止 TOCTOU 竞态绕过）；`modified` 模式下遍历子目录放在 `store.lock` 锁外执行，超过 4096 对象或遇权限错误时 fail-safe 跳过。
4. **同步撤回失效旧提议**：条目的到期日一旦因为重算而推后，此前生成的旧下葬提议和墓地配额提议随同一事务一并撤回。

## #39：删除文件夹策略后，资源管理器下葬提示为什么还留着

最后一个 Issue（#39）来自日常切换策略时的直观异常：用户在小窗口或命令行里移除了一个文件夹策略，策略下的文件明明已经取消追踪了，可切回 Windows 资源管理器刷新，目录里文件的「（12-18 下葬）」标签提示和文件夹只读属性还挂在上面，要等下一轮后台巡检才消失。

翻开 `internal/core/lifecycle/watch_remove.go` 和 `proposals.go`，根因一眼可见：

- `RemoveWatch` 和 `RemoveWatchID` 在提交账本删除策略、条目和提议时，**根本没有接入 `trackChanges()` / `notifyChange()`**；同样漏掉通知的还有 `IgnoreDirs` 规则裁剪旧条目（`pruneWatchItemsForIgnoreDirs`）以及会删改条目的提议拒绝（`Reject`）。
- 与此同时，还有一个并发死锁红线：资源管理器同步器 `AfterChange` 回调会重新读取账本状态去更新 `desktop.ini` 和系统标签，**绝对不能在持有 `store.lock` 或 `proposals.lock` 的时候直接同步触发它。**

在 [`1a048db`](https://github.com/woodfishhhh/obituary/commit/1a048db)（v2.8.0）里，我们把这一整串条目变更路径统一收口成**锁外无锁触发、巡检按批合并**：

- `RemoveWatch` / `RemoveWatchID` 包上 `s, notify := s.trackChanges(); defer notify()`，仅在账本真实提交后、释放 `store.lock` 之后触发 `AfterChange`，并顺带清掉随策略移除而孤立的墓地配额提议。
- `pruneWatchItemsForIgnoreDirs` 和 `Reject`（通过 `Store.WithChangeFlag(&committed)`）同样只在条目数组真实发生变动且退出 `proposals.lock` 与 `store.lock` 之后才调用 `notifyChange()`。
- 后台扫描 `watch.Reconcile`、`ReconcilePolicy` 和常驻 `watch.Run` 改成每轮扫描合并触发一次 `AfterChange`（绝不在 `RegisterWatchChild` 里每扫一个文件就刷一次资源管理器），同时确认了 `obit uninstall` 在 `internal/cli/uninstall/plan.go` 里显式把 `svc.AfterChange` 设为 `nil`，卸载时不会误触发标签重写。

一天之内接连合入 4 个社区 Issue 的修复，其实刚好把文件夹策略从「能用」拉到了「能放心交给日常文件」的程度：豁免得了深层依赖、说清楚了不用 `atime` 的安全底线、改规则不怕瞬间误埋旧文件，删掉策略也能立刻把资源管理器还回干干净净的样子。
