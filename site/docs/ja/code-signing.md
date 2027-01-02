# コード署名ポリシー

[SignPath.io](https://about.signpath.io/) がコード署名を無償で提供し、[SignPath Foundation](https://signpath.org/) が証明書を発行します。

## 署名の対象

- リリースの配布アーカイブに含まれる `obit.exe`、`obitd.exe`、`obit-gui.exe`。
- GitHub Actions のリリースワークフロー（[`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)）が、このリポジトリのタグ付きコミットからのみ、これらのプログラムを自動ビルドします。ビルドスクリプトと CI の設定も同じリポジトリにあります。
- 署名要求は、以下の承認担当者が一件ずつ手動で承認します。
- ファイルの「プロパティ」→「詳細」で、製品名「FileTomb 文件墓碑」とバージョンを確認できます。

## macOS のアドホック署名と SHA-256 検証

- macOS ユニバーサル DMG（`FileTomb-<バージョン>-darwin-universal.dmg`）および `FileTomb.app` は現在アドホック署名（`codesign --sign -`）のみで、Apple Developer ID 証明書や公証（Notarization）は付いていません。
- 初回起動や更新の前には、同じリリースページの `checksums.txt` を使い `shasum -a 256 -c` で DMG の SHA-256 を検証してください。アプリ内のアトミック更新でも同じ SHA-256 検証が自動で行われます。
- 初回起動時に Gatekeeper で止められた場合は、「システム設定 → プライバシーとセキュリティ」の「このまま開く」から許可してください（[デスクトップ版ガイド](desktop#未署名-app-を初めて開くとき)参照）。アドホック署名のハッシュはビルドごとに変わるため、自動更新後にデスクトップやダウンロードなどの TCC フォルダー権限が再確認されることがあります。

## チームの役割

| 役割 | メンバー |
| --- | --- |
| コミッターとレビュアー | [woodfishhhh](https://github.com/woodfishhhh) |
| 署名の承認担当者 | [woodfishhhh](https://github.com/woodfishhhh) |

チーム外からの変更は、メンテナーがレビューしてからマージします。メンバー全員が GitHub で多要素認証を使用しています。

## プライバシー

利用統計の送信と更新の自動確認は個別に無効にできます。詳しくは[プライバシーポリシー](privacy)をご覧ください。
