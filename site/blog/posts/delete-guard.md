---
title: '接住 agent 的 rm -rf：删除护栏怎么设计，拦得住什么、拦不住什么'
description: 'AI agent 清理工作区时敲下的 rm -rf、git clean -fdx 和 Remove-Item 既不经过回收站，也落在编辑器检查点之外。这篇讲讣告删除护栏为什么坚持只拒绝、不改写，我们把「判断删除」和「给等价命令」混为一谈踩了五天坑的经过，真实 shell 语法树解析和 300 万次模糊测试，以及它明确的防护边界。'
developmentDate: '2026-11-08'
translationKey: delete-guard
sequence: 4
draft: false
---

AI coding agent 清理现场时最顺手的三条命令是 `rm -rf`、`git clean -fdx` 和 `Remove-Item`。它们全部直接销毁磁盘文件，系统回收站里什么也不会留下。

编辑器自带的撤销机制也兜不住这一层。以 Claude Code 的检查点为例，[官方文档](https://code.claude.com/docs/en/checkpointing)明确指出：检查点只追踪 agent 经由内置文件编辑工具改过的文件，纯 Bash 命令造成的文件修改不在保护范围内，需要依赖 Git 之类的版本控制。但 agent 顺手清掉的往往是还没提交的草稿、调试脚本、截图和复现日志。

讣告（Obituary）原本负责给临时文件设定寿命，到期把它们移进可复活的本地墓地。面对 `rm -rf` 这类即刻销毁动作，我们把同一套墓地机制往前推了一步：

**删除护栏挂在 agent 的工具调用前置 hook 上，在命令真正进入 shell 之前读取文本，认出删除动作就直接拒绝，并在条件安全时给出一条等价、可复活的 `obit` 命令。**

<figure>
  <img src="../images/delete-guard/guard.zh.webp" alt="删除护栏流程图：agent 发出 rm -rf build，讣告只拦不改，agent 改用等价命令 obit rm -rf build，东西进墓地，obit resurrect 一条命令放回" width="1536" height="467" loading="lazy" decoding="async">
  <figcaption>删除护栏的完整链路：在命令执行前拦下 rm -rf，给出等价的 obit rm 命令，目标安全进墓地，随时可一条命令复活。</figcaption>
</figure>

## 只拒绝，绝不静默改写：改写会绕过用户的权限规则

护栏最初的设想是透明改写：前置 hook 悄悄把 `rm -rf build` 换成 `obit rm -rf build`，agent 毫无感知。这个方案在实测里直接被否决了：

- 在 Claude Code 2.1.317 上实测，宿主是在 hook 改写**之后**再检查权限的。如果用户自己配了一条「禁止任何 `rm`」的规则，静默改写会让命令摇身一变成 `obit rm`，直接绕过用户的拒绝规则。
- 在 Codex 侧，hook 想要替换命令，协议上必须同时返回 `allow`，同样等于替用户放行了原本可能被拦下的操作。

**一个本意是保护用户的安全 hook，反而成了绕过用户权限防线的后门。**

因此护栏立下死规矩：只拒绝，绝不改写。拒绝理由写成简洁的英文陈述句（不翻译、也不写成命令口气），交代原因与替代写法，由 agent 自己重新发起一条 `obit` 调用，用户本机的权限策略对新调用照常生效，代价只是多走一轮工具调用。

下面把一段标准的 `PreToolUse` JSON 喂给开启了护栏的 `obit hook claude`，能看到它返回的原样拒绝载荷：

```text
$ hook() { printf '{"session_id":"demo","cwd":"C:/obit-demo","hook_event_name":"PreToolUse","tool_name":"%s","tool_input":{"command":"%s"}}' "$1" "$2" | obit hook claude; }

$ hook Bash 'rm -rf build'
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Obituary's delete guard is on: `obit rm -rf build` provides restorable deletion; `obit resurrect` restores graveyard entries."}}
```

护栏能够直接指给 agent 的等价命令有四个，参数与退出码语义都贴着原命令实现：

- `obit rm`：对齐 GNU `rm` 的参数、退出码和错误提示。
- `obit rmdir`：对应 `rmdir`。
- `obit remove-item`：解析 PowerShell `Remove-Item` 风格参数。
- `obit git-clean`：先执行 `git clean -n` 预览，再把清单里的路径逐个下葬。

四个命令底层全部走同一套下葬服务，遇到受保护路径就报错拒绝，绝不退化成真实删除。删除护栏默认关闭，执行 `obit init --guard-rm` 才显式启用。

## 踩了五天的认知坑：把「是不是删除」和「能不能等价替换」混为一谈

**「宁可漏拦，绝不多选」是一条好原则，但我们在整整五天里把它用错了地方。**

早期审查护栏时，高危缺陷一直被两股相反的力量拉扯：要么拦漏了删除写法，要么建议出来的 `obit` 等价命令比原命令选中了更多文件。后者后果更重——比如 `rm -r repo || /usr/bin/rm -rf backup` 一旦把前半句换成 `obit rm`，只要讣告因保护规则拒绝 `repo`，就会意外激活 `||` 后面那条不受拦的永久删除。

为了绝对杜绝多选，我们当时规定只在能生成「逐字等价命令」的窄子集里拦截，凡是跨 shell 路径换算、PowerShell 数组通配、猜 shell 类型或复杂组合语句一律放行。结果 1.0.0 发布时，agent 清理现场最常敲的写法全落在子集之外，畅通无阻：

- `rm -rf build && npm run build`
- `rm -rf build 2>/dev/null`
- `rm -rf build || true`
- `rm -rf "$OUT"/*`
- `git clean -fdx && npm ci`

直到 11 月 13 日我们才意识到，自己把两个完全独立的问题绑在了一起：

- **能不能给出逐字等价命令**必须极度保守，因为猜错一次就会把不该删的文件埋进墓地。
- **这条命令里有没有删除动作**完全可以拦得宽，因为拒绝本身不执行任何操作，绝不可能造成多选。

[提交 `12c9d11`](https://github.com/woodfishhhh/obituary/commit/12c9d11) 把两件事彻底拆开：只要语法树里任意命令位置出现字面的 `rm`、`rmdir`、`git clean` 或 `Remove-Item`（含别名），一律拒绝；只有落在安全子集里的才附带逐字等价命令，其余在拒绝理由里写明原因，引导 agent 先列清单核对，再交给 `obit bury <路径>` 或 `obit rm -- <路径>`。现在 `&&` 组合命令会被当场拦下：

```text
$ hook Bash 'rm -rf build && npm run build'
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Obituary's delete guard is on: `rm` deletes permanently and no exact obit equivalent applies to this command (deletion must be the final command segment). `obit bury <path>...` provides restorable deletion for literal paths, `obit git-clean` for git clean; `obit resurrect` restores graveyard entries. For targets selected at runtime, the safe alternative is to list and review the paths first, then give them as explicit operands to `obit rm -- <path>...`."}}
```

## 为什么必须真解析 shell，而不是写几条正则

正则表达式分不清「会被执行的命令」和「普通文本参数」。我们的解析规则按真实 shell 语义判定：

- `\rm`、`'rm'`、`r''m`、`/usr/bin/rm`、`rm.exe` 剥掉引号与路径后都是 `rm`，照拦。
- `git -C x clean` 先跳过 `git` 全局参数，再看子命令是否为 `clean`。
- 字符串、注释、带引号 heredoc 正文和其他命令参数（如 `echo "rm -rf build"`）放行。
- `rm --help`、`git clean -n`、`Remove-Item -WhatIf` 属于只读预览，放行。
- 含变量展开、命令替换或通配符的命令词不算字面命令；宿主无法确认 shell 类型（如未声明 shell 的 Windows Codex）时放行并记审计日志。
- Bash 语法解析失败时，退回到按词扫描整条命令，防止用故意写坏的语法绕过护栏。

实测五条命令，前三条安静放行，后两条准确拦截（PowerShell 给出等价命令，`find -delete` 拒绝并引导先核对目标）：

```text
$ hook Bash 'echo \"rm -rf build\"'
$ hook Bash 'rm --help'
$ hook PowerShell 'Remove-Item -Recurse -Force build -WhatIf'
$ hook PowerShell 'Remove-Item -Recurse -Force build'
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Obituary's delete guard is on: `obit remove-item -Recurse -Force build` provides restorable deletion; `obit resurrect` restores graveyard entries."}}
$ hook Bash 'find . -name \"*.tmp\" -delete'
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Obituary's delete guard is on: `find -delete` deletes permanently and no exact obit equivalent applies to this command (unsupported command structure: find). `obit bury <path>...` provides restorable deletion for literal paths, `obit git-clean` for git clean; `obit resurrect` restores graveyard entries. For targets selected at runtime, the safe alternative is to list and review the paths first, then give them as explicit operands to `obit rm -- <path>...`."}}
```

### 从手写分词换到 `mvdan.cc/sh`，再过 300 万次模糊测试

护栏第一版用了一千行左右的手写分词器，光这一块就占了 10 轮审查。11 月 9 日，我们把 Bash 解析换成了 `shfmt` 背后的 `mvdan.cc/sh`，保留一小段受限静态解码去引号，随后在 11 月 13 日用它的完整 AST 遍历每一处命令位置——包括列表、管道、`||`、后台、子 shell、`$(...)`、反引号、进程替换以及不带引号 heredoc 里的命令替换。PowerShell 在 Go 生态里没有现成解析器，因此保留手写的引号感知扫描器（兼容 PowerShell 认可的弯引号，同时递归进入脚本块与 `$(...)`）。

换库之后，模糊测试立刻挖出了几处靠人工根本想不到的边界：

- 用 90 条种子命令校验「建议命令与原命令只差被替换的命令词」，**5 分钟跑完 3,047,091 次输入**。
- 捕获到「奇数个反斜杠紧接换行」的续行写法会让静态解码与原语义产生偏差，现改为整条保守放行。
- 抓出 `shfmt` 迭代器在调用方提前中止遍历时的一个 `panic`。
- 发现 4 MiB 连续括号可以把解析器递归栈撑爆，遂规定嵌套超过 256 层直接拒交解析器。

## 一次意外的性能剖析：判断只要 18.7 微秒，整个 hook 却花了 3 毫秒

前置 hook 在 agent 每次调用终端命令前都会运行，所以它严禁启动 `git`、严禁联网、也不碰账本。但在本地基准测试里，两个数字差出了整整两个数量级：

| 测量项 | 耗时 |
|---|---|
| 单次 Bash 命令解析与判定 | 约 18.7 微秒 |
| 进程内完成一次完整前置 hook（含 JSON 解码，不含进程启动） | 约 3.0 毫秒 |

CPU 剖析很快抓到了元凶：时间几乎全耗在 Windows 文件系统调用上。原来每次 hook 运行，代码都会抢先在 `PATH` 里搜一遍 `obit` 并核对它是不是自己，好决定建议命令里写 `obit` 还是写绝对路径——哪怕眼前这条命令只是 `git status`，根本不会触发拒绝。

<figure>
  <img src="../images/delete-guard/bench.webp" alt="终端截图：删除护栏两个基准的真实输出，bash 命令的解析和判断每次约 18.7 微秒，整个前置 hook 每次约 3.0 毫秒" width="1600" height="648" loading="lazy" decoding="async">
  <figcaption>基准测试原始输出：命令解析与判断在微秒级，整个前置 hook 在毫秒级，差距几乎全来自无条件扫描 PATH。</figcaption>
</figure>

**11 月 22 日的改动把 `PATH` 解析推迟到了真正决定拒绝删除的那一刻，`git status` 这类普通调用彻底不再碰磁盘。**

同机改前改后复测，普通调用的进程内耗时从毫秒级降到 15–25 微秒，整个 hook 进程墙钟时间立省 6 到 11 毫秒；真正触发拦截的删除命令耗时保持不变。每次放行和拦截都会计入统计与审计日志，方便持续发现漏网写法。

## 护栏拦不住什么：把边界写透

除了基础的 `rm`、`rmdir`、`git clean`、`Remove-Item`（含别名），1.4.2 起护栏还覆盖了 Bash 里的三种间接删除：`find -delete`、`find -exec rm` 和 `xargs rm`。除此之外的边界需要摊在明面上：

**护栏看到的只是 shell 命令文本，看不见某个程序内部调用了什么删除接口；像 `sudo rm`、`bash -c '...'` 这类通用包装命令目前也不会展开执行。**

架构文档里还记录着四条明确不做跨系统模拟的已知边界（一旦命中，最坏结果也是进墓地而非永久丢失）：

- PowerShell 会话里设置了 `$WhatIfPreference` 或 `$ConfirmPreference` 时，`obit remove-item` 读不到会话变量，不会自动退化成预览或询问。
- 目录内部若有 NTFS 拒绝删除 ACL 保护的子项，`rm -rf` 删不掉它们，整目录改名下葬却会把它们连带移进墓地。
- WSL 启用 `metadata` 挂载选项时，Linux 侧权限在 Windows 侧不做校验，`rm` 原本报错的地方 `obit rm` 可能成功。
- 如果 shell 会话里定义了同名导出函数（如 `rm() { /usr/bin/rm -i "$@"; }`），hook 只能读到命令文本，建议出的 `obit rm` 会绕开该包装。

还有一个更隐蔽的边界：如果宿主在 hook 放行之后，又把命令原文转交给另一层 shell（例如 Windows 上的某些跨 shell 转发），引号边界可能在转交途中被破坏，导致护栏眼里无害的字符串变成真实命令。至于宿主本身无法说明当前 shell 类型的情况，护栏会直接拒绝安装并在能力表里诚实标出。最后，任何以你本人权限运行、专门绕开讣告的恶意进程本来就能直接删文件，护栏防的是失误，不是提权攻击。
