---
title: '从 Issue #37 到三阶段递归清理：为什么不能只把 ReadDir 换成 WalkDir'
description: '社区 Issue #37 希望给文件夹策略加上递归按文件清理和空目录自动清理。如果只是把目录遍历从顶层改成递归，很快就会撞上 1 秒 hook 锁超时、desktop.ini 写入风暴和 POSIX 复活断链四堵硬墙。本文记录我们在 12 月 11 日至 13 日把这四堵墙拆成三个可独立发布阶段的真实取舍。'
developmentDate: '2026-12-13'
translationKey: recursive-watch-empty-dirs-and-posix-restore
sequence: 42
draft: false
---

用过 FileTomb（文件墓碑）的人都知道，文件夹策略原本按「顶层单元」运作：你把「下载」或某个缓存目录托管进来，目录里的每个直接子文件或直接子文件夹各自作为一个独立条目倒计时。文件到期且安静 10 分钟后自动移入同盘墓地留 7 天，子文件夹到期则弹出提议等你确认后再下葬。

这套边界平时够稳，但到了社区 [Issue #37](https://github.com/woodfishhhh/obituary/issues/37) 这里就卡住了。用户托管了一个多层归档与缓存混合目录，里面的文件按各自年纪分别过期，等某个子文件夹里的旧文件全部清走、文件夹彻底变空且空了足够久之后，再把这个空文件夹一起清理掉。

听起来像是把扫描循环里的 `os.ReadDir` 换成 `filepath.WalkDir` 就能交差的小改动。真顺着源码往下走，立刻会撞上四堵硬墙：

1. **每条文件抢一次排他锁，千级文件直接挤爆 1 秒 hook 预算。**
2. **递归写 `desktop.ini` 和 xattr 拖垮文件管理器，还会把 FileTomb 自己刚写进目录的 `desktop.ini` 当成「非空」，造成永久自锁。**
3. **最后一个文件下葬瞬间，系统会顺手刷新父目录修改时间，同时用户可能还留着自定义文件夹图标。**
4. **外层空目录清掉之后，早先埋进墓地的内层文件在 macOS 和 Linux 上根本复活不回来。**

我们在 12 月 11 日到 13 日把这四堵墙拆成三个彼此独立、每一步都能单独发布的阶段落地：先修大列表与批量写入底座，再上线有界滑动的递归按文件模式，最后补齐空目录状态机与 POSIX 安全复活。

<figure>
  <img src="../images/recursive-watch-empty-dirs-and-posix-restore/recursive-watch-3phase.zh.webp" alt="Issue #37 递归策略三阶段架构图：Phase 1 展示 ReadCommittedHot 无锁预检、零写入快速路与 64 条每批 40 毫秒持锁预算；Phase 2 展示深度 8 层、500 至 1000 条最旧 mtime 优先滑动窗口及关闭资源管理器和访达标签的决定；Phase 3 展示基于 EmptySince 的叶子空目录状态机与 WatchRootID 受信任锚点 POSIX 父目录重建" width="1600" height="2040" loading="lazy" decoding="async">
  <figcaption>三阶段演进全貌：Phase 1 批量写入与大列表底座（上）、Phase 2 有界递归与停用标签（中）、Phase 3 空目录状态机与跨平台安全复活（下）。</figcaption>
</figure>

## 第一堵墙：把逐条抢锁改成无锁预检与 40 ms 分批提交

翻开动手前的扫描路径 `internal/watch/reconcile.go`，`scanPolicyTargets` 每扫到一个条目就调用一次 `svc.RegisterWatchChild`。而 `RegisterWatchChild` 每次都会进 `Store.UpdateHot` 拿排他锁 `store.lock`，解码整本 `store.json`，再沿当前活跃列表跑一遍重叠检查与 Git 状态查询。

即使 800 个文件一个都没有变化，照旧触发 800 次独占锁抢占和 800 次全量 JSON 编解码。Agent 的每次工具调用 hook 只有 1 秒锁预算，Windows 文件锁轮询间隔又是 10 ms，后台巡检一旦撞上千级目录，前台 Agent 就会频繁撞锁退避。

在 Phase 1（[`2b5664c`](https://github.com/woodfishhhh/obituary/commit/2b5664c)、[`06faa02`](https://github.com/woodfishhhh/obituary/commit/06faa02)），我们先给顶层和未来递归共用了一条批量通道，核心原则只有一句：**没有变更就一次锁都不拿，有变更也不许一把锁占死。**

- **无锁预检与零写入快速路**：扫描入口先调用 `Store.ReadCommittedHot()` 原子读出已提交账本建好只读内存索引，全部目录遍历、符号链接拦截、`.git` 子树剪枝、批量 `OwnerBatch` 问 Git 和时间模拟都在锁外完成。在稳态下没有任何条目改动时，直接返回，**0 次抢 `store.lock`，0 次写 `store.json`**。
- **64 条每批、40 ms 持锁红线**：真正需要新增、刷新或撤回的最小变更集交给 `RegisterWatchBatch`。每批最多提交 `WatchBatchCommitSize = 64` 条，回调内每处理 8 条就看一眼耗时，超过 `WatchBatchLockBudget`（40 ms）立刻交还 `store.lock`、在锁外批量补写审计日志并短暂让渡给前台 hook。在 1,000 个条目场景下，把锁内路径冲突检查从逐项全表扫降到只检查活跃目录与非递归冲突集，压测 P99 持锁远低于 hook 的 1 秒红线。
- **顺手收拢三条大列表瓶颈**：同策略到期的目录或文件不再弹几十上百张卡，而是按 `WatchID` 聚合成一张 `ProposalWatchBurial`（单卡最多 200 条、支持展开后单条点「保留」，审批走每 32 条落盘一代冷快照的 `commitBurialBatch`）；`explorer.json` 改成先在内存算好脏集合，整轮同步最多写 2 次盘（0 变更 0 写盘）；日历查询改走 `ReadCommittedHot()`，墓地页补齐服务端排序和「加载更多」分页，突破首屏 200 条硬限制。

## 第二堵墙：递归模式下为什么干脆关掉资源管理器和访达标签

顶层策略下，FileTomb 会在 Windows 目录里写隐藏 `desktop.ini` 并设只读属性，在 macOS 和 Linux 上写扩展属性 xattr，用来在文件管理器里直接显示下葬日期。

把这套机制套到 300 个子目录、1,000 个文件上，马上会出现两个坏结果：每次扫描要写几百次 `desktop.ini` 并触发 `SHChangeNotify` 或 macOS `mdworker` 索引抖动；更麻烦的是，FileTomb 自己写进子目录的 `desktop.ini` 会让文件夹在删除最后一个业务文件之后依然显得「非空」，而用户自己写的自定义图标 `desktop.ini` 又绝对不能删。

我们在「仅顶层继续打标、深层关掉」和「整条递归策略直接关掉标签」之间选了后者（[`c84620a`](https://github.com/woodfishhhh/obituary/commit/c84620a)、[`c423579`](https://github.com/woodfishhhh/obituary/commit/c423579)）。如果第一层文件夹有日期、点进去第二层突然全没了，体验反而割裂，清理策略时还得额外扫一遍根目录残留。**凡是开启 `--scope recursive` 的策略，Windows `desktop.ini` 与 macOS/Linux xattr 一律停写，把已有顶层策略切到递归时还会自动清理旧标签，到期日期统一看日历、`obit list` 和 `obit watch --list`。**

递归边界同样加了三道护栏，默认依然保持 `top-level` 不变，只有在用户显式选择 `--scope recursive` 并确认后才启用：

- **深度 8 层、活跃上限 500 条（可调至 1,000）与滑动窗口**：一次扫描最多遍历 20,000 个目录项；候选数超过上限时，**优先追踪修改时间（`mtime`）最旧的一批**。这样即使一个目录里有 3,000 个旧缓存文件，也会在 500 条上限内一轮一轮把最老的文件送进墓地，腾出名额后再自动接续下一批，并在状态栏和 `obit doctor` 里给出 `atCap` 缩窄建议。
- **零深层文件监听**：递归策略的 `fsnotify` 只监听策略根目录（0 个深层子目录 watch）并带 30 秒冷却，深层变动交由 5 分钟定期对账和手动刷新收敛，避免在 Linux 上耗尽 `inotify` 句柄。
- **日历自动折叠**：同一天列里来自同一个递归策略的条目达到 4 条及以上时，前端默认折叠成一张策略分组胶囊卡，可以整组勾选延期或下葬，也可以按需展开，把 500 到 1,000 条大列表的首屏 DOM 节点数压在流畅区间。

## 第三堵墙：用 `EmptySince` 和叶子状态机管住空文件夹

到了 Phase 3（[`efe214d`](https://github.com/woodfishhhh/obituary/commit/efe214d)），才轮到 Issue #37 的后半句：文件夹变空之后再计满周期清理。这一步最容易踩两个坑。

**第一个坑是计时基准。** 目录里最后一个文件被下葬的那一秒，操作系统会刷新这个目录的 `mtime`。如果按 `mtime` 算，空目录等于白等了前面所有的日子；如果按早先的 `CreatedAt` 算，刚被清空一秒的目录可能因为目录本身建于半年前而当场到期。

**第二个坑是级联误删骨架。** 如果一次扫描允许把嵌套的空叶子和空父目录连根一起下葬，清空最深层一个临时文件就可能顺手端掉整条 `2026/Q4/` 目录树，而且绕开了「目录到期必须经人审批」的约束。

我们把空目录清理做成默认关闭的可选项 `--clean-empty-dirs`（仅递归模式下可用），并给它定了一条死规矩（记入 `docs/invariants.md` 的 INV-17）：**非空子目录永远不进账本，账本里只允许出现叶子普通文件或叶子空目录。**

一个子目录要被 `IsCleanableEmptyDir` 认成可清理空目录，必须同时过六关：

1. 本身是普通目录（排除符号链接、NTFS Junction、重解析点与跨卷挂载点），不是策略根也不是其他策略根目录。
2. 不命中 `IgnoreDirs` 也不是任何保护规则的祖先目录；不进入嵌套 `.git` 仓库或 worktree（如果策略根目录本身就在 Git 仓库里，只跳过 `.git` 目录和被 Git 跟踪的文件，未跟踪的空目录仍可清理）。
3. 里面没有任何子目录（严格只认叶子空目录）。
4. 里面不含 `desktop.ini`（绝对保护用户自定义的文件夹图标和本地化设置，且递归模式自身不写 `desktop.ini`，没有自锁问题）。
5. 里面没有任何普通业务文件。
6. 如果里面只剩 `.DS_Store` 或 `Thumbs.db`，每个元数据文件必须满足普通文件、硬链接数 `Nlink == 1`、体积不超过 `1 MiB`、未在账本被单独追踪或豁免，防止有人把大文件伪装成缩略图缓存。

通过检查的叶子空目录，从**首次连续观测为空的时刻 `EmptySince`** 开始计时。审批前只要有人往里放了新文件或建了子目录，扫描、巡检和锁内二次复核都会立即发出 `WatchOpWithdraw`（审计原因 `empty-dir-repopulated`）把它从提议里摘除；到期后全部合并进同策略的聚合审批卡等你批准，批准下葬这个叶子后，如果它的父目录因此变成了新的叶子空目录，下一轮扫描再为父目录独立开启 `EmptySince` 计时，严格自底向上每次推进一层。配合基于 `OpenBurialDirectory` 的 $O(1)$ 空目录快速校验，最多 32 个已核验空目录可以直接合并进同一次冷快照落盘。

## 第四堵墙：不降级普通安全底线，让 POSIX 也能安全重建父目录

空目录能清掉之后，一个很实际的问题立刻摆在面前：周二系统下葬了 `sub/a/b/foo.txt`，周五用户批准下葬了变空的 `sub/a/b`。周六用户想把周二那个 `foo.txt` 复活回来，可 `sub/a/b` 已经不在原位了。

Windows 原本就能重建被删掉的普通父目录，但 macOS 和 Linux（POSIX）上 `restore_parents.go` 以前把路彻底堵死：只要缺少任何一级父目录，就拒绝复活，理由是 POSIX 下不能让一条被篡改的记录或者指向已卸载挂载点的路径随便新建目录并跳出信任边界。

直接放宽全部记录的父链 inode 校验会坏掉 FileTomb 最核心的安全边界。看了一眼底层 `internal/winfs/restore_unix.go`，其实 `MkdirRestoreParent` 早就写好了基于 `openat(O_NOFOLLOW|O_DIRECTORY)` 和 `mkdirat` 的安全原语，缺的是一份能证明「这段父路径当初确实归某个合法托管根目录管辖」的凭据。

于是我们在 Phase 3（[`efe214d`](https://github.com/woodfishhhh/obituary/commit/efe214d)）给**仅限递归策略下葬**的墓地记录增加了一个可选字段 `WatchRootID *Identity`（同步写进热账本编解码、冷指纹与 `DisallowUnknownFields` 校验的摘要结构）。只要 `WatchRootID == nil`（所有普通手动下葬和顶层策略记录），POSIX 依然执行最严格的全链原始 inode 校验，半步不让；只有满足以下五条全部成立的递归记录，才允许按句柄链向下重建缺失父目录：

1. 原策略根目录仍在磁盘上且身份严格匹配 `*b.WatchRootID`（防止外接盘拔掉后在本地挂载点下乱建目录）。
2. 所有待重建的祖先后缀在当年下葬快照里都是普通目录（`Reparse == false`，历史上曾是符号链接的祖先永不自动重建）。
3. 缺失深度不超过 8 层。
4. 已存在的前缀通过 `VerifyAndOpenRestorePrefix` 逐级 `openat(O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC)` 核验原始 inode（macOS 同步核对 `F_GETPATH`），直接把钉死的目录句柄 `fd` 移交下去，彻底消掉路径复开的 TOCTOU 窗口。
5. 每一级待建路径都经过 `Guard.ProtectedReason` 检查，并在 `MkdirRestoreParent` 时核对同卷 `Serial`、非 root 下 `EEXIST` 的 `Uid` 归属以及重命名前一微秒的 `VerifyRestoreParentChainWithRebuilt` 复验。

复活顺序也顺带理顺了。以前多选复活纯按传入顺序跑，如果同时勾选 `sub/a/b` 和 `sub/a/b/foo.txt` 却先跑文件，系统会新建一个新 inode 的 `sub/a/b`，轮到原 `sub/a/b` 时又撞名多出一个 `sub/a/b (resurrected)` 空目录。现在 `Service.Resurrect` 会在内存里先按「路径深度升序、目录优先于文件、ID 升序」做拓扑排序（返回结果仍按调用方原槽位回填），先把原目录完整放回原位，内层文件直接命中原父目录 inode 落位；如果分两天先复活文件（重建了目录）、后复活纯空策略目录且目标普通目录已经存在，只要确认墓地里确实是纯空壳（不含真实文件、不含自定义 `desktop.ini`），就直接复用现存目录并清理墓地空壳，同时写一条正常复活审计，不再多造一个让人莫名其妙的 `(resurrected)` 空壳。

## 账本兼容：只对真用上递归功能的用户升到 v20

为了保证不用递归功能的老用户升级后还能无损回滚，Schema 升级沿用了按需触发策略：`targetStateVersion` 只有在账本里真实出现 `Scope == "recursive"`、`CleanEmptyDirs`、`MaxDepth > 0`、`MaxItems > 0`、叶子空目录条目、聚合提议或 `WatchRootID` 时，才自动备份 `store.v19-<sha256>.json.bak`（保留 30 天）并升到 v20；其余用户的账本继续保持在 v18 或 v19。

回过头看，Issue #37 看起来只是一个复选框的需求，拆完四堵墙却顺带把顶层策略的扫描抢锁、批量审批、日历卡顿、墓地分页和资源管理器写盘风暴一起解决了。现在这三阶段改动都已经在 `main` 里跑通了对应的属性测试与跨平台验证，有需要的场景可以直接用 `obit watch <目录> <时长> --scope recursive`（加上 `--clean-empty-dirs` 开启空目录安全清理）试起来。
