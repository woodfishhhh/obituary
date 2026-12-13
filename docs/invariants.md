# 文件墓碑 FileTomb 隐式不变量规约、证明与反例记录

[首页](../README.zh-CN.md) · [文档](README.md) · [架构](architecture.md) · **不变量规约**

本文档记录文件墓碑（FileTomb / `obituary`）核心子系统与展示沙箱的 17 条关键隐式不变量：每一条均给出形式化/半形式化前置条件、状态转换与保持证明；对审查中打穿的不变量，记录可复现反例、根因修复以及固化该不变量的确定性属性测试（Property-Based Tests）。

---

## 总览矩阵

| 编号 | 子系统 | 隐式不变量 | 审计结论 | 属性测试锚点 |
|---|---|---|---|---|
| INV-01 | `core/ledger` · `core/lifecycle` | 跨锁偏序与无死锁 | **已证明** | 架构静态约束 + `core/lifecycle` 并发锁测试 |
| INV-02 | `guardrm` | 删除护栏预过滤健全性与 PowerShell `=` 参数保真 | **发现反例并修复** | `internal/guardrm/property_test.go` |
| INV-03 | `rules` | `.gitignore` 字符类语义等价与否定支配 | **发现 3 处反例并修复** | `internal/rules/property_test.go` |
| INV-04 | `core/internal/pathcheck` | `SamePath` 与 `IsInside` 的 UTF-8 折叠一致性 | **发现反例并修复** | `internal/core/internal/pathcheck/property_external_test.go` |
| INV-05 | `core/internal/fileio` · `core/ledger` | `FileStamp` / `NoticesQuiet` / `grave-notice` 缓存抗陈旧与线性一致性 | **发现反例并修复** | `internal/core/internal/fileio/stamp_property_external_test.go`, `internal/core/ledger/property_test.go` |
| INV-06 | `winfs` · `core/lifecycle` | `AtExpectedPathBatch` 与逐条校验等价及身份安全 | **已证明** | `internal/winfs/property_windows_test.go` |
| INV-07 | `core/ledger` | 冷索引快速路径等价、指纹全字段敏感与编解码双射 | **已证明** | `internal/core/ledger/property_test.go` |
| INV-08 | `core/lifecycle` | 账本状态机守恒与崩溃恢复幂等性 | **已证明** | `internal/core/lifecycle/property_external_test.go` |
| INV-09 | `core/lifecycle` · `winfs` | 永久删除唯一入口、双重核验与活跃身份保护 | **已证明** | `internal/core/lifecycle/purge_protection_external_test.go` |
| INV-10 | `core/lifecycle` | 回收模式失败保留原文件不变量 | **已证明** | `internal/core/lifecycle/property_external_test.go` |
| INV-11 | `core/lifecycle` · `pathutil` | 跨卷同盘下葬零拷贝与复活父链/命名边界 | **已证明** | `internal/core/lifecycle/resurrect_name_property_test.go`, `internal/pathutil/property_test.go` |
| INV-12 | `containercli` | 容器全 ID 钉死、防碰撞、附带删除检测与引擎时钟单调 | **已证明** | `internal/containercli/property_external_test.go` |
| INV-13 | `hook` · `userdirs` | 1.x 兼容、路径穿越拒止与表驱动适配器失败关闭 | **已证明** | `internal/hook/property_test.go`, `internal/userdirs/property_test.go` |
| INV-14 | `site/landing` | 官网展示沙箱对象/字节守恒与跨 OS 发布资产 URL 合法性 | **发现 5 处反例并修复** | `site/landing/src/demo/api.property.test.ts`, `site/landing/src/lib/release.property.test.ts`, `site/landing/src/lib/lab-state.property.test.ts` |
| INV-15 | `winfs` · `core/lifecycle` | Windows NTFS 原始 UTF-16 孤立代理项与字面量 `U+FFFD` 精确区分不变量 | **发现真实反例并修复** | `internal/winfs/utf16_windows_test.go`, `internal/winfs/burial_directory_windows_test.go`, `internal/winfs/purge_windows_test.go`, `internal/core/lifecycle/burial_tree_test.go` |
| INV-16 | `gui` · `watch` · `core/lifecycle` | 桌面端文件夹策略异步扫描非阻塞、防连点幂等与删后不复活不变量 | **发现真实反例并修复** | `internal/gui/watch_scan_test.go`, `internal/watch/reconcile_test.go`, `internal/core/lifecycle/watch_direct_test.go` |
| INV-17 | `watch` · `core/lifecycle` · `winfs` | 递归空目录零重叠叶子状态机、`EmptySince` 计时与 POSIX 受信任锚点重建不变量 | **已证明** | `internal/watch/empty_dir_test.go`, `internal/core/lifecycle/watch_empty_dir_test.go`, `internal/core/lifecycle/restore_posix_anchor_test.go`, `internal/winfs/restore_unix_test.go` |

---

## INV-01：跨锁偏序与无死锁定理

- **涉及模块**：`internal/core/lifecycle`、`internal/core/ledger`
- **形式化规约**：
  定义锁集合 $L = \{\text{sweep.lock},\ \text{graveyard.lock},\ \text{store.lock},\ \text{audit.lock}\}$ 上的严格偏序：
  $$\text{sweep.lock} \prec \text{graveyard.lock} \prec \text{store.lock} \prec \text{audit.lock}$$
  任何调用路径在已持有锁 $l_1$ 的状态下请求另一把锁 $l_2$，必满足 $l_1 \prec l_2$。
- **证明概要**：
  1. `Sweep` 与 `Bury` 先以非阻塞/限时方式获取 `sweep.lock`（顶层锁），其内调用 `recoverManifests` / `commitBurialPrefix` 获取 `graveyard.lock`；
  2. `Resurrect`、`Purge`、`ReadGraveyard`、`recoverManifests` 在 `graveyard.lock` 内调用 `Store.Read` / `Store.UpdateGraveyard` / `Store.Confirm` 获取 `store.lock`；
  3. `Store.loadGraveyardForReference` 与 `Store.UpdateHot` 仅在已持有的 `store.lock` 内运行，从不申请 `graveyard.lock` 或 `sweep.lock`；
  4. `Store.RecordCommitted` / `FlushAudit` 获取 `audit.lock`，且审计写入在 `store.lock` 释放后执行（或于事务提交尾部单独获取），从不反向申请 `store.lock`、`graveyard.lock` 或 `sweep.lock`；
  5. 辅助锁 `grave-notice-paths.lock` 仅在 `saveHot` 尾部以 `TryLockExclusive` 非阻塞尝试，拿不到直接跳过，不形成等待边。
  等待图（Wait-For Graph）为严格有向无环图（DAG），故不存在环路死锁。$\square$

---

## INV-02：删除护栏预过滤健全性与 PowerShell `=` 参数保真

- **涉及模块**：`internal/guardrm`
- **形式化规约**：
  1. **预过滤健全性（Soundness）**：对任意字符串 $c \in \Sigma^*$ 与任意受支持 Shell $s \in \{\text{Bash}, \text{PowerShell}, \text{CMD}\}$：
     $$\neg\text{maybeDeletionText}(c) \implies \text{fullDetect}(c, s) = \varepsilon \ \land\ \text{EmbeddedDeletion}(c) = \varepsilon$$
  2. **快速跳过健全性**：
     $$\text{isPlainSafeNonDeletion}(c) \implies \text{Deletion}(c, s) = \varepsilon \ \land\ \text{Suggest}(c, \text{ctx}).\text{equivalent} = c$$
  3. **PowerShell 原生参数 `=` 保真**：在 PowerShell 中，位于命令位置之后的原生工具（`git`、`docker`、`docker-compose`、`podman`、`podman-compose`、`wsl`）的任意 `k=v` 或 `$var=val` 参数不得被拆分为 PowerShell 赋值语句而截断后续删除子命令。
- **预过滤健全性证明概要**：
  当 $\text{maybeDeletionText}(c) = \text{false}$ 时，$c$ 必仅含 7-bit ASCII 字符，且不含引号（`'`, `"`）、反引号（`` ` ``）、转义/展开符（`\`, `^`, `%`, `$`）和换行（`\r`, `\n`），且不含任一 2 字节 ASCII 小写种子集合：
  $$S = \{\text{rm}, \text{ri}, \text{rd}, \text{re}, \text{de}, \text{do}, \text{er}, \text{cl}, \text{cm}, \text{pr}, \text{pw}, \text{po}, \text{fi}, \text{xa}, \text{un}, \text{ws}\}$$
  由于无引号/转义/续行/非 ASCII 弯引号，各 Shell 解析出的命令词必然是原文的连续字面子串；而 `commandDeletion`、`bashCommandDeletion`、`cmdLineWSLDeletion` 与 `wordDeletion` 识别的全部命令及关键词（`rm`, `rmdir`, `del`, `ri`, `rd`, `erase`, `remove-item`, `clean`, `docker`, `podman`, `wsl`, `cmd`, `powershell`, `pwsh`, `find`, `-delete`, `xargs`, `prune`, `unregister`）均至少包含 $S$ 中的一个 2 字节连续子串；`EmbeddedDeletion` 必需 `` ` `` 或 `$(`。因此无一可匹配。$\square$
- **发现的真实反例与修复**：
  - **反例**：在 PowerShell 下，`git -c $k=false clean -fd`、`docker compose -f $f=b.yml down -v`、`podman --storage-opt $k=nodev volume rm cache`、`wsl --cd $d=sub --unregister Ubuntu` 均返回 `""`（绕过删除护栏）。
  - **根因**：`psScanner.word()` 在遇到前导 `$var` 时提前返回 `"\x00"` 以便处理 `$x=rm foo`；紧随其后的 `=` 进入 `psScanner.code()`，而 `detect.go` 原先仅在 `nativeEqualsCommand(words[0]) && strings.HasPrefix(words[len(words)-1], "-")` 时拼接 `=`，既漏掉 `git`，也拒绝拼接非 `-` 开头的 `$k=v` 参数，导致 `flush()` 截断命令并丢弃前置程序名。
  - **修复**：在 `internal/guardrm/wsl.go` 将 `"git"` 加入 `nativeEqualsCommand`，并在 `internal/guardrm/detect.go` 对 `len(words) > 1 && nativeEqualsCommand(words[0])` 统一拼接 `=` 参数（同时保留 `$x = ...` 与 `@{ k = ... }` 的赋值切分）。
  - **固化测试**：`internal/guardrm/property_test.go`（2000 组随机命令预过滤健全性 + 1500 组 `Suggest` 快速路径健全性 + PowerShell `=` / CMD `^` / 容器参数属性测试）。

---

## INV-03：`.gitignore` 规则编译器语义等价与否定支配不变量

- **涉及模块**：`internal/rules`
- **形式化规约**：
  1. **Glob 语义等价**：对任意合法模式 $p$ 与斜杠相对路径 $x$，
     $$\text{compile}(p).\text{MatchString}(x) \iff \text{refGlobMatch}(p, x)$$
     且字符类 `[...]` / `[!...]` 永不匹配路径分隔符 `'/'`。
  2. **否定支配（Negation Dominance）**：对任意规则集 $S$、绝对路径 $p$ 与目录标记 $d$：
     $$S.\text{Protects}(p, d) = \text{true} \implies S.\text{Match}(p, d).\text{ok} = \text{false}$$
  3. **目录折叠安全**：若存在任意锚定否定规则在当前平台大小写折叠语义下可匹配目录 $D$ 内的路径，则 $\text{collapsible}(D) = \text{false}$。
- **发现的 3 处真实反例与修复**：
  - **反例 A（字符类边界破坏）**：
    - `[!-z]` 被直接拼接为 `[^/-z]`，RE2 将其解析为区间 `'/'..'z'`，导致所有数字、大小写字母全部误判为不匹配；
    - `[/-9]` 丢弃 `'/'` 后变为 `[-9]`（只匹配 `'-'` 和 `'9'`，漏掉 `'0'..'8'`）；
    - `[.-/]` 丢弃 `'/'` 后变为 `[\.-]`（凭空把 `'-'` 纳入匹配集）；
    - `[/]` 丢弃 `'/'` 后变为 `[]` 触发语法报错；`[!a-/]` 未拒绝倒序区间。
    - **修复**：`internal/rules/parse.go` 中保留类体完整区间，在 `compileCharClass` 内按平台标志（Windows/macOS 启用 `syntax.FoldCase`）用 `regexp/syntax.Parse` 在取补之前完成大小写折叠，再统一从解析后的 rune 区间中减去 `'/'`（空集输出 `[^\x00-\x{10ffff}]`）。
  - **反例 B（多字节 UTF-8 折叠前缀切片）**：
    - 规则 `k/ 1d` + `!K/keep/**`（`K` 为 U+212A，UTF-8 占 3 字节，与 1 字节 `k` 大小写折叠等价）下，`hasPrefixFold("K/keep/", "k/")` 执行 `s[:len(prefix)]` 切在 UTF-8 字符中间返回 `false`，错误折叠了含保护子树的目录 `k/`。
    - **修复**：`internal/rules/rules.go` 将 `hasPrefixFold` 改为按 rune 步进的 `equalFoldRune` 前缀匹配。
  - **反例 C（`Set.Match` 先折叠祖先导致覆盖受保护目标）**：
    - 规则 `*.log 1d` + `!*.keep.log` 下，对尚未落盘的路径 `a.log/a.log/x.keep.log`，`Protects` 返回 `true`，而 `Match` 在扫描祖先 `a.log` 时因目录不存在判为可折叠并直接返回正向匹配，违反否定支配不变量。
    - **修复**：`Set.Match` 先沿路径全部前缀（$k = 1 \dots n$）完成否定规则扫描，任一前缀或目标本身命中否定即立即返回未匹配。
  - **固化测试**：`internal/rules/property_test.go`（独立回溯参考引擎 1200×8 组等价验证 + 字符类反例集 + Unicode 折叠折叠安全 + `Protects ⟹ ¬Match` 300 组随机路径验证）。

---

## INV-04：`SamePath` 与 `IsInside` 的 UTF-8 折叠代数一致性

- **涉及模块**：`internal/core/internal/pathcheck`、`internal/core/guard`
- **形式化规约**：
  对任意路径 $a, b, d, p$ 与非空合法文件名 $c$：
  1. 自反与对称：$\text{SamePath}(a, a)$，$\text{SamePath}(a, b) \iff \text{SamePath}(b, a)$；
  2. 反自反与目录边界：$\neg\text{IsInside}(a, a)$，且 $\neg\text{IsInside}(p + \text{"x"}, p)$；
  3. 折叠包含一致性：$\text{SamePath}(d, p) \implies \text{IsInside}(\text{Join}(d, c), p)$。
- **发现的真实反例与修复**：
  - **反例**：`SamePath("C:\\K", "C:\\k") == true`，但 `IsInside("C:\\K\\file.txt", "C:\\k") == false`（同样发生于 `s` 与长 s `ſ` U+017F），导致 `Guard.ProtectedReason` 拒绝 `C:\K` 却放行其子文件 `C:\K\file.txt`。
  - **根因**：`pathcheck.IsInside` 使用 `child[len(parent)]` 与 `strings.EqualFold(child[:len(parent)], parent)` 按字节索引切片，当折叠等价字符 UTF-8 字节长度不同时直接切入多字节序列内部。
  - **修复**：`internal/core/internal/pathcheck/safety.go` 改为按 rune 步进的 `trimFoldPrefix(child, parent)`，确认折叠前缀耗尽后剩余串长度 $\ge 2$ 且首字节为路径分隔符。
  - **固化测试**：`internal/core/internal/pathcheck/property_external_test.go`（显式反例集 + 500 组随机路径代数属性测试）。

---

## INV-05：`FileStamp`、`NoticesQuiet` 与并发 `grave-notice` 缓存线性一致性

- **涉及模块**：`internal/core/internal/fileio`、`internal/core/ledger`
- **形式化规约**：
  1. **防陈旧印记**：对文件执行任意原子替换（即使新文件字节数与 `ModTime` 完全相同）、追加、截断或改写后，新旧 `FileStamp`（含 128 位 `FileID`、卷号、大小、`ModTick`、`ChangeTick`）必不相等；
  2. **`NoticesQuiet` 严格性**：常驻进程之外的任何进程替换 `store.json` 后，`NoticesQuiet()` 必返回 `false`；
  3. **并发 `grave-notice` 缓存线性一致性**：`loadNoticeCache` 绝不会把早于当前磁盘版本的旧内容写入缓存并服务后续读取。
- **发现的真实反例与修复**：
  - **反例**：`internal/core/ledger/store_replay.go` 中 `quietMark` 仍仅保存 `(Size, ModTime)`。当另一进程原子替换 `store.json` 为同字节数且落在同时间戳刻度（或保留 `ModTime`）的新账本时，`NoticesQuiet()` 误返回 `true`，导致 hook 漏报新提议或回执。
  - **修复**：将 `quietMark` 升级为完整 `FileStamp`（`statStamp(path)`），`NoticesQuiet()` 校验 `quiet.stamp.Valid && err == nil && stamp == quiet.stamp`，并同步更新 `internal/cli/mcp/mcp_test.go` 中的 `resident-quiet-any-file` 变异锚点。
- **并发 `grave-notice` 缓存线性一致性证明概要**：
  设读操作 $R$ 在时刻 $t_1$ 读取 `epoch` 为 $g$、随后打开文件读取字节并得到句柄印记 $S_1$；写入操作 $W$ 通过原子改名产生新印记 $S_2 \ne S_1$ 并调用 `invalidateNoticeCache` 递增 `epoch`：
  - 情形 1（同进程并发写）：若 $W$ 在 $R$ 写入缓存锁之前完成，`noticeCache.epoch > g`，CAS 失败，丢弃写入；若 $W$ 在 $R$ 写入缓存之后完成，`invalidateNoticeCache` 立即删除该键；
  - 情形 2（跨进程并发写）：`storeNoticeCache` 写缓存前再次 `statStamp(name)`，若见 $S_2 \ne S_1$ 则放弃缓存；即便跨进程替换发生在二次 `statStamp` 之后，下一次 `loadNoticeCache` 首步即执行 `statStamp(name)`，见 $S_2 \ne S_1$ 必判为缓存未命中并重新读取。$\square$
- **固化测试**：`internal/core/internal/fileio/stamp_property_external_test.go`（40 步随机替换/追加/截断序列）、`internal/core/ledger/property_test.go`（`TestNoticesQuietRejectsSameSizeSameMtimeReplacement`）。

---

## INV-06：`AtExpectedPath` / `AtExpectedPathBatch` 身份与路径安全不变量

- **涉及模块**：`internal/winfs`、`internal/core/lifecycle`
- **形式化规约**：
  1. 批量等价性：对任意长度相同的 `(paths, wants)`，$\text{AtExpectedPathBatch}(paths, wants)[i] = \text{AtExpectedPath}(paths[i], wants[i])$（含 $\ge 64$ 条并发分片路径）；
  2. 失败关闭安全边界：当目标满足以下任一条件时必返回 `false`：
     - `FileID` 全零或长度非法；
     - 路径非绝对、未规范化（`filepath.Clean(p) != p`）或含 8.3 短名 `~`；
     - 卷根与期望不符；
     - 位于远程设备或非本地磁盘；
     - 目标本身或任一祖先目录为重解析点（junction/symlink）；
     - 普通文件硬链接数 $> 1$。
- **证明概要**：
  `AtExpectedPathBatch` 按 `filepath.Dir(path)` 对 `noReparseDirChain(dir)` 去重，仅对祖先链全部无重解析点的索引调用与单条入口完全相同的 `atExpectedPathTarget(path, want)`；每个 worker 仅写入互斥槽位 `out[i]`，无共享写竞争。$\square$
- **固化测试**：`internal/winfs/property_windows_test.go`（72+ 项跨 64 并发阈值、混合普通文件/目录/硬链接/junction 祖先/全零 FileID/错卷/8.3 短名/未规范化路径）。

---

## INV-07：账本冷索引、冷指纹与编解码双射不变量

- **涉及模块**：`internal/core/ledger`
- **形式化规约**：
  1. `graveyardPathKey` 的 ASCII 栈缓冲快速路径与 `unicode.SimpleFold` 最小码点慢路径在全输入域等价；
  2. `graveyardIdentityKey` 的无反射 JSON 拼接快速路径与 `json.Marshal(id.Normalized())` 等价；
  3. `graveyardFingerprint`（`coldHasher`）对 `State.DataID`、`Burial` 与 `RestoreCleanup` 任一持久化字段的变化敏感；
  4. `packLedger` / `unpackLedger` 在账本 v15–v18 上构成无损双射；
  5. `BurialReferenceID` 对所有纯数字形态（含 `#` 前缀、正负号、超 `int64` 溢出或带空白）均归类为数字 ID，绝不静默退回文件名匹配。
- **证明概要**：
  - ASCII 字母 `a-z`/`A-Z` 在 Unicode `SimpleFold` 环中的最小码点恒为大写 `A-Z`（`0x41..0x5A`），其余 ASCII 字符均构成单元素环，故快速路径与慢路径输入 SHA-256 的字节序列逐字节一致；
  - `Identity` 结构体三个 JSON 字段均无 `omitempty`，`appendJSONSafeASCII` 遇任何需转义字符（`<0x20`, `>=0x80`, `"`, `<`, `>`, `&`）均回退至 `json.Marshal`，且转义 `\` 为 `\\`，故输出逐字节一致；
  - `internParents` / `internOperation` 采用长度前缀二进制键，具有单射性，不发生表项错合并。$\square$
- **固化测试**：`internal/core/ledger/property_test.go`。

---

## INV-08：账本状态机守恒与崩溃恢复幂等性

- **涉及模块**：`internal/core/lifecycle`
- **形式化规约**：
  在任意合法操作序列 $\sigma \in \{\text{Add}, \text{Extend}, \text{Cancel}, \text{Bury}, \text{Resurrect}, \text{Sweep}, \text{Purge}\}^*$ 下，每一步结束后均保持：
  1. **ID 唯一与单调边界**：`Items`、`Burials`、`Proposals`、`Watches` 中全部 ID 互不相同，且均满足 $1 \le \text{id} < \text{NextID}$；
  2. **对象互斥守恒**：每个创建的文件恰处于 `{未跟踪在盘, 跟踪中在盘, 已下葬在墓地, 已火化}` 之一，内容无静默丢失；
  3. **统计单调与守恒**：`Buried`、`Resurrected`、`Purged` 单调不减，且 $\text{Resurrected} + \text{Purged} \le \text{Buried}$；
  4. **崩溃恢复幂等**：在 `MovePinned` 之后、账本提交之前中断时，独立清单保留于墓地根；后续多次 `Sweep` 仅补记一次，不重复计数。
- **证明概要**：
  所有状态迁移均通过 `Store.UpdateHot` / `Store.UpdateGraveyard` 在排他锁下原子落盘；下葬前先写清单再 `MovePinned`，提交成功后才删清单；若提交失败，清单保持 `pending` 状态，下次恢复经 `verifyGrave` 校验后仅一次入账并移除清单。$\square$
- **固化测试**：`internal/core/lifecycle/property_external_test.go`。

---

## INV-09：永久删除唯一入口与活跃身份保护不变量

- **涉及模块**：`internal/core/lifecycle`、`internal/core/fs`、`internal/winfs`
- **形式化规约**：
  1. 整个代码库中对用户内容的永久删除仅通过 `Service.Purge` → `FS.PurgeGrave` 执行；
  2. 每次 `PurgeGrave` 必先通过 `verifyGrave`（确认坟墓位于本账本墓地根下一级、目录 ID 匹配 `GraveID`、仅含唯一载荷且身份匹配 `Identity`），并在账本持久确认 `PurgeIntent` 之后才开始删除；
  3. 若存在活动登记，逐项解除链接前在 `PurgePlan.Guard`（持 `store.lock` 读锁）内核对对象身份不在 `ProtectedIDs` 中，命中或无法核验时立即返回 `ErrUnsafe` 保留坟墓。
- **证明概要**：
  `beginPurge` / `reservePurgeBatch` 均调用 `Store.Confirm` 在写锁内落盘确认 `PurgeIntent` 后才进入 `purgeVerified`；`PurgePlan.WithObject` 在每次真实 unlink 前均进入 `Guard` 回调核验活跃身份集合。$\square$

---

## INV-10：回收模式失败保留原文件不变量

- **涉及模块**：`internal/core/lifecycle`
- **形式化规约**：
  当配置为 `ModeRecycle` 且 `FS.Recycle(path, id)` 返回任意非 nil 错误时：
  1. 原文件必须完整留在原路径且内容未损；
  2. 绝不退化为 `os.Remove` 或永久删除；
  3. 账本条目保留并写入指数退避（`Attempts++`、`NextAttempt > now`），仅 `ErrUnsafe` 转拒绝保留原物。
- **证明概要**：
  `recyclePrepared` 在 `FS.Recycle` 失败时直接返回 `failedMove(out, err)`（动作 `ActionRetry` 或 `ActionRefused`），无任何降级删除分支；`commitOutcome` 仅对 `ActionRetry` 累加退避并保留 `st.Items` 记录。$\square$
- **固化测试**：`internal/core/lifecycle/property_external_test.go`（`TestPropertyRecycleFailureRetainsOriginalFile`）。

---

## INV-11：跨卷零拷贝下葬与复活父链/命名边界不变量

- **涉及模块**：`internal/core/lifecycle`、`internal/pathutil`
- **形式化规约**：
  1. `pathutil.VolumeRoot` 幂等且 `pathutil.Parent` 在有限步内收敛到卷根不动点；
  2. `graveyardRoot(path)` 始终将墓地置于与 `path` 相同的卷根下，确保下葬恒为同卷原子改名而非跨卷拷贝，并以 `<ledgerKey>.owner` 绑定数据目录 128 位身份防止键冲突；
  3. 复活通过固定父目录句柄 `MovePinnedInto` 执行单层不覆盖改名；冲突时 `resurrectName(path, n)` 对所有 $n \in [1, 1000]$ 保证：
     - 输出合法 UTF-8；
     - 文件名长度 $\le 255$ 平台单位（Windows 为 UTF-16 code units，POSIX 为 UTF-8 字节），绝不拆分代理对；
     - 不等于原路径且对不同 $n$ 互异。
- **固化测试**：`internal/pathutil/property_test.go`、`internal/core/lifecycle/resurrect_name_property_test.go`。

---

## INV-12：容器生命周期身份钉死与外部接管识别不变量

- **涉及模块**：`internal/containercli`
- **形式化规约**：
  1. `ValidFullID` 仅接受 64 字符规范小写十六进制容器全 ID；`ParsePSEntries` 对 JSON 数组与 NDJSON 输出等价，任一短 ID 或大写 ID 均立即返回 `errIdentity`；
  2. `CheckNameCollision` 拒止任何其他容器以目标全 ID 作为名称；`CheckRemoval` 检测 `rm` 前后快照中除目标外任意容器的附带消失；
  3. `Reclaimed` 仅比较容器引擎回报的 `StartedAt` 时间戳（绝不与本机时钟比对），运行中或 `StartedAt` 变化即判为外部接管；
  4. `StopWait` 对负超时返回安全上限 `24h`，对极大值饱和至 `math.MaxInt64` 不溢出；
  5. `AttributeBinds` 当绑定挂载跨越多个 Git 项目时返回空（拒绝模糊归属）。
- **固化测试**：`internal/containercli/property_external_test.go`。

---

## INV-13：1.x 兼容、用户目录穿越拒止与表驱动适配器安全不变量

- **涉及模块**：`internal/userdirs`、`internal/hook`
- **形式化规约**：
  1. 1.x 环境变量 `OBIT_HOME`、`OBIT_CONFIG_DIR`、`OBIT_USER_HOME` 持续生效；全部 27+ 表驱动 Agent 目录解析器在隔离环境下均返回规范绝对路径，且拒止 profile/suffix 中的 `..`、`/`、`\`、`:`、NUL 与尾随点/空格；
  2. 全部表驱动 `claudeCompatSpecs` 与 `bridgeHostSpecs` 适配器满足：事件冲突必报错、未知事件返回 `ErrSkip`、未确认本地执行环境的 `PreToolUse` 必带非空 `SkipReason`（失败关闭）、编码输出上下文严格受 `maxContext` 预算约束。
- **固化测试**：`internal/userdirs/property_test.go`、`internal/hook/property_test.go`。

---

## INV-14：官网展示沙箱守恒与跨 OS 发布资产 URL 不变量

- **涉及模块**：`site/landing/src/demo/api.ts`、`site/landing/src/lib/release.ts`、`site/landing/src/lib/lab-state.ts`
- **形式化规约**：
  1. **字节数守恒**：任意时刻 `Summary().graveBytes === Graveyard().graveBytes`（统一通过 `localGraveBytes` 统计本地墓地字节数）；
  2. **计数非负**：任意时刻 `Summary().decisionCount >= 0`；
  3. **对象守恒**：经任意 `Extend`/`Cancel`/`Bury`/`ExtendGraves`/`Resurrect`/`Purge` 序列后，`items.length + burials.length + graveyard.restored.length + canceled + purged === initialTotal`，复活记录写入 `restored` 而不蒸发；
  4. **严格正寿命解析**：`parseLifespanHours` 仅接受 `^(\d+[smhdw])+$` 且总时长 $> 0$ 的输入；`"0d"`、负数与非法串必返回错误且不修改到期时间；
  5. **跨 OS 下载 URL 合法性**：对任意快照与 OS，`resolveDownload` 产出的所有 `url` 与 `mirrorUrl` 均非空、以 `https://` 开头、路径段无双斜杠 `//`、版本号无重复 `vv` 前缀，且国内镜像恒指向 `https://cn.obituary.woodfish.site/download/v<ver>/<asset>`；
  6. **估算器与雷达边界**：空间节省估算与雷达勾选汇总恒为有限非负数且单调有界。
- **发现的 5 处真实反例与修复**：
  1. `demo/api.ts` 中 `Summary()` 对全部 `burials` 求和而 `Graveyard()` 过滤 `!b.kind`，带 `kind` 且 `size > 0` 时字节数打架 → 统一抽取 `localGraveBytes`；
  2. `demo/api.ts` 中 `decisionCount - 1` 缺下界，清零后变 `-1` → 改为 `Math.max(0, baseSummary.decisionCount - 1)`；
  3. `demo/api.ts` 中 `Resurrect` 仅 `splice` 且 `Graveyard` 硬编码 `restored: []`，复活对象蒸发 → 持久化 `restored` 回执列表并在 `Graveyard()` 返回副本；
  4. `demo/api.ts` 中 `hoursOf("0d") || 24` 将零值和非法单位静默延 24 小时 → 改为严格 `parseLifespanHours`，非法输入返回 `{ ref, error }` 保持时间戳不变；
  5. `lib/release.ts` 中未规范化前导 `v`、前导 `/` 与空 `directUrls` 项，可产生 `/download/vv3.0.0/` 或空 URL → 新增 `normalizeVersion`、`normalizeAssetName`、`validDirectUrl`。
- **固化测试**：`site/landing/src/demo/api.property.test.ts`、`site/landing/src/lib/release.property.test.ts`、`site/landing/src/lib/lab-state.property.test.ts`。

---

## INV-15：Windows NTFS 原始 UTF-16 孤立代理项与字面量 `U+FFFD` 精确区分不变量

- **涉及模块**：`internal/winfs`、`internal/core/lifecycle`
- **形式化规约**：
  定义原始 NTFS 文件名码元序列 $u \in \text{uint16}^*$ 的合法谓词 $\text{ValidUTF16NoNUL}(u)$：
  1. 对所有下标 $i$，$u_i \ne \text{0x0000}$；
  2. 每个高代理项 $u_i \in [\text{0xD800}, \text{0xDBFF}]$ 必紧邻低代理项 $u_{i+1} \in [\text{0xDC00}, \text{0xDFFF}]$；
  3. 每个低代理项 $u_i \in [\text{0xDC00}, \text{0xDFFF}]$ 必紧接于高代理项 $u_{i-1} \in [\text{0xD800}, \text{0xDBFF}]$ 之后。
  在此定义下，Windows 文件系统边界必须同时保持：
  1. **无损双射（Lossless Bijection）**：对任意满足 $\text{ValidUTF16NoNUL}(u)$ 的序列（包含合法 BMP 字面量 `U+FFFD` / `0xFFFD` 与非 BMP 代理对），`decodeUTF16Strict(u)` 必返回合法 UTF-8 字符串 $s$，且 $\text{utf16.Encode}(\text{[]rune}(s)) = u$；含字面量 `U+FFFD` 的普通文件与目录在墓地模式与回收站模式下均可正常完成下葬、无损复活与火化；
  2. **孤立代理项严格拒止（Fail-Closed Surrogate Rejection）**：对任意 $\neg\text{ValidUTF16NoNUL}(u)$（孤立高代理项、孤立低代理项、反转代理对或内嵌 NUL），在进入 Go 有损 UTF-8 解码之前即于原始 `[]uint16` 边界返回包装 `corefs.ErrUnsafe` 的错误，即使同目录存在字面量 `U+FFFD` 兄弟文件也绝不发生别名混淆；
  3. **父目录登记保留（Parent Retention）**：目录遍历遇到不安全子项（含孤立代理项）时，`walkBurialTree` 返回重试错误（不暴露裸 `ErrUnsafe` 导致 `ActionRefused`），保留父目录的活动寿命登记且不移动任何文件。
- **发现的真实反例与修复**：
  - **反例**：在 Windows 上对包含合法字面量 `U+FFFD` 文件名（如测试夹具 `a\uFFFD.hmr-0.js`、`a\uFFFD.js`、`b\uFFFD.hmr-1.js`、`b\uFFFD.js`）的目录执行 `obit bury --force` 时，报 `inspect burial descendant ...: unsafe to recycle` 拒绝下葬整棵目录；同类缺陷同时存在于 `PurgeGrave` 的 `purgeChildren` 中，会导致含合法字面量 `U+FFFD` 后代的坟墓无法火化。
  - **根因**：Go 标准库 `os.(*File).ReadDir` / `Readdirnames` 在 Windows 上经 `syscall.UTF16ToString` 将原始 UTF-16 转为 UTF-8，会把真正的孤立 UTF-16 代理项（`0xD800..0xDFFF`）与完全合法的字面量 `U+FFFD`（`0xFFFD`）一并折叠为 `utf8.RuneError`。旧代码在 `internal/winfs/burial_directory_windows.go`（`BurialEntry`）与 `internal/winfs/purge_windows.go`（`purgeChildren`）中以 `strings.ContainsRune(..., utf8.RuneError)` 作为代理项检测，从而误杀合法字面量 `U+FFFD` 文件名。
  - **修复**：
    1. 新增 `internal/winfs/utf16_windows.go`，提供 `decodeUTF16Strict` / `decodeUTF16ZStrict` 及基于已核验目录句柄的 `strictDirEnumerator` / `strictDirFile`（直接调用 `windows.GetFileInformationByHandleEx` + `FileFullDirectoryRestartInfo`/`FileFullDirectoryInfo`），在解码前校验每条目录项的原始 `[]uint16` 码元；
    2. `OpenBurialDirectory` 返回 `strictDirFile`，`BurialEntry` 改为校验 `utf8.ValidString(path)`；`purgeChildren` 改用 `strictDirEnumerator`；`finalPath`、`normalizedComponent`、`HardlinkNames`/`collectHardlinkNames` 同步接入严格 UTF-16 校验；
    3. `internal/core/lifecycle/burial_tree.go` 中 `eachBurialEntry` 将目录读取错误按不可退休的重试错误包装，保持父目录登记保留不变量。
- **固化测试**：
  - `internal/winfs/utf16_windows_test.go`（边界单测 + 5000 组确定性属性测试 `TestPropertyDecodeUTF16StrictBijectionAndSurrogateRejection` + 多页枚举与 `finalPath` 真实 NTFS 孤立低代理项测试）；
  - `internal/winfs/burial_directory_windows_test.go`、`internal/winfs/purge_windows_test.go`、`internal/winfs/recycle_windows_test.go`（字面量 `U+FFFD` 放行与真实 NTFS 孤立高代理项 + 兄弟文件防别名拒止测试，以及 Shell 解析只读校验）；
  - `internal/core/lifecycle/burial_tree_test.go`（`graveyard` / `recycle` 双模式 `bury --force` → `resurrect` 字节与文件名无损往返 → `purge` 端到端测试，以及孤立代理项子项触发 `ActionRetry` 保留父登记测试）。

---

## INV-16：桌面端文件夹策略异步扫描非阻塞、防连点幂等与删后不复活不变量

- **涉及模块**：`internal/gui`、`internal/watch`、`internal/core/lifecycle`
- **形式化规约**：
  定义桌面端锁偏序 `API.healthMu` $\prec$ `API.mu` $\prec$ `watchScanner.mu`（`watchScanner.mu` 为叶子锁，持锁期间不访问磁盘、不调用 `Store`、不反向请求 `API.mu`）。对任意文件夹策略操作序列（并发 `SetWatchApproved`、`SetWatch`、`UpdateWatch`、`UpdateWatchFilters`、`UpdateWatchWithFilters`、`RemoveWatch`、`Watches`、`Summary` 与 `Close`）：
  1. **非阻塞响应**：策略变更接口仅在 `API.mu` 内完成路径/Guard 校验、热账本持久化与异步任务入队，绝不在 `API.mu` 内同步扫描子目录；后台扫描 goroutine 绝不请求 `API.mu`；
  2. **防连点幂等**：同一目录以相同参数重复调用 `SetWatchApproved` 时，`Service.SetWatchApproved` 保持 `(ID, Rev)` 不变且不写重复审计事件；`watchScanner` 对同一 `(policyID, Rev)` 在 `scanning` 或 `ready` 状态下绝不启动第二个并发扫描 goroutine；
  3. **删后不复活**：调用 `RemoveWatch` / `RemoveWatchID` 后，对应策略的后台扫描 `context.CancelFunc` 立即触发，扫描条目按单调世代号 `gen` 移除；即使后台 goroutine 处于取消竞态窗口内：
     - `Service.inspectContext` 将 `ctx` 透传至 `Guard.CheckContext`，立即中止 `filepath.WalkDir`；
     - `RegisterWatchChild` 在 `store.lock` 内经 `watchRegistrationPolicy` 核对 `(ID, Rev, ConsentApproved)`，与 `RemoveWatch` 全序互斥，绝不向已删策略写入条目；
     - 退出写回状态时核对 `cur != nil && cur.gen == gen`，绝不复活已删扫描状态；
  4. **优雅降级与零泄漏**：单子目录触发 `WalkLimit`、权限拒绝或稳定性上限时汇总至 `WatchScanDegraded`（`WarningCount` + `SampleError`），不中止兄弟条目且不以巨型错误串轰炸提示；`gui.Close(api)` 取消全部在途上下文并等待 `WaitGroup` 归零。
- **发现的真实反例与修复**：
  - **反例（Issue #31）**：用户在桌面端「设置 -> 选择文件夹 -> 添加策略」选择包含大量子目录与文件的大文件夹后，界面白屏卡死很久，反复点击后集中弹出大量提示。
  - **根因**：`API.SetWatch*` / `API.UpdateWatch*` 持有全局 `API.mu` 同步执行 `watch.Reconcile(a.deps.Service)`；其内 `Service.inspect` 调用 `Guard.Check(context.Background())` 递归遍历每个子目录最多 200,000 项且不可取消；同时 `SetWatchApproved` 重复提交会递增 `Rev`，前端 `AddWatchForm` 缺少提交防连点保护，`ToastProvider` 缺少去重与上限。
  - **修复**：
    1. `internal/core/lifecycle`：`inspectContext` 透传 `s.Store.Context()` 至 `Guard.CheckContext`；`upsertApprovedWatch` 在配置未变且已显式批准时保持幂等；
    2. `internal/watch`：新增支持 `ctx` 取消、节流进度回调与非致命错误汇总的 `ReconcilePolicy`；
    3. `internal/gui`：新增有界并发、世代隔离、可取消的 `watchScanner`（`internal/gui/watch_scan.go`）与 `gui.Close`（接入 `cmd/obit-gui` `OnShutdown`），所有 `SetWatch*` / `UpdateWatch*` / `Approve` 异步触发扫描并立即释放 `API.mu`；
    4. 前端：`AddWatchForm` 增加同步 ref + 状态防连点保护、策略行展示后台扫描进度与降级摘要并在扫描完成后自动刷新，`ToastProvider` 增加同类去重与可见条数上限。
- **固化测试**：`internal/gui/watch_scan_test.go`（2,020 文件深层大目录非阻塞回归、12 并发防连点零重复 goroutine、删后不复活取消、受限子树降级摘要与多随机种子 `-race` 属性测试 `TestWatchScannerPropertyConcurrentOperations`）、`internal/watch/reconcile_test.go`、`internal/core/lifecycle/watch_direct_test.go`。

---

## INV-17：递归空目录零重叠叶子状态机、`EmptySince` 计时与 POSIX 受信任锚点重建不变量

- **涉及模块**：`internal/core/ledger`、`internal/core/lifecycle`、`internal/watch`、`internal/winfs`
- **形式化规约**：
  1. **INV-17.1（父子零重叠不变量）**：
     对任意启用了 `Scope == recursive` 与 `CleanEmptyDirs == true` 的策略 $P$，其下非空子目录永不进入 `st.Items`；`st.Items` 中归属 $P$ 的条目仅可能为叶子普通文件（`IsDir == false`）或叶子空目录（`IsDir == true && Watch != nil && Watch.EmptyDir == true`）。对任意两条活跃项 $a, b \in \text{st.Items}$，$\neg\text{overlapsPath}(a.\text{Path}, b.\text{Path})$ 恒成立；一旦空目录 $D$ 被放入新文件或子目录，下轮扫描先产出 `WatchOpWithdraw(empty-dir-repopulated)` 删除 $D$ 并剥离其待审提议，再登记新子项。
  2. **INV-17.2（可清理叶子空目录谓词 `IsCleanableEmpty(D)`）**：
     目录 $D$ 被判定为可清理空目录当且仅当以下 6 条全部满足：
     - $D$ 为普通目录（`Lstat` 非 symlink/junction/重解析点/挂载点），与策略根同卷，非 `watchRoot`，非其他任何 `WatchPolicy` 根目录；
     - $D$ 不命中 `IgnoreDirs` 且不是任何 `IgnoreDirs` 规则的祖先目录，不进入嵌套 `.git` 仓库（$D$ 本身不含 `.git`；当策略根目录本身位于 Git 仓库内时仅跳过被 Git 追踪文件与 `.git` 目录，允许清理未追踪的空目录）；
     - `OpenBurialDirectory` 枚举直接子项集合 $E$ 不含**任何子目录**（即使子目录也为空，严格只认叶子空目录）；
     - $E$ 不含 **`desktop.ini`**（不区分大小写，绝对保护用户自定义图标/本地化文件夹）；
     - $E$ 不含任何非 `guard.IsSystemMetadata`（非 `.DS_Store` / 非 `Thumbs.db`）的条目；
     - $E$ 中每个 `.DS_Store` 或 `Thumbs.db` 均须满足：`Lstat` 普通文件（非 symlink/重解析点）、`Nlink == 1`、体积 $\le 1\text{ MiB}$、同卷、未在 `st.Items` 追踪、未被 `WatchExemptions`/`AutoExemptions` 豁免。
  3. **INV-17.3（`EmptySince` 计时、单步推进与锁内复核）**：
     - 叶子空目录统一以首次连续观测为空的 `EmptySince` 计龄（`ExpiresAt = EmptySince + Lifespan`），不受最后一个文件移出瞬间目录 `mtime` 刷新影响；
     - 到期空目录全走策略级聚合审批卡 `ProposalWatchBurial`，用户拒绝写入 `WatchExemption`，批准前在 `store.lock` 内二次复核 `IsCleanableEmpty`（审批瞬间变非空立即撤回并写 `empty-dir-repopulated` 审计，绝不误删）；
     - 严格自底向上单步推进：下葬叶子空目录绝不同轮级联删除父目录；最多 32 个已确认无子寿命的 `EmptyDir` 可在移入隔离墓地并复核为空后同批落盘 1 代冷快照。
  4. **INV-17.4（POSIX 受信任锚点重建零放宽与拓扑复活收敛）**：
     - 仅当 `Burial.WatchRootID != nil` 且已存在前缀 `ordered[0..k]` 经 `openat(O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC)` 严格校验全部原始 `Identity`（macOS 同步 `F_GETPATH`）并命中 `*b.WatchRootID`、后缀全部 `Reparse == false`、深度 $\le 8$、每级通过 `Guard.ProtectedReason` 时，才允许通过 `mkdirat` + `openat(O_NOFOLLOW)` + 同卷 `Serial` + 非 root `EEXIST` 同 `Uid` + `BeforeRestoreRename` 瞬前 `VerifyRestoreParentChainWithRebuilt` 重建父目录；
     - 非递归记录（`WatchRootID == nil`）100% 沿用现行最严格 POSIX 全链原始 inode 校验，绝不放宽；
     - 批量复活按（路径深度升序 → 目录优先于文件 → ID 升序）执行并按原槽位回填结果；分次复活空目录遇同名普通目录时，仅在目标为同卷普通目录且墓地源绝对空时经 `PurgeGrave` 清理空壳并按 `ActionResurrected` 核销，否则沿用 `(resurrected)` 保护零覆盖。
- **证明概要**：
  1. `discoverRecursive` 在锁外跳过非空子目录并仅为叶子空目录产出候选；当已追踪空目录变为非空时，`WatchOpWithdraw` 恒排在 `prepared.Ops` 之前，`watchBatchState` 在单次 `store.lock` 内先删除旧目录再对新文件校验 `overlapsPath`；
  2. `preflightChildLifespans`、`currentBurialChildren` 与 `verifyMovedEmptyDirGrave` 均以 `OpenBurialDirectory` + `ReadDir(32)` 做 $O(1)$ 复核，移入隔离墓地确认无活跃后代后才在同批 `UpdateGraveyard` 中调用 `entomb`；
  3. `tryPOSIXAnchoredRestoreParent` 在入口以 `b.WatchRootID == nil` 短路返回未处理，确保非递归记录完全不可达；锚点前缀经 `VerifyAndOpenRestorePrefix` 直接移交 pinned `fd`，消灭 `Resolve` + `OpenRestoreParent` 二次按路径打开的 TOCTOU 窗口，并在 `renameat` 前一微秒再次全链复验。$\square$
- **固化测试**：`internal/watch/empty_dir_test.go`（INV-17 随机状态机 PBT、自定义 `desktop.ini` 零误删、`.DS_Store` 硬链接/超 1 MiB 拒止与自底向上单步推进）、`internal/core/lifecycle/watch_empty_dir_test.go`（锁内二次复核审批瞬间回填安全撤回、32 项空目录单代冷快照合批落盘、批量拓扑复活与空壳撞名收敛）、`internal/core/lifecycle/restore_posix_anchor_test.go` 与 `internal/winfs/restore_unix_test.go`（POSIX 锚点重建、非递归零放宽、symlink/跨卷/重名拒绝与 WSL 原生 Linux 实跑）。
