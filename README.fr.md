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
    <strong>FileTomb — Donnez une date d’expiration à vos fichiers temporaires</strong><br>
    Téléchargements, captures d’écran et fichiers temporaires partent au cimetière local à l’échéance et restent restaurables en un clic pendant 7 jours — fini la peur d’effacer par erreur ou le grand ménage manuel.<br>
    <sub>Gratuit, open source, 100 % local · FileTomb (anciennement Obituary) — la CLI reste <code>obit</code>, 100 % compatible avec 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Télécharger (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Site officiel</a> ·
    <a href="#pour-vos-fichiers-du-quotidien">Usage quotidien</a> ·
    <a href="#pour-les-développeurs-et-agents-ia">Développeurs &amp; IA</a> ·
    <a href="#installation">Installation</a> ·
    <a href="#démarrage-rapide">Démarrage rapide</a> ·
    <a href="docs/usage.en.md">Guide utilisateur</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="Démonstration de FileTomb : le rm -rf build d’un agent est bloqué par le garde de suppression, obit rm -rf build l’enterre à la place et obit resurrect --last remet tout en place" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/fr/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/fr/lifecycle-light.svg">
    <img alt="Cycle de vie de FileTomb : enregistrer (obit add debug.log 2h ou depuis le menu contextuel) → expirer (obit list affiche ce qui reste ; obit extend ou obit spare avant cela) → enterrer au cimetière (obit graveyard, conservé sept jours par défaut) → ressusciter (obit resurrect 3, retour à sa place sans écraser), ou supprimer définitivement après la rétention (obit purge)" src="docs/assets/readme/i18n/fr/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb donne une durée de vie à vos fichiers et dossiers temporaires. Un clic droit sur un installateur ou une capture, un glisser-déposer dans la petite fenêtre, un bilan en lecture seule avec le Radar d’espace, ou des règles automatiques avec filtres d’extension et de taille sur Téléchargements, Bureau, Captures et les dossiers de réception détectés (WeChat, QQ, captures vidéo, Telegram, Feishu) : à l’échéance, les fichiers partent dans un cimetière local sur le même disque pendant 7 jours, restaurables en un clic sans jamais écraser un fichier plus récent. Sous l’application de bureau se trouve aussi la CLI open source `obit`, qui offre suivi de durée de vie, garde de suppression et nettoyage de conteneurs pour les développeurs et plus de 30 agents de code IA. Fonctionnement interne : [docs/architecture.md](docs/architecture.md) (en chinois).

## Pour vos fichiers du quotidien

- **Un clic droit en une seconde — et épargnez l’important aussi vite.** Faites un clic droit dans l’Explorateur Windows (menu **FileTomb** de premier niveau sous Windows 11 en mode développeur, sans droits administrateur ; repli classique sinon), les Actions rapides du Finder (macOS) ou Nautilus / Dolphin (Linux) pour choisir 1, 7 ou 30 jours, enterrer maintenant ou cliquer sur **Épargner** pour garder un fichier définitivement. Les dates d’enterrement s’affichent dans l’Explorateur, Finder et Dolphin sans modifier le nom réel.
- **Dossiers de réception détectés + protection de sous-dossiers, mode récursif optionnel, nettoyage sûr des dossiers vides et filtres de taille.** En plus de Téléchargements, Bureau et Captures, détecte en lecture seule les dossiers de réception fréquents (WeChat `FileStorage/File` et `xwechat_files/*/msg/file`, QQ `FileRecv`, enregistrements `Captures`, Telegram Desktop, Feishu — en excluant strictement bases de discussion et configurations) pour les activer en un clic. Les règles suivent par défaut uniquement le premier niveau, ou vous pouvez activer le mode récursif (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, profondeur par défaut 8 et fenêtre glissante de 500 éléments triés par modification la plus ancienne ; ignore `.git`, liens symboliques/jonctions et cimetières, et désactive les étiquettes Explorateur/Finder pour éviter les tempêtes d’écriture). Ajoutez `--clean-empty-dirs` pour proposer aussi l’enterrement des sous-dossiers feuilles restés vides toute une durée de vie (en protégeant les dossiers contenant un `desktop.ini` personnalisé). Protégez vos sous-dossiers importants (y compris les répertoires imbriqués avec des règles `.gitignore` telles que `deps`, `android/ndk/deps`, `**/vendor` ; les répertoires parents sont parcourus de façon transparente afin que les dossiers et fichiers frères expirent normalement), vos documents ou gros fichiers (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`, avec fusion partielle par champ et effacement ciblé via `0` ou `""`, plus sélection de dossier et préréglages rapides dans les réglages). Avant le premier nettoyage ou tout élargissement de règle, FileTomb demande confirmation ; les sous-dossiers expirés (y compris les dossiers mensuels WeChat) attendent aussi validation.
- **Radar d’espace en lecture seule, petite fenêtre et Bilan mensuel local.** Ouvrez le **Radar d’espace** borné en lecture seule depuis l’accueil, l’assistant d’accueil, la barre du cimetière ou le menu de la barre système : en plus de Téléchargements, Bureau, Captures et des éléments `%TEMP%` inactifs depuis 7 jours (optionnel), il examine les dossiers de réception d’applications (WeChat, QQ, enregistrements, Telegram, Feishu — sans jamais toucher aux bases de discussion) et repère les grosses archives dont le dossier décompressé existe déjà à côté, tout en respectant les filtres approuvés pour fixer 7 jours de durée de vie ou déplacer en un clic vers le cimetière restaurable 7 jours. Glisser-déposer, recherche, filtres, actions par jour dans le calendrier et **Bilan mensuel** anonymisé sans réseau (export SVG/PNG et copie texte sans nom de fichier ni chemin, avec rappel discret désactivable). Disponible en anglais, chinois simplifié, chinois traditionnel et japonais, avec huit apparences.
- **Enterrer d’abord, supprimer ensuite (7 jours pour annuler par défaut).** Les fichiers expirés restent 7 jours sur le même disque et reviennent en un clic ou avec `obit resurrect` sans écraser un fichier plus récent ; les enterrements issus de règles récursives reconstruisent aussi en toute sécurité les dossiers parents supprimés sous Windows, macOS et Linux grâce aux ancres de racine vérifiées et à la restauration topologique par lot. Une limite facultative `[graveyard] max_size` (`obit config --max-size` ou Réglages) supprime d’abord les tombes les plus anciennes en cas de dépassement, tandis qu’un élément seul plus grand que la limite reste en sécurité pour votre revue.
- **Suivi par identité, pas par nom.** Chaque entrée conserve le numéro de série du volume et l’ID de fichier 128 bits : un fichier renommé ou déplacé reste retrouvable, tandis qu’un autre fichier arrivé à l’ancien chemin n’est jamais touché.
- **Démarrage rapide, autoréparation résidente et stockage 100 % local.** Démarrage à froid accéléré pour les utilisateurs existants et réglage mémoire discret au repos (respectant à 100 % `GOGC` / `GOMEMLIMIT` explicites). Le diagnostic d’autoréparation reste invisible lorsque tout va bien et affiche un bandeau compact de réparation en un clic dans la petite fenêtre si le service est arrêté, si le démarrage automatique ou la barre système est désactivé, si un dossier surveillé manque ou si le cimetière signale un avertissement. Reste discret dans la barre système (double-clic sous Windows ou Activate sous KDE pour ouvrir la fenêtre ; clic droit pour lancer le bilan d’espace, restaurer les enterrements récents ou mettre en pause). Vos fichiers ne quittent jamais votre machine.

## Pour les développeurs et agents IA

FileTomb est né quand les agents de code IA ont rempli nos dépôts de scripts de débogage, journaux, captures et `test-results/` plus vite que personne ne pouvait nettoyer. Depuis la 0.0.1, chaque version suivante a été développée dans des dépôts surveillés par FileTomb.

- **L’agent étiquette lui-même ses fichiers temporaires.** `obit init` relie FileTomb à plus de 30 agents IA (`OBIT.md`, Agent Skill, MCP facultatif). L’agent donne une durée de vie avec `obit mark` à ses scripts, journaux et captures, crée des dossiers temporaires avec `obit mktemp`, enterre le douteux avec `obit bury` et enregistre les `*.bak`. S’il relit un fichier enterré dans les 7 jours, FileTomb lui indique aussitôt le numéro de tombe pour le restaurer via `obit resurrect`.
- **Garde de suppression contre un mauvais `rm -rf`.** Une fois activé, il bloque `rm -rf`, `git clean`, `Remove-Item`, `find -delete` et `xargs rm` et propose la commande `obit` équivalente vers le cimetière. Il stoppe aussi `wsl --unregister` et les suppressions destructrices Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`), en rappelant d’abord comment sauvegarder.
- **Vérification du vrai chemin même si le shell réécrit la commande.** Une erreur de guillemets ou un proxy peut transformer `rm -rf "$OUT"/` en `rm -rf /`. Avant d’agir, `obit rm` vérifie le chemin réel sur disque, refuse racines de disque, dossiers système et profil utilisateur, et enterre le reste de manière restaurable. Sous Windows, les suppressions Codex dans des backticks ou `$(…)` sont bloquées même entre guillemets.
- **Enregistrement automatique facultatif et rangement de fin de session.** Désactivé par défaut ; activable dans les réglages en mode gradué, automatique ou confirmation pour tout selon des règles (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`). Dépendances, builds et caches ne sont jamais enregistrés automatiquement et les fichiers suivis par Git ne sont jamais touchés. En fin de session, il peut demander une fois à l’agent de trier ses nouveaux fichiers en conservant les livrables.
- **Conteneurs Docker, Podman, nerdctl et volumes locaux Docker.** Donnez une durée de vie aux conteneurs temporaires avec `obit docker add <container> 3d`, `obit podman add <container> 3d` ou `obit nerdctl add <container> 3d` (arrêtés à l’échéance, redémarrables par `obit resurrect`, supprimés après rétention). Gérez explicitement vos volumes locaux avec `obit mark --docker-volume cache 3d` ou `obit bury --docker-volume -- cache` (jamais auto-enregistrés ; images et réseaux préservés).
- **100 % compatible avec 1.x.** La CLI reste `obit` / `obitd`, en conservant configuration, journaux, `.obitrules`, variables d’environnement et outils MCP de 1.x ; mise à niveau fluide via `obit update`.

## Installation

Windows 10 / 11, macOS et Linux (x64 et ARM64).

- **Utilisateurs bureau (recommandé) :** téléchargez l’installateur depuis [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) ou [filetomb.woodfish.site](https://filetomb.woodfish.site) :
  - **Windows :** installateur graphique `FileTomb-Setup-<version>-windows-amd64.exe` (sans droits administrateur, configuration guidée en 30 secondes).
  - **macOS :** `.dmg` universel (glisser dans `Applications`) — petite fenêtre, barre des menus avec badge en attente, notifications cliquables, Actions rapides Finder, étiquettes de date et commande de lien symbolique CLI dans Settings → About.
  - **Linux :** paquet `.deb` pour Ubuntu 24.04 amd64 (fenêtre, barre système, actions Nautilus / Dolphin), ou le script `install.sh` pour d’autres distributions.
- **Gestionnaires de paquets et scripts :** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — installation manuelle, mise à jour et désinstallation dans le [guide d’installation](docs/install.en.md).
- **Laissez votre agent IA l’installer et le connecter :** envoyez cette phrase à votre agent ; il installera FileTomb, s’y connectera et s’arrêtera lorsque la décision vous revient :

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Agents auxquels FileTomb se connecte : Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi et Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Chaque plateforme en bref :

| | Windows | macOS | Linux |
|---|---|---|---|
| Installation | Installateur graphique `FileTomb-Setup-<version>-windows-amd64.exe` (sans admin, guide 30 s), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | `.dmg` universel, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | `.deb` Ubuntu 24.04 amd64, `install.sh` |
| Vérification des échéances | processus résident dans la barre système, Planificateur des tâches en secours | agent launchd utilisateur | minuteur `systemd --user` ; crontab utilisateur sans systemd |
| CLI, cimetière et résurrection, enregistrement automatique optionnel, garde de suppression, intégration agent (Skill, MCP, CLI), conteneurs Docker / Podman / nerdctl, politiques de dossiers | oui | oui | oui |
| Barre système, petite fenêtre, menus contextuels, dates d’enterrement dans le gestionnaire de fichiers | oui (menu de premier niveau sous Win11 en mode développeur, sans UAC ; repli classique) | Fenêtre et icône barre des menus (DMG universel) · Finder : Actions rapides, Étiquettes de date | Fenêtre et barre système sur Ubuntu 24.04 amd64 (deb) · Nautilus : Scripts · Dolphin : menu, Étiquettes de date |
| Mode Corbeille | oui | oui (Corbeille macOS) | oui |

Avec la supervision du bureau activée, le processus résident traite les échéances à temps et une tâche indépendante vérifie les retards toutes les heures. Sans icône de zone de notification, les éditions en ligne de commande gardent une vérification toutes les cinq minutes.

## Changer de langue

FileTomb prend en charge English (`en`), le chinois simplifié (`zh-CN`), le chinois traditionnel (`zh-TW`) et le japonais (`ja`) dans la CLI, la zone de notification, la petite fenêtre et les menus du gestionnaire de fichiers.

- Changement temporaire : définissez `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` ou `OBIT_LANG=ja` avant une commande.
- Enregistrer le réglage : exécutez `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`, ou choisissez-le dans les réglages.
- Choix automatique : supprimez `OBIT_LANG` et laissez `ui.language = auto` ; FileTomb vérifie la configuration, `LC_ALL`, `LC_MESSAGES`, `LANG` puis la langue de l’interface du système.
- Portée : la sortie CLI destinée aux personnes, la zone de notification, la petite fenêtre et le menu de l’Explorateur suivent ce réglage. Le protocole Hook et MCP reste en anglais et stable.
- Unité de taille : la CLI, la petite fenêtre et les notifications affichent par défaut les tailles en `MB` décimaux (base 1000) ; exécutez `obit config --size-unit mib`, définissez `OBIT_SIZE_UNIT=mib` ou changez dans les réglages pour passer en `MiB` binaires (base 1024).

## Démarrage rapide

Commandes courantes (remplacez `<id>` par le numéro du reçu de `obit add` ou `obit bury`, ou par celui affiché par `obit list` / `obit graveyard`) :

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

Le fonctionnement en arrière-plan, la connexion de chaque agent, le garde de suppression, MCP et Skill sont détaillés dans le [guide utilisateur](docs/usage.en.md).

## Documentation

- [Guide utilisateur](docs/usage.en.md) : toutes les fonctions en détail
- [Guide d’installation](docs/install.en.md) : installation manuelle, mise à jour et désinstallation
- [Couverture des agents](docs/agents.md) : jusqu’où chacun des 30 agents se connecte
- [Index des documents](docs/README.md) : tous les documents, dont l’architecture et les règles de code
- [Politique de signature du code](https://filetomb.woodfish.site/docs/en/code-signing) : signature gratuite par [SignPath.io](https://about.signpath.io/), certificat par [SignPath Foundation](https://signpath.org/)
- [Politique de confidentialité](https://filetomb.woodfish.site/docs/en/privacy)

## Construisons FileTomb ensemble

Les issues et pull requests sont les bienvenues. Le plus utile est une issue accompagnée de sa correction : trouvez le problème, corrigez-le et votre avatar apparaîtra ici après fusion. [CONTRIBUTING.md](CONTRIBUTING.md) explique comment commencer ; signalez en privé tout problème susceptible de supprimer le mauvais fichier, comme indiqué dans [SECURITY.md](SECURITY.md).

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Contributeurs" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Les utilisateurs sinophones discutent aussi dans le groupe QQ **1135603207** et la communauté [LINUX DO](https://linux.do).

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Historique des étoiles" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## Licence

[MIT](LICENSE)
