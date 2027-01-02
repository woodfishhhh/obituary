<p align="center"><a href="README.md"><img src="docs/assets/flags/us.svg" height="14" align="absmiddle" alt="">&nbsp;English</a> | <a href="README.zh-CN.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;简体中文</a> | <a href="README.zh-TW.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;繁體中文</a> | <a href="README.ja.md"><img src="docs/assets/flags/jp.svg" height="14" align="absmiddle" alt="">&nbsp;日本語</a> | <a href="README.ko.md"><img src="docs/assets/flags/kr.svg" height="14" align="absmiddle" alt="">&nbsp;한국어</a> | <a href="README.es.md"><img src="docs/assets/flags/es.svg" height="14" align="absmiddle" alt="">&nbsp;Español</a> | <a href="README.fr.md"><img src="docs/assets/flags/fr.svg" height="14" align="absmiddle" alt="">&nbsp;Français</a> | <a href="README.de.md"><img src="docs/assets/flags/de.svg" height="14" align="absmiddle" alt="">&nbsp;Deutsch</a> | <a href="README.pt-BR.md"><img src="docs/assets/flags/br.svg" height="14" align="absmiddle" alt="">&nbsp;Português (Brasil)</a> | <a href="README.ru.md"><img src="docs/assets/flags/ru.svg" height="14" align="absmiddle" alt="">&nbsp;Русский</a></p>
<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/obituary-horizontal-dark.png">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/obituary-horizontal-light.png">
      <img alt="FileTomb 文件墓碑" src="docs/assets/brand/obituary-horizontal-light.png" width="520">
    </picture>
  </h1>
  <p>
    <strong>FileTomb — 一時ファイルに「賞味期限」をつける</strong><br>
    ダウンロードしたファイルやスクリーンショットは期限が来ると自動で墓地へ移り、7 日間いつでもワンクリックで復元できます。誤削除の不安も、手動の大掃除も不要です。<br>
    <sub>無料・オープンソース・完全ローカル動作 · FileTomb（旧 Obituary）CLI は <code>obit</code> のまま 1.x と 100% 互換 · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>ダウンロード（Windows .exe / macOS .dmg / Linux）</strong></a> ·
    <a href="https://filetomb.woodfish.site">公式サイト</a> ·
    <a href="#日常ファイルのための機能">日常での使い方</a> ·
    <a href="#開発者と-ai-エージェント向け">開発者・AI 向け</a> ·
    <a href="#インストール">インストール</a> ·
    <a href="#クイックスタート">クイックスタート</a> ·
    <a href="docs/usage.en.md">ユーザーガイド</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="FileTomb デモ：エージェントの rm -rf build は削除ガードに止められ、obit rm -rf build で墓地へ埋葬され、obit resurrect --last ですべて戻ります" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/ja/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/ja/lifecycle-light.svg">
    <img alt="FileTomb ライフサイクル：登録（obit add debug.log 2h、またはコンテキストメニューから）→ 期限切れ（obit list で残り時間を確認し、期限前なら obit extend または obit spare）→ 墓地へ埋葬（obit graveyard、既定で 7 日間保持）→ 復活（obit resurrect 3、元の場所へ戻し、上書きしない）、または保持期間後に永久削除（obit purge）" src="docs/assets/readme/i18n/ja/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb は一時ファイルやフォルダーに寿命を設定できるツールです。インストーラーやスクリーンショットを右クリックしたり、小さなウィンドウへドラッグ＆ドロップしたり、読み取り専用のスペースレーダーで点検したり、ダウンロード・デスクトップ・スクリーンショットや自動検出したアプリ受信フォルダー（WeChat、QQ、画面録画、Telegram、Feishu）に拡張子・サイズフィルター付きの自動期限ルールを設定すれば、期限が来たファイルは同じドライブの墓地へ移動し、7 日間ワンクリックで元の場所へ戻せます（新しい同名ファイルは上書きしません）。さらにその土台にはオープンソースの CLI `obit` があり、開発者や 30 以上の AI コーディングエージェント向けの削除ガード・コンテナ寿命管理も備えています。内部の仕組みは [docs/architecture.md](docs/architecture.md)（中国語）をご覧ください。

## 日常ファイルのための機能

- **右クリック 1 秒で期限を設定、大切なファイルはワンクリックで保護。** Windows エクスプローラー（開発者モード有効の Windows 11 では管理者権限なしでトップレベルの **FileTomb** メニューを表示、オフ時はクラシックメニューへフォールバック）、macOS Finder クイックアクション、Linux Nautilus / Dolphin からファイル・フォルダーを右クリックして 1 日・7 日・30 日・即時埋葬、または永久保持（保護）を選べます。実際のファイル名を変えずにエクスプローラー、Finder、Dolphin に埋葬日を表示します。
- **アプリ受信フォルダーの自動検出とサブフォルダー保護・任意の再帰モード・空きフォルダー安全整理。** ダウンロード・デスクトップ・スクリーンショットに加え、WeChat（`FileStorage/File`、`xwechat_files/*/msg/file`）、QQ `FileRecv`、画面録画（`Captures`）、Telegram Desktop、Feishu などの受信フォルダーを読み取り専用で検出しワンクリック登録できます（チャットデータベースや設定は完全に除外）。ポリシーは既定で直下のみを対象とし、必要に応じて再帰モード（`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`、既定深さ 8・上限 500 件の古い変更時刻順スライディングウィンドウ、`.git`・シンボリックリンク/ジャンクション・墓地をスキップし、書き込み負荷を避けるためファイルマネージャーのラベルを無効化）に切り替えられます。`--clean-empty-dirs` を併用すると、カスタム `desktop.ini` や実ファイルのない末端の空フォルダーが 1 期間ずっと空のまま保たれた場合のみ埋葬を提案します。`.gitignore` 構文（`deps`、`android/ndk/deps`、`**/vendor` など）によるサブフォルダー保護（親ディレクトリを透過的に走査し、同じ階層の他フォルダーやファイルは通常どおり期限処理）、拡張子ホワイトリスト／対象限定やサイズ上限・下限（CLI `obit watch --ignore-dir / --ignore-ext / --only-ext / --min-size / --max-size`：フィールド単位のマージと `0` または `""` での個別クリア対応、設定画面のフォルダー選択とクイックプリセットチップ付き）で大切なフォルダーや文書・大容量ファイルを守ります。初回自動整理や対象範囲の拡大時には確認を求め、期限切れのサブフォルダー（WeChat 月別フォルダーを含む）も承認を待ちます。
- **スペースレーダー読み取り専用診断、小さなウィンドウ、完全ローカル月次レビュー。** ホーム画面、初回ガイド、墓地バー、システムトレイメニューから直結できる読み取り専用・上限付きの**スペースレーダー**は、ダウンロード・デスクトップ・スクリーンショットや任意の 7 日未使用 `%TEMP%` に加え、WeChat・QQ・画面録画・Telegram・Feishu の受信フォルダー（チャット DB を厳格除外）や展開済みとみられる大容量圧縮ファイルも検出し、承認済みフィルターを尊重したまま 7 日寿命設定や 7 日復元可能な墓地への移動をワンクリックで行えます。ドラッグ＆ドロップ、検索・フィルター、カレンダー日別一括操作に加え、ファイル名やパスを含まないゼロ通信の**月次整理レビュー**（SVG/PNG カード出力・テキストコピー、ミュート可能な控えめ通知）を搭載。日本語・英語・簡体字中国語・繁体字中国語、8 種類の見た目に対応しています。
- **先に埋葬し、7 日後に永久削除。** 期限切れのファイルは同じドライブの墓地に 7 日間保管され、ウィンドウ・トレイ・`obit resurrect` からワンクリックで上書きせず復元できます。再帰ポリシーで埋葬した項目も、Windows・macOS・Linux 上で検証済みポリシールートアンカーとトポロジカル一括復元により、失われた親フォルダーを安全に再構築できます。任意の `[graveyard] max_size` 上限（設定または `obit config --max-size`）を指定すれば容量超過時に古い墓地から自動削除され、単体で上限を超える項目は安全に残って確認待ちになります。
- **名前ではなくファイル ID で追跡。** 各記録はボリュームシリアル番号と 128 ビットのファイル ID を保持するため、名前変更や移動後も見つかり、元のパスに置かれた別のファイルには触れません。
- **高速コールドスタート、常駐セルフ修復と完全ローカル保存。** 既存ユーザー向けの高速起動とアイドル時の控えめなメモリ調整（明示的な `GOGC` / `GOMEMLIMIT` を完全に尊重）を備えています。常駐セルフ修復診断は正常時には画面を一切占有せず、デーモン停止・自動起動やトレイ未常駐・監視フォルダー欠落・墓地警告を検知した場合のみ小さなウィンドウにコンパクトなワンクリック修復バーを表示します。トレイに静かに常駐し（Windows はダブルクリック、Linux KDE は Activate で起動、右クリックから容量診断・最近の埋葬の復元・一時停止が可能）、ファイルが外部へ送信されることはありません。

## 開発者と AI エージェント向け

FileTomb は、AI コーディングエージェントがリポジトリにデバッグスクリプトやログ、スクリーンショット、`test-results/` を人の片づけより速く溜め込む課題から生まれました。0.0.1 以降のすべてのバージョンは、FileTomb が見守るリポジトリ内でエージェントと一緒に開発されています。

- **エージェント自身が一時ファイルに寿命を設定。** `obit init` で 30 以上の AI エージェントに接続できます（`OBIT.md`、Agent Skill、任意の MCP）。エージェントは書き出したデバッグスクリプトやログに `obit mark` で寿命をつけ、`obit mktemp` で一時フォルダーを取り、迷うものは `obit bury` で埋葬し、編集時の `*.bak` も登録します。7 日以内に埋葬済みファイルを参照すると墓地番号が即座に伝わり、`obit resurrect` で戻せます。
- **一度の `rm -rf` を防ぐ削除ガード。** 削除ガードを有効にすると、`rm -rf`、`git clean`、`Remove-Item`、`find -delete`、`xargs rm` を止めて同等の `obit` コマンドへ誘導し、墓地へ送ります。データを破壊する `wsl --unregister` や Podman / Docker / Compose のボリューム削除コマンド（`podman volume rm`、`podman system reset`、`docker compose down -v`、`docker rm -v`）も停止し、安全なバックアップ手順を案内します。
- **コマンドが途中で変わっても実パスで検証。** シェルの引用符やエスケープ、プロキシの書き換えで `rm -rf "$OUT"/` が `rm -rf /` になる事故を防ぐため、`obit rm` は実行前にディスク上の実パスを確認し、ドライブルート・システムディレクトリ・ユーザープロファイル自体を拒否します。Windows の Codex では引用符内のバッククォートや `$(…)` に含まれる削除も止めます。
- **任意の自動登録とセッション終了時の整理。** 既定ではオフで、設定で有効にするとルール（`.playwright-mcp/`、`test-results/`、`*.log`、`*.bak`、`*.orig`、`*~` など）に応じて段階式・完全自動・すべて確認の 3 モードで登録します。依存関係・ビルド出力・キャッシュは自動登録されず、Git 管理ファイルにも触れません。セッション終了前に未分類ファイルを整理するようエージェントへ最大 1 回促せます。
- **Docker・Podman・nerdctl コンテナと Docker ローカルボリューム。** `obit docker add <container> 3d`、`obit podman add <container> 3d`、`obit nerdctl add <container> 3d` で一時コンテナに寿命を設定できます（期限で停止、`obit resurrect` で再起動、保持期間後に削除）。Docker ローカルボリュームは `obit mark --docker-volume cache 3d` または `obit bury --docker-volume -- cache` で明示的に管理できます（自動登録なし、イメージやネットワークには触れません）。
- **1.x と 100% 互換。** CLI は `obit` / `obitd` のまま 1.x の設定・台帳・`.obitrules`・環境変数・MCP ツールを維持し、`obit update` でそのままアップグレードできます。

## インストール

Windows 10 / 11、macOS、Linux（x64 と ARM64）に対応しています。

- **デスクトップユーザー向け（おすすめ）：** [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) または公式サイト [filetomb.woodfish.site](https://filetomb.woodfish.site) から直接ダウンロード：
  - **Windows：** グラフィカルインストーラー `FileTomb-Setup-<version>-windows-amd64.exe`（管理者権限不要、30 秒の初回ガイド付き）。
  - **macOS：** ユニバーサル `.dmg`（`Applications` へドラッグして導入）— 小さなウィンドウ、確認待ちバッジ付きメニューバートレイ、クリックで該当ページへ遷移する通知、Finder クイックアクション、日付タグ、「情報・更新」からの `obit` CLI リンク案内に対応。
  - **Linux：** Ubuntu 24.04 amd64 向け `.deb`（ウィンドウ、トレイ、Nautilus / Dolphin 連携）、その他のディストリビューションは `install.sh` スクリプト。
- **パッケージマネージャーとスクリプト：** WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、Homebrew（`woodfishhhh/tap/obituary`）、`install.ps1` / `install.sh` — 手動インストール、更新、アンインストールは[インストールガイド](docs/install.en.md)をご覧ください。
- **AI エージェントにインストールと接続を任せる：** 次の文を使っているエージェントに送ると、FileTomb をインストールして接続し、判断が必要な箇所で停止します。

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="FileTomb が接続できるエージェント：Claude Code、Codex、Cursor、GitHub Copilot、Gemini CLI、Windsurf、Trae、Qoder、CodeBuddy、Kimi、DeepSeek Harness、WorkBuddy、OpenCode、Cline、Roo Code、Kilo Code、OpenClaw、Hermes、MiniMax Code、Lingma、Google Antigravity、Mistral Vibe、Factory Droid、ZCode、Pi、Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

各プラットフォームの導入方法と機能：

| | Windows | macOS | Linux |
|---|---|---|---|
| インストール | インストーラー `FileTomb-Setup-<version>-windows-amd64.exe`（管理者不要・30 秒ガイド）、WinGet（`winget install woodfishhhh.FileTomb`）、Scoop（`obituary`）、`install.ps1` | ユニバーサル `.dmg`、Homebrew（`woodfishhhh/tap/obituary`）、`install.sh` | Ubuntu 24.04 amd64 `.deb`、`install.sh` |
| 期限の確認 | 常駐トレイプロセス、予備としてタスクスケジューラ | ユーザー launchd エージェント | `systemd --user` タイマー、systemd がない場合はユーザー crontab |
| CLI、墓地と復活、任意の自動登録、削除ガード、エージェント連携（Skill、MCP、CLI 連携）、Docker / Podman / nerdctl コンテナ、フォルダーポリシー | あり | あり | あり |
| トレイ、小さなウィンドウ、コンテキストメニュー、ファイルマネージャーの埋葬日 | あり（Win11 開発者モードで UAC 不要のトップレベルメニュー、未有効時はクラシックへフォールバック） | ユニバーサル DMG でウィンドウとメニューバートレイを提供 · Finder: クイックアクション、日付タグ | Ubuntu 24.04 amd64 の deb でウィンドウとトレイを提供 · Nautilus: スクリプト · Dolphin: メニュー、日付タグ |
| ごみ箱モード | あり | あり（macOS ゴミ箱） | あり |

デスクトップ版で監視が有効な場合、トレイの常駐プロセスが期限に合わせて処理し、独立したジョブが 1 時間ごとに取りこぼしを確認します。トレイのない版では従来どおり 5 分間隔です。

## 言語の切り替え

FileTomb は English（`en`）、簡体字中国語（`zh-CN`）、繁体字中国語（`zh-TW`）、日本語（`ja`）に対応しています。CLI、トレイ、小さなウィンドウ、ファイルマネージャーのメニューで同じ設定を使います。

- 一時的に切り替える：コマンドの前に `OBIT_LANG=en`、`OBIT_LANG=zh-CN`、`OBIT_LANG=zh-TW`、`OBIT_LANG=ja` を設定します。
- 保存する：`obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto` を実行するか、設定画面から選びます。
- 自動選択：`OBIT_LANG` を削除して `ui.language = auto` にすると、設定、`LC_ALL`、`LC_MESSAGES`、`LANG`、OS の UI 言語を順に確認します。
- 適用範囲：人向けの CLI 出力、トレイ、小さなウィンドウ、エクスプローラーメニューがこの言語設定に従います。Hook と MCP のプロトコル文字列は英語で安定しています。
- サイズ単位：CLI・小さなウィンドウ・デスクトップ通知は既定で 10 進法の `MB`（1000 進）で表示します。`obit config --size-unit mib` の実行、`OBIT_SIZE_UNIT=mib` の設定、または設定画面から 2 進法の `MiB`（1024 進）へ切り替えられます。

## クイックスタート

よく使うコマンド（`<id>` は `obit add` または `obit bury` の結果、あるいは `obit list` / `obit graveyard` に表示された番号に置き換えます）：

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

バックグラウンド実行、各エージェントへの接続、削除ガード、MCP、Skill の詳細は[ユーザーガイド](docs/usage.en.md)にあります。

## ドキュメント

- [ユーザーガイド](docs/usage.en.md)：すべての機能を詳しく説明
- [インストールガイド](docs/install.en.md)：手動インストール、更新、アンインストール
- [エージェント対応表](docs/agents.md)：30 個のエージェントがどこまで接続できるか
- [ドキュメント索引](docs/README.md)：アーキテクチャとコード規約を含む全ドキュメント
- [コード署名ポリシー](https://filetomb.woodfish.site/docs/en/code-signing)：[SignPath.io](https://about.signpath.io/) による無料のコード署名、証明書は [SignPath Foundation](https://signpath.org/)
- [プライバシーポリシー](https://filetomb.woodfish.site/docs/en/privacy)

## FileTomb と一緒に作る

Issue と PR を歓迎します。最もありがたいのは修正付きの Issue です。問題を見つけ、修正し、取り込まれるとあなたのアバターがここに表示されます。始め方は [CONTRIBUTING.md](CONTRIBUTING.md) を、誤ったファイルを削除する可能性のある問題は [SECURITY.md](SECURITY.md) の説明に従って非公開で報告してください。

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="コントリビューター" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

中国語を話すユーザーは QQ グループ **1135603207** と [LINUX DO](https://linux.do) コミュニティでも交流できます。

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Star history" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## ライセンス

[MIT](LICENSE)
