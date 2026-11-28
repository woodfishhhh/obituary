---
title: '接入 30 个 agent：hook、插件，还是规则文件加 MCP'
description: 'AI coding agent 形态各异，有的提供命令式 hook，有的只给 TypeScript/Python 插件，有的只有规则文件和 MCP。这篇讲讣告怎样在一天内把接入层从两家扩到 30 家而不写 30 套删除安全逻辑，为什么删除护栏在能力表里最苛刻，以及如何诚实标出每一家的能力上限。'
developmentDate: '2026-11-09'
translationKey: agents-30
sequence: 6
draft: false
---

讣告（Obituary）要替 AI coding agent 自动管理临时文件寿命，并在 `rm -rf` 执行前把它拦进可复活的墓地，就必须嵌进 agent 自己的工具调用链路里。只支持 Claude Code 和 Codex 两家时，直接写死两份入口并不费事；但开发者手里的编码工具远不止这两家——IDE 扩展、终端 agent、本地守护 harness 以及国内各大厂商的编码助手加起来有几十种，每家的事件格式、配置位置和扩展机制截然不同。

如果为每家各写一套删除判断和账本逻辑，安全边界很快就会裂成三十份。11 月 9 日下午，我们把接入层抽成了统一的适配器注册表，不到半天接通了 29 家，第二天上午补齐到 **30 个 agent**：

**其中 17 家走原生命令 hook，9 家走轻薄插件，4 家只接规则文件加 MCP。** 文档里的能力覆盖表由 `obit init --show --format markdown` 直接从代码生成，代码里的声明一变，文档同步更新。

## 三种接法：宿主给什么入口，决定讣告能守到哪一层

能不能在文件写入时登记寿命、能不能在 `rm -rf` 执行前踩刹车，完全取决于宿主开放了哪种扩展点：

| 接法 | 数量 | 宿主提供的入口 | 讣告实际安装的内容 |
|---|---:|---|---|
| 原生 hook | 17 | 工具调用前后拉起外部命令，从标准输入递入事件 JSON | `obit hook <agent>` |
| 轻薄插件 | 9 | 运行在宿主进程内的 TypeScript / Python 插件，无命令式 hook | 一层极薄的插件，把事件封装为带版本号的 JSON 交给同一个 `obit hook <agent>` |
| 规则文件 + MCP | 4 | 未开放可拦截的生命周期 hook，只认规则文件与 MCP | 把寿命规范写进规则文件，并注册讣告 MCP 服务 |

### 原生 hook（17 家）

Claude Code、Codex、GitHub Copilot、Cursor、Gemini CLI、Factory Droid 都属于这一类。每次工具调用都会起一个短命的 `obit hook <agent>` 进程，所以这条路径必须足够轻。

### 轻薄插件（9 家）

OpenCode、Pi、OpenClaw、Hermes 等宿主把扩展做成进程内的 TypeScript 或 Python 插件。我们不把安全逻辑写进脚本语言，只在插件里做极薄的格式转发，把宿主事件整理成版本 1 的统一 JSON 喂给 `obit hook <agent>`。

### 规则文件加 MCP（4 家）

Roo Code、Windsurf、WorkBuddy 和 QoderWork 目前只接入规则文件与 MCP。讣告把使用习惯写进它们读取的规则文件，并注册 MCP 工具，由 agent 自己决定何时调用 `obit mark` 与 `obit bury`。

**这 4 家不会自动安装写文件后登记，也没有执行前的删除护栏——我们在能力表里直接写明，绝不模糊宣传。**

<figure>
  <img src="../images/agents-30/agents-band.zh.webp" alt="官网首页接入栏的截图：三排卡片，每张卡片是一个已接入的 agent，包括 Codex、GitHub Copilot、Cursor、Gemini CLI、Factory Droid、Kimi、OpenCode、Cline、Windsurf 等" width="1440" height="788" loading="lazy" decoding="async">
  <figcaption>官网首页的 agent 接入墙。每一张卡片对应一家已接入的编码工具，点击直达该工具的专属接入说明。</figcaption>
</figure>

## 三十家共用一个 `Handle`：把差异锁在薄翻译层里

安全判断绝不能复制三十份。在适配器注册表架构下，每一家适配器严格只做三件事：

- 把宿主原始输入解码成统一的内部事件。
- 把统一的处理结果编码回宿主协议。
- 遇到输入异常时返回中立、不干扰宿主的应答。

所有业务判断全部留在唯一的 `Handle` 函数里。命令行子命令 `obit hook <agent>` 直接由注册表动态生成，输入硬限制 4 MiB，并在解码前剥离 UTF-8 BOM。

### 骨架先行：先改结构，一字节不改行为

11 月 9 日下午我们先落了纯结构重构。**改前与改后，Claude Code 和 Codex 的测试集产出完全一致，都是 2,522 个通过结果，`Handle` 函数体逐字节不变。**

动手前的代码盘点还提前拆掉了一个隐患：旧入口在解码事件类型之前就去读配置，每多接一家新 agent，每条普通 shell 命令都要白开一次配置文件。改成「先解码为统一事件，非 `PreToolUse` 事件才打开完整服务」后，删除护栏继续保持零账本读取、零 `git`、零网络开销。

### 插件协议的四条硬规矩

走版本 1 插件协议的 9 家宿主必须守住四条底线：

- 文件路径只能取自宿主官方工具参数或明确的成功回执，严禁从模型回复文本里猜路径。
- shell 命令必须附带可信证据标明执行环境是 Bash 还是 PowerShell。
- 会话 ID 按 agent 名前缀隔离，避免跨工具串台。
- 回应协议里只允许「拒绝」和「补充上下文」，压根不提供「自动放行」或「命令改写」字段——从协议层锁死删除护栏「只拦不改」的原则。

## 如实标明每一家的边界，删除护栏门槛最高

同一种事件在不同宿主里能拿到的信息天差地别。讣告把接入能力拆成写后登记、会话提示、删除护栏、MCP 和 Skill 几栏，每一格明确标为支持、有限或不支持，并在后面写清原因。`obit init --show`、`obit doctor --verbose` 和官网覆盖表全部共用这份声明。

**所有能力里门槛最严的是删除护栏：如果宿主说不清命令到底跑在 Bash 还是 PowerShell 里，我们宁可不装。**

同一条 `rm -rf` 在两种 shell 里的引号与参数语义完全不同，猜错 shell 要么漏拦，要么给出错误的等价命令。各家的处理方式直接反映在能力表上：

- **Claude Code**：把 Bash 和 PowerShell 拆成两个独立工具，按工具名即可准确识别，标为支持。
- **Codex**：0.167 在原生 Windows 上把所有终端调用统一报成 Bash，并不披露实际 shell。我们增加了按 agent 声明的 `[agent_shells]` 配置，`obit init --guard-rm` 会从 Codex 配置里推断并写入，用户也可手工调整；声明了才按对应语法拦截，未声明一律放行。CodeBuddy 和 MiniMax Code 沿用同一机制，远端执行的命令不拦截。
- **Gemini CLI 与 Factory Droid**：`run_shell_command` 和 `Execute` 都不暴露底层 shell 身份，能力表直接标为不支持，安装器也不会替它们挂前置拦截 hook。

<figure>
  <img src="../images/agents-30/capabilities.webp" alt="终端截图：obit init --show 按 agent 列出删除护栏的支持情况，Claude Code 和 Codex 为支持，Gemini CLI 和 Droid 为不支持并写明原因，CodeBuddy 为有限并要求声明 shell" width="1600" height="206" loading="lazy" decoding="async">
  <figcaption>obit init --show 的真实输出节选（按删除护栏列过滤）：支持、有限、不支持后面逐条写清原因，例如 CodeBuddy 要求先在配置里声明 shell。</figcaption>
</figure>

## 宿主不让回传文字时：改用至少送达一次

接多宿主很快撞上了第二个现实差异：Antigravity、Hermes、Kilo Code 的写文件回调，以及 Cursor 的异步会话开始回调，都允许通知讣告「刚刚写了文件」，却不支持在这次回调里把提示文字回传给 agent。

最早的做法是遇到无法回传文字的回调干脆整体跳过，结果连文件观察和登记都丢了。

我们很快修正了这条逻辑：事件照常执行登记、观察和快照，只是暂不把待告知的提议标成「已通知」。等到同一个会话里下一次走到支持注入上下文的事件时，再把积压的通知一并递给 agent，递完才打标。**语义变成「至少送达一次」：宁可多提醒一次，绝不悄悄吞掉观察。**

## 看不清配置路径时不瞎猜，国内工具同步纳入测试夹具

对于公开文档未写死全局配置路径的宿主（例如 Trae 的全局 MCP 位置和 Roo 的配置目录），`obit init` 绝不硬猜路径去写别人的文件，而是精确打印手工配置步骤，并在状态里标记为「需要手动步骤」——既不报假失败，也不假装已经装好。

11 月 9 日晚我们集中调研了二十余款国内编码 agent，按同样的适配标准接入了 CodeBuddy、WorkBuddy、Qoder（含国内版）、通义灵码、MiniMax Code、DeepSeek Harness，次日上午补上 ZCode。已停服或极小众的工具没有强行做专用适配器，它们仍可通过手工注册 MCP 服务共享同一套寿命管理能力。

每一家新增宿主都在测试里配有一份真实协议载荷夹具，命令行验收会对注册表里的每一个 agent 名称逐一过关，确保 30 家接入的是一套标准，而不是 30 个脆弱特例。
