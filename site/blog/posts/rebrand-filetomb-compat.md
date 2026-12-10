---
title: '更名 FileTomb（v2.0.0）：把名字换掉，却把 1.x 的契约全部冻结'
description: '12 月初我们将项目从 Obituary（讣告）正式更名为 FileTomb（文件墓碑），启用新官网 filetomb.woodfish.site 与 WinGet 包名 woodfishhhh.FileTomb，并同步落地免 UAC 的 Windows 11 一级顶层右键菜单。为了不让任何 1.x 用户的定时任务、脚本、Agent 工具或国内镜像更新在升级当天断掉，我们把品牌层与底层契约彻底拆开：CLI、目录、环境变量、MCP 工具和 cn.obituary.woodfish.site 的 HTTP 200 直出全部原样冻结。'
developmentDate: '2026-12-02'
translationKey: rebrand-filetomb-compat
sequence: 38
draft: false
---

FileTomb（文件墓碑）做一件很直接的事：给本地文件和容器设上存活倒计时，到期后先收进可核验、能按原路径复活的墓地，过完默认 7 天保留期才真正删除，同时在 AI coding agent 调用 `rm` 或 `Remove-Item` 时提前拦住误删。

过去一个月，这个项目一直叫「Obituary（讣告）」。对熟悉 Unix 历史梗的开发者来说这个词不难懂，可一旦放到桌面菜单和普通下载页面里，它带来两个实际障碍：第一，新用户第一眼根本猜不出这是清理和防误删工具，甚至以为是某种纪念页生成器；第二，在多语言界面里，英文 `Obituary` 和中文「讣告」都太重，放进文件管理器右键菜单里显得很突兀。

2.0.0 版本里，我们把产品名正式换成 **FileTomb（文件墓碑）**，官网主域切到 `filetomb.woodfish.site`，WinGet 包名换成 `woodfishhhh.FileTomb`，同时落地了基于原生 C++20 COM 扩展的 Windows 11 一级顶层右键菜单（[`0e3a6c4`](https://github.com/woodfishhhh/obituary/commit/0e3a6c4)、[`758c1ab`](https://github.com/woodfishhhh/obituary/commit/758c1ab)、[`9ea1cad`](https://github.com/woodfishhhh/obituary/commit/9ea1cad)、[`73f914c`](https://github.com/woodfishhhh/obituary/commit/73f914c)、[`5a39394`](https://github.com/woodfishhhh/obituary/commit/5a39394)、[`f3c0b70`](https://github.com/woodfishhhh/obituary/commit/f3c0b70)、[`34dfdc7`](https://github.com/woodfishhhh/obituary/commit/34dfdc7)）。

**但改名最难的部分在兼容边界：一旦把二进制命令、数据目录或镜像域名跟着一起换掉，所有正在跑的 1.x 脚本、Agent 配置和自动升级通道会在同一天全部断掉。**

<figure>
  <img src="../images/rebrand-filetomb-compat/rebrand-compat-boundary.zh.webp" alt="FileTomb v2.0.0 更名边界与 Windows 11 一级菜单结构图：上半对比升级的品牌展示层与永久冻结的 1.x 兼容契约，下半说明国内镜像域名严禁 301 重定向的原因与 filetomb-shell.dll 免 UAC 匿名管道通路" width="1600" height="1608" loading="lazy" decoding="async">
  <figcaption>FileTomb v2.0.0 的两层切分：上层换新品牌与 Windows 11 桌面体验，底层永久冻结 1.x 命令、目录、MCP 与镜像直出契约。</figcaption>
</figure>

## 把「人看到的」和「程序依赖的」彻底拆开

项目在 1.x 阶段已经长出了不少外部契约：用户的 Windows 计划任务、Claude Code 和 Codex 的 hook 配置、跨盘墓地路径哈希、CI 里的 SHA-256 校验脚本、以及各家包管理器索引。如果采取「全部改成 `filetomb` 再留一堆临时软链接和别名」的方案，过半年维护两套名称只会让文档和排障更乱。

我们选择了更干脆的一刀切法：**只改面向人和应用商店的展示层，把程序和自动化依赖的接口层永久冻结在 1.x 约定上。**

具体来说，这几样东西全部换新：

- **产品名称与官网**：对外统一称 `FileTomb / 文件墓碑`，主站和文档站切到 `https://filetomb.woodfish.site`，并在博客页头加一行历史说明，1.x 时期的旧开发日志保留原称呼不变。
- **WinGet 与桌面入口**：WinGet 新包名改为 `woodfishhhh.FileTomb`（同时更新器在检测升级通道时保留对旧 `woodfishhhh.Obituary` 的识别），Windows PE 资源里的 `ProductName` 改为 `FileTomb 文件墓碑`，开始菜单快捷方式迁到 `文件墓碑 FileTomb.lnk`。
- **受控清理旧菜单与旧快捷方式**：用户执行 `obit init` 或升级刷新桌面集成时，只清理经归属核验确认属于 1.x 的 `Obituary.lnk`、`讣告 Obituary.lnk` 和 `Obituary.*` 注册表右键项。别人建的或用户手动改过的快捷方式一律不动。

而另一侧的底层接口一条都不改：

- **CLI 与数据目录**：可执行文件继续叫 `obit` 和 `obitd`，`obit --version` 的输出前缀维持 `obit version `；本地数据与配置目录依然是 `%LOCALAPPDATA%\obituary` 和 `%APPDATA%\obituary`（跨卷墓地哈希算法与 `.obituary-install.json` 安装回执一并沿用）。
- **规则、环境变量与 MCP**：`.obitrules`、`.obit/`、`OBIT_*` 环境变量、`obit_*` MCP 工具名和动作签名保持原样。`internal/integrate` 里的 Agent 提示文案虽然换了品牌名，但保留了 1.8.0 的提示词 SHA-256 指纹识别，升级时能准确认出老版本写过的文件。
- **包管理器与仓库标识**：GitHub 仓库路径继续留在 `woodfishhhh/obituary`，Scoop 与 Homebrew 保持 `obituary` 包名，避免老用户 `scoop update` 或 `brew upgrade` 失效。

## 为什么 `cn.obituary.woodfish.site` 必须维持 HTTP 200 直出，严禁 301

更名时最容易顺手做错的一步，就是把旧下载域名 `cn.obituary.woodfish.site` 设一个 `301 Moved Permanently` 跳到 `filetomb.woodfish.site`。我们检查完自更新代码和安装脚本后，立刻否掉了这个做法。

原因写在 `internal/update/installer.go` 和 `internal/update/check.go` 里：

1. **已发行的 1.x 客户端硬编码了旧镜像基址**：1.x 用户的 `obit update` 每天或手动触发时，会请求 `https://cn.obituary.woodfish.site/download/latest.json` 与对应版本的安装包，安装脚本 `install.ps1` 和 `install.sh` 同样写死了这个地址。
2. **重定向白名单会拒止域外跳转**：安装器下载校验函数 `allowedInstallerRedirectHost` 只放行四个域名：`github.com`、`cn.obituary.woodfish.site`、`objects.githubusercontent.com` 和 `release-assets.githubusercontent.com`。一旦旧域名返回 301 跳转到 `filetomb.woodfish.site`，已经装在用户电脑上的 1.x / 2.x 客户端会当场触发安全校验拒绝，导致无法原地自更新。

因此我们在构建检查脚本 `site/scripts/check-docs.mjs` 与官网测试中把这条写死：**`cn.obituary.woodfish.site` 永远直接返回 HTTP 200 静态资源和版本清单，不做任何 301 重定向。** 访客浏览官网和文档走 `filetomb.woodfish.site`，程序和镜像拉取走 `cn.obituary.woodfish.site`，两条线各走各的。

## Windows 11 一级顶层右键菜单：免 UAC 权限的原生 C++20 扩展

2.0.0 另一个大改动，是把 Windows 11 右键菜单从「显示更多选项」里的二级经典菜单，搬到右键第一层顶层菜单。

很多 Windows 工具会用管理员权限写系统级注册表，或者直接打包成完整的 MSIX 商店应用。这两条路都有明显代价：要求管理员 UAC 会让非管理员用户卡住；而完整 MSIX 包自带文件系统和注册表写入虚拟化，一旦扩展启动的进程继承了虚拟化视图，它看到的 `%LOCALAPPDATA%\obituary` 会被重定向到沙箱私有目录，和用户在终端里跑的 `obit` 账本彻底分裂成两份。

我们最终采用的是 **原生 C++20 COM DLL（`windows/shell-ext/filetomb-shell.dll`）+ 开发者模式松散清单 Sparse Package**：

- **零外部运行库依赖**：DLL 用纯 Win32/COM 编写，MSVC 下按 `/MT` 静态链接 CRT（原生输出 `x64` 与 `arm64` 双架构），并在 `containers.h` 自己实现带溢出和 `PTRDIFF_MAX` 校验的轻量容器，避免 MinGW 或额外 C++ 运行库 DLL 缺失导致资源管理器加载失败。
- **通过 `com:SurrogateServer` 隔离宿主机进程**：在 `AppxManifest.xml.tmpl` 中把选中项（`{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}`）和目录空白处（`{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}`）两个 CLSID 注册到 COM 代理宿主 `DllHost.exe`，同时在清单里声明禁用 MSIX 注册表和文件系统写虚拟化，并通过 `AppListEntry="none"` 隐藏多余的开始菜单应用入口。只要系统开了开发者模式，WinRT `PackageManager` 就能在当前用户态**免 UAC 权限**完成注册。
- **匿名管道绕开 32 KB 命令行上限**：用户选中上百个文件点右键时，把路径全拼进命令行很快会撞上 Windows 的 `32767` 字符限制。扩展启动同目录下的 `obitd.exe --context-menu-stdin <obit.exe> <action>` 时，配置 `PROC_THREAD_ATTRIBUTE_HANDLE_LIST`、隐身窗口和 MSIX breakaway 策略（脱离 AppX 作业对象），再通过异步匿名管道把 UTF-8 NUL 分隔的路径流式写给 `obitd`。
- **自动降级与互斥去重**：如果系统是 Windows 10，或者 Windows 11 未开开发者模式，`WindowsMenuPlan` 会自动切回经典 `FileTomb.*` 注册表菜单，并在界面给出直达 `ms-settings:developers` 的引导；开启并切到顶层菜单后，经典菜单和 1.x 的 `Obituary.*` 项会被一并清理干净，保证菜单里永远只有一组入口。

在发布前第一轮审查（[`34dfdc7`](https://github.com/woodfishhhh/obituary/commit/34dfdc7)）里，还真抓出了几个边界坑：比如在非 Windows 11 主机上误调 `PackageManager.Find`、COM 线程模型已被初始化成 STA 时 `RoInitialize` 返回 `RPC_E_CHANGED_MODE` 需要自动转到专用 MTA 线程执行，以及 `RemovePackageAsync` 卸载 Sparse Package 后系统会残留一个隐藏空目录 `microsoft.system.package.metadata` 导致清理失败。把这些细节逐一补齐并在真机资源管理器自动化测试跑通后，2.0.0 才正式挂上首页。

回过头看，把名字改成 FileTomb 只花了几天改动文案和图标，但为了守住「1.x 用户敲 `obit update` 就能无感升到 2.0.0、原有脚本和代理工具零断链」这条底线，我们在包管理器命名、镜像直出、MSIX 虚拟化隔离和旧集成清理上花了十倍的测试精力。品牌可以升级，底层已经交给用户和脚本的契约不能随便毁约。
