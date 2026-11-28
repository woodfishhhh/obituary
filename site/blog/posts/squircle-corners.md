---
title: '圆角的连续曲率，以及它带来的 40 分钟白屏'
description: '为了给讣告的桌面小窗口、官网和文档站换上苹果那种连续曲率平滑圆角，我们拿 13 种尺寸拟合出 1.78 的半径补偿系数，写了一个零依赖 PostCSS 插件让源码继续只写普通 border-radius。结果合入主线三分钟后，线上首页白屏了将近 40 分钟——这篇复盘拟合数学与那条落进 @layer 里的 @import。'
developmentDate: '2026-11-21'
translationKey: squircle-corners
sequence: 22
draft: false
---

11 月 21 日下午 1 点 40 分，我们把一套苹果风格的连续曲率圆角（squircle）合进了主线——讣告（Obituary）的桌面小窗口、官网首页和文档站里，所有圆角卡片瞬间拥有了从直边平滑过渡进弧线的质感，源码里甚至一行普通 `border-radius` 都没改。

**仅仅过了三分钟，线上官网首页变成了一片刺眼的白屏。海外站耗时 39 分钟、国内镜像耗时 41 分钟才彻底恢复。**

这篇文章前半段讲我们怎么用数学拟合和零依赖 PostCSS 插件做出不破坏旧浏览器的平滑圆角，后半段完整复盘那次「构建全绿、线上白屏」的 CSS 组装事故。

## 直接开 `corner-shape: squircle` 为什么不行

iOS 图标和卡片圆角耐看的原因，是曲率从直边慢慢起弯，没有普通圆弧在切点处「突然拐弯」的生硬感。Chromium 与 WebView2 从 139 版起原生支持 `corner-shape: squircle`，但直接套在现有半径上会立刻翻车：

- 原生 `squircle` 在对角线方向切掉的深度只有半径的 **0.23 倍**。
- 普通圆弧的对角线深度是半径的 **0.41 倍**。

同等半径直接切过去，整套界面上的卡片和按钮会肉眼可见地变方。

## 拟合 1.78：把半径放大到贴合苹果曲线

解法是同步放大圆角半径。我们以 Figma 圆角平滑 60%（即苹果 iOS 曲线）为参照（仅离线对比，不引入产品代码），挑出从 `60×20` 徽标到 `600×360` 首屏大卡片共 **13 种真实组件尺寸**、半径覆盖 5 到 32 像素，放大 2 到 8 倍逐像素叠图算偏差。

除开半径超过高度 0.28 倍会被浏览器自动夹紧的尺寸，其余每种尺寸的最优放大系数都精准收敛在 **1.77 到 1.79** 之间，最终定值为 **`1.78`**。补偿后与苹果参照曲线的对比极为接近：

| 指标 | 苹果参照曲线 | `squircle` 半径 × 1.78 |
|---|---:|---:|
| 对角线切角深度（半径倍数） | 0.41 | 0.40 |
| 沿直边起弯长度（半径倍数） | 1.60 | 1.78 |
| 半径 8 px 时轮廓最大偏差 | — | **0.18 px** |
| 半径 32 px 时轮廓最大偏差 | — | **0.67 px** |

<figure>
  <img src="../images/squircle-corners/overlay.zh.webp" alt="三幅叠图，同一个半径 24 的角和苹果的曲线重合：普通圆角的差异面积是 22 平方像素，squircle 半径不补偿是 349 平方像素，橙色区域很明显，半径乘 1.78 之后是 40 平方像素，和红线几乎重合" width="1600" height="419" loading="lazy" decoding="async">
  <figcaption>半径 24 px 拟合叠图：红线为苹果曲线，橙色为偏差面积。未补偿的 squircle 差异高达 349 平方像素，乘 1.78 后降到 40 平方像素，几乎紧贴红线。</figcaption>
</figure>

<figure>
  <img src="../images/squircle-corners/deviation.zh.webp" alt="柱状图：六种常见尺寸下，普通圆角、半径不补偿的 squircle 和半径乘 1.78 的 squircle 离苹果曲线最远一点的距离，不补偿的 squircle 最大偏差从 0.98 像素到 6.13 像素，普通圆角和乘 1.78 之后都在 0.12 到 0.67 像素之间" width="1600" height="652" loading="lazy" decoding="async">
  <figcaption>六种常见尺寸下距苹果曲线的最大单点偏差：未补偿 squircle 偏差飙至 6.13 px，乘 1.78 后压回 0.12–0.67 px 区间。</figcaption>
</figure>

## 零依赖构建插件：源码仍写普通 `border-radius`，旧引擎零像素变动

为了不把 `1.78` 散落进几百条 CSS，我们写了一个零外部依赖的 PostCSS 插件 `scripts/squircle-corners.mjs`，统一挂进桌面小窗口、官网首页和文档站三个构建里。它自动把圆角改写成：

- `border-radius: calc(<原半径> * var(--squircle-k, 1))`
- `corner-shape: var(--squircle-shape, round)`

关键在两个 CSS 变量**只定义在 `@supports (corner-shape: squircle)` 内部**：

- Chromium / WebView2 139+ 自动生效平滑圆角。
- Safari / WKWebView、WebKitGTK、Firefox 不命中 `@supports`，回退系数 `1` 与 `round`，渲染结果与改动前完全一致。

插件同时放过百分比、100 px 及以上、`calc(infinity * 1px)` 胶囊以及 0–4 px 微小圆角；嵌套内外框手写 `calc(var(--r) * var(--squircle-k, 1) + 内缩)` 保持同心。我们拒绝了 JS 算 SVG `clip-path`/`mask`（会裁掉边框、阴影与焦点环），也放弃了现成 `postcss-smooth-corners`（它把固定系数写死进规则且不兼容 `var()` / `calc()` 令牌）。

验证数据非常干净：插件 11 条单测抓住了全部 7 处故意改坏的逻辑；在不支持新特性的 WebKit 里逐像素比对，桌面小窗口所有外观、文档站和首页静态元素**差异像素全为 0**；gzip 后 CSS 仅增 163–367 字节，零新增 JS，官网 FCP（184–188 ms）与 LCP（448 ms）零回退。

<figure>
  <img src="../images/squircle-corners/beam-corner.webp" alt="官网安装框左上角改动前后的对比：改动前，转圈的光线在圆角处和边框略有错位，改动后光线、边框和外圈沿着连续曲率的角完全贴合" width="1340" height="692" loading="lazy" decoding="async">
  <figcaption>官网安装框左上角改动前后实景对比：右侧绕框流光沿着连续曲率圆角与边框、外圈严密贴合。</figcaption>
</figure>

## 三分钟后的线上白屏：一条 `@import` 掉进了 `@layer`

13:40 合入主线，13:43 海外站首页彻底变白，13:53 国内镜像跟着变白（所幸下载包与桌面程序未受影响）。

事故根因藏在两份样式的拼接方式里：

1. 桌面小窗口的样式表开头加了一行 `@import "./squircle.css"`。
2. 官网首页因为嵌入了真小窗口组件，为了不让小窗口里的全局 `button` 样式压过官网样式，构建时把整份小窗口 CSS 包进了低优先级的 `@layer gui { ... }`。
3. 合并之后，那条 `@import` 落到了 `@layer` 大括号**内部**。按 CSS 规范，`@layer` 内的 `@import` 是无效语法，Vite 因此没有把它内联进打包产物。
4. 线上访客打开首页时，浏览器照字面去请求相对路径 `assets/squircle.css`，拿到的是 404 页面；Vite 负责加载小窗口演示分块的 CSS 预加载随即抛错，整个首页脚本崩成白屏。

### 为什么发版前的构建和截图都没拦住？

截图确实是在生产构建上截的——但那是**最后一次 rebase 之前**的产物。rebase 之后我们重跑了双站构建和文档检查，全部绿灯，却没在合并后的最终产物上再打开浏览器看一眼首页。上线刚出 404 时还误以为是边缘缓存未同步，直到看到白屏截图和控制台预加载报错才查进 `dist/assets/`。

### 14:14 紧急修复与七行永久闸门

我们在官网构建里直接剥离了小窗口样式表重复的 `@import`（首页 `index.css` 顶层本就引入了同一份 `squircle.css`），同时在组装脚本 `assemble.mjs` 里焊进了七行铁闸：**构建结束后扫描首页与文档站打包出的每一份 CSS，只要残留任意一条 `@import`，构建直接失败。** 故意在产物里放回 `@import`，首页和文档站两次检查均准确报红拦截。

| 站点 | 恢复时间 | 实际白屏窗口（按部署完成计） |
|---|---|---|
| 海外站（GitHub Pages） | 14:22 | 39 分 10 秒 |
| 国内镜像站 | 14:34 | 41 分 07 秒 |

<figure>
  <img src="../images/squircle-corners/assemble-check.webp" alt="assemble.mjs 里新增的检查代码：遍历 assets 和 docs/assets 里所有的 CSS 文件，只要文件里还有 @import 就抛出错误，注释说明残留的导入会让浏览器去请求旁边的文件、拿到 404 页面、使加载样式的脚本分块失败" width="1600" height="311" loading="lazy" decoding="async">
  <figcaption>合进 assemble.mjs 的七行构建守卫：只要任何打包后的 CSS 文件里残留 @import，整个双站构建立刻失败。</figcaption>
</figure>

这次事故直接改写了我们的网站发布纪律：此后共享站点的合并与部署统一由协调者执行，worker 只推独立分支；**任何截图验收必须产自合并到最新 `main` 之后的最终生产构建树，CI 绿灯绝不替代这一步。**
