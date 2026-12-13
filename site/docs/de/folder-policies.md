# Ordnerrichtlinien

Eine Ordnerrichtlinie gibt jedem neu hinzukommenden Element eine eigene Lebensdauer. Ein typisches Beispiel ist der Downloadordner:

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (adds --clean-empty-dirs for safe leaf empty-folder cleanup)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

Unter macOS und Linux wird nach der Freigabe jeder direkte Eintrag einzeln erfasst. Die Frist beginnt standardmäßig beim ersten Erkennen. Der überwachte Ordner bleibt geschützt; für abgelaufene Unterordner gibt es nur Vorschläge. Temporäre Downloads werden übersprungen.

Nach Ablauf bleibt eine reguläre Datei standardmäßig weitere zehn Minuten liegen. Ändern sich Größe oder Änderungszeit oder ist die Datei geöffnet, beginnt die Wartezeit von vorn. Windows sperrt Schreibzugriffe während des Verschiebens. Unter macOS und Linux kann ein Prozess die Datei zwischen Prüfung und Umbenennung öffnen.

Im automatischen Modus müssen alle Prozesse des Dateieigentümers prüfbar sein. Unlesbare Prozesse anderer Benutzer einschließlich root werden nur bei eigenen Dateien ohne Schreibrecht für Gruppe oder andere ignoriert. Mit `propose` prüfen Sie jede Datei einzeln. Die Freigabe akzeptiert Lücken in der Prozessliste. Eine nachweislich geöffnete Datei bleibt mit Begründung liegen.

Zur Einzelbestätigung unter `[watch]` die Einstellung `file_expiry = "propose"` setzen. Mit `obit proposals` prüfen und mit `obit approve <ID>` bestätigen. Abgelaufene Unterordner erzeugen weiterhin Vorschläge und bleiben unter macOS und Linux auch nach Bestätigung am alten Ort.

```sh
obit watch "$HOME/Downloads" 2w
```

## Wann die Richtlinie greift

- **Die Richtlinie muss zuerst genehmigt werden.** `obit watch` erstellt einen Vorschlag. Die Richtlinie gilt erst, wenn du ihn mit `obit approve` oder auf der Seite „For you“ im kleinen Fenster bestätigst.
- **Zehn Minuten ohne Änderungen.** Eine Datei wird erst begraben, wenn ihre Lebensdauer abgelaufen ist und sie seit mindestens zehn Minuten unverändert ist.
- **Für Unterordner gibt es eigene Vorschläge.** Läuft die Lebensdauer eines Unterordners ab, entsteht zunächst nur ein Vorschlag. Begraben wird er erst mit deiner Zustimmung.
- **Änderungen der Dauer gelten standardmäßig nur für neue Dateien (Neuberechnung bestehender Einträge optional).** Wenn du Lebensdauer oder Altersbasis einer Ordnerrichtlinie änderst, behalten bestehende Einträge ihr bisheriges Datum. Um auch bestehende aktive Einträge neu zu berechnen, aktiviere in den Einstellungen die entsprechende Option (bei verkürzten Fristen zeigt FileTomb vorab genaue Zahlen und bittet um Bestätigung) oder nutze in der CLI `--apply-existing` (greift nach Genehmigung). Manuell verlängerte Einträge bleiben unberührt, verkürzte Dateien erhalten mindestens zehn Minuten Ruhezeit und Unterordner erfordern weiterhin deine Zustimmung.
- **Bestimmte Unterordner schützen (`--ignore-dir`).** Gib relative Pfade, absolute Pfade innerhalb des überwachten Ordners oder `.gitignore`-Muster an (etwa `deps`, `/top-only`, `android/ndk/deps`, `cache/*/deps`, `**/vendor`; `""` löscht die Liste) oder wähle verschachtelte Unterordner in der Desktop-App unter „Protection & filters“. Treffer und deren gesamter Inhalt werden vom Richtlinienscan ausgeschlossen und nie automatisch begraben, während ihre Elternordner transparent durchsucht werden, damit benachbarte Ordner und Dateien normal ablaufen. Neue geschützte Ordner greifen sofort; das Entfernen fragt nach Bestätigung. Explizites `obit bury` oder `obit mark` wird nicht blockiert.
- **Desktop/Screenshots, App-Empfangsordner, Filter und asynchrone Scans.** Neben Downloads, Desktop (nimmt `.lnk`, `.url`, `.desktop`, `.appref-ms`-Verknüpfungen sowie `desktop.ini`, `.DS_Store`, `Thumbs.db` automatisch aus) und Screenshots erkennt die Desktop-App schreibgeschützt häufig genutzte App-Empfangsordner (WeChat `FileStorage/File` und `xwechat_files/*/msg/file` Monatsordner, QQ `FileRecv`, Bildschirmaufnahmen `Captures`, Telegram Desktop, Feishu/Lark, ohne Chat-Datenbanken und Konfigurationen). Mit `--ignore-ext`, `--only-ext`, `--min-size` und `--max-size` lassen sich Dateitypen und Größen filtern; große Ordner werden sofort gespeichert und asynchron im Hintergrund gescannt, ohne das Fenster zu blockieren (beim Entfernen wird der Scan sofort abgebrochen).
- Wenn Sie eine Richtlinie entfernen, werden die von ihr registrierten Lebensdauern aufgehoben.

## Altersbasis und Scan-Bereich

- **Erfassung pro direktem Eintrag (Einheiten oberster Ebene)**: Standardmäßig erfasst und zählt eine Ordnerrichtlinie jede direkte Datei und jeden direkten Unterordner im überwachten Ordner als eigene Einheit (`--scope top-level`). Nur übergeordnete Ordner oberhalb eines geschützten Unterordners (`--ignore-dir`) werden transparent durchdrungen, sodass benachbarte Ordner und Dateien weiterhin normal ablaufen.
- **Optionaler rekursiver Modus & sichere Leerordner-Bereinigung (`--scope recursive` / `--clean-empty-dirs`)**: Wenn einzelne verschachtelte Dateien unabhängig ablaufen sollen, übergib `--scope recursive` (oder wähle Rekursive Unterordner unter Settings → Cleanup & policies), optional mit `--max-depth` (1–8, Standard 8) und `--max-items` (1–1000, Standard 500). Bei Erreichen des Limits rücken über ein gleitendes Fenster jeweils die ältesten Einträge nach Änderungszeit vor, während neue Dateien nachrücken, sobald alte begraben wurden; der Scan überspringt verschachtelte `.git`-Repositories und Worktrees (liegt der Richtlinien-Stammordner selbst in einem Git-Repo, werden nur `.git` und von Git verfolgte Dateien übersprungen), Symlinks/Junctions/Reparse-Points, andere Richtlinien und Friedhöfe. Standardmäßig werden nur Dateien verwaltet; mit `--clean-empty-dirs` (oder der Option in den Einstellungen) werden ausschließlich **leere Blatt-Unterordner** (ohne Unterordner, ohne eigene `desktop.ini` für Ordnersymbole und ohne echte Dateien; erlaubt sind nur `.DS_Store` / `Thumbs.db` mit genau einem Hardlink und ≤ 1 MiB) ab `EmptySince` (Zeitpunkt der ersten durchgehenden Leere-Beobachtung) verfolgt, in einer Richtlinien-Sammelkarte zur Genehmigung gebündelt, bei erneuter Befüllung automatisch zurückgezogen und von unten nach oben schrittweise jeweils eine Ebene pro Zyklus abgebaut. Bereichswechsel, Leerordner-Bereinigung und höhere Limits verlangen ausdrückliche Bestätigung; rekursive Funktionen sichern das Ledger vor dem Upgrade auf v20 (ohne sie bleibt es bei v18/v19).
- **Unterschied zwischen `first-seen` und `modified`**: Die Standardeinstellung `first-seen` (ab erster Erkennung) zählt ab dem ersten Fund durch FileTomb herunter; **spätere Änderungen an einer Datei oder in einem Unterordner verlängern die Frist nicht** (reguläre Dateien warten nach Ablauf weiterhin 10 Minuten ohne Änderungen auf das Begraben, abgelaufene Unterordner warten auf deine Bestätigung). Wenn sich oft bearbeitete aktive Ordner automatisch verlängern sollen, wähle `modified` (ab letzter Änderung bzw. `--age modified` in der CLI).
- **Plattformübergreifende sichere Wiederherstellung**: Einträge aus rekursiven Richtlinien legen gelöschte übergeordnete Ordner unter Windows, macOS und Linux sicher neu an. Nicht-rekursive Einträge behalten unverändert die strenge Prüfung der ursprünglichen Inodes über die gesamte Kette, während rekursive Einträge mit geprüftem Richtlinien-Wurzelanker (`WatchRootID`) fehlende Elternordner per `openat`/`mkdirat` und Prüfung derselben Volume-Seriennummer nur dann neu erstellen, wenn die Wurzel intakt ist, kein fehlender Vorfahre ein Symlink war, die Tiefe ≤ 8 beträgt und Guard zustimmt – mit erneuter Prüfung unmittelbar vor dem atomaren Umbenennen. Stapel-Wiederherstellung ordnet Ordner vor tieferen Dateien ein; wird ein rein leerer überwachter Ordner auf einen bereits bestehenden gewöhnlichen Ordner wiederhergestellt, wird dieser weiterverwendet und die leere Grab-Hülle sauber entfernt (Ordner mit echten Dateien oder `desktop.ini` behalten den `(resurrected)`-Schutz).

## Warum gibt es keinen Modus nach letztem Zugriff (`atime`)? {#why-not-atime}

Sicherheit steht an erster Stelle, weshalb FileTomb bewusst auf eine Altersberechnung anhand der letzten Zugriffszeit (`atime`) verzichtet:

- **Windows deaktiviert Zugriffszeit-Updates standardmäßig**: Auf größeren NTFS-Laufwerken schalten Windows 10 und 11 `LastAccessTime`-Aktualisierungen standardmäßig ab. Täglich genutzte Abhängigkeiten oder Dateien behalten so monatealte Download-Zeitstempel und würden fälschlich zur Bereinigung markiert.
- **Andere Plattformen und Hintergrund-Scanner verfälschen `atime`**: Gängige Linux-Mount-Optionen wie `relatime` / `noatime` sowie verzögerte APFS-Updates unter macOS aktualisieren die Zeit bei normalen Lesezugriffen nicht zuverlässig, während Virenscanner, Suchindizes und Vorschauprozesse `atime` im Hintergrund berühren können.
- **Sicherere Alternative**: Kombiniere für Tool-Caches oder Abhängigkeitsordner (etwa Gradle, Maven oder npm) `modified` mit geschützten Unterordnern (`--ignore-dir`), um wichtige Abhängigkeiten auszunehmen, und überlasse feinkörnige interne Cache-Bereinigung dem jeweiligen Build-Tool.

## Datumsanzeige im Explorer {#dates-in-explorer}

Im Downloadordner, auf dem Desktop und in Ordnern mit Richtlinie zeigt der Explorer registrierte Elemente etwa als „name (11-13 burial)“ an. Der tatsächliche Dateiname bleibt unverändert. Der Zusatz folgt der Sprache von FileTomb: Bei vereinfachtem Chinesisch erscheint „name（11-13 下葬）“, sonst die englische Form.

- Die Datumsangaben stammen aus der versteckten Datei `desktop.ini` im jeweiligen Ordner.
- Im Abschnitt `[explorer]` der Datei `config.toml` kannst du die Anzeige mit `enabled = false` abschalten oder mit `everywhere = true` überall einschalten.
- Beim Entfernen einer Ordnerrichtlinie, beim Bereinigen nach `--ignore-dir` oder beim Ablehnen eines Begräbnisvorschlags eines überwachten Ordners werden `desktop.ini`-Hinweise, schreibgeschützte Ordnerattribute sowie Finder-/Dolphin-Tags sofort gelöscht, ohne auf den nächsten Hintergrundlauf zu warten.
- **Keine Dateimanager-Markierungen bei rekursiven Richtlinien**: Um `desktop.ini`- und xattr-Schreibstürme in tiefen Verzeichnisbäumen zu vermeiden und eigene `desktop.ini`-Dateien nicht die Leerordner-Prüfung blockieren zu lassen, schaltet `--scope recursive` Explorer-, Finder- und Dolphin-Markierungen ab (und entfernt ältere Markierungen beim Wechsel in den rekursiven Modus); Fristen stehen im Kalender, unter `obit list` und `obit watch --list`.
- Der Explorer speichert Ordneransichten zwischen. Nach einer Verlängerung kann dasselbe Fenster noch bis zu einer Minute das alte Datum anzeigen.

Finder und Dolphin zeigen das Begräbnisdatum als Tag, ohne die Datei umzubenennen. Eine Verlängerung aktualisiert das Datum. Beim Beenden der Erfassung oder Deinstallieren entfernt FileTomb nur eigene Tags. Nautilus zeigt kein Datum an; nutze `obit list`.
