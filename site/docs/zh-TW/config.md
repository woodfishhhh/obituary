# 設定參考

文件墓碑的設定都寫在設定目錄裡的 `config.toml`。這個檔案不是必要的：沒有它，或是裡面只寫了幾項，其餘的都使用預設值。`obit config` 會告訴你檔案在哪裡、有沒有建立，以及每一項目前實際採用的值；`obit config --create` 會寫出一份附有註解、所有值都是預設值的檔案，從它開始修改最省事。

設定目錄在 Windows 上是 `%APPDATA%\obituary`，在 macOS 上是 `~/Library/Application Support/obituary`，在 Linux 上是 `~/.config/obituary`（若設定了 `XDG_CONFIG_HOME`，就是它底下的 `obituary`）。想換位置的話，設定環境變數 `OBIT_CONFIG_DIR`。

| 鍵 | 預設值 | 可用的值 |
| --- | --- | --- |
| `graveyard.mode` | `graveyard` | `graveyard`、`recycle` |
| `graveyard.retention_days` | `7` | 1 到 3650 的整數 |
| `graveyard.max_size` | `""`（不限制） | 容量字串（例如 `500MB`、`5GB`、`10GiB`）、位元組數，`0` / `""` / `unlimited` 表示不限制 |
| `proposals.mode` | `off` | `off`、`tiered`、`auto`、`ask` |
| `hooks.session_cleanup` | `true` | `true`、`false` |
| `hooks.session_summary` | `false` | `true`、`false` |
| `watch.stable_window` | `10m` | 正的時間長度，例如 `30s`、`10m`、`1h30m` |
| `watch.file_expiry` (macOS/Linux) | `quiet` | `quiet`, `propose` |
| `explorer.enabled` | `true` | `true`、`false` |
| `explorer.everywhere` | `false` | `true`、`false` |
| `explorer.in_git` | `false` | `true`、`false` |
| `ui.language` | `auto` | `auto`、`en`、`zh-CN`、`zh-TW`、`ja` |
| `ui.size_unit` | `mb` | `mb`（預設，十進位 1000：`KB`/`MB`/`GB`）、`mib`（二進位 1024：`KiB`/`MiB`/`GiB`）；別名 `decimal` / `binary` |
| `ui.tray` | `true` | `true`、`false` |
| `ui.taskbar` | `true` | `true`、`false` |
| `notifications.enabled` | `true` | `true`、`false` |
| `notifications.upcoming_digest` | `true` | `true`、`false` |
| `notifications.attention_alerts` | `true` | `true`、`false` |
| `notifications.space_milestones` | `true` | `true`、`false` |
| `notifications.space_milestone_mb` | `500` | 1 到 1048576 的整數（MiB） |
| `update.check` | `true` | `true`、`false` |
| `telemetry.enabled` | `true` | `true`、`false` |
| `agent_shells` | 未設定 | 資料表，鍵是 agent 名稱，值是 `bash` 或 `powershell` |
| `codex_windows_shell` | 未設定 | `bash`、`powershell` |

## 到期之後去哪裡

預設情況下，壽命用完的項目會進文件墓碑自己的墓地，在 `graveyard.retention_days` 天內（預設 7 天）可以用 `obit resurrect` 放回原處，超過這個期限才會被永久刪除。天數可以在 1 到 3650 之間調整。

Windows、macOS（系統垃圾桶）和 Linux 可將 `graveyard.mode` 設為 `recycle`：一般檔案會進系統資源回收筒或垃圾桶（請從該處還原，不能用 `obit resurrect`），目錄仍會進文件墓碑墓地。

`graveyard.max_size` 預設留空（不限制墓地容量）。設為具體容量（例如 `500MB`、`5GB`、`10GiB` 或位元組數）後，僅統計墓地裡本機檔案與目錄的實際占用（不跟隨符號連結，不含容器）：正常下葬導致總占用超限時，會依最早下葬順序自動火化最舊的墓地直到降回上限以內；單件本身大於上限時不移入墓地也不清空舊墓地，而是安全留在原處並轉入「待你決定」佇列，由你決定永久刪除、延長、不再追蹤或調高上限。使用 `obit config --max-size` 調低上限時會先預演並確認，可搭配 `--dry-run` 預覽、`--yes` 非互動確認。

## 自動登記與 agent 工作階段

`proposals.mode` 決定文件墓碑會不會自己替檔案登記壽命。預設的 `off` 什麼都不自動做，只有 agent 或你透過命令、右鍵選單、資料夾策略登記的項目才會進來。`tiered` 讓 agent 在這次工作階段中建立的檔案、工作階段啟動的容器直接進來，事後再告訴你，不想要的話可以用 `obit spare` 撤回；其餘的先放進 `obit proposals`，等你批准。`auto` 會把自動登記找到的一切直接登記，事後告訴你。`ask` 則是每一項都先問你。無論哪一種模式，Git 已經追蹤的檔案，以及相依套件、建置產物和快取（`node_modules`、`dist`、`__pycache__` 之類）都不會被自動登記。詳細規則見[哪些項目會納入文件墓碑](./auto-register)。

`hooks.session_cleanup` 預設開啟。每個工作階段快結束時，agent 會被告知它這次建立、還沒有壽命、Git 也沒有追蹤的檔案，並被請求替暫存檔登記壽命（`obit mark`）或直接下葬，交付成果則保持不動。`hooks.session_summary` 預設關閉；開啟後，agent 在工作階段開始時還會聽到專案裡 24 小時內到期的項目和最近下葬的項目。預設關閉是為了節省 token：agent 碰到已下葬的路徑時，本來就會被告知。

## 資料夾策略與檔案總管裡的日期

`watch.stable_window` 是資料夾策略的耐心：新檔案出現後，必須連續這麼久沒有變動才會被移動，免得把還在下載的檔案搬走。它使用 Go 的時間長度格式，數字後面接 `s`、`m` 或 `h`，可以連著寫，例如 `1h30m`，而且必須大於零。

自動模式必須能檢查檔案擁有者的所有行程。只有檔案屬於目前使用者，且群組及其他人均無寫入權限時，才會忽略其他使用者（包括 root）無法讀取的行程。選擇 `propose` 可逐項核准。核准可以接受行程資訊不完整，但只要確認檔案仍開啟，就會保留檔案並顯示原因。

Windows 在檔案總管的顯示名稱旁標出日期；Finder 和 Dolphin 使用原生標籤。三者都遵循 `explorer.*`，不改動真實檔名。預設只在「下載」、桌面（含子資料夾）和資料夾策略管理的位置顯示；開啟 `explorer.everywhere` 後，其他被追蹤的位置也會顯示；Git 工作區預設不顯示，要顯示就把 `explorer.in_git` 設為 `true`；`explorer.enabled` 設為 `false` 則完全不寫入。見[資料夾策略](./folder-policies)。

## 介面

`ui.language` 管理命令列、小視窗、系統匣和右鍵選單的語言，目前支援 `en`、`zh-CN`、`zh-TW` 與 `ja`；`auto` 會依序參考環境變數 `OBIT_LANG`、`LC_ALL`、`LC_MESSAGES`、`LANG`，最後是系統的介面語言。`ui.size_unit` 控制檔案大小的顯示單位，預設為十進位 `mb`（1000 進位：`B`、`KB`、`MB`、`GB`、`TB`、`PB`），可設為 `mib`（1024 進位：`B`、`KiB`、`MiB`、`GiB`、`TiB`、`PiB`），命令列、小視窗與背景桌面通知同步生效；單次執行可用環境變數 `OBIT_SIZE_UNIT` 覆蓋。`ui.tray` 控制系統匣圖示（macOS 上是選單列圖示）的顯示，隱藏之後背景清理和更新檢查照常進行。`ui.taskbar` 只對 Windows 有效，決定小視窗開啟時是否在工作列上占一個按鈕。

## 背景通知

`notifications.enabled` 是輕柔靜默背景通知的總開關。開啟 `notifications.upcoming_digest` 後，每 24 小時最多送出一次未來 24 小時內到期項目的摘要。`notifications.attention_alerts` 會在出現待決定項目或需要復原的警示時發送去重提醒。`notifications.space_milestones` 與 `notifications.space_milestone_mb` 控制每當墓地新釋放空間達到指定的 MiB 數（預設 `500`，範圍 1 到 1048576）時發送一次里程碑提示（每 24 小時最多一次）。

## 更新檢查與使用統計

`update.check` 開啟時，文件墓碑每天最多讀取一次 GitHub 上公開的發行資訊，不會傳送任何使用資料；關閉之後仍然可以隨時用 `obit update --check` 手動檢查。`telemetry.enabled` 控制匿名的使用統計，它和更新檢查是兩個獨立的開關：`obit config telemetry off` 只會關閉統計，並清除這台電腦上的安裝 ID 和尚未送出的資料。詳情見[隱私政策](./privacy)。

## Windows 上 agent 使用哪種 shell

刪除護欄必須讀懂 agent 即將執行的刪除命令，才能給出對等的 `obit` 命令。Windows 上的 agent 可能使用 bash，也可能使用 PowerShell，文件墓碑自己分辨不出來，所以由你來宣告：這個 agent 就在這台 Windows 電腦上，用這種 shell 執行命令。沒有宣告時，意思不明確的命令一律放行，不攔截。

```toml
[agent_shells]
codex = "powershell"
```

`agent_shells` 裡的鍵是 agent 的名稱，目前會讀取它的有 `codex`、`codebuddy`、`codebuddy-ide` 和 `minimax-code`。`codex_windows_shell` 是只給 Codex 用的舊寫法；它和 `agent_shells.codex` 同時出現而且值不一樣時，設定會被拒絕。

## 寫錯了會怎麼樣

文件墓碑不會默默忽略寫錯的鍵。如果忽略，`retention = 30` 會讓 7 天的保留期照舊生效，而你以為已經改成 30 了。所以遇到不認得的鍵，`obit config` 會回報檔案路徑、行號和完整的鍵名，拼法接近時還會給出建議：

```text
obit: config file has errors: …\config.toml:2: unknown key "graveyard.retention" (did you mean "graveyard.retention_days"?)
```

值超出範圍時同樣會指出是哪一項、允許什麼，例如 `graveyard.retention_days must be between 1 and 3650`。TOML 語法錯誤也一樣會讓 `obit config` 失敗。修正檔案後再執行一次，不再報錯就是好了。

## 常用命令

```powershell
obit config                  # 檔案位置、資料目錄，以及目前生效的值
obit config --create         # 寫出附有註解的預設檔案
obit config --language en    # 把介面語言寫進設定：auto、en、zh-CN、zh-TW 或 ja
obit config --size-unit mib  # 切換檔案大小顯示單位：mb（十進位 1000，預設）或 mib（二進位 1024）
obit config --max-size 5GB   # 設定墓地容量上限（--dry-run 預演，--yes 非互動確認）
obit config telemetry off    # 關閉使用統計（on 則重新開啟）
```

`--create` 不會覆蓋既有的檔案，檔案已經存在時它會回報錯誤並結束。`--language` 在檔案不存在時，會連同預設內容一起建立。
