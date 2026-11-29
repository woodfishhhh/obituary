---
title: '墓地有了上限之后：为什么一个超大文件绝不能把老墓挤掉'
description: '给墓地加上容量上限听起来像写一个标准的 FIFO 缓存，但一旦一个 3 GB 的构建产物撞上 2 GB 上限，天真的驱逐算法会把过去一周可复活的 200 座老墓瞬间清空。这篇讲讣告如何在 [graveyard] max_size 里用 Plan A 超大隔离、排除临时墓、防双倍驱逐和无锁预览漂移校验，在控制磁盘占用的同时守住后悔药。'
developmentDate: '2026-11-26'
translationKey: graveyard-capacity-fifo
sequence: 32
draft: false
---

讣告（Obituary）把到期或被拦截下葬的文件移进本地私有墓地，默认保留 7 天，随时可以用 `obit resurrect` 原样救回。只要磁盘空间充裕，按天数保留没有任何问题；但开发者的笔记本 SSD 空间有限，如果 AI agent 几天里连续埋进几个 GB 的测试产物与构建缓存，墓地本身就会把硬盘撑红。

于是用户自然提出了需求：给墓地设一个可选容量上限（`[graveyard] max_size` 或 `obit config --max-size 2GB`，默认不限制），超限时按先进先出自动清理最旧的墓。

写起来听着像一道教科书级的 FIFO 缓存题，**可真正一推演边界，里面藏着一颗足以摧毁用户信任的地雷**：

假设你把墓地上限设成 **2 GB**，里面安安静静躺着最近七天还能复活的 **200 座老墓**（共占 1.6 GB）。这时，一个 **3.0 GB** 的超大构建目录到期准备下葬。如果按普通缓存逻辑「腾出空间直到放得下」去做 FIFO 驱逐——**算法会先把 200 座原本还能挽救的老墓全部永久火化清空，最后发现 3.0 GB 依然超过 2 GB 上限！** 一周的后悔药，因为一个大文件瞬间归零。

<figure>
  <img src="../images/graveyard-capacity-fifo/quota-plan-a.zh.webp" alt="架构对比图：上半展示天真缓存驱逐在 3 GB 文件撞上 2 GB 上限时把 200 座老墓全部清空的后果；下半展示讣告的 Plan A 与严格 FIFO 分流设计：普通超限按时间顺序火化并防双倍驱逐，超大单项零驱逐留在原处转入待你决定队列" width="1600" height="1698" loading="lazy" decoding="async">
  <figcaption>天真缓存驱逐（上）与讣告 Plan A + 严格 FIFO 方案（下）的核心分歧：绝不允许一个超大单项毁掉整座墓地的可复活历史。</figcaption>
</figure>

## Plan A：单个对象大于上限，绝不挤出任何一座老墓

11 月 26 到 27 日落地墓地容量上限时（[`c3626e4`](https://github.com/woodfishhhh/obituary/commit/c3626e4)、[`e499587`](https://github.com/woodfishhhh/obituary/commit/e499587)、[`c608515`](https://github.com/woodfishhhh/obituary/commit/c608515)），我们从第一天起就把「超大单项」和「普通超限」彻底切成了两条路径：

- **普通对象（单项体积 ≤ 上限），但入墓后总占用超过 `max_size`**：正常移入墓地，随后按 **`buried_at ASC, id ASC`** 严格先进先出自动火化最旧的本地墓，每一条写入 `graveyard_capacity_fifo` 审计记录，大批量驱逐时每满 32 项主动刷新一次 `audit_outbox`。
- **超大单项（单个文件或目录本身 > `max_size`）**：**一座老墓也不碰，超大对象安全留在原位**，同步写入「待你决定」队列（`ProposalGraveyardQuota`），由人自己在桌面小窗口或 CLI 里四选一：永久删除这一个大项、延长寿命、不再跟踪，或者调高上限后再一键「移入墓地」。

为了防止 AI agent 看到超限报错后自作聪明去敲 `rm -rf`，超限的机器提示里直接写死了硬提醒：`ask the user to decide in Obituary or raise graveyard.max_size; do not bypass Obituary with raw rm`。

同时，待审阅的配额提议绝不是一张只记路径的卡片：它把审核时刻的 **`ItemRev` 与文件 `Identity`** 一并绑进决策指纹（哪怕是从未跟踪路径直接 `obit bury` 产生的 `ItemID == 0` 卡片，也会经 `BeforeCommit` 在账本锁内二次核对身份），彻底堵死用户在点击确认的空档里路径被调包的 TOCTOU 窗口。

## 五个在审查里揪出来的隐蔽坑

把 Plan A 和 FIFO 写通只是前半程，两轮严格只读代码审查紧接着挖出了五个极容易酿成误删的隐蔽缺陷：

### 1. 「只删除这个超大项」建出的临时墓，差点反向挤光老墓

讣告有一条不可动摇的数据安全铁律：**整个代码库里严禁对用户内容直接调 `os.RemoveAll`，任何永久删除都必须经 `MovePinned` 入墓再由 `PurgeRefs` 核验后火化。**

因此即使用户明确点了「永久删除这个 3 GB 超大项」，代码也会先给它建一座 `Source == "quota-decision"`、`PurgeAt = now` 的临时墓，再立刻走标准火化销毁。

审查当场指出了连锁反应：如果这座 3 GB 临时墓在入墓瞬间被算进了墓地占用分子，它紧接着就会触发 FIFO 驱逐，把原本千方百计保下来的 200 座老墓一波全带走！

修法干净利落：`isQuotaManagedBurial`、热账本统计和 GUI 容量条全部排除 `Source == "quota-decision"` 的临时墓——**临时墓既不算作配额占用，也不进入 FIFO 驱逐候选，绝不可能挤掉任何老墓；就算火化中途意外中断，下一次 `Purge` 也会立刻把它清掉。**

### 2. 清理失败时的「双倍驱逐」陷阱

当最旧的 1 号墓因为文件被锁或权限问题火化失败时，FIFO 必须跳过它去处理下一座，否则整套配额就会死循环卡死。

但这里藏着一种微妙的半失败状态：如果 1 号墓的 **`PurgeIntent` 已经持久化落盘**，只是最后一步物理删除短暂失败——说明 1 号墓已经板上钉钉即将被清掉。如果不把 1 号墓已承诺释放的字节数从 `remaining` 里扣除，FIFO 会立刻继续去把无辜的 2 号老墓也火化掉，造成双倍驱逐！

修复后，`sortedQuotaCandidates` 自动跳过已带 `PurgeIntent` 的墓，且 `enforceGraveyardQuotaOnState` 在失败但 `PurgeIntent != nil` 时照常扣除已承诺空间，绝不连坐第二座老墓。

### 3. 别把 Docker 卷归档混进本地磁盘配额分子

墓地目录里除了本地文件和目录，还存着显式归档的 Docker 卷 `volume.tar`。如果不加区分，一个 2 GB 的 Docker 卷归档不仅会歪曲界面上的磁盘占用条，还可能挤占本地文件配额。

我们把统计分子严格收窄为本地文件与目录墓地（`b.IsFile() && b.Source != "quota-decision"`），递归计量实际磁盘字节时**绝不跟随符号链接或 Windows junction**，`obit stats` 与小窗口 `Summary.GraveQuotaBytes` 保持完全同源，Docker 容器与卷统一排除在外。

### 4. 调低上限前的无锁预览，与并发 `GraveyardSnapshotHash` 防漂移

如果用户把上限从 10 GB 调低到 1 GB，调完就会立刻触发一批老墓火化。因此 `obit config --max-size` 和小窗口设置页在**确实会产生驱逐**（`maxBytes > 0 && BeforeBytes > maxBytes`）前，必须先弹出预览：会火化哪几座墓、预计腾出多少空间，确认后才执行（支持 `--dry-run` 与 `--yes`，空墓地不强求多余确认）。

这里审查又抓出两个细节：

- **预览绝不能留 `.lock` 文件**：`PreviewGraveyardQuotaEviction` 改成基于无锁 `Store.Inspect()`，跑完 `--dry-run` 后目录里零锁文件残留。
- **预览后、确认前墓地变了怎么办？** 预览同时记录一份 `GraveyardSnapshotHash()`，真正落盘改配置前复核一遍快照哈希；如果这期间后台刚新埋进一批文件导致受影响范围扩大，直接拦截并发漂移并要求重新预览。而 GUI 里一旦新配置已经成功写入 `config.toml`、只是后续火化部分失败，返回 `PlanReceipt{Changed: true, Error: ...}` 并强制刷新界面，绝不谎称配置没保存。

### 5. `NextDueFor` 防饿死、常驻实时重载与多入口协同

最后一块拼图是和其他子系统的咬合：

- **别让一个卡在配额队列里的到期大文件挡住后面的小文件**：后台定时器 `NextDueFor(maxBytes)` 自动跳过已经挂入待决定队列的超限条目，既不遮挡后续正常到期项，也不会让常驻进程陷入空转死循环。
- **文件夹策略不产双卡**：被监视目录（`watch`）里的超大文件转入配额决定时，同步清理旧的 `watch-burial` 卡片防止出现僵尸双卡，批准与删除仍完整执行 `approvedWatch` 与 Git 复核。
- **改完上限立刻生效，不用重启**：常驻 MCP 服务和已打开的桌面小窗口现在每次调用都会经 `app.Configured(svc)` 实时刷新 `config.toml`（同时保留实时 `Service.Mode`），用户刚把上限从 2 GB 提到 5 GB，待决定页里的 3 GB 卡片立刻亮出主按钮「移入墓地」，点一下就能安全入墓——而后台 `sweep` 绝不会擅自替用户把未跟踪的 `ItemID == 0` 文件静默收走。

小窗口「墓地」顶栏现在只在设置了上限时克制地展示一条进度占用条，「设置」页提供常用预设和自定义容量输入。给墓地加上上限，省下来的是硬盘空间，真正守住的仍是那份「任何时候都能放心把文件交给讣告」的确定性。
