# Docker・Podman コンテナーとボリューム

エージェントのセッション中に起動した Docker コンテナと独立した Podman コンテナにも寿命を設定できます。

```powershell
obit docker add web-1 3d       # register a container by name or ID; it expires in three days
obit docker list               # registered containers (--json works too)
obit resurrect <id>            # start a container that was stopped at expiry
```

## コンテナー作成時に寿命を登録する

一時コンテナーは起動時に寿命を決めておかないと止め忘れがちです。`docker run -d` は完全なコンテナー ID を標準出力に返すため、そのまま `obit docker add` に渡せます。

```powershell
# PowerShell
$cid = docker run -d --name tmp-redis redis:7
if ($LASTEXITCODE -eq 0) { obit docker add $cid 4h }
```

```bash
# Bash / zsh (no name required; pass the returned ID directly)
cid=$(docker run -d redis:7) && obit docker add "$cid" 4h
```

`obit docker add <name-or-id> <lifespan>` はコンテナー名、短い ID、または完全な 64 文字 ID を受け取り、`--at` や `--note` オプションはありません。登録すると台帳番号と期限時刻（`#<id> docker:<name> (<12-char-id>)  expires <time>`）を表示します。`docker run --rm` は付けないでください。AutoRemove 付きのコンテナーは停止と同時に Docker が削除するため、`obit docker add` は登録を拒否します。期限前に延長または追跡解除する場合は、`obit docker list` か `obit list` に出た番号で `obit extend <id> <lifespan>` または `obit spare <id>` を実行します。

## 保持期間中に停止済みコンテナーを確認・復活する

期限切れで `docker stop` されたコンテナーは、稼働中の追跡一覧である `obit docker list` から墓地へ移り、`[graveyard] retention_days`（既定は 7 日間）の保持期間に入ります。保持期間中の停止済みコンテナーを確認・復活するには次のコマンドを使います。

```powershell
obit graveyard                 # list all restorable burials; containers show as docker:<name> (<12-char-id>) with purge countdown
obit graveyard --json          # machine-readable output; filter burials where kind == "container"
obit stats                     # total graveyard count and the next purge time
obit resurrect <id>            # start the stopped container by its numeric graveyard ID and stop tracking it
```

`obit docker add` で手動登録したコンテナーはプロジェクトディレクトリに紐付かないため、`obit graveyard --here` には表示されません。`--here` に一致するのはプロジェクト経由で自動登録または提案承認されたコンテナーだけです。デスクトップ版ではトレイメニューで墓地の件数と直近 10 件までの埋葬項目を確認でき（項目をクリックするとそのまま復活します）、ウィンドウの「Graveyard」ページでは名前で検索し、残りの保持期間を確認して選んで復活できます。コンテナー停止時や永久削除の直前にバックグラウンドからシステム通知は送られないため、保持期間中に見直すときは `obit graveyard` かウィンドウの墓地ページを確認してください。

## ボリュームに寿命を設定する・すぐに埋葬する

ボリュームは自動登録されません。明示的に登録または埋葬したものだけが対象です。イメージやネットワークは削除しません。

`obit mark --docker-volume cache 3d`（`add` も可）で `cache` を3日後に埋葬できます。すぐに埋葬するには `obit bury --docker-volume -- cache` を実行します。

Docker は Linux コンテナーモードで使ってください。対象は追加オプションのない `local` ドライバーのローカルボリュームだけです。初回は補助イメージが手元になければ、固定バージョンの Debian イメージを取得します。

墓地には完全なアーカイブを保存できる空き容量が必要です。アーカイブを作成して検証できた場合にのみボリュームを削除します。停止中も含めてコンテナーから参照されている場合や、パスが bind マウントと重なる場合はそのまま残します。

`obit resurrect <ID>` は元の名前でボリュームを作り直します。復活したボリュームには `io.obituary.restore` ラベルが恒久的に付きます。同名のボリュームがあれば、空でも上書きしません。

削除の前後に Docker のイベントを照合します。削除を確認できなければ、検証済みのアーカイブを残して `obit doctor` を確認してください。埋葬が済んだとはみなせません。 `docker-volume-recovery` の警告は要確認の記録ごとに表示されます。指示に従い、元の Docker デーモンでボリュームを確認してください。未記帳のアーカイブは `obit resurrect` や `obit purge` では扱えません。

削除ガードは `docker volume rm`、`docker volume remove`、`docker volume prune`、`docker compose down -v`（または `--volumes`）、`docker system prune --volumes` を認識します。単純な `docker volume rm` で名前が明示されている場合に限り、`obit bury --docker-volume` を提案します。

## 期限が切れたら停止

- `docker stop` の後もコンテナとその書き込み可能なレイヤーは残ります。`obit resurrect <id>` は `docker start` を実行し、寿命の追跡を終了します。
- `docker rm` でコンテナを削除するのは、保持期間（`[graveyard] retention_days`、既定は 7 日間）が過ぎてからです。`-v` と `-f` は使いません。
- 保持期間中にコンテナを起動すると、その後また停止しても削除されず、寿命の追跡が終了します。旧版が停止したコンテナには照合用の起動時刻がないため削除されません。引き続き `obit resurrect <id>` で復活できます。
- `obit purge` や `--all` を指定してもコンテナの保持期間は短縮できません。ごみ箱モードも対象外で、まず停止し、保持期間後に削除します。

## 完全な ID で識別

- 名前は表示にのみ使います。停止、起動、削除の前には必ず完全な ID と作成日時を照合し、記録と一致しなければ操作しません。
- コンテナが属する Docker コンテキストとデーモンを記録し、そのデーモンにだけ操作を行います。`docker context` を切り替えても操作先は変わりません。
- FileTomb 以外でコンテナを削除した場合は、外部で削除されたことを記録してから、追跡対象から外します。
- `--rm`（AutoRemove）付きのコンテナは停止時に Docker 自身が削除するため、登録できません。

## セッション中のコンテナを自動登録する

自動登録は既定で無効です。FileTomb はコンテナを探しませんが、`obit docker add` で個別に登録できます。有効にすると、セッション終了時に、その間に作成されたコンテナをバックグラウンドで探します。対象は Compose の作業ディレクトリかバインドマウントがプロジェクト内にあるものだけです。それ以外は別の場所で起動した可能性があるため何もしません。該当するコンテナは寿命 3 日で登録し、後から通知します。`obit spare <id>` で取り消すと、同じセッションでは再登録しません。セッションを Git プロジェクトの外（ホームディレクトリなど）で開始した場合や、複数のセッションが同じコンテナを作成したと判断された場合は、起動元を特定できないため提案にとどめ、承認を待ちます。`[proposals] mode = "ask"` の場合も提案のみで、`obit approve` の後に追跡を始めます。

提案はコンテナごとに一件までです。フックが Docker を呼び出すことはありません。Docker が未インストールまたは停止中なら通知せずに処理をスキップし、理由は `obit doctor` で確認できます。停止中はコンテナの提案を承認できません。`obit proposals` とウィンドウの「For you」にその旨が表示され、Docker を起動すれば承認できます。

## 独立した Podman コンテナー

Pod に属さない独立した Podman コンテナーも共通の寿命フロー（`kind: "podman-container"`）に対応しており、v18 台帳内の既存の Docker コンテナー・ボリューム記録と後方互換性を保って共存します。

```bash
obit podman add web-1 3d       # register a standalone Podman container by name or ID
obit podman list               # list tracked standalone Podman containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

`obit podman add <name-or-id> <lifespan>` はコンテナー名、短い ID、または完全な 64 文字 ID を受け取り、`--at` や `--note` オプションはありません。登録すると `#<id> podman:<name> (<12-char-id>)  expires <time>` を表示します。期限前には `obit extend <id> <lifespan>` や `obit spare <id>` を台帳番号で実行できます。

- **独立した非 Pod コンテナーのみ対象**：Pod メンバー、infra コンテナー、`kube play` サービスコンテナー、および `--rm`（AutoRemove）付きコンテナーは登録時に拒否され、自動提案にも入りません。Pod、イメージ、ボリューム、ビルドキャッシュ、Podman Machine 仮想マシンには一切触れません。
- **期限切れは停止、完全な ID と固定エンジンで検証**：期限切れで `podman stop` を実行して書き込み可能レイヤーを残し、墓地（`obit graveyard --json` では `kind == "podman-container"`）へ移ります。保持期間（`[graveyard] retention_days`、既定 7 日間）内は `obit resurrect <id>` で再起動して追跡を終了でき、保持期間中に手動起動されたコンテナーは保持して追跡を終了します。保持期間を過ぎてから `-v`・`-f` なしで `podman rm` を実行します。ごみ箱モードはコンテナーには適用されません。毎回の操作前に完全な 64 文字 ID、作成時刻、固定された Podman エンジンとストレージ（ローカルの rootless/rootful ストレージ、または Windows/macOS の Podman Machine 既定接続）を再確認します。
- **自動検出と診断**：自動登録が有効な場合、セッション終了時に Compose 作業ディレクトリ（`com.docker.compose.project.working_dir` または `io.podman.compose.working_dir`）またはプロジェクト内のバインドマウントから新規の独立 Podman コンテナーを検出します（寿命 3 日、Docker と同じ提案・承認ルール）。Podman が未インストールまたは利用できない場合は静かにスキップし、`obit doctor` で `podman` を `INFO` として報告します（記録がある場合は `podman-targets` も検査）。Podman が停止中は関連提案を承認できません。

## スタンドアロン nerdctl コンテナ

containerd や Rancher Desktop を使う場合、Compose や Kubernetes に属さないスタンドアロン `nerdctl` コンテナも同じ寿命フロー（`kind: "nerdctl-container"`）で管理できます。

```bash
obit nerdctl add web-1 3d      # 名前または ID でスタンドアロン nerdctl コンテナを登録
obit nerdctl list              # 追跡中のスタンドアロン nerdctl コンテナを一覧表示（--json 対応）
obit resurrect <id>            # 保持期間中に停止済みコンテナを再起動
```

- **スタンドアロンコンテナ限定**：Kubernetes（`k8s.io` 名前空間）、Compose、サービスコンテナ、および `--rm`（AutoRemove）付きコンテナは登録を拒否します。ボリュームとイメージには触れません。
- **期限切れ = 停止、完全 ID と名前空間で検証**：期限が来ると書き込み可能レイヤーを残したままコンテナを停止し、墓地で `[graveyard] retention_days`（既定 7 日）保持します。保持期間中は `obit resurrect <id>` で再開でき、期間終了後にボリュームやイメージを残したまま停止済みコンテナを削除します。各操作で不変の 64 文字 ID、名前空間、作成時刻を再検証します。
