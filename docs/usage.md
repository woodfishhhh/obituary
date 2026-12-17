# 使用手册

[English](usage.en.md) · [首页](../README.zh-CN.md) · [官网](https://filetomb.woodfish.site)

文件墓碑（FileTomb，原 Obituary — CLI 命令仍为 `obit`，完全兼容 1.x）各项功能的详细用法。安装见[安装文档](install.md)，命令速查见 README 的[快速上手](../README.zh-CN.md#快速上手)。

## 给人用：托盘、小窗口、右键菜单

```powershell
obit init                                   # 装 Claude Code 的 hook，并让托盘随登录启动
obit init --context-menu --yes              # 兼容写法，右键菜单默认安装（Win11 开发者模式下免 UAC 启用一级顶层菜单，未开自动降级经典菜单；--dry-run 列出每一项菜单名和命令）
obit watch C:\Users\你\Downloads 2w          # 下载文件夹：放进来的每样东西两周后进墓地（生成提议，obit approve 或在「待你决定」里批准后才生效；文件到期、并且安静 10 分钟没被改动后自动下葬，子文件夹到期另出提议）
obit watch C:\Users\你\Downloads 1w --apply-existing # 修改时长默认只对之后新加入的文件生效；加 --apply-existing 可在批准后同步重算已有活跃条目（手动延期的条目保留不动，提前到期文件仍保底 10 分钟安静缓冲）
obit watch C:\Users\你\SDKCache 14d --ignore-dir android/ndk/deps,**/vendor # 保护单级或多级子目录（支持 .gitignore 规则，传 "" 清空）；受保护子目录及内容永不参与策略清理，祖先目录透明下钻，兄弟目录照常清理
obit watch C:\Users\你\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # 可选递归模式（仅跟踪嵌套文件；加 --clean-empty-dirs 可在叶子空目录持续为空满周期后提议下葬，严格保护 desktop.ini；关闭文件管理器标签）
obit watch --list                           # 有哪些文件夹策略，各自的豁免和安静期
obit watch --remove C:\Users\你\Downloads    # 移除策略，它登记过的寿命一起取消
```

- 右键菜单：
  - **Windows 11（已开启开发者模式）**：通过随附的原生 C++20 COM 扩展（`filetomb-shell.dll`）与松散清单 Sparse Package 注册，**免管理员 UAC 权限**直接在一级顶层右键菜单显示「文件墓碑」入口（同时自动清理经典菜单及 1.x 旧 `Obituary.*` 项，不会出现重复菜单）。右键文件或文件夹（支持任意多选）展开「设寿命 · 1 天 / 7 天 / 30 天」「饶命（永久保留）」「现在埋掉（可恢复）」「复活最近下葬的」；在文件夹空白处右键展开「设置文件夹策略」「复活最近下葬的」。
  - **Windows 11（未开开发者模式）与 Windows 10**：自动降级为经典「文件墓碑」右键菜单（Windows 11 位于「显示更多选项」，包含设寿命、饶命、现在埋掉与复活），同时在终端、`obit doctor` 和小窗口「设置」里提供直达系统开发者选项（`ms-settings:developers`）的升级引导；开启开发者模式后刷新即可免 UAC 升级为一级顶层菜单。做完操作都会弹一条通知，说完成了几项、失败几项；对未在倒计时中的文件点「饶命」也会安全免除自动清理且不报错。
  - **macOS 与 Linux**：macOS 在 Finder 的「快速操作」里，Linux 在 Nautilus 的「脚本 → FileTomb」（升级时自动清理旧 `Obituary` 目录）或 Dolphin 的文件墓碑菜单里（同样提供设寿命、「饶命（永久保留）」、现在埋掉、复活与文件夹策略）；Dolphin 单独选中一个文件夹时没有入口，请改用命令（`obit mark <路径> 7d`、`obit bury <路径>`）或 Nautilus。
- 文件夹策略与开箱引导：下载（`Downloads`）、桌面（`Desktop`）与截图（`Pictures/Screenshots`）均支持设为文件夹策略目录（目录本身依然受 Guard 绝对保护，绝不会被下葬）。针对桌面目录的策略会自动保护快捷方式与软件图标（`.lnk`、`.url`、`.desktop`、`.appref-ms`）及系统隐藏元数据（`desktop.ini`、`.DS_Store`、`Thumbs.db`），不会误清理。文件墓碑还支持只读识别微信（`FileStorage/File`、`xwechat_files/*/msg/file`）、QQ `FileRecv`、系统录屏 `Captures`、Telegram Desktop 与飞书等高频应用接收目录（硬排除聊天数据库与配置），并为策略提供扩展名白名单/限定类型及体积筛选（`--ignore-ext` / `--only-ext` / `--min-size` / `--max-size`）。首次打开小窗口时，30 秒开箱向导默认勾选开启右键菜单、开机自启托盘和下载目录 30 天策略（可选勾选桌面 14 天策略），点击「开始使用」后一步直接激活生效；「设置 → 清理与策略」提供下载 / 桌面 / 截图快捷预设卡片，添加大文件夹策略时立即原子落盘并在后台异步扫描（不卡顿窗口，移除策略立即取消扫描），并支持对已有策略原地修改保质期时长（默认仅对之后新加入的文件生效，也可显式勾选同步重算已有条目，提前到期前会二次确认并保底 10 分钟缓冲，手动延期条目不受影响）。
- 文件夹策略的计龄基准与顶层单元扫描：
  - **按顶层单元跟踪，修改是否顺延取决于计龄基准**：策略默认按监控目录下的**直接子项（顶层文件与顶层子文件夹）**登记并倒计时；仅当某级子目录命中「保护的文件夹（`--ignore-dir`）」时，其祖先目录才会自动透明下钻，使同级兄弟目录与文件继续照常到期。默认的**「从文件墓碑发现它时算（`first-seen`）」**按首次扫描发现时间倒计时，后续修改文件内容或子文件夹内部变动**不会**顺延到期日（普通文件仍需满足到期前 10 分钟内无写入的安静期，子文件夹到期则生成提议等待你确认）。若希望频繁改动的活跃文件或文件夹自动延后到期日，请改用**「从它最后修改时算（`modified`）」**（命令行传 `--age modified`，或在桌面端策略表单切换）。
  - **可选递归模式与安全清理空目录（`--scope recursive` / `--clean-empty-dirs`）**：默认保持顶层单元模式（`top-level`）不变。需要按单个子孙文件逐一计龄时，可在命令行传 `--scope recursive`（或在桌面端「设置 → 清理与策略」切换扫描范围），并可调最大深度（`--max-depth`，1–8，默认 8）与单策略活跃上限（`--max-items`，1–1000，默认 500；超限时按最旧修改时间优先滑动，老文件到期下葬后自动接续下一批，并提示缩窄范围）。递归模式严格跳过嵌套 `.git` 仓库与 worktree（若策略根目录本身在 Git 仓库内则仅跳过被 Git 追踪文件与 `.git` 目录）、符号链接/Junction/重解析点、嵌套策略及墓地目录，并自动关闭资源管理器/Finder 标签（到期时间统一在日历、`obit list` 与 `obit watch --list` 展示）。
    默认仅处理文件不删目录；显式加 `--clean-empty-dirs`（或在桌面端勾选「自动清理空文件夹」）后，仅当**叶子空子目录**（不含任何子目录、不含 `desktop.ini` 自定义图标配置、不含任何业务文件，仅允许 ≤ 1 MiB 且单硬链接的 `.DS_Store` / `Thumbs.db`）从首次连续观测为空（`EmptySince`）起持续为空满一个周期，才会按策略聚合提议下葬（批准前变非空自动撤回，多层空目录严格自底向上每次推进一层）。开启、切换模式、勾选清理空目录或调大上限前都需要显式确认；启用递归策略的账本会自动备份旧版并升级到 v20，未启用递归的用户保持 v18/v19 不受影响。
  - **为什么不提供「按最后访问/读取时间（`atime`）算」**：Windows 10/11 在大容量 NTFS 卷上默认关闭 `LastAccessTime` 更新，会导致每天都在使用的依赖或文件依然停留在数月前的下载时间戳而被误判到期；Linux 常见的 `relatime` / `noatime` 挂载选项、macOS APFS 懒更新策略，以及杀毒软件和系统搜索索引的后台扫描同样会让访问时间失真。出于安全第一的原则，文件墓碑明确不做基于 `atime` 的计龄模式；对于 Gradle、Maven、npm 等工具缓存或依赖目录，建议结合「从它最后修改时算（`modified`）」与「保护的文件夹（`--ignore-dir`）」豁免核心依赖子目录，构建工具内部的精细垃圾回收交由工具自身处理。

  <img alt="资源管理器右键菜单：文件墓碑（设寿命 1 天、7 天、30 天、现在埋掉（可恢复）、复活最近下葬的）" src="assets/readme/context-menu-zh.png" width="420">

- 托盘菜单：Windows 上左键双击托盘图标可直接打开或唤起小窗口（托盘采用内存加载图标与单写者同步机制，不写 `%TEMP%` 临时图标，开机时等待任务栏就绪后再注册并在资源管理器重启时自动恢复，避免 Windows 10/11 出现空白占格或后台卡住），右键单击打开托盘菜单；macOS 单击菜单栏图标展开菜单；Linux 在支持 StatusNotifierItem `Activate` 的桌面（如 KDE）左键单击可打开小窗口、右键展开菜单。菜单顶上一行是 24 小时内要下葬几项、墓地里有几座（暂停时写「已暂停」）；最近下葬的（点一条就复活，通知会说放回了哪里）、24 小时内要到期的（点一条打开小窗口，在那里延长或不再跟踪）、空间体检（`--page radar`）、暂停 / 继续、打开文件墓碑（小窗口）、退出（定时任务仍在兜底）。
- 小窗口 `obit-gui.exe` 和 `obitd.exe` 放在同一个目录，托盘才能打开它。窗口包含「即将下葬」「墓地」「待你决定」「设置」「日志」五页，其中「设置」按「常规」「清理与策略」「系统集成」「进阶与 AI」「关于」五个分类标签页组织，支持键盘方向键切换、会话内标签记忆、更新/旧版菜单红点提示，以及从通知栏与「待你决定」直达对应卡片的深链跳转高亮；各项系统检查（右键菜单、开机自启、快捷方式与暂停状态）彼此故障隔离，单项读取异常只在对应行显示「状态异常」内联告警并安全禁用受影响的暂停开关而不影响其余设置（整页读取失败时显示重试提示），并兼容识别早期含空格未加引号的 Windows `Run` 自启命令在切换时自动规范写回。默认「日历」外观保留 8 天看板布局，顶栏刷新按钮旁新增同布局浅色 / 深色 / 跟随系统配色切换（支持平滑圆形扩散过渡，遵循系统减弱动态效果偏好），「设置 → 外观」也提供三态选择器；点某一天列头可以全选当天卡片，拖动列边缘分隔线可调整列宽（110–480 px，双击恢复默认、按住 `Shift` 同步全部列，拉宽后长文件名自动展开，窄列保留文件前缀、扩展名与表情字符不截断中文首字），同一递归策略的密集条目会自动折叠成策略分组胶囊卡以保持大列表流畅，底部胶囊栏支持批量续命、下葬、复活和永久火化（下葬与永久火化分别确认）。「待你决定」按策略聚合展示到期文件夹/空目录提议（单张卡可展开并逐项「保留」），「墓地」支持按时间排序与「加载更多」服务端分页浏览。
- 空间雷达、自愈诊断与墓地统计：在首页、空状态、新手引导完成页、墓地成就条或托盘菜单均可打开严格只读、限流扫描的**空间雷达**（3 秒超时 / 5000 项上限；支持在矮屏或缩放窗口下独立滚动扫描列表并固定底部操作按钮，扫描出错时自动隐藏统计胶囊），扫描下载、桌面、截图、应用接收目录（微信按月目录、QQ、录屏、Telegram、飞书，硬排除聊天数据库）、疑似已解压原压缩包及可选 `%TEMP%` 7 天未占用陈旧项，支持一键设 7 天保质期或直接移入 7 天可复活墓地。「墓地」顶部空间成就条分离统计指标与操作按钮以适配窄窗，并支持纯本地零联网脱敏的「月度整理回顾」与「空间战绩卡」（可导出 SVG/PNG 或复制文字摘要，不含文件名或路径）。内置守护自愈诊断在健康时零占高，一旦出现守护停止、开机自启或托盘未运行、监听目录失效或墓地目录告警，即在首屏弹出紧凑横幅并提供一键安全修复。设置了墓地容量上限时，「墓地」顶栏显示占用条，「设置 → 清理与策略」里可调上限并先预演将被火化的条目，单个超限条目会留在原处并出现在「待你决定」里。「待你决定 → 登记提议」存在两条及以上可批准提议时（含已到期文件夹下葬提议，不含超限大件与不可用容器），标题栏右侧提供「全部批准」按钮，确认弹窗会列明本次快照条数及即将立即移入墓地的文件夹数（保留期内可恢复），逐条执行既有安全校验并汇总部分失败原因。后台若出现仅墓地内互链导致的暂停火化、原磁盘或墓地目录已消失的失效记录，或受保护目录写 `desktop.ini` 失败的权限冲突，「待你决定」（以及墓地页）会以通俗说明呈现并提供一键安全处理（保留全部原文件，实时核验墓地外无硬链接后彻底清理 / 复活回原位置，或在二次确认盘符已永久移除且实查磁盘缺失后清理失效记录；若是临时拔出的移动硬盘插回即可恢复）。每个开关先给你看要改什么，确认后才写入；信任 `.obitrules` 时只信任你在窗口里看到的那一版内容，若原 `.obitrules` 文件已从磁盘删除（状态显示「原文件已删除」），可直接点击「移除记录」清理残留信任记录并同步更新待办与托盘计数。
- 资源管理器里的日期靠文件夹里隐藏的 `desktop.ini`，默认只在下载、桌面和文件夹策略管的目录里显示，日期标签会随界面语言自动刷新；移除文件夹策略、按保护规则裁剪条目或拒绝相关提议时，资源管理器提示、目录只读属性与 Finder / Dolphin 标签会立即同步清除，不用等下一轮后台巡检。`config.toml` 的 `[explorer]` 可以关掉（`enabled = false`）或扩大到其他位置（`everywhere = true`）。若受追踪文件被移入权限受限的非托管目录导致写 `desktop.ini` 失败，后台会自动退避并汇总到小窗口「待你决定」中，支持一键停止写入标签并取消追踪（不移动、不删改原文件）。资源管理器有自己的缓存，延长寿命后同一个窗口最长约一分钟还显示旧日期。macOS Finder 和 Linux Dolphin 用原生标签显示下葬日期，同样遵循 `[explorer]` 配置且不改真实文件名。

## 切换语言

文件墓碑支持 English（`en`）、简体中文（`zh-CN`）、繁體中文（`zh-TW`）和日本語（`ja`）。命令行、托盘、小窗口和文件管理器右键菜单共用同一个语言设置。

- 临时切换：设置环境变量 `OBIT_LANG=en`、`OBIT_LANG=zh-CN`、`OBIT_LANG=zh-TW` 或 `OBIT_LANG=ja` 后运行命令；`auto` 或删除变量时按配置、`LC_ALL`、`LC_MESSAGES`、`LANG` 和系统界面语言选择。
- 保存设置：运行 `obit config --language en`、`obit config --language zh-CN`、`obit config --language zh-TW`、`obit config --language ja` 或 `obit config --language auto`。
- 查看当前设置：运行 `obit config`；其中 `ui.language` 是保存值，`effective_language` 是本次运行实际使用的语言。

## 接入 Claude Code

```powershell
obit init -g             # 所有项目（~/.claude）；obit init 只装当前项目（.claude/）
obit init -g --show --agent claude  # 装了什么、这家 agent 能做到哪一步（不加 --agent 只给简短摘要；加 --verbose 再列每家的明细）
obit init -g --uninstall # 只删文件墓碑加的东西
```

`obit init` 默认安装所选 agent 的 Agent Skill、右键菜单、开始菜单和桌面快捷方式；可用 `--no-skill` / `--no-context-menu` / `--no-shortcuts` 跳过，右键菜单和快捷方式以后也能在设置里关闭。托盘图标和小窗口的任务栏图标也可在设置里切换，隐藏托盘后后台清理仍会运行。

`obit init` 在 `settings.json` 里注册 `obit hook claude`（SessionStart、每次调用工具前、写文件后、Stop、SessionEnd），写一份给 agent 看的 `OBIT.md`，并在 `CLAUDE.md` 里加一行引用：用户级（`-g`）是 `~/.claude/CLAUDE.md` 里的 `@OBIT.md`，项目级是项目根 `CLAUDE.md` 里的 `@.claude/OBIT.md`。

- <details>
  <summary><code>obit init</code> 怎么改你的配置</summary>

  - 你原来的设置和键顺序保持不变。重复执行不会重复添加；`obit.exe` 换了位置，再执行一次就会刷新路径。
  - 每次改之前都先备份：第一次是 `.bak`，之后是 `.bak.1`、`.bak.2` …，旧备份永远不会被覆盖。从算出改动到写入之间，如果你保存过这个文件，文件墓碑就拒绝写入。
  - 只有带文件墓碑标记的 `OBIT.md` 才会被替换或删除，同名的其他文件不会动；你自己写的、恰好包含 `obit hook claude` 的复合命令，也不会被当成文件墓碑的。只有用绝对路径指向 `obit.exe` 的 hook 才算文件墓碑的（`obit init` 总是写绝对路径）；用相对路径或裸命令 `obit` 写的，文件墓碑不改也不删。

  </details>

- hook 出任何错都静默放行（错误写进 `hook.log`）。设置 `OBIT_DISABLED=1` 可以临时关掉；设置 `OBIT_HOOK_AUDIT=1` 会记下每次 hook 收到了什么、做了什么，用 `obit hook audit` 查看。

```powershell
obit doctor              # 体检，一个方面一行；完整报告存成 HTML 文件（--open 打开，--verbose 打印完整文字版，--json）
```

装好后：

- **什么进文件墓碑，由 agent 和你决定**（默认，`[proposals] mode = "off"`）：什么都不会自己进文件墓碑。进来的只有 agent 用 `obit mark` / `obit mktemp` / `obit bury` 登记的、你在资源管理器里右键「放进文件墓碑」的，和你批准过的文件夹策略管的。删除护栏、墓地提醒和收工整理照常工作。从旧版本升级时，文件墓碑把这个设置切到关闭一次（之后你再改的设置一直有效），以前自动登记的依赖、构建产物和缓存一并撤回：东西留在原处，不再计时。
- **需要时打开自动登记**：常驻进程会在写入后处理自动登记，刚写的文件可能要稍等片刻才会出现在 `obit list` 中。在小窗口「设置」或「待你决定」页切换，或在 `config.toml` 里设 `[proposals] mode`：
  - `"tiered"`（分级）：下面两类直接登记，事后告诉 agent，也列在 `obit proposals` 和「待你决定」的「已自动处理」里，`obit spare <编号>` 撤回（东西留在原处、不再计时），`obit extend <编号> <寿命>` 续命，下葬了就 `obit resurrect <编号>`：
    1. **agent 这次会话自己新建的文件**：hook 看着它写的，会话开始时的快照里没有它、它上面的文件夹和它里面的东西，文件系统记的创建时间也在会话开始之后（改名、挪过来的旧文件夹创建时间不变，照样算你的）。规则认得的按规则的寿命登记。
    2. **会话里为这个项目起的容器**（Docker 容器、Podman 独立容器与 nerdctl 独立容器，见下面「Docker 容器」「Podman 独立容器」和「nerdctl 独立容器」）。

    其余的先提议：会话开始前就在的文件、hook 没看到 agent 写的文件（比如会话期间别的程序生成的），文件墓碑只列成提议，等你 `obit approve <id>`；批准一个项目的提议后，这个项目里规则认得的东西以后都直接登记，`obit reject <id>` 则表示以后别再自动登记这个项目（拒绝过的项目在任何模式下都不会被直接登记）。超大的东西（超过 1 GB 或 200 个文件）不是 agent 新建的，也先提议。
  - `"auto"`（全自动）：自动登记找到的东西都直接进，只事后告诉你。
  - `"ask"`（全部都问）：都先列成提议。

  依赖目录、构建输出和缓存（`node_modules`、`dist`、`.turbo`、`__pycache__` 等）在任何模式下都不会被自动登记，也不会出现在提议里，要清理就自己 `obit mark`。Git 跟踪的文件不会被自动登记，下葬后照样能复活；文件夹策略和 `.obitrules` 的信任始终要你点头。改了模式之后，还在等你的提议由后台按新模式重新分一次：能直接进的自动登记并告诉你，其余照旧等你。
- **会话差分**（自动登记打开时）：会话开始时记一份快照（存在数据目录，不往你的仓库里放东西），结束时对比。规则认得的东西按上面的模式处理；规则认不得的新文件既不登记也不提议，它们可能是你还没提交的代码或 `.env` 这类本地配置。下次会话开始时，agent 会看到「上次自动登记了哪些东西」。你复活或饶过的东西，在再次被写入之前不会被重新登记。
- **收工整理**：Claude Code 和 Codex 的 agent 停下来时，如果这次会话它自己新建的文件里还有没归类的（没被登记、没被 Git 跟踪、不在提议里），文件墓碑请它过一遍：调试脚本、日志、截图、临时输出用 `obit mark <路径> 2d` 登记或 `obit bury` 下葬，正式成果留下。只列 agent 自己这次新建的文件，每个会话最多问一次，没有就不打扰。其他 agent 停下时没法接着干，改在这个项目下一次会话开始时提一次。不想要就在小窗口「设置」里关掉「收工整理」，或设 `[hooks] session_cleanup = false`。
- **下葬前再问一次 Git**：按规则或提议登记的东西，到期时如果已经被提交，就不下葬。
- **提议会自己过期**：展示提议时，已经不存在的文件不再列出；后台运行器每次都按项目分批问一遍 git，已经被提交或删掉的条目从提议里去掉，全部失效的提议自动撤回（记进审计日志，不算你拒绝）。项目文件夹或 Git 仓库暂时访问不到时（改名、盘离线），提议原样保留。
- **墓地提醒**：agent 的工具调用用到一个已经下葬、还能复活的路径（或下葬目录里的东西）时，文件墓碑告诉它编号、什么时候下葬的、还能复活到什么时候和 `obit resurrect <编号>`。只提醒，不拦也不改它的操作；同一个会话里每座坟只提一次。Claude Code 和 Codex 在调用工具前当场提醒，其他家按 `obit init --show` 里写的时机。以前装过的，重新执行一次 `obit init` 才有。
- **开工清单（可选）**：为了省 agent 的 token，会话开始时默认只转告需要你拍板的提议和刚自动登记的东西。在桌面程序「设置」里打开「开工清单」，或在 `config.toml` 里设 `[hooks] session_summary = true`，agent 开工时还会看到这个项目 24 小时内要到期的条目和最近下葬、还能复活的东西（`obit mktemp` 的临时目录不算）。
- **到期预告（开工清单打开时）**：会话开始时，agent 会看到这个项目 24 小时内要到期的条目。

```powershell
obit proposals           # 等你点头的提议，和没问你就登记了的东西
obit approve 3           # 同意：登记里面列的东西
obit reject 3            # 拒绝
obit spare 12            # 撤回一项自动登记：东西留在原处，不再计时
```

## 接入 Codex

```powershell
obit init -g --agent codex   # ~/.codex/hooks.json + AGENTS.md 里的说明块；obit init --agent codex 只装当前项目
```

- 同一份 `hooks.json` 同时支持 Windows 和 WSL：`command` 写 `/mnt/d/…/obit.exe hook codex`（WSL 里通过 interop 调用 Windows 版），`commandWindows` 写 PowerShell 形式的 Windows 命令（`& "D:/…/obit.exe" hook codex`），因为 Windows 版 Codex 用 PowerShell 跑 hook。WSL 传来的 `/mnt/<盘>/…` 路径会自动换成 `<盘>:\…`；WSL 自己文件系统里的路径（`/home/…`）暂时静默跳过。
- Codex 改文件用 `apply_patch`，文件墓碑从补丁里解析出新增、修改、移动后的文件（删除的不算）。
- **Codex 只执行你信任过的 hook**：装完后打开 Codex，运行 `/hooks`，信任文件墓碑的 hook。项目级的 hook 还需要这个项目本身是受信任的。
- 项目级安装时，如果 `.codex`、`.claude` 或备份文件是指向项目外的链接，就拒绝写入。

## 接入其他 agent

```powershell
obit init -g --show                         # 全部可接入的 agent 和装没装的简短摘要（--verbose：各自能做到哪一步）
obit init -g --agent gemini,cursor          # 装一家或几家；不带 -g 只装当前项目
obit init -g --agent gemini --mcp --skill   # 同时注册 MCP 服务、安装 Skill（看各家是否支持）
obit init -g --agent gemini --uninstall     # 只删文件墓碑加的东西
```

不带 `--agent` 时只装 Claude Code（Codex 照上一节单独装），不会替你给别的 agent 装东西。

| 方式 | agent |
|---|---|
| 原生 hook | GitHub Copilot（VS Code 和 Copilot CLI）、Cursor、Gemini CLI、Factory Droid、Trae / Trae CN、Kimi、Mistral Vibe、Google Antigravity；国内的腾讯 CodeBuddy（CLI 和 IDE）、Qoder / Qoder CN / 灵码、智谱 ZCode |
| 插件（文件墓碑装一个小插件，插件调用 `obit hook`） | OpenCode、OpenClaw、Pi、Oh My Pi、Hermes、Cline、Kilo Code、MiniMax Code、DeepSeek Harness |
| 只有规则文件和 MCP | Roo Code、Windsurf、WorkBuddy、QoderWork |

- 各家能做到的程度不一样：写文件后的登记、会话开头的提示、删除护栏、MCP、Skill。逐项的「支持 / 有限 / 不支持」和原因见 [agent 覆盖表](agents.md)，它由 `obit init --show --format markdown` 从代码里的能力声明生成，和代码对不上时测试会失败。删除护栏只在宿主能证明命令在本机、用哪种 shell 执行时才开。
- 公开资料不足以安全地自动写入的地方（例如 OpenClaw 的 JSON5 配置、Windsurf 和 Cursor 的全局规则、部分 MCP 位置），`obit init` 打印完整的手动步骤，结果标成「未完成，需要手动步骤」，不会假装装好了，也不会往猜测的目录里写东西。
- 插件类需要你确认它在本机执行（例如设 `OBIT_OPENCODE_LOCAL=1`、`OBIT_CLINE_LOCAL_SHELL=bash`），安装输出里会写清楚要设什么；远端或云端执行的操作不会登记本机同名的文件。

## Docker 容器

```powershell
obit docker add web-1 3d       # 按名字或 ID 登记一个容器，三天后到期
obit docker list               # 登记了哪些容器（--json 可用）
obit resurrect <编号>          # 到期被停下的容器重新启动
```

### 起容器时顺手登记寿命

临时容器最容易忘关，起的时候直接把寿命写上最省事。`docker run -d` 会把完整容器 ID 打到标准输出，接住它立刻交给 `obit docker add` 就行：

```powershell
# PowerShell
$cid = docker run -d --name tmp-redis redis:7
if ($LASTEXITCODE -eq 0) { obit docker add $cid 4h }
```

```bash
# Bash / zsh（不用手动起名，直接传返回的 ID）
cid=$(docker run -d redis:7) && obit docker add "$cid" 4h
```

`obit docker add <容器名或 ID> <时长>` 接收容器名、短 ID 或完整 64 位 ID，不支持 `--at` 或 `--note`；登记后会输出账本编号和到期时间（格式为 `#<编号> docker:<名字> (<12位短ID>)  到期 <时间>`）。起临时容器时不要加 `docker run --rm`：带 `--rm` 的容器停下就会被 Docker 直接删掉，文件墓碑会拒绝登记它。到期前要续命或取消跟踪，按 `obit docker list` 或 `obit list` 里的编号运行 `obit extend <编号> <时长>` 或 `obit spare <编号>`。

### 保留期内查看和捞回已停止容器

容器到期被 `docker stop` 后，就会从 `obit docker list` 转进墓地，进入保留期（`[graveyard] retention_days`，默认 7 天）。`obit docker list` 只列尚未到期的活跃容器；要翻看保留期里待清理的已停止容器，用下面几个入口：

```powershell
obit graveyard                 # 查看全部保留期条目，容器显示为 docker:<名字> (<12位短ID>) 及火化倒计时
obit graveyard --json          # 机器可读输出，可按 burials 中 kind == "container" 筛选
obit stats                     # 查看墓地总数和下一次火化时间
obit resurrect <编号>          # 按墓地里的数字编号执行 docker start，并结束寿命跟踪
```

手动用 `obit docker add` 登记的容器不绑定项目目录，不会出现在 `obit graveyard --here` 里，只有通过项目自动登记或提议批准的容器才会按当前目录过滤出来。桌面端也可以在托盘菜单里看当前墓地总数和「最近下葬的」（最多最近 10 条，点一条直接复活），或打开小窗口的「墓地」页按名字搜索、查看剩余倒计时并勾选复活。后台在容器停下或临近火化前不会主动弹系统通知，想在 7 天内定期清理或捞回，直接看 `obit graveyard` 或小窗口墓地页。

卷不会自动登记。文件墓碑只处理你明确登记或下葬的卷，不删除镜像和网络。
- **到期 = 停下。** `docker stop` 之后容器和它的可写层都还在，`obit resurrect <编号>` 就是 `docker start`，复活后不再跟踪它的寿命。保留期（`[graveyard] retention_days`，默认 7 天）过后才 `docker rm`，不带 `-v`、不带 `-f`；如果你在保留期内手动启动过容器，即使后来又停了它，文件墓碑也会保留它并停止跟踪（旧版本停下的容器没有启动时间可供核对，文件墓碑同样保留它，仍可用 `obit resurrect <编号>` 复活）。`obit purge` 和 `--all` 对容器同样要等保留期。回收站模式对容器不适用，照样是先停下、保留期后删除。
- **按完整 ID 认容器。** 名字只用于显示；每次停、启、删之前都重新核对完整 ID 和创建时间，对不上就不动。文件墓碑还记住容器所在的 Docker 上下文和 daemon，之后只对那一个 daemon 操作；你切换了 `docker context` 也不会动到别处的同名容器。容器被你在文件墓碑之外删掉了，文件墓碑会把它记成「外部移除」并清掉记录。设了 `--rm`（AutoRemove）的容器停下就会被 Docker 自己删掉，文件墓碑拒绝登记它。
- **打开自动登记后，会话里新起的容器也会登记。** 自动登记关闭（默认）时文件墓碑不找容器，用 `obit docker add` 手动登记。打开后，agent 会话结束时，文件墓碑在后台找出这个会话期间新建的容器：只认 compose 的工作目录或绑定挂载在项目里的；归不到项目的可能是你在别处起的，不碰。认出来的直接登记 3 天寿命，事后告诉你；`obit spare <编号>` 撤回后，这个会话不会再登记它。会话不在 Git 项目里（比如在用户目录里开的会话），或者同一个容器同时被几个会话认领，说不清是谁起的，就只列成提议等你批准。设了 `[proposals] mode = "ask"` 时改为提议，你 `obit approve` 才登记。每个容器只出一条提议。hook 里从不调用 docker；没装 Docker 或 Docker 没启动时静默跳过，`obit doctor` 会说明；已有的容器提议在 Docker 没启动时不能批准，`obit proposals` 和「待你决定」会直说，启动 Docker 后再批准。

### 给卷设寿命，或立即下葬

运行 `obit mark --docker-volume cache 3d`（也可用 `add`）让 `cache` 三天后下葬；要立即下葬，运行 `obit bury --docker-volume -- cache`。

Docker 必须使用 Linux 容器模式。只支持本地作用域、使用 `local` 驱动且没有额外选项的卷。首次使用时，如果本地还没有辅助镜像，Docker 会拉取固定版本的 Debian 镜像。

请给墓地留够存放完整归档的空间。文件墓碑先归档、校验，再删卷；归档失败就不删。只要还有容器引用这个卷（即使容器已停止），或卷路径与 bind 挂载路径重叠，文件墓碑就不会动它。

`obit resurrect <编号>` 按原名重建卷，重建的卷会永久带有 `io.obituary.restore` 标签。原名已被占用时，即使同名卷是空的也不会覆盖。

文件墓碑在删除前后核对 Docker 事件。如果无法确认卷已删除，请保留已校验的归档，查看 `obit doctor` 的诊断，不要当作下葬成功。

删除护栏能识别 `docker volume rm`、`docker volume remove`、`docker volume prune`、`docker compose down -v`（或 `--volumes`）、独立的 `docker-compose down -v`、连同匿名卷一起删容器的 `docker rm -v` / `docker container rm -v` 和 `docker system prune --volumes`，`-fv`、`-vf` 这类组合短参数也算，`-f v.yml` 这类参数值里的 `v` 不算。只有直接用 `docker volume rm` 指定卷名时，才建议改用 `obit bury --docker-volume`；不会猜测批量清理会删哪些卷。`docker rm -v`、`docker compose down -v` 和 `docker-compose down -v` 拦下时会说明去掉 `-v` 即可保留卷，要留数据就先手动备份。

### Podman 独立容器

```bash
obit podman add web-1 3d       # 按名字或 ID 登记一个独立 Podman 容器，三天后到期
obit podman list               # 列出正在跟踪的独立 Podman 容器（--json 可用）
obit resurrect <编号>          # 在保留期内重新启动已停止的容器
```

`obit podman add <容器名或 ID> <时长>` 接收容器名、短 ID 或完整 64 位 ID，不支持 `--at` 或 `--note`；登记后输出 `#<编号> podman:<名字> (<12位短ID>)  到期 <时间>`，到期前同样可用 `obit extend <编号> <时长>` 续命或 `obit spare <编号>` 取消跟踪。

- **仅限独立非 Pod 容器**：属于 Pod 的成员容器、infra 容器、`kube play` 服务容器以及带 `--rm`（AutoRemove）启动的容器都会被拒绝登记，也不会进入自动提议；Pod、镜像、卷、构建缓存和 Podman Machine 虚拟机保持不动。
- **到期 = 停下，按完整 ID 与引擎身份核对**：到期执行 `podman stop` 并保留可写层，进入墓地（`obit graveyard --json` 中 `kind == "podman-container"`）；保留期（`[graveyard] retention_days`，默认 7 天）内可用 `obit resurrect <编号>` 启动并结束跟踪；保留期内被手动启动过的容器会保留并停止跟踪；保留期过后才执行 `podman rm`（不带 `-v` 和 `-f`）。回收站模式不适用于容器。每次操作都会重新核对完整 ID、创建时间以及绑定的 Podman 引擎与存储身份（本机 rootless/rootful 存储目录，或 Windows/macOS Podman Machine 默认命名连接），防止切换连接后误操作别处同名容器。
- **自动发现与诊断**：打开自动登记后，会话结束时同样会在后台按 compose 工作目录（`com.docker.compose.project.working_dir` 或 `io.podman.compose.working_dir`）或项目内绑定挂载发现新建的独立 Podman 容器（默认 3 天寿命，与 Docker 容器沿用同一套提议与审批规则）；与既有 v18 账本中的 Docker 容器与卷记录向后兼容共存。本机未安装或未运行 Podman 时静默跳过，`obit doctor` 会以 `INFO` 如实说明（检查 `podman` 与 `podman-targets`）；Podman 不可用时无法批准相关容器提议。

### nerdctl 独立容器（containerd / Rancher Desktop）

```bash
obit nerdctl add web-1 3d      # 按名字或 ID 登记一个独立 nerdctl 容器，三天后到期
obit nerdctl list              # 列出正在跟踪的独立 nerdctl 容器（--json 可用）
obit resurrect <编号>          # 在保留期内重新启动已停止的容器
```

`obit nerdctl add <容器名或 ID> <时长>` 接收容器名、短 ID 或完整 64 位 ID，不支持 `--at` 或 `--note`；登记后输出账本编号和到期时间，到期前同样可用 `obit extend <编号> <时长>` 续命或 `obit spare <编号>` 取消跟踪。

- **仅限独立非 Compose、非 Kubernetes 容器**：属于 `k8s.io` 命名空间或带 `io.kubernetes.*` / `io.cri-containerd.*` 标签的 Kubernetes 容器、Compose 项目容器、编排/服务容器以及带 `--rm`（AutoRemove）启动的容器都会被拒绝登记，也不会进入自动提议；镜像、卷、构建缓存和 Kubernetes 工作负载保持不动。
- **到期 = 停下，按完整 ID 与命名空间固定核对**：到期执行 `nerdctl stop` 并保留可写层，进入墓地（`obit graveyard --json` 中 `kind == "nerdctl-container"`）；保留期（`[graveyard] retention_days`，默认 7 天）内可用 `obit resurrect <编号>` 启动并结束跟踪；保留期内被手动启动过的容器会保留并停止跟踪；保留期过后才执行 `nerdctl rm`（不带 `-v` 和 `-f`）。回收站模式不适用于容器。每次操作都会重新核对完整 ID、创建时间以及绑定的 containerd 引擎和命名空间，防止切换命名空间后误操作别处同名容器。
- **自动发现与诊断**：打开自动登记后，会话结束时在后台按项目内绑定挂载发现新建的独立 nerdctl 容器（默认 3 天寿命，与 Docker / Podman 沿用同一套提议与审批规则）。本机未安装或未运行 nerdctl / containerd 时静默跳过，`obit doctor` 会以 `INFO` 如实说明（检查 `nerdctl` 与 `nerdctl-targets`）；nerdctl 不可用时无法批准相关容器提议。

## 删除护栏：agent 删掉的东西都能复活

```powershell
obit init -g --guard-rm                 # Claude Code；Codex 加 --agent codex。默认不开
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/i18n/zh-CN/delete-guard-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/readme/i18n/zh-CN/delete-guard-light.svg">
    <img alt="删除护栏：agent 发出 rm -rf build，文件墓碑拦下这一次执行（只拦不改），告诉 agent 等价命令 obit rm -rf build；agent 改用它，东西进墓地，obit resurrect &lt;id&gt; 一条命令放回原处" src="assets/readme/i18n/zh-CN/delete-guard-light.svg" width="100%">
  </picture>
</p>

开启后，agent 执行 `rm -rf build`、`rmdir`、`git clean -fdx`、`Remove-Item -Recurse` 这类删除命令时，文件墓碑会拦下这一次执行，并告诉 agent 一条等价命令，比如 `obit rm -rf build`。agent 改用它之后，东西进墓地而不是消失，`obit resurrect <id>` 一条命令放回原处。

- **只拦不改。** 文件墓碑不改写 agent 的命令：Claude Code 会按改写后的命令检查权限，改写会让你设的 `deny` 规则失效。拦下再让 agent 自己发出等价命令，你的所有权限规则照常生效。
- **出现字面的删除就拦。** 命令里任何一个命令位置上出现 `rm`、`rmdir`、`git clean`、`Remove-Item`（含 `del`、`rd`、`ri` 这些别名），不论在 `&&`、`||`、`;`、管道、`$(…)`、子 shell、条件还是循环里，都拦下这一次执行，例如 `rm -rf build && npm run build`、`rm -rf build 2>/dev/null`、`git clean -fdx && npm ci`。字符串、注释、`echo` 的参数里的 `rm` 不算；`rm --help`、`git clean -n`、`Remove-Item -WhatIf` 只是预览，也不算。
- **拦截 `wsl --unregister`。** 删除护栏还会拦截会永久销毁整个发行版及其虚拟磁盘（`ext4.vhdx`）的 `wsl --unregister`（含 `wsl.exe`、完整路径、`=` 写法以及经 `cmd /c`、`powershell -Command` 调用的形态）。WSL 发行版不纳入文件墓碑自动下葬与复活，拦下时会提示先执行 `wsl --export <distro> <backup.tar>` 导出备份，再由你确认手动执行；`wsl --list`、`wsl --status`、`wsl --export`、`wsl --terminate`、`wsl --shutdown` 等只读或非销毁命令不受影响。
- **拦截 Podman 删数据命令。** 删除护栏还会拦截 Podman 的删数据命令：`podman volume rm`（或 `remove`）、`podman volume prune`、`podman compose down -v`、独立的 `podman-compose down -v`、`podman system prune --volumes`、`podman rm -v` / `podman container rm -v`，以及会清空本机全部容器、镜像、Pod 与卷的 `podman system reset`（含 `podman.exe`、完整路径、`--connection`、`--url`、`--root` 等全局参数、`-fv` 这类组合短参数以及经 `cmd /c`、`powershell -Command` 调用的形态）。Podman 的卷不纳入文件墓碑自动下葬与复活，也不会被改写成 `obit bury --docker-volume`；拦下时会提示先执行 `podman volume export <name> -o <backup.tar>` 导出要保留的卷，再由你确认手动执行。`podman volume ls`、不带 `-v` 的 `podman compose down`、`podman rm <容器>`、`podman --version` 以及带 `--help`、`--dry-run`、`--volumes=false` 的命令不受影响。
- **运行时才选出的目标先列出再下葬。** Bash 的 `find -delete`、`find -exec rm`（含 `-execdir`）和 `xargs rm`，以及 PowerShell 的 `Get-ChildItem … | Remove-Item`，都会被拦下，但不提供等价改写。先列出并核对目标，再把明确的路径逐项或批量交给 `obit rm -- <路径>...`；只查找或列出路径的 `find` 不受影响。护栏不分析任意包装命令，例如 `sudo rm` 和 `bash -c '…'`。
- **Windows 上的 Codex，引号里的替换也查。** Codex 在 Windows 上会把命令再交给另一层 shell，引号可能在那一层失效，按 Bash 规则只是文字的内容也可能被执行。所以 Windows 上 Codex 的命令里，反引号片段和 `$(…)` 片段不论出现在引号、带引号的 heredoc 还是注释里，都按 Bash 和 PowerShell 两种读法检查，里面出现删除就拦下。带反引号的文字用编辑工具写进文件、再把文件路径交给命令，就不会被拦。
- **不会退回成真删。** `obit rm` / `obit remove-item` / `obit git-clean` 的每个路径都走下葬；被 Guard 拒绝（盘符根、系统目录、用户目录本身等）时照 `rm` 的格式报错、返回非零。
- 被 Git 跟踪的文件也照样下葬，这样未提交的修改也找得回来（这是 agent 主动删除，和「自动登记绝不碰被跟踪文件」不冲突）。
- `obit rm -rf` 一个含 `.git` 的目录会把整个仓库下葬：真正的 `rm -rf` 会把它永久删掉，下葬至少还能复活；拒绝反而可能让 agent 改用 `/bin/rm`。系统目录、用户文件夹这些不能强制的保护照样生效。
- **等价命令刻意收窄**：等价命令绝不能比原命令选中更多东西，所以文件墓碑不做跨 shell 的翻译，只在下表的写法里给。给不出时照样拦下，理由里写明为什么给不出，并说明 `obit bury <路径>`（字面路径）和 `obit git-clean` 可以做到可复活的删除，agent 据此改写命令。

  <details>
  <summary>各场景下拦下和放行的写法</summary>

  | 场景 | 拦下并给等价命令 | 拦下，附原因和通用说明 | 放行 |
  |---|---|---|---|
  | Claude Code（Bash 工具） | `rm`、`rmdir`、`git clean`，前面只能有字面的 `cd x`（用 `&&`、`;` 或换行连接）；`rm -f *.log`（当前目录里没有以 `-` 开头的文件时）、`rm -rf ../dist`、`rm -- "$target"`（变量在 `--` 之后） | 其他字面删除：前后还有别的语句（`npm …`、`trap`、`hash` 等）、`--` 之前的变量（可能展开成选项）、以 `/` 开头的 POSIX 绝对路径、重定向、`\|\|`、管道、`$(…)`、交互式、带路径的 `/usr/bin/rm` | 不是删除的命令 |
  | Codex，WSL 的 `/mnt/<盘>` 下 | 单独一条 `rm` / `rmdir`，参数都是不含 `..`、`~`、通配、引号的相对路径（建议用 interop 的 `obit.exe`） | 其他字面删除，含 `git clean` 和指向 WSL 自己文件系统的路径 | 工作目录在 WSL 自己的文件系统里 |
  | Codex，明确是 Windows PowerShell | 单独一条 `Remove-Item` 或别名，只带一个字面路径（可加 `-Recurse`、`-Force`） | 其他字面删除：多条语句、管道、`-ErrorAction` 等其他参数、provider 路径、`~`、通配、反引号 | 弯引号字符串里的文字 |
  | Codex 在 Windows 上但看不出是哪种 shell | — | 原文反引号或 `$(…)` 片段中的删除 | 其他命令 |
  | Linux 上的 pwsh、`git rm` | — | — | 全部放行 |

  另外几条给等价命令的规则：删除命令必须是整条命令的**最后一段**，前面只能用 `&&`、`;` 或换行连接（`obit rm` 和 `rm` 的成功与失败不完全一样，后面若还有依赖退出码的命令，结果可能分叉）；文件名以点或空格结尾的不给（Windows 会把它们归一化成另一个名字）；bash 命令里有回车、NUL 字节、反引号，或者反斜杠续行和 `#` 注释同时出现、续行不止一处的，也不给。这些情况下命令里的字面删除照样拦下。建议命令里的 obit 与已安装的 hook 用同一个路径。

  </details>

- 你自己也可以直接用：`obit rm`、`obit rmdir`、`obit git-clean` 接受 `rm`、`rmdir`、`git clean` 常用的非交互参数（`-i`、`rmdir -p` 这类不支持的参数会报错，不会悄悄忽略）；`obit remove-item` 只接受一个字面路径（不展开通配，也不遵守 `$WhatIfPreference`），不是完整的 `Remove-Item` 替代；要用通配，在 bash 里用 `obit rm *.log`。已知限制见 [docs/architecture.md](architecture.md#威胁模型)。
- 临时关掉：`OBIT_GUARD_RM=0`。`obit stats` 会显示拦下了多少次删除、埋了多少东西。

## MCP 服务与 Agent Skill

```powershell
obit init -g --mcp --skill                 # Claude Code；Codex 加 --agent codex。Skill 默认安装，MCP 按需启用
obit init -g --show                        # 也会列出 mcp / skill 是否装了、是不是最新
```

- **`obit mcp`** 是一个 stdio MCP 服务，把文件墓碑的操作做成 agent 可以直接调用的工具：`obit_mark`、`obit_mktemp`、`obit_bury`、`obit_resurrect`、`obit_extend`、`obit_spare`，以及查询用的 `obit_list`、`obit_graveyard`、`obit_proposals`、`obit_stats`（`obit_graveyard` 会顺手补记核实过的中断复活，其余只读）。
- **你的决定不交给 agent。** 批准或拒绝提议、信任 `.obitrules`、火化墓地、改配置，MCP 里都没有对应的工具，工具清单由测试固定。agent 只能把提议的内容转述给你。
- 路径必须是绝对路径：MCP 服务的工作目录不一定是 agent 的，不猜相对路径。编号写成 `5` 或 `#5`，找不到这个编号就报错，不会退回去当成文件名。一次最多 100 项；备注、会话这类文字最长 4 KiB（命令行同样限制）；`obit_list`、`obit_graveyard`、`obit_proposals` 每页最多 200 条，按编号用 `limit` / `after` 翻页；回执带 `version`，翻页时传回它，列表在两页之间变了会标出 `changed: true`，这时从头再读一遍才是完整的，回执里过长的文字会截断并标明，保证回执始终在协议的大小上限以内。
- <details>
  <summary>注册位置</summary>

  - Claude Code 用户级交给官方命令（`claude mcp add --scope user --transport stdio obituary -- <obit.exe> mcp` / `claude mcp remove --scope user obituary`，`--dry-run` 会打印完整命令），需要 Claude Code 2.1.318 或更新（`claude update`）：更早的版本写这个文件时不拿锁。`~/.claude.json` 是 Claude Code 运行时不断整体重写的状态文件，文件墓碑只读它、不直接改。项目级直接写 `.mcp.json`。
  - Codex 写 `config.toml` 的 `[mcp_servers.obituary]`，用 `# obit:mcp:begin` / `# obit:mcp:end` 两行注释包起来。卸载删掉整个标记块，包括你在块里加的选项（如 `enabled`、`env`）。块里的命令或参数被改成别的东西、或者块外也定义了 `obituary`，文件墓碑就不认这块，安装和卸载都不动它。

  </details>

- **Agent Skill** 是一份 `SKILL.md`，告诉 agent 什么时候给产物设寿命、怎么可复活地删除、哪些事要交给你决定。Claude Code 装到 `~/.claude/skills/obituary/`，Codex 装到 `~/.agents/skills/obituary/`（项目级对应 `.claude/skills/`、`.agents/skills/`）。旁边的 `.obituary-skill` 记着装进去时的哈希：你改过这份文件，文件墓碑就不再覆盖或删除它。
- 普通的 `obit init -g` 会安装或刷新 Skill（`--no-skill` 跳过）；Codex 的 MCP 块会在已安装时刷新（比如 `obit.exe` 换了位置），没装的 MCP 不会新装。Claude Code 用户级的 MCP 注册例外：官方命令只能先删再加，不是原子的，所以普通刷新只报告「过期」并给出手动命令，要替换就显式加 `--mcp`。扩展的配置文件坏了也不会挡住 hooks 的安装，只给出警告。
- 安装器只执行 PATH 里绝对目录下的 `claude.exe`（npm 安装的会顺着 `claude.cmd` 找到它背后的 exe），落在当前目录或当前仓库里的一律拒绝，免得在别人的仓库里运行 `obit init` 时执行了仓库里放的程序。判断按文件夹在磁盘上的身份，不按路径写法，所以换个名字（junction、`\\localhost\C$`、短名、硬链接）也绕不过去。手动命令里的参数含双引号时，需要在 PowerShell 7.3 或更新版本里粘贴。
- `config.toml` 里设了 `mode = "recycle"` 时，普通文件进入系统回收站，从回收站恢复。目录进入文件墓碑墓地，用 `obit resurrect <id>` 恢复。
- 装完重启 agent。`obit doctor` 会检查两项是否装好、指向的 `obit.exe` 是否是当前这个（没装算正常，它们是可选的）；它只说明配置写对了，不代表 agent 已经连上。

## 按规则给 agent 产物定寿命

```powershell
obit rules                       # 当前项目生效的规则（内置规则 + 已信任的 .obitrules）
obit rules check debug.log out/  # 预览：会登记什么、按哪条规则（不做任何改动）
obit rules apply debug.log       # 按规则登记
$dir = obit mktemp 1d            # 会自动下葬的临时目录：项目里放在 .obit/tmp/（不进 Git），否则放在系统临时目录；bash 里写 dir=$(obit mktemp 1d)
```

`obit rules apply` 随时可以手动按规则登记；自动登记打开时，hook 也按这些规则登记。内置规则覆盖 agent 常见的垃圾：`.playwright-mcp/`、`test-results/`、`*.log` 等，编辑时留下的备份（`*.bak`、`*.bak.*`、`*.orig`、`*.rej`、`*.old`、`*.backup`、`*~`）留 7 天；LevelDB 的 `LOG.old` 不算。项目根目录的 `.obitrules` 用 `.gitignore` 的写法，每条后面跟寿命：

```
output/**        7d      # output 下的每一项单独计算寿命
!output/keep/**          # 永远不碰（否定规则优先，连上级目录都不会被整体登记）
test-results/    off     # 关掉某条内置规则
```

和 `.gitignore` 不同的地方：否定规则优先，不是最后一条为准；Windows 上匹配不分大小写（非 ASCII 字母也一样，不看 Git 的 `core.ignorecase`）；写错的模式（比如没闭合的 `[`）会报错并指出文件和行号，这个项目的自动登记先停下，不会把它悄悄当成不匹配。

**自动登记的硬规则：** 只登记 Git 工作区里、没有被 Git 跟踪的东西；目录里只要有一个被跟踪的文件，整个目录都不碰；Git 回答不了时一律跳过；已经有寿命的不会被改短。

**项目规则要先信任。** 仓库自带的 `.obitrules` 在你审过并执行 `obit trust` 之前不生效（防止别人的仓库用规则收走你的私人文件）。信任时记下文件的 SHA-256，内容一改就要重新审。非交互环境必须加 `--yes`；CI 里可以用 `OBIT_TRUST_PROJECT_RULES=1`。

时长单位：`s` `m` `h` `d` `w`，可以组合（`1d12h`）。查询和结果类命令（`list`、`graveyard`、`proposals`、`stats`、`mark`、`bury`、`resurrect` 等）支持 `--json`，方便脚本和 AI agent 调用；`obit rm` 这类删除包装器照原命令的格式输出，不支持 `--json`。

`resurrect` 和 `purge` 里的纯数字（`5`、`#5`）一律当编号，找不到就报错，不会退回去当成文件名；文件名本身是数字时写成 `./5` 或绝对路径。按路径引用时，短名写法（如 `DIRECT~1`）会先展开成长名再查。

## 安全设计

在 Windows 本地盘上，`obit bury ./NUL` 下葬的是当前目录里名叫 `NUL` 的真实文件，不是空设备。`CON`、`PRN`、`AUX`、`COM1`–`COM9`、`LPT1`–`LPT9` 及其带扩展名的写法（如 `con.txt`）也一样。可以给它们登记寿命、按原名复活（不覆盖同名文件），或火化已下葬的文件。也可以写完整路径，如 `\\?\C:\work\NUL`。请使用墓地模式：这类文件不交给系统回收站，不接受 `\\.\NUL` 这样的设备路径、末级是保留名的 UNC 路径，以及父目录中含保留名的路径。

- **先下葬，再火化。** 到期的东西搬进墓地，默认保留 7 天（`config.toml` 里 `[graveyard]` 的 `retention_days` 可改）后才真正删除，期间随时 `obit resurrect`。墓地在同一块盘上（数据目录所在的盘用数据目录里的墓地，其他盘用该盘根目录下隐藏的 `.obituary`），所以下葬只是改名，又快又不会只搬了一半。设置 `[graveyard]` 的 `mode = "recycle"` 后，普通文件从系统回收站恢复，目录仍从墓地用 `obit resurrect` 恢复。
- **火化是唯一的永久删除。** 每次下葬都新建一个坟墓目录，并记下它的文件 ID。火化和复活之前都要核对：这个坟墓目录还是当初那个，里面只有一项，而且就是当初埋进去的对象。所以账本被改坏了、墓地被换成了链接，也删不到墓地以外的东西。
- **复活只回原处。** 原处已经有同名的东西时，不覆盖它，改名放在旁边（`名字 (resurrected).扩展名`），两份都保留，回执里写着实际放回的路径。原路径就是原位置：在 Windows 上上级目录被删了复活会重建；在 macOS / Linux 上，普通手动下葬或非递归记录依然严格校验全链原始 inode 绝不放宽，只有归属递归策略且墓地记录带有已核验策略根目录锚点（`WatchRootID`）时，才会在确认策略根目录完好、缺失父链历史上非符号链接、深度不超过 8 层且不在受保护区后，通过 `openat`/`mkdirat` + 同卷设备号校验安全重建缺失父目录并复验。批量复活会先按拓扑序（浅层目录优先于深层文件）把原目录放回再复活子文件；若分次先复活了文件再复活同一位置的纯空策略目录且同名普通目录已存在，会直接复用当前目录并安全清理墓地空壳（含业务文件或 `desktop.ini` 的目录仍按 `(resurrected)` 保护零覆盖）。要拦的是「被引到别处」：上级目录变成了 junction / 符号链接、原本的 junction 被改指、盘符换了卷，都拒绝复活（墓地原样保留）。最后一步固定住目标文件夹再移动，检查之后有人改名或换链接也影响不了落点。按路径复活时，路径完全一致的优先；只差英文字母大小写的，结果必须唯一，否则要求用编号。
- **认文件，不认文件名。** 每条记录都存着卷序列号和 128 位文件 ID：文件改名或移动了照样找得到；原路径上换成了别的文件，就不碰它。删除前再核对一次身份。有多个硬链接的文件默认一律拒绝；仅当全部硬链接均位于已验证的墓地内部且经你在小窗口显式确认后，才会在实时复核墓地外 0 个硬链接的前提下允许清理，存在任何墓地外部硬链接时始终阻断。另外，同卷上与当前目标目录无关的多硬链接文件（其全部硬链接均位于目标目录之外时）不再误拦文件夹下葬预检或自动登记重叠检查。
- **受保护路径。** 盘符根目录、`C:\Windows`、Program Files、ProgramData，以及用户目录、桌面、文档、下载等文件夹本身和它们的上级目录都拒绝（被重定向到别处的也算）。这些文件夹里面的东西可以设。比较之前先把 8.3 短名、父目录里的 junction 都还原成真实路径；链接本身一律拒绝。
- **Git 仓库。** `obit add`、`obit bury` 一个任何一层含 `.git` 的文件夹都要加 `--force`；到期时会再查一次，查不完也拒绝。例外是删除护栏给的 `obit rm -rf`：它照真正的 `rm -rf` 的语义整个下葬（见[删除护栏](#删除护栏agent-删掉的东西都能复活)）。
- **不确定就不删。** 只有确定文件已经不在了才放弃这条记录。拒绝访问、卷被拔掉这类情况一律稍后重试。重试的间隔从 1 分钟起越来越长，最长一天；连续失败 12 次就停下等你，原因写在 `obit list` 和小窗口「待你决定」的「没埋成的」里：`obit extend <编号> 1m`（或窗口里的「重试」）再试一次，`obit spare <编号>`（「不再跟踪」）让它留在原处。很大的文件夹下葬前要找一遍里面有没有 Git 仓库，最多找 30 秒，找完才埋，找不完就稍后再试；里面有仓库就不埋。
- **全程留痕。** 每次添加、续期、取消、删除都写进审计日志（`obit log`）。

## 后台运行

桌面版启用监督后，托盘常驻进程在到期时处理，另有独立任务每小时兜底一次。无托盘版本仍每 5 分钟检查一次。

Windows 用登录时启动的计划任务看管托盘（原地更新替换二进制后会自动脱离父进程组/Job Object 拉起并探活校验，计划任务不可用时回退直接拉起托盘并自动重试一次），macOS 用用户 LaunchAgent，Linux 在图形会话中用用户 systemd 服务。异常退出后等 60 秒重新启动；15 分钟内第三次异常退出后停止重启。

Windows 旧计划任务只有与文件墓碑为当前安装生成的定义一致才会迁移。迁移前保存原始定义，供回滚使用；改过或已停用的任务保持原样。

它在任务计划程序里设为隐藏，用电池时照样运行，错过的时间点（关机、睡眠）会补跑。agent 的 hook 在会话开始和结束时也会顺手处理一轮；`obit reap` 立即处理。`list`、`graveyard`、`stats`、`log` 这类查询只读，不会顺手下葬。

```powershell
obit init                       # 托盘随登录启动，--uninstall 撤掉
obit daemon enable              # 托盘随登录启动，并装兜底的定时任务（--dry-run 只列出要装什么）
obit daemon status              # 现在是哪种模式、下一次到期（支持 --json）
obit daemon disable             # 撤掉定时任务和登录启动，并停掉正在运行的常驻进程（--dry-run 只预览）
```

登记（`add`、`approve`、`mktemp`、`rules apply`）或下葬之后，如果没有运行器在服务你的数据目录，文件墓碑会先临时启动一个常驻进程，并提示你执行 `enable`。定时任务服务的是另一个数据目录（比如你用 `OBIT_HOME` 换过位置）时也算没有；`obit daemon status` 会指出这一点。

数据放在 `%LOCALAPPDATA%\obituary`：`store.json`（账本）、`audit.jsonl`（审计日志）、`obitd.log`（后台进程日志）、`graveyard\`（这块盘的墓地），完整清单见 [docs/architecture.md](architecture.md#数据布局)。配置文件是 `%APPDATA%\obituary\config.toml`，`obit config` 可以查看，`obit config --create` 生成带注释的默认配置：

```toml
[graveyard]
mode = "graveyard"      # 或 "recycle"：普通文件进系统回收站，目录进文件墓碑墓地，可用 obit resurrect 恢复
retention_days = 7      # 墓地保留天数
max_size = ""           # 可选墓地容量上限，如 "500MB"、"5GB"、"10GiB"；留空、"0" 或 "unlimited" 为不限制

[ui]
language = "auto"       # 界面语言："auto"、"en"、"zh-CN"、"zh-TW" 或 "ja"
size_unit = "mb"        # 文件大小显示单位："mb"（默认，十进制 1000）或 "mib"（二进制 1024）；可用 obit config --size-unit 或 OBIT_SIZE_UNIT 切换
```

设置 `max_size`（或运行 `obit config --max-size 5GB`）后，墓地只统计当前处于墓地状态的本地文件与目录（递归汇总真实字节数，不跟随符号链接；不含无磁盘载荷的容器项）：

- **正常下葬超限时按最早下葬顺序自动火化（FIFO）**：新项入墓后总占用超过上限时，按最早下葬时间（同时间按编号升序）依次走安全火化流程释放空间，直到回落至上限以内，并记入审计日志（`graveyard_capacity_fifo`）。调低上限时 `obit config --max-size` 与小窗口「设置」会先预演将被火化的条目与释放空间，确认后才写入并执行（命令行可用 `--dry-run` 预演、`--yes` 非交互确认）。
- **单件本身大于墓地容量上限（安全留在原位）**：不移入墓地，也不火化该单件或清空已有墓地，而是留在原处并转入「待你决定」队列（`obit proposals` 或小窗口「待你决定」页），由你决定永久删除、延长寿命、不再跟踪，或调高墓地容量上限。

写错的键会让配置无效，而不是被悄悄忽略：报错和 `obit doctor` 都会指出文件、行号和键名，并给出最接近的正确写法（例如 `retention` → `retention_days`）。否则一个拼写错误就会让默认值继续生效，坟墓比你以为的早火化。

可以用环境变量 `OBIT_HOME`（数据目录）、`OBIT_CONFIG_DIR`（配置目录）、`OBIT_USER_HOME`（用户主目录）换位置；`obit init` 找 Claude Code 和 Codex 的配置时，也认它们自己的 `CLAUDE_CONFIG_DIR` 和 `CODEX_HOME`。测试就是靠这几个变量隔离的。

## 构建

需要 Go 1.26+。Windows：

```bash
go build -o bin/obit.exe ./cmd/obit
go build -ldflags=-H=windowsgui -o bin/obitd.exe ./cmd/obitd   # 必须加这个参数，否则登录时会弹出黑框
CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui" -o bin/obit-gui.exe ./cmd/obit-gui
go test -short ./...                                           # 快的一档；全量在 CI 上跑
```

macOS / Linux 只有命令行和后台程序两个：

```bash
go build -o bin/obit ./cmd/obit
go build -o bin/obitd ./cmd/obitd
```

Windows 的三个 exe（以及用于 Windows 11 一级顶层右键菜单的 `filetomb-shell.dll`，位于 `windows/shell-ext/`，可用 `windows/shell-ext/build.ps1` 构建）要放在同一个目录，macOS / Linux 的两个程序也一样。小窗口的界面在 `cmd/obit-gui/frontend`（React，pnpm），构建结果 `dist/` 已经提交，只改 Go 代码时不需要 Node；改界面时 `pnpm install`、`pnpm dev` 打开预览，`pnpm build` 更新 `dist/`。真实回收站测试默认跳过，设置 `OBIT_TEST_RECYCLE=1` 才会跑，跑的时候测试文件会进你的回收站。

