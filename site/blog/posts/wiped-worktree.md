---
title: '发布说明里的一对反引号，清空了主工作目录'
description: '发布 1.4.2 当晚，一条用带引号 heredoc 写发布说明的补丁命令在一分钟内删光了项目主检出目录——动手的竟然是写进更新日志当例子的反引号文字 `find -delete`。这篇完整复盘事故经过、我们最初错在哪里的判断、1.4.3 的 EmbeddedDeletion 新规则、为什么放弃操作系统沙箱，以及删除护栏的真正边界。'
developmentDate: '2026-11-19'
translationKey: wiped-worktree
sequence: 17
draft: false
---

2026 年 11 月 19 日 22:57，我们正在发布讣告（Obituary）`1.4.2`。负责更新发布说明的 Codex worker 用一条带引号 heredoc 的 shell 命令应用补丁；不到一分钟，整个项目的主工作目录被彻底清空——`.git`、私有文档 `docs-internal/`、未跟踪配置全都没了，`ls -la` 只返回一行 `total 0`。

**真正执行清空的，是写进发布说明正文里当示例的一小段 Markdown 文字：`` `find -delete` ``。**

事故发生后的前十几分钟，我们的第一判断是「拦 `find -delete` 的修复正好在待发布的 1.4.2 里，只是本机还没装上」。回头对照代码逐行复核，才惊出一身冷汗：**这个判断完全错了。就算机器上当时装的已经是 1.4.2，删除护栏照样会放行那条命令。**

漏洞不在删除规则漏了关键词，而在护栏检查命令与命令真正落进 shell 之间，隔着一次跨 shell 转交——引号边界在转交那一刻碎掉了。

<figure>
  <img src="../images/wiped-worktree/second-door.webp" alt="概念插图：昏暗的空间里，一个人站在一道拱门前，手电光照进第一道门；门后还有第二道门，一束橙色的光从第二道门里斜射出来，第一道门前的人看不到它" width="1024" height="572" loading="lazy" decoding="async">
  <figcaption>删除护栏站在第一道门前，看到的是一段合法的字面文本；命令穿过第二道门后，被另一层 shell 重新解释成了真实删除指令。</figcaption>
</figure>

## 事故现场：下午刚补完的洞，晚上在主工作区里爆了

讣告的删除护栏挂在 AI coding agent 的前置 hook 上，执行前解析 shell 命令，拦截 `rm`、`rmdir`、`git clean`、`Remove-Item`（含别名），能精确替换时建议改用可复活的 `obit` 命令。在我们的多 agent 开发环境里，执行 worker 运行在 Windows 上，经由 WSL 里的 Bash 执行命令。

当天下午到晚上，两件事迎面撞在了一起：

- **下午补洞时的前兆**：16:00 前后，我们看到社区分享过 agent 被禁用 `rm` 后改敲 `find -delete` 绕过的案例，立刻派 worker 在独立工作区 `guard-find` 里补齐对 `find -delete`、`find -exec rm` 和 `xargs rm` 的拦截（[提交 `b131063`](https://github.com/woodfishhhh/obituary/commit/b131063)，17:09 合入 `main`）。其实在 16:57 时，那个 worker 提交测试补丁已经触发过一次同类事故——补丁里的 Bash 示例被意外执行，清空了它自己的独立工作区。因为删的只是可丢弃副本，当时我们没深挖到底层跨 shell 转交的根因。
- **晚上发 1.4.2 犯了操作大忌**：发版任务没有分配独立工作区，worker 直接在项目主工作目录里干活；而发版步骤要把包含大量反引号示例（`` `find -delete` ``、`` `find -exec rm` ``、`` `xargs rm` ``、`` `git clean` ``、`` `Remove-Item` ``、`` `obit rm` ``）的发布说明写进 `README.md` 与 `CHANGELOG.md`。

22:54:27，worker 第一次把补丁放进带引号 heredoc 交给补丁命令时漏写了 `cat`，报错未改动文件。22:56:19，它补上 `cat` 重试：

```bash
codex --codex-run-as-apply-patch "$(cat <<'PATCH'
*** Begin Patch
*** Update File: README.md
@@
-- **怕 agent 一句 `rm -rf`。** ...
+- ... Bash 的 `find -delete`、`find -exec rm` 和 `xargs rm` 也会被拦下，但要先核对目标再用 `obit rm` 下葬。
...
*** Update File: CHANGELOG.md
@@
 - Fix: the delete guard now denies Bash `find -delete`, `find -exec rm`, and `xargs rm`, and explains how to list the targets first and bury them with `obit rm`.
...
*** End Patch
PATCH
)"
```

照标准 Bash 语法，带单引号的 `<<'PATCH'` 里的正文是纯死文本，反引号绝不会执行。可 10 秒后，终端接连吐出两轮毛骨悚然的报错：

```text
fatal: clean.requireForce defaults to true and neither -i, -n, nor -f given; refusing to clean
/bin/bash: line 1: Remove-Item: command not found
/bin/bash: line 1: obit: command not found
```

强行中断后又冒出 `find: missing argument to '-exec'`、`rm: missing operand`、`fatal: not a git repository`，最后补丁工具报 `README.md: No such file or directory`。**22:57:02，整个主工作目录只剩 `total 0`。** 庆幸的是远端 `main` 停在 `8a05e62`，没有打标签，什么都没发出去。

虽然日志没有保留转交后 Bash 收到的最终参数全文，但 `stderr` 的输出顺序完全吻合「补丁里的每一对反引号都被当成了命令替换执行」：其中 `` `find -delete` `` 没有写起始路径，默认从当前目录（主仓库根）一路向下删空；且发生在 WSL Bash 内，根本不进 Windows 回收站。

## 靠三份意外备份找回六天私有文档

22:58，我们立刻叫停所有对数据盘的写入，防止覆盖磁盘上可能残留的扇区。清点损失后，开源代码全部在 GitHub 上完好无损；**最惊险的是私有文档目录 `docs-internal/`——它在远端最新一次推送停在 11 月 13 日 15:51，最近整整六天的决策和记录全只在本机。**

一边准备磁盘恢复方案，我们一边只往系统盘写文件，从另一条路拼回了全部丢失文档：

1. 开发期间 agent 每次读写 `docs-internal/`，完整内容都留在了本地会话历史里。
2. 当晚 20:17 恰好有 worker 跑过一次 `git status`，日志确认 11 月 13 日之后新增和改动的文件精确为 9 个。
3. 逐个对照会话记录与 GitHub Release 正文复原出全部 9 份文件。

23:15，两个仓库重新克隆归位，9 份文档补齐推送。真正永久丢失的只有几个早期未推的临时本地分支和旧工作区目录。

复盘时也有人提到要不要把 PowerShell 禁用或卸载——这次动手的是 WSL 里的 Bash，而且 Windows PowerShell 5.1 属于系统组件卸不掉。**真正危险的症结在于让自动化进程在唯一一份副本所在的目录里拥有写权限，换哪一个 shell 都一样。**

## 为什么第一反应错了：护栏看到的是「第一道门」

23:11 的第一份复盘曾认为「装上 1.4.2 就能拦住这种 `find -delete`」。十几分钟后在独立工作区亲手发完 1.4.2、回头核对原文，我们当场推翻了这个结论。

hook 在命令进入下一层 shell 之前运行，读到的是 worker 提交的命令原文。在原文里，`` `find -delete` `` 端端正正躺在 `<<'PATCH'` 带引号 heredoc 里面——**任何符合 POSIX / Bash 规范的解析器都必须判定它只是纯字符串。** 1.4.2 能准确拦截直接写的 `find ./probe -name x -delete`，却必然放行写在带引号 heredoc 里的相同文字。

**真正把文档字符串变成删除命令的，是 Windows 上的 Codex 把命令转交给 WSL Bash 的那一步：外层引号在转交过程中失效，带引号 heredoc 退化成了不带引号 heredoc，里面的反引号当场触发了命令替换。** 这场畸变发生在护栏放行之后，第一道门前的护栏根本看不见。

同一次排查还揪出一个本地盲区：这台机器上 Claude Code 的删除护栏当时只开着 `--notice-only`（只提醒不拦截），我们当即用 `obit init --guard-rm` 补开了强拦截。

## 1.4.3：`EmbeddedDeletion` 不再信任跨 shell 的引号边界

补救设计回到删除护栏的核心原则——「是不是删除」和「能不能给等价命令」分开处理：只拒绝、不改写，就不会有多选误伤，因此可以拦得足够严。

11 月 20 日凌晨 01:06，我们发布了 `1.4.3`（`b6cae61`），为 Windows 上的 Codex 新增专用规则 `EmbeddedDeletion`，做了三处硬取舍：

- **不再信任任何引号与 heredoc 边界**：扫描命令原文里出现的每一段反引号和 `$(...)` 片段——不管它躲在单引号、双引号、带引号 heredoc 还是注释里——只要内部藏着删除命令，一律拒绝。
- **每个片段按 Bash 与 PowerShell 双语解析**：初版只按 Bash 解析，审查发现单引号里的 `'$(Remove-Item -Recurse x)'` 会漏网。因为反引号只在类 Bash 中生效，而 `$(...)` 在 Bash 和 PowerShell 里都生效，转交后无法确定落入哪个 shell，所以两套语法各扫一遍。
- **排在上下文校验之前，绝不因缺 cwd 放行**：普通护栏为了生成精确等价命令，会先确认 shell、工作目录和可执行文件路径，缺一项就跳过；`EmbeddedDeletion` 只拒绝不给等价命令，必须前置到上下文检查之前，堵死「带 POSIX 工作目录绕过检测」的缺口。

拒绝提示保持纯 ASCII 陈述句，明确告知 agent：Windows 上的 Codex 转交命令时引号可能失效，含反引号的内容应直接用文件编辑工具写入，勿经 shell 传递。

<figure>
  <img src="../images/wiped-worktree/embedded.webp" alt="终端截图：三条命令交给 Windows 版 1.4.3 的 obit hook codex。带引号 heredoc 里只有普通文字的补丁命令没有输出，表示放行；同一条命令的文字里加上一对反引号后返回 deny，理由说明 Codex 在 Windows 上会把命令交给另一层 shell；echo 单引号里的 $(Remove-Item -Recurse build) 同样返回 deny" width="1600" height="892" loading="lazy" decoding="async">
  <figcaption>1.4.3 真实 hook 验证：同一条带引号 heredoc 补丁，无反引号时正常放行，加上反引号删除示例或单引号里的 $(Remove-Item …) 即刻返回 deny。</figcaption>
</figure>

新规则配齐了 5 个编译级变异检查（作用域、PowerShell 读法、嵌套递归等），全部被测试精准抓到；用发布的 1.4.3 回放当晚事故命令，当场返回 `deny`。

## 没用上的操作系统沙箱，以及护栏的真实边界

除 1.4.3 外，我们当晚把四条纪律锁进了工作流：worker 严禁进主检出目录、含反引号的修改严禁经 shell 拼补丁、私有文档改完立刻推远端、起后台进程前先切出工作目录防锁盘。

我们也实测了更激进的防线——Codex 自带的 Windows 操作系统级沙箱。在临时仓库里它确实用 `Access is denied` 挡住了越界删除，但副作用同样致命：独立 worktree 里 `git commit` 要写主仓库 `.git` 被直接挡死，网络访问也断了；定制放行白名单后 `.git` 写入与联网仍跑不通，强行调通还要提权改 Windows 系统策略并放弃 WSL，代价过高，只能暂时搁置。

把各道防线对着当晚那条事故命令排开看，分工非常清楚：

| 防线 | 对当晚那条命令的实际效果 |
|---|---|
| worker 只在独立工作区干活 | **彻底兜底**：即使再被清空，毁掉的也只是可丢弃副本 |
| 私有文档改动即推远端 | **彻底兜底**：本地丢了可秒级拉回 |
| 带反引号文本改走文件编辑工具 | 从源头规避，但依赖执行方遵守 |
| 1.4.2 删除护栏 | **拦不住**：反引号藏在合法的带引号 heredoc 里 |
| 1.4.3 `EmbeddedDeletion` | **执行前直接拒绝** |

最后必须承认护栏的天花板：**删除护栏只认识删除命令。** 下一次如果引号坏掉后意外执行的是 `git reset --hard`，或者用 `>` 重定向清空源码文件，护栏管不到。对一切非删除类破坏，独立工作区加高频远端备份才是真正的主防线；不能再指望会话记录这种没人刻意维护的意外副本救第二次命。
