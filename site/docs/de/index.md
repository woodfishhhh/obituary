# Schnellstart

FileTomb gibt Dateien und Ordnern eine Lebensdauer. Wenn sie abläuft, werden sie auf einem Friedhof begraben; während der Aufbewahrungszeit (standardmäßig 7 Tage) können Sie sie jederzeit wiederbeleben, und erst danach werden sie wirklich gelöscht. Es wurde für KI-Agenten entwickelt: Debugskripte, Protokolle, Screenshots und Testausgaben eines Agenten haben ab dem Erstellen eine Lebensdauer. Niemand muss sich an das Aufräumen erinnern, und das `rm -rf` eines Agenten zerstört nichts mehr dauerhaft.

> **FileTomb (ehemals Obituary)** — die CLI bleibt `obit`, und Konfigurationen, Datenverzeichnisse sowie MCP-Tools bleiben zu 100 % kompatibel mit 1.x.

## 1. Installieren

Windows 10 / 11, macOS und Linux (x64 und ARM64):

| | Windows | macOS | Linux |
|---|---|---|---|
| Installieren mit | Grafischer Installer `FileTomb-Setup-<Version>-windows-amd64.exe` (ohne Adminrechte), Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), das Skript `install.ps1` | Universelles DMG `FileTomb-<Version>-darwin-universal.dmg`, Homebrew (`woodfishhhh/tap/obituary`), das Skript `install.sh` | dem Skript `install.sh` |
| Ablauf prüfen | residenter Prozess in der Taskleiste, Aufgabenplanung als Ersatz | launchd-Agent des Benutzers | `systemd --user`-Timer; Benutzer-Crontab ohne systemd |
| CLI, Friedhof und Wiederbelebung, automatische Registrierung (optional), Löschschutz, Agent-Integration (Hooks, Skill, MCP), Docker-, Podman- und nerdctl-Container, Ordnerrichtlinien | ja | ja | ja |
| Taskleiste, kleines Fenster, Startmenü und Desktopverknüpfungen | ja | Universelles macOS-DMG: [Fenster und Menüleiste](./desktop) | Ubuntu 24.04 amd64: [Fenster und Infobereich](./desktop) |
| Kontextmenü und Begräbnisdaten im Dateimanager | Explorer (Win11-Top-Level-Menü im Entwicklermodus ohne UAC; sonst klassisches Menü) | Finder: Schnellaktionen, Datums-Tags | Nautilus: Skripte · Dolphin: Menü, Datums-Tags |
| Papierkorbmodus | ja | ja (macOS Papierkorb) | ja |

**Am einfachsten: Lassen Sie Ihren Agenten die Arbeit erledigen.** Senden Sie diesen Satz an den Agenten, den Sie verwenden (Claude Code, Codex, Cursor usw.). Er installiert FileTomb, verbindet es mit sich selbst und hält an, wenn Sie entscheiden müssen.

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

**Manuell:** Wählen Sie unten Ihr Betriebssystem aus und führen Sie `obit doctor` aus, um die Installation zu prüfen.

### macOS / Linux

Unter macOS lässt sich FileTomb mit Homebrew in einer Zeile installieren:

```bash
brew install --cask woodfishhhh/tap/obituary
```

Oder laden Sie das Installationsskript herunter, lesen Sie es und führen Sie es aus (macOS und Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/woodfishhhh/obituary/main/install.sh -o install.sh
bash install.sh
# Custom directory: --install-dir "$HOME/bin"; preview only: --dry-run
```

Das Skript installiert standardmäßig die neueste Version (`--version <version>` wählt eine andere). Das Archiv wird gleichzeitig in vier Teilen heruntergeladen (einige Routen begrenzen die Geschwindigkeit je Verbindung) und fällt bei Problemen auf eine einzelne Verbindung zurück. Es erkennt Betriebssystem und Architektur, prüft den SHA-256-Wert aus derselben Downloadquelle und installiert `obit` und `obitd` in `~/.local/bin`. Befolgen Sie die PATH-Hinweise und führen Sie anschließend `obit --version` aus. Für den Spiegel in Festlandchina verwenden Sie `--mirror cn`; das Skript steht unter `https://cn.obituary.woodfish.site/install.sh`.

Führen Sie FileTomb bei der ersten Verwendung unter macOS mit `obit --version` und `obitd --help` aus. Wenn Gatekeeper eine Genehmigung verlangt, öffnen Sie Systemeinstellungen → Datenschutz & Sicherheit, wählen Sie für jede ausführbare Datei mit geprüfter Herkunft „Trotzdem öffnen“ und versuchen Sie den Befehl erneut.

Unter WSL gehören Projekte und Agent-Konfiguration in das native Linux-Dateisystem, etwa nach `~/projects`. DrvFS-Laufwerke wie `/mnt/c` unterstützen möglicherweise nicht das sichere Umbenennen bei der Installation. Verwenden Sie ausschließlich die Windows-Version, um Dateien auf diesen Laufwerken eine Lebensdauer zu geben, sie zu begraben oder wiederherzustellen.

Liefert das overlayfs eines Docker-Containers keine dauerhaften Dateikennungen, lehnt `obit mark` die Registrierung ab und lässt die Datei an ihrem Platz. Für Lebensdauer und Wiederherstellung legen Sie die Dateien und das FileTomb-Datenverzeichnis auf einem Volume oder Bind-Mount mit dauerhaften Kennungen ab, etwa auf ext4.

### Windows

Desktop-Nutzer können den grafischen Installer `FileTomb-Setup-<Version>-windows-amd64.exe` von [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) oder [filetomb.woodfish.site](https://filetomb.woodfish.site) herunterladen und per Doppelklick ohne Administratorrechte installieren sowie den 30-Sekunden-Einrichtungsassistenten starten (installiert nach `%LOCALAPPDATA%\Programs\obituary`, kompatibel mit `install.ps1` und 1.x). Alternativ über Paketmanager oder das Installationsskript:

::: code-group

```powershell [Scoop]
scoop bucket add obituary https://github.com/woodfishhhh/scoop-bucket
scoop install obituary
```

```powershell [winget]
winget install woodfishhhh.FileTomb
```

```powershell [Install script]
# Install script: download it, read it, then run it
# (installs to %LOCALAPPDATA%\Programs\obituary, adds it to your user PATH, creates a Start menu shortcut)
irm https://raw.githubusercontent.com/woodfishhhh/obituary/main/packaging/install.ps1 -OutFile install.ps1
.\install.ps1          # installs the latest release; -WhatIf previews, -NoPath leaves PATH alone
```

:::

- Alle Wege liefern dieselben Windows-Programme aus dem GitHub-Release (`checksums.txt` deckt sowohl den `.exe`-Installer als auch die `.zip`-Archive ab) und prüfen vor der Installation den SHA-256-Wert; bei einer Abweichung wird die Installation beendet.
- Codesignatur: [SignPath.io](https://about.signpath.io/) stellt die kostenlose Codesignatur bereit, das Zertifikat kommt von der [SignPath Foundation](https://signpath.org/). Siehe die [Richtlinie zur Codesignatur](code-signing) und die [Datenschutzerklärung](privacy).
- Wenn Sie den `.exe`-Installer oder das `.zip`-Archiv im Browser herunterladen, zeigt Windows möglicherweise „Windows hat Ihren PC geschützt“ an; prüfen Sie zuerst den SHA-256-Wert und wählen Sie dann „Weitere Informationen → Trotzdem ausführen“. Scoop, WinGet und das Installationsskript lösen diese Meldung normalerweise nicht aus.
- Das kleine Fenster `obit-gui.exe` benötigt die WebView2-Laufzeitumgebung (in Windows 11 enthalten und auf den meisten Windows-10-Rechnern vorhanden) und ist nur für x64 verfügbar; der ARM64-Build enthält die Befehlszeile und die Taskleiste.

Prüfen Sie anschließend die Installation:

```powershell
obit doctor              # health check: short summary, full HTML report (--open, --verbose, --json)
```

## 2. Agenten verbinden

```powershell
obit init -g                 # Claude Code, all projects; also the Skill (and desktop integration on Windows)
obit init -g --agent codex   # Codex
```

Starten Sie den Agenten danach neu. Weitere Agenten, den MCP-Server und den Agent Skill finden Sie unter [Agenten verbinden](./agents).

Unter macOS / Linux verwendet Claude Code `~/.claude`, Codex `~/.codex` und gemeinsame Skills `~/.agents/skills`. Überschreibungen durch `CLAUDE_CONFIG_DIR` und `CODEX_HOME` werden ebenfalls berücksichtigt.

Bei aktiver Desktop-Überwachung verarbeitet der Tray-Prozess fällige Einträge sofort; ein unabhängiger Auftrag prüft stündlich nach. Ohne Tray-Überwachung für dieses Datenverzeichnis läuft der Auftrag alle fünf Minuten.

```bash
obit daemon enable --dry-run
obit daemon enable
obit doctor
```

macOS verwendet den launchd des angemeldeten Benutzers, Linux `systemd --user`. Unter Linux ohne systemd planen Sie `obitd --once` alle 5 Minuten in der Benutzer-Crontab ein und geben die absoluten Pfade zu `obitd`, zum Datenverzeichnis `--home` und zum Konfigurationsverzeichnis `--config-dir` an. Agent-Hooks starten außerdem eine Hintergrundprüfung, sobald eine Aufgabe fällig ist.

## 3. Häufige Befehle

Ersetzen Sie `<id>` durch die Nummer aus einem Beleg von `obit add` oder `obit bury`, oder durch die Nummer aus `obit list` / `obit graveyard`.

```powershell
obit add debug.log 2h        # bury it in 2 hours (alias: mark)
obit list                    # what is left and for how long
obit extend <id> 1d          # one more day
obit bury old-build          # bury right away
obit graveyard               # what is in the graveyard and when it will be purged
obit resurrect <id>          # put it back, never overwriting
obit resurrect --last        # undo the last deletion
```

Alles Weitere finden Sie unter [Befehle](./commands).

## Danach

| Das möchten Sie wissen | Lesen |
|---|---|
| Wie Registrierung, Begräbnis, Wiederbelebung und dauerhaftes Löschen funktionieren und wo sich der Friedhof befindet | [Funktionsweise](./how-it-works) |
| Claude Code, Codex und andere Agenten verbinden | [Agenten verbinden](./agents) |
| Was aufgenommen wird: Agent-Registrierungen, Kontextmenü, optionale automatische Registrierung | [Was aufgenommen wird](./auto-register) |
| Das `rm -rf` eines Agenten in ein rückgängig machbares Begräbnis verwandeln | [Löschschutz](./delete-guard) |
| Was geschieht, wenn ein Agent auf eine begrabene Datei zugreift | [Meldungen aus dem Friedhof](./grave-notices) |
| Lebensdauern für Ordner wie Downloads und Desktop | [Ordnerrichtlinien](./folder-policies) |
| FileTomb ohne Befehlszeile verwenden | [Fenster, Taskleiste und Kontextmenü](./desktop) |
| Docker- und eigenständige Podman-Container sowie lokale Docker-Volumes | [Docker- und Podman-Container & Volumes](./docker) |
| Jeder Befehl | [Befehle](./commands) |
| FileTomb entfernen | [Deinstallieren](./uninstall) |
| Alles Weitere | [FAQ](./faq) |
