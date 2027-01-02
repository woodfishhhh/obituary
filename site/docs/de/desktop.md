# Fenster, Infobereich und Kontextmenü

Dateien wiederbeleben, Vorschläge genehmigen und Einstellungen ändern geht auch ohne Kommandozeile.

## Was jede der drei Plattformen bietet

Fenster, Infobereichs-Symbol und Desktop-Benachrichtigungen gibt es unter Windows, macOS und Ubuntu 24.04. Die Desktop-Ausgabe für Ubuntu 24.04 ist vorerst eine Vorabversion; andere Linux-Distributionen haben keine Desktop-Ausgabe und nutzen die Befehlszeile.

| | Windows | macOS | Ubuntu 24.04 |
| --- | --- | --- | --- |
| Fenster | `obit-gui.exe`, nur x64 | `FileTomb.app` (nahtlose Migration von `Obituary.app`), universell für Intel und Apple Silicon | ein `.deb`-Paket, nur amd64 |
| Symbol | Infobereich | Menüleiste | Symbol im Infobereich; braucht einen Desktop mit StatusNotifierItem |
| Symbol bei der Anmeldung | nach `obit init` standardmäßig an | Schalter in den Settings | Schalter in den Settings |
| Prüfung auf Abgelaufenes | residenter Prozess des Symbols | LaunchAgent | systemd |
| Desktop-Benachrichtigungen | ja | ja | ja |
| Kontextmenü | im Explorer | Finder: Schnellaktionen | Nautilus: Skripte · Dolphin |
| Datums-Tags | ja | Finder | Dolphin |
| Papierkorbmodus | ja | ja (macOS Papierkorb) | ja |
| Installiert mit | dem `.exe`-Installer, Installationsskript, Scoop, WinGet oder dem Archiv | dem universellen DMG (`FileTomb-<Version>-darwin-universal.dmg`) | dem `.deb` |
| Erster Start | ein im Browser heruntergeladener `.exe`-Installer oder ein Archiv kann eine SmartScreen-Warnung auslösen | braucht eine manuelle Freigabe, siehe [unten](#erste-offnung-einer-unsignierten-app) | öffnet sich direkt |
| Voraussetzungen | die WebView2-Runtime | 1.6.0 braucht macOS 26 (behoben in 1.6.1) | GTK 3 und WebKitGTK 4.1, von apt installiert |

Windows nutzt eine Aufgabe bei der Anmeldung, macOS einen Benutzer-LaunchAgent und Linux einen systemd-Benutzerdienst in der grafischen Sitzung. Nach einem Absturz erfolgt der Neustart nach 60 Sekunden; beim dritten Absturz innerhalb von 15 Minuten enden die Versuche.

Bei aktiver Desktop-Überwachung verarbeitet der Tray-Prozess fällige Einträge sofort; ein unabhängiger Auftrag prüft stündlich nach. Ohne Tray-Überwachung für dieses Datenverzeichnis läuft der Auftrag alle fünf Minuten.

Unter Windows werden nur alte Aufgaben migriert, die der für diese Installation erzeugten Definition entsprechen. Das Original wird für eine Rückkehr zum alten Stand gesichert. Geänderte oder deaktivierte Aufgaben bleiben erhalten.

## Kleines Fenster und Menüsymbol unter macOS

Lade das universelle DMG (`FileTomb-<Version>-darwin-universal.dmg`) und `checksums.txt` von der Release-Seite herunter, prüfe den SHA-256, öffne das DMG und ziehe `FileTomb.app` auf die enthaltene `Applications`-Verknüpfung (oder in `~/Applications`; Upgrades migrieren nahtlos von `Obituary.app` und alten LaunchAgent-Labels), wirf das DMG aus und öffne die App aus dem Programme-Ordner. Wird die App direkt aus `/Volumes/` oder einem schreibgeschützten App-Translocation-Pfad gestartet, weist das Gesundheitsbanner darauf hin, sie zuerst nach `/Applications` oder `~/Applications` zu verschieben.

Die App enthält das Fenster, das Menüsymbol und die dazugehörigen Programme `obit` und `obitd`. Bei offenen Entscheidungen zeigt die Menüleiste einen kompakten Zähler (`· N`), und ein Klick auf eine macOS-Benachrichtigung öffnet direkt die passende Ansicht in `FileTomb.app` (Bald fällig, Entscheidungen oder Friedhof). Der Autostart-Schalter installiert den eigenen Benutzer-LaunchAgent; ist der Hintergrunddienst unter Systemeinstellungen → Allgemein → Anmeldeobjekte & Erweiterungen deaktiviert, protokolliert FileTomb den Grund in `obitd.log`, startet die Menüleiste direkt für die aktuelle Sitzung und unterscheidet in der Diagnose klar zwischen deaktiviertem Anmeldeobjekt und gestopptem Prozess.

Das atomare In-App-Update (DMG-SHA-256-Prüfung und automatisches Rollback bei Fehlern) setzt Schreibrechte auf den übergeordneten Ordner voraus: Administratorkonten können direkt in `/Applications/FileTomb.app` aktualisieren, Standardkonten ohne Adminrechte sollten `~/Applications/FileTomb.app` verwenden. Sind Finder-Schnellaktionen installiert, aktualisiert das Update auch automatisch deren `.workflow`-Pfade in der aktuellen Sprache.

- **Finder-Schnellaktionen und TCC-Berechtigungen**: Das Kontextmenü registriert native Finder-Schnellaktionen (`com.apple.Automator.quickAction`), aktualisiert den Dienst-Cache automatisch und meldet das Ergebnis per Benachrichtigung. Beschränkt macOS TCC Schreibtisch, Downloads, Dokumente oder externe Volumes, weisen Space Radar und `obit doctor` darauf hin und bieten einen Direktlink zu Datenschutz & Sicherheit.
- **Terminal-CLI (`obit`)**: Das enthaltene `obit`-Programm liegt nicht im Standard-`PATH`, und FileTomb verändert niemals `.zshrc`; unter Settings → About lässt sich ein Einzeiler (`ln -sf`) zum Verknüpfen nach `~/.local/bin/obit` kopieren.

Mit `obit daemon enable` installierst du den unabhängigen Prüfauftrag. Er läuft auch bei geschlossenem Fenster oder beendeter Menüleisten-App weiter.

Wenn du `FileTomb.app` entfernst, bleiben deine Daten standardmäßig unter `~/Library/Application Support/obituary/`: das Register in `store.json`, die Einstellungen in `config.toml` und die auf diesem Volume begrabenen Dateien in `graveyard/`.

### Erste Öffnung einer unsignierten App

Das Release hat keine Developer-ID-Signatur und ist nicht notarisiert, daher hält macOS es beim ersten Mal an. Stelle sicher, dass der Download von einer vertrauenswürdigen Release-Seite stammt, prüfe den SHA-256 und öffne die App dann einmal ganz normal. Sagt das System, es könne den Entwickler nicht überprüfen, öffne Systemeinstellungen, dann Datenschutz & Sicherheit, suche unten auf der Seite FileTomb, wähle „Trotzdem öffnen“, bestätige noch einmal und öffne die App erneut. Schalte Gatekeeper dafür nicht global aus und entferne das Quarantäne-Attribut nicht rekursiv. Meldet das System, die App sei beschädigt oder enthalte Schadsoftware, oder verbietet eine Unternehmensrichtlinie das Öffnen, höre hier auf.

### 1.6.0 braucht macOS 26

Das macOS-Fenster in 1.6.0 braucht macOS 26. Unter macOS 15 und früher meldet das System, die App sei mit dieser Version nicht kompatibel, und sie öffnet sich nicht. In 1.6.1 ist das behoben.

## Ubuntu 24.04 (amd64)

Lade das Desktop-Paket `obituary_<Version>_linux_amd64.deb` und `checksums.txt` von der Release-Seite herunter. Führe im Download-Verzeichnis die folgenden Befehle aus und ersetze `VERSION` durch die heruntergeladene Version; das Paket wird nur installiert, wenn die Prüfung gelingt:

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict - && sudo apt install "./$file"
```

Öffne danach FileTomb aus der Anwendungsliste. Das Fenster nutzt GTK 3 und WebKitGTK 4.1, und apt installiert beides mit dem Paket. Die Programme liegen in `/usr/libexec/obituary/`, das nicht in deinem PATH steht; um `obit` im Terminal zu nutzen, installiere die Befehlszeile gesondert mit dem Installationsskript.

Das Symbol im Infobereich braucht einen Desktop, der StatusNotifierItem bereitstellt, und GNOME tut das standardmäßig nicht. Dort öffnest du dasselbe Fenster aus der Anwendungsliste, ohne Erweiterung, aber es gibt kein Symbol. Auf Desktops, die StatusNotifierItem `Activate` senden (etwa KDE), öffnet ein Linksklick auf das Symbol direkt das Fenster und ein Rechtsklick das Menü. Damit das Symbol bei deiner nächsten Anmeldung erscheint, schalte in den Settings „Start the tray at sign-in“ ein; schaltest du es aus, wird der Autostart-Eintrag gelöscht, den FileTomb geschrieben hat. Zum Deinstallieren siehe [Deinstallation](./uninstall).

## Das Symbol im Infobereich

`obit init` richtet ein Symbol im Infobereich ein, das bei der Anmeldung erscheint. Das Symbol wird direkt im Arbeitsspeicher ohne temporäre Dateien unter `%TEMP%` geladen, wartet beim Anmelden auf die Bereitschaft der Explorer-Taskleiste und synchronisiert über einen einzelnen Schreiber (samt Wiederherstellung nach einem Explorer-Neustart), damit unter Windows 10/11 weder ein leeres Platzhaltersymbol noch ein blockierter Hintergrundstart entsteht. Ein Doppelklick auf das Symbol öffnet oder fokussiert direkt das kleine Fenster, ein Rechtsklick öffnet das Tray-Menü. Sein Menü bietet:

- die zuletzt begrabenen Einträge; klicke einen an, um ihn wiederzubeleben;
- Einträge, die innerhalb der nächsten 24 Stunden ablaufen;
- Space Checkup (springt direkt zu Space Radar im Fenster, `--page radar`);
- die automatische Bereinigung anhalten oder fortsetzen;
- „Open FileTomb“ zum Öffnen des kleinen Fensters; fehlt `obit-gui.exe` im Verzeichnis von `obitd.exe`, erklärt ein Hinweis das Problem;
- Beenden (die geplante Aufgabe läuft weiter).

## Das kleine Fenster

`obit-gui.exe` hat fünf Hauptseiten: Expiring, Graveyard, For you, Settings und Logs. Du öffnest das Fenster über „FileTomb“ im Startmenü, die Desktop-Verknüpfung, einen Doppelklick auf das Tray-Symbol oder „Open FileTomb“ im Tray-Menü. Bei einer Neuinstallation öffnet sich beim ersten Start ein 30-Sekunden-Einrichtungsassistent (Kontextmenü, Tray-Autostart und eine 30-Tage-Richtlinie für Downloads sind vorausgewählt, optional 14 Tage für den Desktop; bestehende Installationen werden übersprungen).

- **Fünf Settings-Tabs mit Deep-Link-Navigation**: Settings ist in fünf Kategorietabs gegliedert (General, Cleanup & policies, Integration, Advanced & AI, About) und unterstützt Tastaturnavigation, Tab-Speicherung innerhalb der Sitzung, Hinweis-Punkte für Updates und klassisches Menü sowie Deep-Links aus Benachrichtigungen und For you direkt zum hervorgehobenen Abschnitt. Einzelne Systemprüfungen (Kontextmenü, Autostart, Verknüpfungen und Pausenstatus) sind gegeneinander isoliert, sodass ein einzelner Prüffehler nur eine Zeilenwarnung zeigt statt die ganze Seite im Ladezustand zu blockieren (mit Retry-Schaltfläche bei Lesefehlern und deaktiviertem „unbekannt“-Status für den Pauseschalter), und ältere Windows-`Run`-Einträge mit Leerzeichen ohne Anführungszeichen werden beim Umschalten sauber erkannt und normalisiert.
- **Space Radar**: Öffne den strikt schreibgeschützten, zeitlich begrenzten **Space Radar** (3 Sekunden / 5.000 Einträge) von der Startseite, leeren Ansichten, dem Onboarding-Abschluss, der Graveyard-Leiste oder dem Tray-Menü (`--page radar`). Auf niedrigen oder skalierten Bildschirmen bleibt die Trefferliste unabhängig scrollbar ohne die unteren Aktionsbuttons abzuschneiden, und bei Scanfehlern werden die Zähler-Badges ausgeblendet. Er prüft Downloads, Desktop, Screenshots, erkannte App-Empfangsordner (WeChat 3.x/4.x Monatsordner, QQ `FileRecv`, Bildschirmaufnahmen `Captures`, Telegram Desktop, Feishu/Lark, ohne Chat-Datenbanken und Caches), vermutlich bereits entpackte Originalarchive und optional 7 Tage ungenutzte `%TEMP%`-Einträge unter Berücksichtigung genehmigter Ordnerfilter; ein Klick setzt eine 7-Tage-Frist oder begräbt Einträge 7 Tage lang wiederherstellbar.
- **Selbstheilungsdiagnose**: Bleibt im gesunden Zustand unsichtbar und blendet bei gestopptem Hintergrunddienst, deaktiviertem Autostart oder Tray, fehlenden überwachten Ordnern oder Speicher-/Rechte-/Registerwarnungen des Friedhofs ein kompaktes Banner samt Reparaturdialog für sichere Ein-Klick-Behebung ein, ohne persönliche Dateien oder Gräber zu löschen.
- **Automatische Registrierung**: Die obere Leiste der Startseite zeigt „Auto registration: off“ oder „on“. Ein Klick öffnet Settings → Advanced & AI. Oben auf For you und unter Settings kannst du zwischen aus (Standard: nur du und der Agent registrieren), abgestuft, vollautomatisch und immer nachfragen wählen; siehe [Was registriert wird](./auto-register). Weiter unten stehen unter „Handled automatically“ die ohne Rückfrage registrierten Einträge. Je Eintrag kannst du die Registrierung mit einem Klick rückgängig machen (die Frist endet, der Eintrag bleibt an Ort und Stelle) oder die Lebensdauer verlängern.
- **Nicht blockierende Hintergrund-Ordnerscans & optionaler rekursiver Bereich**: Das Hinzufügen einer Ordnerrichtlinie für große Verzeichnisbäume speichert unter Settings → Cleanup & policies sofort und scannt asynchron mit Live-Fortschritt im Hintergrund, ohne das Fenster einzufrieren (beim Entfernen wird der Scan sofort abgebrochen). Wechsle auf **Recursive subfolders**, wenn verschachtelte Dateien eigene Lebensdauern erhalten sollen (Tiefe 1–8, Limit 1–1000 und optionale Leerordner-Bereinigung mit Schutz für `desktop.ini`; Dateimanager-Markierungen bleiben aus), inklusive klarer Hinweise zum Eingrenzen per `IgnoreDirs` / `OnlyExts`.
- **Fehlgeschlagene Begräbnisse und Bereinigung fehlender Laufwerke**: Fällige Einträge, die nicht begraben werden konnten, etwa weil ein Programm die Datei offen hält, erscheinen unter „Burials that failed“ auf For you. Dort stehen Grund und nächster Versuch. Die Wartezeit zwischen den Versuchen wächst. Nach wiederholten Fehlern wartet FileTomb auf dich: „Retry“ versucht es sofort erneut, „Stop tracking“ lässt den Eintrag an seinem Platz und beendet die Überwachung. Wenn ein Wechsellaufwerk getrennt oder ein Friedhofsordner gelöscht wurde, zeigen For you und Graveyard eine Karte **Missing disk or grave**: Schließe ein nur vorübergehend getrenntes Laufwerk wieder an und klicke auf **Refresh status** zur automatischen Wiedererkennung, oder wähle **Confirm disk removed & clear record** erst dann, wenn das Laufwerk oder Verzeichnis dauerhaft entfernt ist (FileTomb prüft unter Sperre in Echtzeit auf dem Datenträger nach, bevor der Eintrag bereinigt wird).
- **Friedhofs-Statistikleiste, Kapazitätsgrenze, Paginierung und Monatsrückblick**: Die Statistikleiste auf Graveyard trennt Kennzahlen von Aktionsschaltflächen für schmale Fenster, unterstützt serverseitige Sortierung sowie „Mehr laden“ (Load more) über die ersten 200 Gräber hinaus und enthält den rein lokalen, anonymisierten **Monatsrückblick (Monthly Review)** sowie die **Space Freed**-Karte (Export als SVG/PNG oder reiner Text ohne Dateinamen oder Pfade). Unter Settings → Cleanup & policies lässt sich eine Kapazitätsgrenze für den Friedhof festlegen (Vorgaben oder eigene Größe); vor dem Absenken zeigt eine Vorschau die betroffenen Gräber zur Bestätigung. Bei aktiver Grenze zeigt Graveyard einen Belegungsbalken, und einzelne zu große Einträge bleiben an ihrem Platz unter For you, damit du sie endgültig löschen, verlängern, nicht mehr verfolgen oder die Grenze erhöhen kannst.
- **Gebündelte Richtlinienkarten & „Approve all“**: Abgelaufene Ordner oder leere Verzeichnisse derselben Ordnerrichtlinie werden pro Richtlinie zu einer Sammelkarte gebündelt (ausklappbar bis 200 Einträge mit Einzel-Button „Behalten“); stehen unter For you → Proposals zwei oder mehr genehmigungsfähige Vorschläge bereit (einschließlich abgelaufener Ordner-Begräbnisvorschläge, ohne übergroße Kontingenteinträge und nicht verfügbare Container), erscheint rechts in der Abschnittsleiste „Approve all“: Ein Bestätigungsdialog nennt die genaue Anzahl im Snapshot und wie viele abgelaufene Ordner sofort auf den Friedhof wandern (innerhalb der Aufbewahrungsfrist wiederherstellbar), prüft jeden Eintrag einzeln durch alle Sicherheitsprüfungen und meldet Teilfehler klar, während erfolgreiche Einträge bestehen bleiben.
- **Container und `.obitrules`-Vertrauensverwaltung**: Läuft Docker oder Podman nicht, ist „Approve“ bei den jeweiligen Containervorschlägen nicht verfügbar. Die Karte nennt den Grund. Sobald die Engine läuft, kannst du den Vorschlag genehmigen. Wenn du einer `.obitrules` vertraust, gilt das nur für die im Fenster angezeigte Version; wurde eine zuvor vertrauenswürdige `.obitrules` von der Platte gelöscht („File removed“), lässt sich der veraltete Eintrag über **Remove record** sicher entfernen, wobei Tray- und For-you-Zähler sofort mitaktualisiert werden.
- **Wiederherstellung und vier Oberflächensprachen**: Nach einer Wiederherstellung öffnet der Hinweis auf Wunsch direkt den Zielordner im Explorer. Fenster, Infobereich und Kontextmenü unterstützen English (`en`), 简体中文 (`zh-CN`), 繁體中文 (`zh-TW`) und 日本語 (`ja`) über `[ui] language` in `config.toml` (`auto` folgt der Systemsprache) oder direkt unter Settings → General.
- Das kleine Fenster gibt es nur für x64. Es benötigt die WebView2-Laufzeit, die zu Windows 11 gehört und auf den meisten Windows-10-Rechnern vorhanden ist.

### Updates

Unter Settings → About kannst du eine neuere stabile Version installieren. FileTomb schließt Fenster und laufendes Tray, aktualisiert über den ursprünglichen Installationsweg (grafischer `.exe`-Installer, Scoop, WinGet oder Skript) und versucht anschließend, Tray und Fenster wieder zu öffnen. Fehler und Protokollpfade stehen auf derselben Seite.

Eine selbst entpackte Kopie wird ebenfalls an Ort und Stelle aktualisiert; ihre Schaltfläche heißt „Download and restart to update“. FileTomb lädt die Version von GitHub herunter (vom Spiegelserver in Festlandchina, wenn GitHub nicht innerhalb von zehn Sekunden antwortet), prüft die SHA-256-Prüfsumme und schließt erst dann das Fenster und ersetzt die eigenen Programme von FileTomb in diesem Ordner (`obit`, `obitd`, `obit-gui` und `filetomb-shell.dll`). Alle anderen Dateien im Ordner bleiben unverändert, auch PATH und das Startmenü werden nicht angefasst. Die bisherigen Programme bleiben einen Tag in einem versteckten Ordner `.obituary-update-…` am selben Ort und kommen dann auf den Friedhof, wo sie noch wiederbelebt werden können; schlägt ein Schritt fehl, auch wenn ein neues `obit` nicht startet, wird die vorherige Version zurückgelegt. Voraussetzung sind eine stabile Version (kein Entwicklungs-Build), alle Programme der Version als normale Dateien im Ordner und ein Ordner, in den der aktuelle Benutzer ohne Administratorrechte schreiben kann. Trifft etwas davon nicht zu, nennt die Seite den Grund, und du kannst den Ersatz von der Release-Seite herunterladen. Im Terminal erledigt `obit update --apply` dasselbe. „What changed“ zeigt die Hinweise in der Sprache des Fensters, auf Englisch, wenn es keine Übersetzung gibt.

### Acht Ansichten

Unter Settings → General → Appearance wechselst du die Ansicht. Das wirkt sofort und nur auf das Fenster dieses Computers. Die Standardansicht **Kalender** unterstützt einen **Hell / Dunkel / System**-Farbmodus-Schalter neben der Aktualisieren-Schaltfläche oben (mit kreisförmigem Übergang unter Beachtung von `prefers-reduced-motion`) sowie einen 3-Stufen-Wahlschalter in den Appearance-Einstellungen; die übrigen sieben Ansichten behalten ihre feste Farbpalette.

| Ansicht | Beschreibung |
|---|---|
| Kalender | Eine Spalte pro Tag; jede Datei steht am Tag des Begrabens oder der dauerhaften Löschung. Ziehe sie auf einen späteren Tag, um die Lebensdauer zu verlängern, oder klicke eine Tagesüberschrift, um alle Einträge dieses Tages auszuwählen und über die untere Aktionsleiste gesammelt zu verlängern, zu begraben, wiederzubeleben oder dauerhaft zu löschen (mit getrennter Bestätigung). Vier oder mehr Einträge derselben rekursiven Richtlinie in einer Spalte werden zu einer Gruppenkapsel eingeklappt (mit Gruppenauswahl, Stapelaktionen oder Aufklappen) und durch Spalten-Renderlimits bei 500–1.000 Einträgen flüssig gehalten. Ziehe Spaltenränder zum unabhängigen Anpassen der Breite (110–480 px, pro Ansicht gespeichert), doppelklicke auf einen Spaltengriff zum Zurücksetzen, halte `Shift` beim Ziehen für alle Spalten gemeinsam oder nutze `Shift+Doppelklick` zum Zurücksetzen aller Spalten; breitere Spalten zeigen vollständige Dateinamen, schmale behalten Präfixe, Dateiendungen und ZWJ-Emojis ohne Abschneiden führender CJK-Zeichen. |
| Eine Zeile | Eine Eingabezeile, alles per Tastatur: Datei suchen und mit Enter wiederbeleben oder verlängern. |
| Tunnel | Ein 3D-Zeittunnel: Je näher eine Datei steht, desto früher läuft sie ab. Scrolle durch die Zeit. |
| Nachtwache | Dunkle Ansicht, eine Lampe pro Datei. Je schwächer das Licht, desto näher der Ablauf. |
| Anzeigen | Nachrufe wie in einer Zeitung, in Spalten mit Serifenschrift. Beim Wiederbeleben erscheint ein Stempel. |
| Horizont | Die registrierten Dateien liegen über der Erde, der Friedhof darunter. |
| Mica | Windows-11-Ansicht mit Seitenleiste. |
| Nacht | Ruhige, dunkle Ansicht mit einer Leiste am oberen Rand. |

## Kontextmenü

`obit init` installiert das Explorer-Kontextmenü standardmäßig nur für das aktuelle Benutzerkonto. Klicke mit der rechten Maustaste auf eine Datei oder einen Ordner und wähle „Add to FileTomb“. Du hast folgende Möglichkeiten:

- **1 Tag / 7 Tage / 30 Tage**: Der Eintrag wird nach Ablauf begraben. Bis dahin nutzt du ihn wie gewohnt.
- **Dauerhaft verschonen (Spare)**: Beendet den laufenden Countdown und schützt die Datei dauerhaft vor bereinigenden Ordnerrichtlinien.
- **Bury now (recoverable)**: Der Eintrag kommt sofort auf den Friedhof. Während der Aufbewahrungsfrist (standardmäßig sieben Tage) kannst du ihn wiederbeleben.

Du kannst mehrere Dateien gleichzeitig auswählen und hinzufügen. Ein Hinweis nennt die Anzahl der hinzugefügten Einträge, den Zeitpunkt des Begrabens und die Zahl der Fehler. Unter Windows 11 mit aktiviertem Entwicklermodus registriert `obit init` den Eintrag „FileTomb“ ohne Administratorrechte direkt auf der obersten Ebene des modernen Kontextmenüs (sowohl für ausgewählte Dateien/Ordner als auch für den Ordnerhintergrund und entfernt doppelte klassische Einträge automatisch). Ist der Entwicklermodus deaktiviert, fällt das Menü automatisch auf das klassische Menü zurück („Weitere Optionen anzeigen“ oder Umschalt+Rechtsklick), und in den Einstellungen führt ein direkter Link zu den Windows-Entwickleroptionen zum Aktivieren und Aktualisieren. `obit init --dry-run` listet die Menüeinträge mit den zugehörigen Befehlen auf. `obit doctor` prüft die Installation.

Erscheinen nach einem Upgrade alle Explorer-Menüeinträge in einer anderen unterstützten Sprache, funktioniert das Menü weiterhin. `obit doctor` meldet dies als Hinweis (JSON: `installation: label-language-mismatch`). `obit init --context-menu --yes` stellt die Beschriftung auf die aktuelle Oberflächensprache um.

Im Finder stehen die Aktionen unter Schnellaktionen, in Nautilus unter Skripte → FileTomb. Dolphin kann in statischen Dienstmenüs eine freie Fläche nicht von einem einzelnen ausgewählten Ordner unterscheiden; in beiden Fällen fehlen die FileTomb-Aktionen. In Dolphin ist das Untermenü für eine Datei oder eine Mehrfachauswahl verfügbar, und Ordnerrichtlinien erfordern mindestens zwei ausgewählte Ordner. Für einen einzelnen ausgewählten Ordner die Befehlszeile oder Nautilus verwenden. Bestehende Menüs mit `obit init --context-menu --yes` aktualisieren.

## Symbole und Menüs

`obit init` richtet die folgenden Elemente standardmäßig ein. Unter Settings → Integration → Icons and menus lassen sie sich einzeln schalten:

| Einstellung | Wirkung |
|---|---|
| Tray-Symbol | Zeigt FileTomb im Infobereich. Die Bereinigung läuft auch bei ausgeblendetem Symbol. |
| Taskleistensymbol | Bestimmt, ob das geöffnete Fenster einen Platz in der Taskleiste belegt. |
| Startmenü | „FileTomb“ im Startmenü. |
| Desktop-Verknüpfung | "FileTomb" auf dem Desktop |
| Kontextmenü | Das Menü „Add to FileTomb“ im Explorer. |

Willst du sie schon bei der Installation nicht haben, gib `obit init --no-context-menu` an, um das Kontextmenü wegzulassen, oder `--no-shortcuts`, um die Verknüpfungen im Startmenü und auf dem Desktop wegzulassen. Dieselben Optionen gelten beim Deinstallieren: `obit init --uninstall --no-shortcuts` lässt die vorhandenen Verknüpfungen stehen und entfernt den Rest wie gewohnt, und `--no-context-menu` verhält sich beim Kontextmenü genauso.

Wie der Explorer die Begräbnisdaten anzeigt, steht unter [Ordnerrichtlinien](./folder-policies#dates-in-explorer).
