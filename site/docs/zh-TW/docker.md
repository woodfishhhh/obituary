# Docker 與 Podman 容器與資料卷

在 agent 工作階段中啟動的 Docker 容器與 Podman 獨立容器也可以設定壽命。

```powershell
obit docker add web-1 3d       # 按名字或 ID 登记一个容器，三天后到期
obit docker list               # 登记了哪些容器（--json 可用）
obit resurrect <编号>          # 到期被停下的容器重新启动
```

## 啟動容器時順手登記壽命

臨時容器最容易忘記關閉，啟動當下直接設定壽命最省事。`docker run -d` 會把完整容器 ID 印到標準輸出，接住後立刻交給 `obit docker add` 即可：

```powershell
# PowerShell
$cid = docker run -d --name tmp-redis redis:7
if ($LASTEXITCODE -eq 0) { obit docker add $cid 4h }
```

```bash
# Bash / zsh（不用手動命名，直接傳回傳的 ID）
cid=$(docker run -d redis:7) && obit docker add "$cid" 4h
```

`obit docker add <容器名或 ID> <時長>` 接受容器名、短 ID 或完整 64 位元 ID，不支援 `--at` 或 `--note`；登記後會印出帳本編號與到期時間（格式為 `#<編號> docker:<名字> (<12位短ID>)  到期 <時間>`）。啟動臨時容器時不要加 `docker run --rm`：加上 `--rm` 的容器一停止就會被 Docker 直接刪除，文件墓碑會拒絕登記它。到期前若要延長壽命或取消追蹤，依 `obit docker list` 或 `obit list` 裡的編號執行 `obit extend <編號> <時長>` 或 `obit spare <編號>`。

## 保留期內查看與救回已停止的容器

容器到期並執行 `docker stop` 後，就會從 `obit docker list` 轉入墓地，進入保留期（`[graveyard] retention_days`，預設 7 天）。`obit docker list` 只列尚未到期的活躍容器；要查看保留期內待清理的已停止容器，可使用以下入口：

```powershell
obit graveyard                 # 查看全部保留期項目，容器顯示為 docker:<名字> (<12位短ID>) 及火化倒數
obit graveyard --json          # 機器可讀輸出，可依 burials 中 kind == "container" 篩選
obit stats                     # 查看墓地總數與下一次火化時間
obit resurrect <編號>          # 依墓地裡的數字編號執行 docker start，並結束壽命追蹤
```

手動以 `obit docker add` 登記的容器不綁定專案目錄，不會出現在 `obit graveyard --here` 中，只有透過專案自動登記或提議核准的容器才會依目前目錄篩選出來。桌面端也可以在系統匣選單中查看目前墓地總數與「最近下葬的」（最多最近 10 筆，點一筆即可復活），或打開小視窗的「墓地」頁依名字搜尋、檢視剩餘倒數並勾選復活。背景程式在容器停止或接近火化前不會主動跳出系統通知，想在 7 天內定期檢視或救回，直接查看 `obit graveyard` 或小視窗墓地頁。

## 為資料卷設定壽命或立即下葬

資料卷不會自動登記。文件墓碑只處理你明確登記或下葬的資料卷，不會刪除映像檔或網路。

執行 `obit mark --docker-volume cache 3d`（也可以用 `add`）讓 `cache` 在三天後下葬；要立即下葬，請執行 `obit bury --docker-volume -- cache`。

Docker 必須使用 Linux 容器模式。僅支援本機範圍、採用 `local` 驅動程式且沒有額外選項的資料卷。首次使用時，若本機沒有輔助映像檔，Docker 會下載固定版本的 Debian 映像檔。

墓地必須有足夠空間存放完整封存檔。文件墓碑先封存並驗證，再刪除資料卷；封存失敗就不刪。只要還有容器參照資料卷（即使容器已停止），或路徑與 bind 掛載重疊，文件墓碑就不會動它。

`obit resurrect <編號>` 以原名重建資料卷，並永久保留 `io.obituary.restore` 標籤。若同名資料卷已存在，即使是空的也不覆寫。

文件墓碑在刪除前後核對 Docker 事件。若無法確認已刪除，請保留驗證過的封存檔並查看 `obit doctor`，不要視為下葬成功。 每條 `docker-volume-recovery` 警告對應一筆待核實的記錄。請依提示在原 Docker 常駐程式上檢查卷；未提交的封存檔不能用 `obit resurrect` 或 `obit purge` 處理。

刪除防護能辨識 `docker volume rm`、`docker volume remove`、`docker volume prune`、`docker compose down -v`（或 `--volumes`）及 `docker system prune --volumes`。只有直接以 `docker volume rm` 指定卷名時才建議改用 `obit bury --docker-volume`，不會猜測批次清理的目標。

## 到期只停止容器

- 執行 `docker stop` 後，容器和它的可寫層都會保留。`obit resurrect <编号>` 會執行 `docker start`，並停止追蹤容器的壽命。
- 保留期（`[graveyard] retention_days`，預設 7 天）結束後才會用 `docker rm` 移除容器，絕不帶 `-v` 或 `-f`。
- 如果你在保留期內啟動過容器，即使後來又停止了它，文件墓碑也會保留它並停止追蹤。舊版停止的容器沒有啟動時間可供核對；文件墓碑不會刪除，你仍可用 `obit resurrect <編號>` 復活。
- 即使用 `obit purge` 或 `--all`，也要等容器的保留期結束。資源回收筒模式不適用於容器：仍是先停止，保留期過後才移除。

## 以完整 ID 識別容器

- 名字只用於顯示；每次停、啟、刪之前都重新核對完整 ID 和建立時間，對不上就不動。
- 文件墓碑會記錄容器所屬的 Docker context 和 daemon，往後只對該 daemon 操作，切換 `docker context` 不會改變操作對象。
- 容器被你在文件墓碑之外刪掉了，文件墓碑會把它記成「外部移除」並清掉記錄。
- 設了 `--rm`（AutoRemove）的容器停下就會被 Docker 自己刪掉，文件墓碑拒絕登記它。

## 自動登記工作階段中的容器

自動登記預設關閉；此時文件墓碑不會尋找容器，你仍可用 `obit docker add` 自行登記。開啟後，文件墓碑會在工作階段結束時，從背景尋找這段期間建立的容器，只納入 Compose 工作目錄或繫結掛載位於專案內的容器。其他容器可能是你在別處啟動的，不會受影響。符合條件的容器會登記 3 天壽命，事後通知你；用 `obit spare <编号>` 取消後，同一工作階段不會再次登記該容器。如果工作階段不在 Git 專案內（例如從家目錄啟動），或有多個工作階段認領同一個容器，就無法確定是誰啟動的，只會列為提議等你核准。設為 `[proposals] mode = "ask"` 時也會先提出建議，執行 `obit approve` 後才開始追蹤。

每個容器最多只會產生一項提議。Hook 不會呼叫 Docker；如果未安裝或未啟動 Docker，文件墓碑會直接略過，`obit doctor` 可查看原因。Docker 未執行時不能核准容器提議，`obit proposals` 和小視窗的「待你決定」頁都會說明；啟動 Docker 後即可核准。

## Podman 獨立容器

Podman 獨立非 Pod 容器同樣納入統一壽命流程（`kind: "podman-container"`），並與既有 v18 帳本中的 Docker 容器與資料卷記錄向後相容共存。

```bash
obit podman add web-1 3d       # 依名稱或 ID 登記一個獨立 Podman 容器，三天後到期
obit podman list               # 列出追蹤中的獨立 Podman 容器（--json 可用）
obit resurrect <編號>          # 在保留期內重新啟動已停止的容器
```

`obit podman add <容器名或 ID> <時長>` 接受容器名、短 ID 或完整 64 位元 ID，不支援 `--at` 或 `--note`；登記後會輸出 `#<編號> podman:<名稱> (<12位短ID>)  到期 <時間>`。到期前同樣可用 `obit extend <編號> <時長>` 延長壽命，或用 `obit spare <編號>` 取消追蹤。

- **僅限獨立非 Pod 容器**：屬於 Pod 的成員容器、infra 容器、`kube play` 服務容器以及加上 `--rm`（AutoRemove）啟動的容器都會被拒絕登記，也不會進入自動提議；Pod、映像檔、資料卷、建置快取與 Podman Machine 虛擬機均保持不動。
- **到期即停止，依完整 ID 與引擎身分核對**：到期執行 `podman stop` 並保留可寫層，移入墓地（`obit graveyard --json` 中 `kind == "podman-container"`）；保留期（`[graveyard] retention_days`，預設 7 天）內可用 `obit resurrect <編號>` 重新啟動並停止追蹤；保留期內若由你手動啟動過，文件墓碑會保留它並停止追蹤；保留期過後才會執行 `podman rm`（不帶 `-v` 或 `-f`）。資源回收筒模式不適用於容器。每次操作都會重新核對完整 64 位元 ID、建立時間與綁定的 Podman 引擎及儲存身分（本機 rootless/rootful 儲存目錄，或 Windows/macOS Podman Machine 預設命名連線）。
- **工作階段自動發現與診斷**：開啟自動登記後，工作階段結束時同樣會在背景依 Compose 工作目錄（`com.docker.compose.project.working_dir` 或 `io.podman.compose.working_dir`）或專案內繫結掛載發現新建的獨立 Podman 容器（預設 3 天壽命，沿用與 Docker 容器相同的提議與核准規則）。本機未安裝或未執行 Podman 時會直接略過，`obit doctor` 以 `INFO` 說明（檢查 `podman` 與 `podman-targets`）；Podman 不可用時無法核准相關容器提議。

## nerdctl 獨立容器

使用 containerd 或 Rancher Desktop 時，獨立的非 Compose、非 Kubernetes `nerdctl` 容器同樣支援壽命追蹤（`kind: "nerdctl-container"`）：

```bash
obit nerdctl add web-1 3d      # 依名稱或 ID 登記獨立 nerdctl 容器，三天後到期
obit nerdctl list              # 列出追蹤中的獨立 nerdctl 容器（支援 --json）
obit resurrect <編號>          # 在保留期內重新啟動已停止的容器
```

- **僅限獨立容器**：Kubernetes（`k8s.io` 命名空間）、Compose、服務容器與帶 `--rm`（AutoRemove）啟動的容器都會被拒絕登記；磁碟區與映像檔保持不動。
- **到期 = 停止，依完整 ID 與命名空間核對**：到期後會停止容器並保留可寫層，進入墓地保留期（`[graveyard] retention_days`，預設 7 天）；保留期內可用 `obit resurrect <編號>` 重新啟動，保留期過後移除已停止的容器且不動磁碟區或映像檔。每次操作都會重新核對不可變的完整 64 位元 ID、命名空間與建立時間。
