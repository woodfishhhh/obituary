---
title: '右键菜单和日期标签的验收：15 次失败的界面自动化，和一个一律写成中文的标签'
description: '为了在 GitHub 一次性 Windows 机器上真验收资源管理器右键菜单，我们试图用 UI 自动化点开 Windows 11 经典菜单，47 分钟连挂 15 次。改用直接调用注册表处理程序与 COM DropTarget 后，不仅全线跑通，还揪出一个隐藏真缺陷：不管用户选什么界面语言，资源管理器里的下葬日期标签全被硬编码写成了中文。'
developmentDate: '2026-11-23'
translationKey: explorer-menu-labels
sequence: 26
draft: false
---

讣告（Obituary）在 Windows 上有两项直接嵌进资源管理器的功能：右键把文件一键放进讣告（1 天、7 天、30 天或立即下葬），以及通过隐藏的 `desktop.ini` 在文件名旁直接显示下葬日期。

11 月 23 日，我们想在干净的 GitHub Windows runner 上对刚发布的 `1.7.0` 正式包做一次不碰本机桌面的端到端验收。过程带来了两个意外：**第一，试图让 UI 自动化用鼠标点开 Windows 经典右键菜单，47 分钟里连挂 15 次彻底撞墙；第二，换路跑通后竟然当场挖出一个真实产品缺陷——不管界面切成了英文还是其他语言，资源管理器里的日期标签一律被写成了中文「名字（11-13 下葬）」。**

## 为什么放弃点鼠标：47 分钟、16 次运行、15 次失败

开发机未开 Windows Sandbox，我们也不允许测试往真实桌面写右键菜单，所以验收全部跑在手动触发的 `explorer-acceptance.yml`（使用校验过 SHA-256 的正式 `1.7.0` amd64 压缩包，分别按中文、英文两种讣告界面配置跑独立账本）。

最初我们执着于让 UI 自动化真的右键点开菜单，结果 12:51 到 13:38 之间折腾了 17 个提交、16 次运行，**前 15 次全军覆没**：

- 第一次根本枚举不到经典右键菜单。
- 第二次只摸到了 Windows 11 / Server 2025 新菜单的第一层按钮和一个 `Popup`。
- 第三次连这个 `Popup` 的边界框坐标都是 `NaN`，鼠标压根无处下点。

<figure>
  <img src="../images/explorer-menu-labels/runner-popup.webp" alt="runner 上 Windows Server 2025 的截图：资源管理器里选中一个文件后弹出的右键菜单，上方一排剪切、复制、重命名、分享、删除按钮，下面是打开、打开方式、分享、添加到收藏夹、压缩为、复制为路径、属性，最底下是 Show more options，没有讣告的菜单项" width="1024" height="768" loading="lazy" decoding="async">
  <figcaption>runner 真实桌面截图：Windows Server 2025 弹出的只有现代第一层菜单，经典菜单躲在最底部的 Show more options 后面，UI 自动化始终进不去。</figcaption>
</figure>

## 绕开易碎的鼠标点击：直接调注册表里真正挂上去的处理程序

第 16 次运行终于全绿——因为我们放弃了模拟点鼠标，改为**直接按 Windows Shell 的真实机制调用注册表里注册出来的处理器**：

- **单文件与单目录动作**：直接读出注册表里该菜单项的命令行模板，替换路径占位符并执行。
- **多选混选动作**：直接拉起注册表里的 `LocalServer32` COM 服务，把同一组 Shell 文件项打包成真实 `IDataObject` 送进 `IDropTarget::Drop`。

中英文两轮的 COM 处理进程全部返回 `0`，错误清单 `failures.json` 为空，未走任何绕过入口。

<figure>
  <img src="../images/explorer-menu-labels/receipt.webp" alt="终端截图：英文配置那一轮多选动作的回执文件，命令是 obitd.exe 带 --context-menu-server 和 30d，退出码 0，回执写着 Added 2 items to Obituary; burial in 30 days; 0 failed，下面是文件 test file.txt 和目录 test folder，各自的编号和 2026-12-23 的到期时间" width="1600" height="476" loading="lazy" decoding="async">
  <figcaption>runner 实测的多选 COM 回执：文件与目录混选设 30 天寿命，两项全部落账成功，退出码 0。</figcaption>
</figure>

整套右键与标签契约逐项过关：

- **菜单文案与序号**：文件、目录和空白处文字中英两轮全部吻合，共享寿命子菜单严格按 1、7、30 天排布。
- **单选与混选寿命**：单文件 1 天、单目录 7 天、文件加目录混选 30 天，路径、到期时间与磁盘对象逐一对齐。
- **文件夹空白处**：正确提出 30 天文件夹策略且状态保持 `consent: pending`，绝不静默批准。
- **饶命、下葬、复活闭环**：`obit spare` 撤销后准确退表；右键下葬只移走目标目录，旁边文件丝毫未动；复活动作恢复后字节完全一致。
- **保护用户原配置与干净卸载**：文件夹里原有的 `desktop.ini` 注释和 `InfoTip` 加标签时原样保留，卸载后逐字节复原；父目录属性 `16 → 17 → 16`、INI 属性 `32 → 38 → 32`，第三方右键项安然无恙。

## 意外捕获的真实缺陷：全世界的用户都看到了中文标签

正是跑了英文配置这一轮，藏在文档和代码之间的缺口立刻现了原形：

十种语言的用户文档里，资源管理器日期标签都被写成了各自语言的样子（例如英文 `name (11-13 burial)`、西班牙语 `nombre (entierro el 13 de noviembre)`），**但真正写进 `desktop.ini` 的代码一直硬编码着中文格式 `名字（11-13 下葬）`。** 英文及其他八种语言的用户看到的清一色是中文。

我们没有为了迎合文档把标签硬拆成十种语言——讣告的软件界面本来就明文约定只提供简体中文和英文，其他语言环境统一回退英文（右键菜单和桌面通知皆如此）。因此代码和文档向同一条诚实规则对齐：

- 简体中文界面：`名字（11-13 下葬）`
- 其他所有语言：`name (11-13 burial)`
- 同步修正另外八种语言的文档与 README 示例，不再宣传超出软件能力的译法。

同时还补上了一个升级细节：过去同步标签用来判断是否需要重写的印记，只记录账本文件的大小和修改时间；现在把**当前界面语言**拼进印记（`%d %d` 改为 `%d %d %s`）。用户切换语言、或者从 `1.7.0` 升级到新版时，旧印记自动失效，下一轮同步立刻把历史中文标签刷新成当前语言，同时绝不动用户自己改过的显示名。

<figure>
  <img src="../images/explorer-menu-labels/label.webp" alt="终端截图：提交 fafefdb 里的改动。en.go 里的 ExplorerBurialLabel 是 %s (%s burial)，zh_cn.go 里是 %s（%s 下葬），explorer_stamp.go 里记录账本状态的印记多加了语言，由 %d %d 变成 %d %d %s" width="1600" height="428" loading="lazy" decoding="async">
  <figcaption>修复提交 fafefdb 的三处关键改动：英文与简体中文双标签格式，以及把界面语言纳入同步印记以自动刷新旧标签。</figcaption>
</figure>

修复在 11 月 23 日 14:33 合入主线，全量 CI 转绿。这套自动化验收的边界同样明确：它证明了注册表声明与 COM 处理器行为正确，未覆盖真实鼠标点开经典菜单、屏幕上的相对排序、`F2` 编辑框初始文本以及桌面通知的实际弹出观感。
