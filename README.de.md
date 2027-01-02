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
    <strong>FileTomb — Gib temporären Dateien ein Ablaufdatum</strong><br>
    Downloads, Screenshots und temporäre Dateien wandern bei Ablauf in einen lokalen Friedhof und lassen sich sieben Tage lang per Klick wiederherstellen — ohne Angst vor Fehllöschungen und ohne manuelles Aufräumen.<br>
    <sub>Kostenlos, Open Source, 100 % lokal · FileTomb (ehemals Obituary) — CLI bleibt <code>obit</code>, 100 % kompatibel mit 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Herunterladen (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Website</a> ·
    <a href="#für-den-alltag-gemacht">Alltag</a> ·
    <a href="#für-entwickler-und-ki-agenten">Entwickler &amp; KI</a> ·
    <a href="#installation">Installation</a> ·
    <a href="#schnellstart">Schnellstart</a> ·
    <a href="docs/usage.en.md">Benutzerleitfaden</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="FileTomb-Demo: Das rm -rf build eines Agenten wird vom Löschschutz gestoppt, obit rm -rf build begräbt es stattdessen und obit resurrect --last bringt alles zurück" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/de/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/de/lifecycle-light.svg">
    <img alt="FileTomb-Lebenszyklus: registrieren (obit add debug.log 2h oder über das Kontextmenü) → ablaufen (obit list zeigt, was übrig ist; vorher obit extend oder obit spare) → auf dem Friedhof begraben (obit graveyard, standardmäßig sieben Tage aufbewahrt) → wiederbeleben (obit resurrect 3, zurück an den alten Ort ohne Überschreiben), oder nach der Aufbewahrung dauerhaft löschen (obit purge)" src="docs/assets/readme/i18n/de/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb gibt temporären Dateien und Ordnern eine Lebensdauer. Rechtsklicke Installer oder Screenshots, ziehe Dateien ins kleine Fenster, starte einen schreibgeschützten Speicher-Radar-Check oder richte automatische Ablaufregeln mit Dateiendungs- und Größenfiltern für Downloads, Desktop, Screenshots sowie erkannte App-Empfangsordner (WeChat, QQ, Bildschirmaufnahmen, Telegram, Feishu) ein: Bei Fälligkeit landen Dateien auf demselben Laufwerk im lokalen Friedhof und bleiben sieben Tage lang per Klick wiederherstellbar, ohne neuere Dateien zu überschreiben. Unter der Desktop-App steckt die Open-Source-CLI `obit` mit Lebensdauer-Tracking, Löschschutz und Container-Aufräumen für Entwickler und über 30 KI-Coding-Agenten. Interne Funktionsweise: [docs/architecture.md](docs/architecture.md) (Chinesisch).

## Für den Alltag gemacht

- **Rechtsklick in einer Sekunde — und Wichtiges genauso schnell verschonen.** Rechtsklicke Dateien oder Ordner im Windows-Explorer (unter Windows 11 im Entwicklermodus direkt als oberstes **FileTomb**-Menü ohne Administratorrechte; sonst klassisches Menü), in Finder-Schnellaktionen (macOS) oder Nautilus / Dolphin (Linux) für 1, 7 oder 30 Tage, sofortiges Begraben oder **Verschonen** zum dauerhaften Behalten. Begräbnisdaten erscheinen im Explorer, Finder und Dolphin ohne Änderung des echten Dateinamens.
- **Erkannte App-Empfangsordner + Unterordner-Schutz, optionaler rekursiver Modus, sichere Leerordner-Bereinigung & Größenfilter.** Neben Downloads, Desktop und Screenshots erkennt FileTomb schreibgeschützt typische Empfangsordner (WeChat `FileStorage/File` und `xwechat_files/*/msg/file`, QQ `FileRecv`, Aufnahmen `Captures`, Telegram Desktop, Feishu — Chat-Datenbanken und Konfigurationen bleiben strikt ausgeschlossen) für die Ein-Klick-Aktivierung. Richtlinien verfolgen standardmäßig nur die oberste Ebene, oder du aktivierst den rekursiven Modus (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, Standardtiefe 8 und gleitendes 500-Einträge-Fenster ab ältestem Änderungsdatum; überspringt `.git`, Symlinks/Junctions und Friedhöfe und schaltet Explorer-/Finder-Markierungen ab, um Schreibstürme zu vermeiden). Mit `--clean-empty-dirs` werden auch reine leere Blatt-Unterordner vorgeschlagen, die eine volle Lebensdauer durchgehend leer bleiben (Ordner mit eigener `desktop.ini` bleiben geschützt). Schütze wichtige Unterordner (einschließlich mehrstufig verschachtelter Verzeichnisse über `.gitignore`-Muster wie `deps`, `android/ndk/deps`, `**/vendor`; übergeordnete Verzeichnisse werden transparent durchlaufen, sodass Geschwisterordner und -dateien normal ablaufen), Dokumente oder sehr große Dateien (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`, mit feldspezifischem Zusammenführen und gezieltem Zurücksetzen per `0` oder `""` sowie Ordnerauswahl und Schnell-Presets in den Einstellungen). Vor der ersten Reinigung und bei jeder Ausweitung fragt FileTomb nach; abgelaufene Unterordner (inkl. WeChat-Monatsordner) warten ebenfalls auf dein Okay.
- **Schreibgeschützter Speicher-Radar, kleines Fenster & lokaler Monatsrückblick.** Öffne den strikt schreibgeschützten, begrenzten **Speicher-Radar** direkt über Startansicht, Onboarding, Friedhofs-Leiste oder Tray-Menü: Neben Downloads, Desktop, Screenshots und optional 7 Tage ungenutzten `%TEMP%`-Einträgen prüft er erkannte App-Empfangsordner (WeChat, QQ, Aufnahmen, Telegram, Feishu — Chat-Datenbanken bleiben strikt ausgeschlossen) sowie wahrscheinlich bereits entpackte große Archive neben ihrem Zielordner, beachtet freigegebene Ordnerfilter und versieht Treffer per Klick mit 7 Tagen Lebensdauer oder schickt sie in den 7-Tage-Friedhof. Drag-and-Drop, Suche, Filter, Tages-Stapelaktionen im Kalender und ein lokaler, netzwerkfreier **Monatsrückblick** (SVG/PNG-Export und Textkopie ohne Dateinamen oder Pfade, mit dezent abschaltbarer Erinnerung). Verfügbar auf Englisch, vereinfachtem Chinesisch, traditionellem Chinesisch und Japanisch mit acht Oberflächen.
- **Erst begraben, später dauerhaft löschen (7 Tage Rückgängig als Standard).** Abgelaufenes bleibt sieben Tage auf demselben Laufwerk und kehrt per Klick oder `obit resurrect` zurück, ohne neuere Dateien zu überschreiben; Einträge aus rekursiven Richtlinien stellen gelöschte übergeordnete Ordner unter Windows, macOS und Linux über geprüfte Richtlinien-Wurzelanker und topologische Stapelwiederherstellung sicher wieder her. Ein optionales Limit `[graveyard] max_size` (`obit config --max-size` oder Einstellungen) entfernt bei Überschreitung zuerst die ältesten Gräber, während einzelne zu große Einträge sicher auf deine Prüfung warten.
- **Nach Identität statt nach Name verfolgen.** Jeder Eintrag speichert Volume-Seriennummer und 128-Bit-Datei-ID, sodass umbenannte oder verschobene Dateien weiter gefunden werden und eine andere Datei am alten Pfad unberührt bleibt.
- **Schneller Kaltstart, Selbstheilung im Hintergrund & 100 % lokal.** Startet für bestehende Nutzer schneller und hält den Speicherverbrauch im Leerlauf behutsam niedrig (explizites `GOGC` / `GOMEMLIMIT` wird zu 100 % respektiert). Die integrierte Selbstheilungs-Diagnose bleibt im Normalbetrieb unsichtbar und blendet im kleinen Fenster nur bei Bedarf eine kompakte Ein-Klick-Reparaturleiste ein (gestoppter Dienst, deaktivierter Autostart/Tray, fehlender überwachter Ordner oder Friedhofs-Warnung). Läuft unauffällig im Infobereich (Doppelklick unter Windows oder Activate unter KDE öffnet das Fenster; Rechtsklick startet Speicher-Check, stellt letzte Begräbnisse wieder her oder pausiert). Deine Dateien verlassen nie deinen Rechner.

## Für Entwickler und KI-Agenten

FileTomb entstand, als KI-Coding-Agenten unsere Repositories schneller mit Debug-Skripten, Logs, Screenshots und `test-results/` füllten, als jemand aufräumen konnte. Seit Version 0.0.1 wurde jede Ausgabe in Repositories entwickelt, die FileTomb selbst überwacht.

- **Der Agent markiert seine eigenen temporären Dateien.** `obit init` verbindet FileTomb mit über 30 KI-Agenten (`OBIT.md`, Agent Skill, optional MCP). Der Agent vergibt mit `obit mark` eine Lebensdauer für Skripte, Logs und Screenshots, holt temporäre Ordner per `obit mktemp`, begräbt Unsicheres mit `obit bury` und registriert `*.bak`-Backups. Greift er binnen 7 Tagen wieder auf eine begrabene Datei zu, nennt FileTomb sofort die Grabnummer für `obit resurrect`.
- **Löschschutz gegen ein einziges falsches `rm -rf`.** Bei aktivem Schutz werden `rm -rf`, `git clean`, `Remove-Item`, `find -delete` und `xargs rm` gestoppt und durch den gleichwertigen `obit`-Befehl für den Friedhof ersetzt. Auch `wsl --unregister` sowie destruktive Podman- / Docker- / Compose-Befehle (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) werden gestoppt und weisen zuerst auf sichere Backups hin.
- **Echte Pfadprüfung, selbst wenn die Shell den Befehl verändert.** Quoting-Fehler oder Proxys können `rm -rf "$OUT"/` zu `rm -rf /` machen. Vor dem Eingriff prüft `obit rm` den realen Pfad auf der Festplatte, verweigert Laufwerkswurzeln, Systemordner und das Benutzerprofil und begräbt alles andere wiederherstellbar. Unter Windows stoppt der Schutz bei Codex auch Löschungen in Backticks oder `$(…)` innerhalb von Anführungszeichen.
- **Optionale automatische Registrierung & Aufräumen am Sitzungsende.** Standardmäßig aus; in den Einstellungen nach Regeln (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`) abgestuft, automatisch oder mit Bestätigung aktivierbar. Abhängigkeiten, Build-Ausgaben und Caches werden nie automatisch registriert, Git-verfolgte Dateien nie angefasst. Am Sitzungsende kann der Agent einmalig gebeten werden, unklassifizierte Dateien einzuordnen und Ergebnisse zu behalten.
- **Docker-, Podman-, nerdctl-Container & lokale Docker-Volumes.** Vergib Container-Lebensdauern per `obit docker add <container> 3d`, `obit podman add <container> 3d` oder `obit nerdctl add <container> 3d` (Stopp bei Ablauf, Neustart mit `obit resurrect`, Entfernung nach Aufbewahrung). Verwalte explizite lokale Docker-Volumes mit `obit mark --docker-volume cache 3d` oder `obit bury --docker-volume -- cache` (nie automatisch; Images und Netzwerke bleiben unberührt).
- **100 % kompatibel mit 1.x.** Die CLI bleibt `obit` / `obitd` mit voller Kompatibilität für 1.x-Konfiguration, Ledger, `.obitrules`, Umgebungsvariablen und MCP-Tools; Upgrade ohne Bruch via `obit update`.

## Installation

Windows 10 / 11, macOS und Linux (x64 und ARM64).

- **Desktop-Nutzer (empfohlen):** Lade das Installationspaket von [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) oder direkt auf [filetomb.woodfish.site](https://filetomb.woodfish.site) herunter:
  - **Windows:** grafisches Setup `FileTomb-Setup-<version>-windows-amd64.exe` (ohne Administratorrechte, 30-Sekunden-Einrichtung).
  - **macOS:** universelles `.dmg` (in `Applications` ziehen) — kleines Fenster, Menüleisten-Tray mit Zähler, klickbare Benachrichtigungen, Finder-Schnellaktionen, Datums-Tags und CLI-Symlink-Anleitung unter Settings → About.
  - **Linux:** `.deb` für Ubuntu 24.04 amd64 (Fenster, Tray, Nautilus- / Dolphin-Aktionen) oder das `install.sh`-Skript für andere Distributionen.
- **Paketmanager & Skripte:** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — manuelle Installation, Aktualisierung und Deinstallation stehen im [Installationsleitfaden](docs/install.en.md).
- **Vom KI-Agenten installieren und verbinden lassen:** Sende diesen Satz an deinen Agenten; er installiert FileTomb, verbindet es mit sich selbst und hält an, sobald du entscheiden musst:

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Agenten, mit denen sich FileTomb verbinden kann: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi und Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Die Plattformen im Überblick:

| | Windows | macOS | Linux |
|---|---|---|---|
| Installation | Grafisches Setup `FileTomb-Setup-<version>-windows-amd64.exe` (ohne Admin, 30-s-Guide), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | Universelles `.dmg`, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | Ubuntu 24.04 amd64 `.deb`, `install.sh` |
| Ablaufprüfung | residenter Tray-Prozess, Aufgabenplanung als Fallback | Benutzer-Agent von launchd | `systemd --user`-Timer; Benutzer-crontab ohne systemd |
| CLI, Friedhof und Wiederbelebung, optionale automatische Registrierung, Löschschutz, Agent-Integration (Skill, MCP, CLI), Docker- / Podman- / nerdctl-Container, Ordner-Richtlinien | ja | ja | ja |
| Tray, kleines Fenster, Kontextmenüs, Begräbnisdaten im Dateimanager | ja (Win11-Hauptmenü im Entwicklermodus ohne UAC; klassischer Fallback) | Fenster und Menüleisten-Tray (universelles DMG) · Finder: Schnellaktionen, Datums-Tags | Fenster und Tray unter Ubuntu 24.04 amd64 (deb) · Nautilus: Skripte · Dolphin: Menü, Datums-Tags |
| Papierkorbmodus | ja | ja (macOS-Papierkorb) | ja |

Bei aktiver Desktop-Überwachung verarbeitet der Tray-Prozess fällige Einträge sofort; ein unabhängiger Auftrag prüft stündlich nach. Ausgaben ohne Tray prüfen weiterhin alle fünf Minuten.

## Sprache wechseln

FileTomb unterstützt English (`en`), vereinfachtes Chinesisch (`zh-CN`), traditionelles Chinesisch (`zh-TW`) und Japanisch (`ja`) in CLI, Tray, kleinem Fenster und Dateimanager-Menüs.

- Vorübergehend wechseln: Vor einem Befehl `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` oder `OBIT_LANG=ja` setzen.
- Einstellung speichern: `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto` ausführen oder in den Einstellungen wählen.
- Automatische Auswahl: `OBIT_LANG` entfernen und `ui.language = auto` lassen; FileTomb prüft Konfiguration, `LC_ALL`, `LC_MESSAGES`, `LANG` und die UI-Sprache des Betriebssystems.
- Geltungsbereich: menschenlesbare CLI-Ausgabe, Tray, kleines Fenster und Explorer-Menü folgen dieser Spracheinstellung. Hook- und MCP-Protokolltexte bleiben englisch und stabil.
- Größeneinheit: CLI, kleines Fenster und Desktop-Benachrichtigungen zeigen Dateigrößen standardmäßig dezimal in `MB` (Basis 1000) an; mit `obit config --size-unit mib`, `OBIT_SIZE_UNIT=mib` oder in den Einstellungen lässt sich auf binäres `MiB` (Basis 1024) umschalten.

## Schnellstart

Übliche Befehle (ersetze `<id>` durch die Nummer aus der Quittung von `obit add` oder `obit bury` bzw. aus `obit list` / `obit graveyard`):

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

Hintergrundbetrieb, Agent-Verbindungen, Löschschutz, MCP und Skill werden im [Benutzerleitfaden](docs/usage.en.md) erklärt.

## Dokumentation

- [Benutzerleitfaden](docs/usage.en.md): alle Funktionen im Detail
- [Installationsleitfaden](docs/install.en.md): manuelle Installation, Aktualisierung und Deinstallation
- [Agent-Abdeckung](docs/agents.md): wie weit jeder der 30 Agenten verbunden wird
- [Dokumentationsindex](docs/README.md): alle Dokumente einschließlich Architektur und Code-Regeln
- [Richtlinie zur Codesignatur](https://filetomb.woodfish.site/docs/en/code-signing): kostenlose Codesignatur von [SignPath.io](https://about.signpath.io/), Zertifikat von [SignPath Foundation](https://signpath.org/)
- [Datenschutzrichtlinie](https://filetomb.woodfish.site/docs/en/privacy)

## FileTomb gemeinsam weiterentwickeln

Issues und Pull Requests sind willkommen. Am wertvollsten ist ein Issue mit seiner Lösung: Du findest das Problem, behebst es und nach dem Merge erscheint dein Avatar hier. [CONTRIBUTING.md](CONTRIBUTING.md) erklärt den Einstieg; melde Probleme, die die falsche Datei löschen könnten, wie in [SECURITY.md](SECURITY.md) beschrieben privat.

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Mitwirkende" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Chinesischsprachige Nutzer chatten auch in der QQ-Gruppe **1135603207** und in der [LINUX DO](https://linux.do)-Community.

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Sterne-Verlauf" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## Lizenz

[MIT](LICENSE)
