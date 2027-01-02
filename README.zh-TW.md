<p align="center"><a href="README.md"><img src="docs/assets/flags/us.svg" height="14" align="absmiddle" alt="">&nbsp;English</a> | <a href="README.zh-CN.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;简体中文</a> | <a href="README.zh-TW.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;繁體中文</a> | <a href="README.ja.md"><img src="docs/assets/flags/jp.svg" height="14" align="absmiddle" alt="">&nbsp;日本語</a> | <a href="README.ko.md"><img src="docs/assets/flags/kr.svg" height="14" align="absmiddle" alt="">&nbsp;한국어</a> | <a href="README.es.md"><img src="docs/assets/flags/es.svg" height="14" align="absmiddle" alt="">&nbsp;Español</a> | <a href="README.fr.md"><img src="docs/assets/flags/fr.svg" height="14" align="absmiddle" alt="">&nbsp;Français</a> | <a href="README.de.md"><img src="docs/assets/flags/de.svg" height="14" align="absmiddle" alt="">&nbsp;Deutsch</a> | <a href="README.pt-BR.md"><img src="docs/assets/flags/br.svg" height="14" align="absmiddle" alt="">&nbsp;Português (Brasil)</a> | <a href="README.ru.md"><img src="docs/assets/flags/ru.svg" height="14" align="absmiddle" alt="">&nbsp;Русский</a></p>
<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/obituary-horizontal-dark.png">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/obituary-horizontal-light.png">
      <img alt="文件墓碑 FileTomb" src="docs/assets/brand/obituary-horizontal-light.png" width="520">
    </picture>
  </h1>
  <p>
    <strong>文件墓碑 FileTomb · 幫電腦裡的暫存檔案加上保存期限</strong><br>
    下載檔、截圖、暫存文件到期自動移進本機墓地，七天內隨時一鍵找回——不用擔心誤刪，也不必手動大掃除。<br>
    <sub>免費開源、純本機執行 · FileTomb（原 Obituary）CLI 仍為 <code>obit</code>，完整相容 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>直接下載（Windows .exe / macOS .dmg / Linux）</strong></a> ·
    <a href="https://filetomb.woodfish.site">前往官網</a> ·
    <a href="#日常檔案整理">日常整理</a> ·
    <a href="#開發者與-ai-agent-專區">開發者與 AI</a> ·
    <a href="#安裝">安裝</a> ·
    <a href="#快速上手">快速上手</a> ·
    <a href="docs/usage.md">使用手冊</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-light.gif">
    <img alt="文件墓碑示範：agent 執行 rm -rf build 被刪除護欄攔下，改用 obit rm -rf build 後進入墓地，obit resurrect --last 將全部放回原處" src="docs/assets/demo/demo-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/zh-TW/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/zh-TW/lifecycle-light.svg">
    <img alt="文件墓碑生命週期：登記（obit add debug.log 2h，或從右鍵選單加入）→ 到期（obit list 查看剩餘項目；到期前可用 obit extend 或 obit spare）→ 收割並下葬進墓地（obit graveyard，預設保留 7 天）→ 復活（obit resurrect 3，放回原處，絕不覆蓋），或保留期後永久刪除（obit purge）" src="docs/assets/readme/i18n/zh-TW/lifecycle-light.svg" width="100%">
  </picture>
</p>

文件墓碑（FileTomb）替檔案和資料夾設定保存期限。在檔案總管右鍵安裝檔或截圖、直接拖曳進小視窗、用唯讀空間雷達健檢，或為「下載」「桌面」「螢幕擷取畫面」與自動偵測的高頻應用接收資料夾（微信、QQ、螢幕錄影、Telegram、飛書）設定帶白名單與體積篩選的自動清理規則：時間到了就先移入同一磁碟的本機墓地保留 7 天，期間隨時一鍵還原原處，絕不覆蓋同名新檔。桌面體驗底下同時是開源命令列工具 `obit`，為開發者與 30+ AI Agent 提供壽命管理、刪除護欄與容器清理。內部運作方式見 [docs/architecture.md](docs/architecture.md)（中文）。

## 日常檔案整理

- **右鍵 1 秒設保存期限，重要檔案一鍵「饒命」**：在 Windows 檔案總管（Windows 11 開啟開發人員模式時免系統管理員權限顯示一級頂層「文件墓碑」選單，未開則自動降級經典選單）、macOS Finder「快速動作」或 Linux Nautilus / Dolphin 右鍵檔案或資料夾（支援多選），選 1 天、7 天、30 天、立即下葬，或直接點「饒命」永久保留。已登記檔案會在檔案總管、Finder 與 Dolphin 顯示下葬日期標籤，不改動實際檔名。
- **高頻應用接收資料夾偵測 + 受保護子資料夾、可選遞迴與空資料夾安全清理**：除了下載、桌面與截圖，支援唯讀偵測微信（`FileStorage/File`、`xwechat_files/*/msg/file`）、QQ `FileRecv`、系統錄影（`Captures`）、Telegram Desktop 與飛書等高頻接收目錄並一鍵託管（嚴格排除所有聊天資料庫與設定）。策略預設僅追蹤頂層項目，也支援顯式開啟可選遞迴模式（`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`，預設深度 8、活躍上限 500 項、最舊修改時間優先滑動視窗，略過 `.git`、符號連結／Junction 與墓地目錄，並在遞迴模式下停用深層檔案管理員標籤避免寫盤風暴）；加上 `--clean-empty-dirs` 時，僅在葉子空子資料夾持續為空滿一個週期（嚴格保護自訂 `desktop.ini` 與非空樹）後才提議下葬。支援依子資料夾路徑／萬用字元規則（`.gitignore` 語義，如 `deps`、`android/ndk/deps`、`**/vendor`，祖先目錄透明下鑽、同層兄弟目錄照常清理）、副檔名白名單／限定類型與檔案大小篩選（命令列 `obit watch --ignore-dir / --ignore-ext / --only-ext / --min-size / --max-size`，支援按欄位局部合併、傳入 `0` 或 `""` 定向清空；小視窗支援彈窗點選子資料夾與快捷預設）。首次自動清理或放寬規則前均須你確認，到期子資料夾（含微信按月資料夾）也等你核准才下葬。
- **空間雷達深度健檢、小視窗拖曳與純本機月度回顧**：可從首頁、新手引導、墓地成就條或系統匣選單直達嚴格唯讀、限流掃描的**空間雷達**：除了下載、桌面、截圖與可選 `%TEMP%` 7 天未佔用陳舊項目外，還會健檢微信、QQ、錄影、Telegram、飛書等應用接收資料夾（嚴格排除聊天資料庫），並自動辨識旁有同名解壓目錄的「疑似已解壓大壓縮檔」，遵循已核准策略白名單，一鍵設 7 天保存期限或安全移入 7 天可復活墓地；小視窗支援拖曳設壽命、搜尋篩選、月曆按日多選批次操作與拖曳調整欄寬（雙擊復原、按住 `Shift` 同步全部欄），以及零聯網的純本機去識別**月度整理回顧**（匯出 SVG/PNG 戰績卡或複製純文字，絕不外洩檔名與路徑）。提醒溫和可靜音，支援繁體中文、簡體中文、English 與日本語，內建八種外觀。
- **先下葬、再永久刪除，預設留 7 天後悔藥**：到期檔案先移到同一磁碟上的墓地保留 7 天，小視窗、系統匣或 `obit resurrect` 一鍵原樣放回，絕不覆蓋已有檔案；遞迴策略下葬的記錄也可在 Windows、macOS 與 Linux 上憑已驗證的策略根錨點安全重建遺失父目錄並依拓樸序批次復活。可透過設定或 `obit config --max-size` 設定 `[graveyard] max_size` 容量上限：超限時依最早下葬順序自動清理最舊墓地，單個超限項目則安全留在原處等你決定。
- **依檔案身分追蹤，而不是檔名**：每筆記錄都保存磁碟區序號和 128 位元檔案 ID，檔案改名或搬移後仍找得到；原路徑換成別的檔案時不會誤碰。
- **輕快冷啟動、守護自癒與純本機保存**：舊使用者冷啟動更快，常駐系統匣於閒置時溫和控制記憶體佔用（100% 尊重顯式 `GOGC` / `GOMEMLIMIT`）。內建守護自癒診斷：健康時首屏零干擾，遇到背景守護停止、開機自啟或系統匣未常駐、託管資料夾失效或墓地告警時，在小視窗顯示緊湊橫幅提供一鍵安全修復。安靜待在系統匣（Windows 連按兩下、Linux KDE 單擊 Activate 開啟小視窗，右鍵可開啟空間健檢、復活最近下葬或暫停清理），檔案全程留在本機。

## 開發者與 AI Agent 專區

文件墓碑最初是為了應對 AI coding agent 在專案裡快速累積的除錯腳本、日誌、截圖與 `test-results/`。從 0.0.1 開始，之後的每個版本都是 agent 在文件墓碑看顧的儲存庫裡開發出來的。

- **由 AI 自行幫暫存產出設壽命**：`obit init` 可接入 30+ 個 AI Agent（寫入 `OBIT.md`、Agent Skill，MCP 可選）。agent 寫下除錯腳本、日誌與截圖時用 `obit mark` 設壽命、用 `obit mktemp` 取得暫存空間、拿不準的檔案先 `obit bury`，並登記編輯時留下的 `*.bak`。7 天內 agent 再次讀取已下葬檔案時，文件墓碑會立即告知墓地編號，`obit resurrect` 即可放回原處。
- **刪除護欄，攔下高危 `rm -rf`**：開啟刪除護欄後，agent 的 `rm -rf`、`git clean`、`Remove-Item`、`find -delete`、`xargs rm` 會被攔下並改用等價 `obit` 命令進墓地；不可逆清除資料的 `wsl --unregister` 與 Podman / Docker / Compose 刪資料卷命令（`podman volume rm`、`podman system reset`、`docker compose down -v`、`docker rm -v`）也會被攔下，先提示安全備份。
- **核對磁碟真實路徑，防命令在路上變形**：shell 引號、跳脫或代理改寫可能讓 `rm -rf "$OUT"/` 變成 `rm -rf /`。`obit rm` 動手前會檢查實際磁碟路徑，拒絕磁碟根目錄、系統目錄與使用者目錄本身，其餘皆以可復活方式下葬；Windows 上 Codex 命令裡反引號或 `$(…)` 中的刪除，寫在引號內也照樣攔下。
- **選用的自動登記與收工整理**：預設關閉，不會自行加入任何東西。在設定開啟後可依規則（`.playwright-mcp/`、`test-results/`、`*.log`、`*.bak`、`*.orig`、`*~` 等）採分級、全自動或全部詢問模式；依賴、建置輸出與快取永不自動登記，Git 追蹤中的檔案絕不碰觸。工作階段快結束時可提醒 agent 整理未分類檔案，保留交付成果（每次工作階段最多一次）。
- **Docker、Podman、nerdctl 容器與 Docker 本機資料卷**：以 `obit docker add <container> 3d`、`obit podman add <container> 3d` 或 `obit nerdctl add <container> 3d` 替暫存容器設壽命（到期先停止、可用 `obit resurrect` 重啟，保留期後才移除）。用 `obit mark --docker-volume cache 3d` 或 `obit bury --docker-volume -- cache` 顯式管理 Docker 本機資料卷（不自動登記、不刪映像檔或網路）。
- **完整相容 1.x**：CLI 仍為 `obit` / `obitd`，相容 1.x 設定、帳本、`.obitrules`、環境變數與 MCP 工具，老使用者可直接 `obit update` 平滑升級。

## 安裝

支援 Windows 10 / 11、macOS 和 Linux（x64 與 ARM64）。

- **桌面使用者（推薦）**：直接從 [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) 或官網 [filetomb.woodfish.site](https://filetomb.woodfish.site) 下載安裝檔：
  - **Windows**：圖形安裝檔 `FileTomb-Setup-<版本>-windows-amd64.exe`（免系統管理員權限，含 30 秒新手引導）。
  - **macOS**：通用 `.dmg`（內建 `Applications` 替身拖入即裝），含小視窗、帶待處理角標的選單列圖示、可點擊跳轉通知、Finder 快速動作、日期標籤，以及「設定 → 關於」一鍵複製 `obit` CLI 符號連結引導。
  - **Linux**：Ubuntu 24.04 amd64 可安裝 `.deb`（含小視窗、系統匣與 Nautilus / Dolphin 動作），其他發行版使用 `install.sh` 腳本。
- **套件管理員與腳本**：支援 WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、Homebrew（`woodfishhhh/tap/obituary`）、`install.ps1` / `install.sh`——完整手動安裝、更新與解除安裝說明見[安裝指南](docs/install.md)。
- **讓 AI Agent 幫你安裝並接入**：把這句話傳給你使用的 agent，它會裝好文件墓碑、接入自己，遇到需要你決定的地方就停下來詢問：

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="文件墓碑可接入的 agent：Claude Code、Codex、Cursor、GitHub Copilot、Gemini CLI、Windsurf、Trae、Qoder、CodeBuddy、Kimi、DeepSeek Harness、WorkBuddy、OpenCode、Cline、Roo Code、Kilo Code、OpenClaw、Hermes、MiniMax Code、靈碼、Google Antigravity、Mistral Vibe、Factory Droid、ZCode、Pi、Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

各平台的安裝方式與功能：

| | Windows | macOS | Linux |
|---|---|---|---|
| 安裝方式 | 圖形安裝檔 `FileTomb-Setup-<版本>-windows-amd64.exe`（免管理員、30 秒引導）、WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、`install.ps1` | 通用 `.dmg`、Homebrew（`woodfishhhh/tap/obituary`）、`install.sh` | Ubuntu 24.04 amd64 `.deb`、`install.sh` |
| 到期檢查 | 常駐系統匣程序，工作排程器作為備援 | 使用者 launchd agent | `systemd --user` 計時器；沒有 systemd 時使用使用者 crontab |
| CLI、墓地與復活、選用的自動登記、刪除護欄、agent 整合（Skill、MCP、CLI 協作）、Docker / Podman / nerdctl 容器、資料夾政策 | 有 | 有 | 有 |
| 系統匣、小視窗、右鍵選單、檔案管理員下葬日期 | 有（Win11 開發人員模式免管理員一級頂層選單；未開自動降級經典選單） | 通用 DMG 提供小視窗與選單列圖示 · Finder: 快速動作、日期標籤 | Ubuntu 24.04 amd64 桌面套件（deb）提供小視窗與系統匣 · Nautilus: 指令稿 · Dolphin: 選單、日期標籤 |
| 資源回收筒模式 | 有 | 有（系統垃圾桶） | 有 |

桌面版啟用監督後，由常駐系統匣在到期時處理，另有獨立工作每小時檢查一次。無系統匣版本仍每 5 分鐘檢查一次。

## 切換語言

文件墓碑支援 English（`en`）、簡體中文（`zh-CN`）、繁體中文（`zh-TW`）與日本語（`ja`），命令列、系統匣、小視窗與檔案管理員選單共用一個語言設定。

- 臨時切換：執行命令前設定 `OBIT_LANG=en`、`OBIT_LANG=zh-CN`、`OBIT_LANG=zh-TW` 或 `OBIT_LANG=ja`。
- 儲存設定：執行 `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`，或直接在設定頁切換。
- 自動選擇：移除 `OBIT_LANG` 並保持 `ui.language = auto`；文件墓碑會依序檢查設定、`LC_ALL`、`LC_MESSAGES`、`LANG` 與作業系統介面語言。
- 適用範圍：給人看的命令列輸出、系統匣、小視窗與檔案總管選單均跟隨該語言設定；Hook 與 MCP 協議文字保持英文且穩定。
- 大小單位：命令列、小視窗與桌面通知預設使用十進位 `MB`（1000 進位）顯示檔案大小；執行 `obit config --size-unit mib`、設定 `OBIT_SIZE_UNIT=mib` 或在設定頁切換即可改用二進位 `MiB`（1024 進位）。

## 快速上手

常用命令（將 `<id>` 替換成 `obit add` 或 `obit bury` 回執中的編號，或 `obit list` / `obit graveyard` 列出的編號）：

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
obit watch Downloads 30d --ignore-ext .pdf,.docx --max-size 500MB # folder policy with extension & size filters (--ignore-dir / --only-ext / --min-size; 0 or "" clears a field)
obit watch SDKCache 14d --ignore-dir android/ndk/deps,**/vendor    # protect nested subfolders (.gitignore rules); sibling folders still expire normally
obit watch Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive file + safe empty-dir cleanup (skips .git, links & desktop.ini; labels off)
obit list                                   # what is left and for how long
obit extend <id> 1d                         # one more day
obit spare <id>                             # stop tracking, keep the file (alias: cancel)
obit reap                                   # bury everything that is due now (alias: sweep; --dry-run previews)
obit bury old-build                         # bury right away
obit graveyard                              # what is in the graveyard and when it will be purged (--here: this folder only)
obit resurrect <id>                         # put it back; if the name is taken, it comes back renamed, never overwriting
obit resurrect --last                       # undo the last deletion: everything one obit bury / obit rm buried comes back
obit purge                                  # purge what is past retention (--all for everything, after confirming; --dry-run previews)
obit purge <id>                             # purge this grave now (permanent; asks first, --yes outside a terminal); also abandons an unverifiable interrupted resurrect
obit stats                                  # eulogy: how much was buried, space freed, resurrections (alias: eulogy)
obit log                                    # the full record of everything done
```

背景執行、接入各個 agent、刪除護欄、MCP 和 Skill 的詳細用法請參閱[使用手冊](docs/usage.md)。

## 文件

- [使用手冊](docs/usage.md)：每項功能的詳細說明
- [安裝指南](docs/install.md)：手動安裝、更新和解除安裝
- [agent 覆蓋表](docs/agents.md)：30 個 agent 各自能接入到哪一步
- [文件索引](docs/README.md)：包含架構與程式碼規範的全部文件
- [程式碼簽署政策](https://filetomb.woodfish.site/docs/code-signing)：由 [SignPath.io](https://about.signpath.io/) 提供免費程式碼簽署，憑證由 [SignPath Foundation](https://signpath.org/) 提供
- [隱私政策](https://filetomb.woodfish.site/docs/privacy)

## 一起打造文件墓碑

歡迎提出 issue 和 PR。最受歡迎的是附帶修正的 issue：發現問題、順手修好，合併後你的頭像就會出現在這裡。如何開始請見 [CONTRIBUTING.md](CONTRIBUTING.md)；可能誤刪檔案的問題請依 [SECURITY.md](SECURITY.md) 說明私下回報。

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="貢獻者" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

使用中文的使用者也可以加入 QQ 群 **1135603207**，或在 [LINUX DO](https://linux.do) 社群交流。

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Star 歷史" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## 授權條款

[MIT](LICENSE)
