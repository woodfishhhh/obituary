# Fenêtre, zone de notification et menu contextuel

Ressuscitez des fichiers, approuvez les propositions et modifiez les réglages sans passer par la ligne de commande.

## Ce que propose chacune des trois plateformes

La fenêtre, l’icône de notification et les notifications de bureau existent sous Windows, macOS et Ubuntu 24.04. L’édition de bureau pour Ubuntu 24.04 est pour l’instant une préversion ; les autres distributions Linux n’ont pas d’édition de bureau et utilisent la ligne de commande.

| | Windows | macOS | Ubuntu 24.04 |
| --- | --- | --- | --- |
| Fenêtre | `obit-gui.exe`, x64 uniquement | `FileTomb.app` (migration fluide depuis `Obituary.app`), universelle pour Intel et Apple Silicon | un paquet `.deb`, amd64 uniquement |
| Icône | zone de notification | barre des menus | icône de notification ; nécessite un bureau qui fournit StatusNotifierItem |
| Icône à l’ouverture de session | activée par défaut après `obit init` | interrupteur dans Settings | interrupteur dans Settings |
| Vérification des expirations | processus résident de l’icône | LaunchAgent | systemd |
| Notifications de bureau | oui | oui | oui |
| Menu contextuel | dans l’Explorateur | Finder: Actions rapides | Nautilus: Scripts · Dolphin |
| Étiquettes de date | oui | Finder | Dolphin |
| Mode Corbeille | oui | oui (Corbeille macOS) | oui |
| Installé avec | l’installeur `.exe`, le script d’installation, Scoop, WinGet ou l’archive | le DMG universel (`FileTomb-<version>-darwin-universal.dmg`) | le `.deb` |
| Première ouverture | un installeur `.exe` ou une archive téléchargés via un navigateur peuvent déclencher un avertissement SmartScreen | demande une autorisation manuelle, voir [plus bas](#premiere-ouverture-d-une-app-non-signee) | s’ouvre directement |
| Prérequis | le runtime WebView2 | la 1.6.0 nécessite macOS 26 (corrigé dans la 1.6.1) | GTK 3 et WebKitGTK 4.1, installés par apt |

Windows utilise une tâche à l’ouverture de session, macOS un LaunchAgent utilisateur et Linux un service systemd utilisateur dans la session graphique. Après un arrêt anormal, le redémarrage a lieu au bout de 60 secondes ; au troisième en 15 minutes, les tentatives cessent.

Avec la supervision du bureau activée, le processus résident traite les échéances à temps et une tâche indépendante vérifie les retards toutes les heures. Sans supervision de l’icône pour ce répertoire de données, la tâche s’exécute toutes les cinq minutes.

Sous Windows, seules les anciennes tâches conformes à la définition créée pour cette installation sont migrées. La définition d’origine est conservée pour le retour en arrière ; les tâches modifiées ou désactivées restent intactes.

## Petite fenêtre et icône de barre des menus sur macOS

Téléchargez le DMG universel (`FileTomb-<version>-darwin-universal.dmg`) et `checksums.txt` depuis la page de la version, vérifiez le SHA-256, ouvrez le DMG puis glissez `FileTomb.app` sur le raccourci `Applications` fourni (ou dans `~/Applications` ; les mises à jour migrent automatiquement depuis `Obituary.app` et les anciens labels LaunchAgent), éjectez le DMG et ouvrez l’app depuis Applications. Si l’app est lancée directement depuis `/Volumes/` ou un chemin isolé en lecture seule (App Translocation), le bandeau de santé vous invite à la déplacer dans `/Applications` ou `~/Applications` avant d’activer le démarrage automatique ou les mises à jour.

L’app contient la fenêtre, l’icône de la barre des menus et les programmes `obit` et `obitd` qui l’accompagnent. La barre des menus affiche un badge léger (`· N`) lorsqu’une action est attendue, et cliquer sur une notification macOS ouvre directement la page correspondante dans `FileTomb.app` (échéances, décisions ou cimetière). Activer le démarrage à l’ouverture de session installe le LaunchAgent utilisateur de FileTomb ; si l’élément d’arrière-plan est désactivé dans Réglages Système → Général → Ouverture et extensions, FileTomb consigne la raison dans `obitd.log`, bascule vers un lancement direct de l’icône pour la session en cours et distingue « élément d’ouverture désactivé » de « processus arrêté » dans le diagnostic de santé.

La mise à jour atomique intégrée (vérification SHA-256 du DMG et retour arrière automatique en cas d’échec) exige les droits d’écriture sur le dossier parent : un compte administrateur peut mettre à jour directement dans `/Applications/FileTomb.app`, tandis qu’un compte standard devrait l’installer dans `~/Applications/FileTomb.app`. Si les Actions rapides du Finder sont installées, la mise à jour rafraîchit aussi automatiquement les chemins `.workflow` dans la langue courante.

- **Actions rapides du Finder et permissions TCC** : l’intégration du clic droit enregistre des Actions rapides natives du Finder (`com.apple.Automator.quickAction`), actualise automatiquement le cache des services et affiche une notification de résultat. Si macOS TCC restreint Bureau, Téléchargements, Documents ou des volumes externes, Space Radar et `obit doctor` indiquent les dossiers bloqués avec un raccourci vers Confidentialité et sécurité.
- **CLI dans le terminal (`obit`)** : le binaire `obit` intégré n’est pas ajouté au `PATH` et FileTomb ne modifie jamais `.zshrc` ; Settings → About propose une commande `ln -sf` à copier en un clic vers `~/.local/bin/obit`.

Installez la tâche indépendante de vérification des échéances avec `obit daemon enable`. Fermer la fenêtre ou quitter l’icône de la barre des menus ne la désactive pas.

Supprimer `FileTomb.app` laisse vos données dans `~/Library/Application Support/obituary/` par défaut : `store.json` contient le registre, `config.toml` les réglages et `graveyard/` les fichiers enterrés sur ce volume.

### Première ouverture d’une app non signée

La version n’a pas de signature Developer ID et n’est pas notarisée ; macOS l’arrête donc la première fois. Après vous être assuré que le téléchargement vient d’une page de version de confiance et avoir vérifié le SHA-256, ouvrez-la normalement une fois. Si le système dit qu’il ne peut pas vérifier le développeur, ouvrez Réglages Système, puis Confidentialité et sécurité, trouvez FileTomb en bas de la page, choisissez « Ouvrir quand même », confirmez encore une fois et rouvrez l’app. Ne désactivez pas Gatekeeper globalement pour cela et n’effacez pas récursivement l’attribut de quarantaine. Si le système signale que l’app est endommagée ou contient un logiciel malveillant, ou qu’une politique de l’entreprise interdit de l’ouvrir, arrêtez-vous là.

### La 1.6.0 nécessite macOS 26

La fenêtre macOS de la 1.6.0 nécessite macOS 26. Sous macOS 15 et antérieur, le système indique que l’app n’est pas compatible avec cette version, et elle ne s’ouvre pas. C’est corrigé dans la 1.6.1.

## Ubuntu 24.04 (amd64)

Téléchargez le paquet de bureau `obituary_<version>_linux_amd64.deb` et `checksums.txt` depuis la page de la version. Depuis le répertoire de téléchargement, lancez les commandes ci-dessous en remplaçant `VERSION` par la version téléchargée ; le paquet n’est installé que si la vérification réussit :

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict - && sudo apt install "./$file"
```

Ouvrez ensuite FileTomb depuis la liste des applications. La fenêtre utilise GTK 3 et WebKitGTK 4.1, et apt les installe avec le paquet. Les programmes se trouvent dans `/usr/libexec/obituary/`, qui n’est pas dans votre PATH ; pour utiliser `obit` dans un terminal, installez la ligne de commande séparément avec le script d’installation.

L’icône de notification nécessite un bureau qui fournisse StatusNotifierItem, ce que GNOME ne fait pas par défaut. Vous y ouvrez la même fenêtre depuis la liste des applications, sans aucune extension, mais il n’y a pas d’icône. Sur les bureaux qui envoient `Activate` via StatusNotifierItem (comme KDE), un clic gauche sur l’icône ouvre directement la fenêtre et un clic droit ouvre le menu. Pour que l’icône apparaisse à votre prochaine ouverture de session, activez « Start the tray at sign-in » dans Settings ; le désactiver supprime l’entrée de démarrage qu’FileTomb a écrite. Pour la désinstallation, voir [Désinstallation](./uninstall).

## L’icône de notification

`obit init` affiche une icône dans la zone de notification à l’ouverture de session. L’icône est chargée en mémoire sans écrire de fichiers temporaires dans `%TEMP%`, attend que la barre des tâches de l’Explorateur soit prête au démarrage puis synchronise via un rédacteur unique lors des redémarrages de l’Explorateur, évitant ainsi toute icône vide ou blocage silencieux sous Windows 10/11. Un double-clic gauche sur l’icône ouvre ou ramène directement au premier plan la petite fenêtre, et un clic droit ouvre le menu de la zone de notification. Son menu permet de :

- voir les derniers éléments enterrés et cliquer sur l’un d’eux pour le ressusciter ;
- consulter les éléments qui expirent dans les 24 heures ;
- ouvrir Space Checkup (accès direct au Space Radar dans la fenêtre, `--page radar`) ;
- suspendre ou reprendre le nettoyage automatique ;
- choisir « Open FileTomb » pour ouvrir la petite fenêtre ; une notification explique le problème si `obit-gui.exe` n’est pas à côté de `obitd.exe` ;
- quitter le programme de la zone de notification sans arrêter la tâche planifiée.

## La petite fenêtre

`obit-gui.exe` comporte cinq pages principales : Expiring, Graveyard, For you, Settings et Logs. Le raccourci « FileTomb » du menu Démarrer, celui du Bureau, un double-clic sur l’icône de notification et « Open FileTomb » dans son menu ouvrent tous la même fenêtre. À la première ouverture d’une nouvelle installation, un assistant de 30 secondes pré-coche le menu contextuel, le démarrage de l’icône à la connexion et une règle de 30 jours sur Téléchargements (avec 14 jours optionnels pour le Bureau) ; les utilisateurs existants ne sont pas dérangés.

- **Cinq onglets dans Settings et liens profonds** : Settings est organisé en cinq onglets (General, Cleanup & policies, Integration, Advanced & AI, About) avec navigation au clavier, mémorisation de l’onglet pendant la session, pastilles pour les mises à jour ou l’ancien menu, et liens directs depuis les notifications et For you qui font défiler et mettent en évidence la section ciblée. Les vérifications système (menu contextuel, démarrage automatique, raccourcis et état de pause) sont isolées les unes des autres : une erreur isolée affiche un avertissement en ligne sans figer Settings sur le squelette de chargement (avec un bouton Réessayer en cas d’échec de lecture et l’interrupteur de pause désactivé comme inconnu en cas d’erreur), tandis que les anciennes entrées Windows `Run` sans guillemets contenant des espaces sont reconnues et normalisées lors du basculement.
- **Bilan Space Radar** : ouvrez **Space Radar** (lecture seule, borné à 3 s / 5 000 entrées) depuis l’accueil, les vues vides, l’assistant initial, la barre du cimetière ou le menu de la zone de notification (`--page radar`). La fenêtre adapte sa hauteur sur les écrans compacts en gardant la liste défilable sans rogner les boutons du bas et masque les compteurs d’en-tête en cas d’erreur d’analyse. Il inspecte Téléchargements, Bureau, Captures d’écran, les dossiers de réception détectés (dossiers mensuels WeChat 3.x/4.x, QQ `FileRecv`, captures `Captures`, Telegram Desktop, Feishu/Lark, en excluant strictement bases de discussion et caches), les archives originales probablement déjà extraites et, en option, les éléments `%TEMP%` inutilisés depuis 7 jours tout en respectant les filtres de dossiers approuvés, pour fixer une durée de 7 jours ou enterrer en un clic avec récupération sur 7 jours.
- **Auto-réparation du résident** : invisible lorsque tout va bien, une bannière compacte et une fenêtre de réparation apparaissent en haut si le service s’arrête, si le démarrage automatique ou l’icône est coupé, si un dossier surveillé manque ou si le cimetière signale un problème d’espace, de droits ou de registre, pour réparer en un clic sans supprimer aucun fichier personnel ni aucune tombe.
- **Enregistrement automatique** : la barre en haut de l’accueil indique « Auto registration: off » ou « on ». Cliquez dessus pour accéder à Settings → Advanced & AI. En haut de For you ou dans Settings, choisissez entre désactivé (par défaut, seuls les éléments que vous ou l’agent enregistrez sont pris en compte), par niveaux, entièrement automatique ou toujours demander. Voir [Éléments enregistrés](./auto-register). Plus bas, « Handled automatically » liste les enregistrements sans demande préalable. Un clic suffit pour les annuler (le décompte s’arrête et l’élément reste en place) ou prolonger leur durée de vie.
- **Analyse asynchrone non bloquante et portée récursive optionnelle** : ajouter une règle sur un gros dossier depuis Settings → Cleanup & policies enregistre immédiatement la règle et lance l’analyse en arrière-plan avec progression en direct sans figer la fenêtre (l’analyse s’annule aussitôt si la règle est retirée). Passez en **Recursive subfolders** pour donner une durée de vie à chaque fichier imbriqué (profondeur 1–8, plafond 1–1000 et nettoyage optionnel des dossiers vides protégeant `desktop.ini` ; étiquettes désactivées), avec indications claires pour affiner via `IgnoreDirs` / `OnlyExts`.
- **Échecs d’enterrement et nettoyage des disques manquants** : un fichier arrivé à échéance mais impossible à enterrer, par exemple parce qu’un autre programme le garde ouvert, apparaît dans « Burials that failed » sur la page For you, avec le motif et l’heure du prochain essai. FileTomb espace progressivement ses tentatives. Si les échecs se répètent, il attend votre décision : « Retry » réessaie immédiatement, « Stop tracking » arrête le suivi et laisse l’élément en place. Lorsqu’un disque amovible est débranché ou qu’un dossier du cimetière n’existe plus sur le disque, For you et Graveyard affichent une carte **Missing disk or grave** : rebranchez un disque déconnecté temporairement puis cliquez sur **Refresh status** pour le retrouver automatiquement, ou cliquez sur **Confirm disk removed & clear record** uniquement lorsque le disque ou le dossier est définitivement supprimé (FileTomb revérifie en temps réel sous verrou l’absence sur disque avant de retirer la fiche).
- **Barre de statistiques du cimetière, limite de capacité, pagination et bilan mensuel** : la barre de statistiques de Graveyard sépare les indicateurs des boutons d’action pour rester lisible en fenêtre étroite, prend en charge le tri côté serveur et le bouton « Charger plus » (Load more) au-delà des 200 premières tombes, et donne accès au **Monthly Review** ainsi qu’à la carte **Space Freed** 100 % locaux, sans réseau et sans noms de fichiers ni chemins (export SVG/PNG ou copie texte). Dans Settings → Cleanup & policies, vous pouvez définir une limite de capacité du cimetière (préréglages ou taille personnalisée) ; baisser la limite affiche d’abord l’aperçu des tombes supprimées avant confirmation. Quand une limite est active, Graveyard affiche une barre d’occupation et tout élément seul supérieur à la limite reste en place dans For you pour que vous puissiez le supprimer définitivement, le prolonger, arrêter le suivi ou relever la limite.
- **Cartes agrégées par règle et approbation groupée (« Approve all »)** : les dossiers et répertoires vides expirés d’une même règle se regroupent en une carte par règle (dépliable jusqu’à 200 entrées avec bouton « Conserver » unitaire), et lorsqu’au moins deux propositions approuvables attendent dans For you → Proposals (y compris les enterrements de dossiers expirés, hors dépassements de quota et conteneurs indisponibles), un bouton « Approve all » apparaît à droite de l’en-tête : une confirmation précise le nombre exact d’éléments de l’instantané et combien de dossiers expirés partiront aussitôt au cimetière (récupérables pendant la rétention), vérifie chaque élément avec les mêmes contrôles de sécurité et résume d’éventuels échecs partiels sans annuler les réussites.
- **Conteneurs et gestion de confiance `.obitrules`** : si Docker ou Podman ne tourne pas, le bouton d’approbation d’une proposition de conteneur correspondante est désactivé et la carte en indique la raison. Approuvez-la une fois le moteur démarré. La confiance accordée à un fichier `.obitrules` approuve exactement la version affichée dans la fenêtre ; si un fichier `.obitrules` approuvé a été supprimé du disque (« File removed »), cliquez sur **Remove record** pour nettoyer l’ancien enregistrement en toute sécurité et synchroniser aussitôt les compteurs de la zone de notification et de For you.
- **Résurrection et quatre langues d’interface** : après une résurrection, la notification permet d’ouvrir le dossier cible dans l’Explorateur. La fenêtre, la zone de notification et le menu contextuel prennent en charge English (`en`), 简体中文 (`zh-CN`), 繁體中文 (`zh-TW`) et 日本語 (`ja`) selon `[ui] language` dans `config.toml` (`auto` suit la langue du système), modifiable aussi dans Settings → General.
- La fenêtre est réservée à x64 et nécessite le runtime WebView2, intégré à Windows 11 et présent sur la plupart des PC sous Windows 10.

### Mises à jour

Pour installer une version stable plus récente, ouvrez Settings → About. FileTomb ferme la fenêtre et le programme de la zone de notification, effectue la mise à jour par le canal d’installation d’origine (installeur graphique `.exe`, Scoop, WinGet ou script), puis tente de rétablir l’icône et de rouvrir la fenêtre. La même page indique les échecs et le chemin des journaux.

Une copie que vous avez extraite vous-même se met aussi à jour sur place ; son bouton affiche « Download and restart to update ». FileTomb télécharge la version depuis GitHub (depuis le miroir de Chine continentale si GitHub ne répond pas en dix secondes), vérifie son empreinte SHA-256, puis seulement ferme la fenêtre et remplace les programmes propres à FileTomb dans ce dossier (`obit`, `obitd`, `obit-gui` et `filetomb-shell.dll`). Les autres fichiers du dossier ne sont pas touchés, ni PATH ni le menu Démarrer. Les anciens programmes restent un jour dans un dossier masqué `.obituary-update-…` au même endroit, puis vont au cimetière, où ils peuvent encore être ressuscités ; si une étape échoue, y compris un nouveau `obit` qui ne démarre pas, la version précédente est remise en place. Il faut une version stable (pas une version de développement), tous les programmes de la version présents dans le dossier comme fichiers ordinaires, et un dossier où l’utilisateur actuel peut écrire sans droits d’administrateur. Si l’une de ces conditions manque, la page indique laquelle et vous pouvez toujours télécharger la nouvelle copie sur la page des versions. Dans un terminal, `obit update --apply` fait la même chose. « What changed » affiche les notes dans la langue de la fenêtre, en anglais s’il n’y a pas de traduction.

### Huit apparences

Choisissez une apparence dans Settings → General → Appearance. Le changement est immédiat et ne concerne que la fenêtre de cet ordinateur. L’apparence par défaut **Calendrier** propose un sélecteur de mode **Clair / Sombre / Système** à côté du bouton d’actualisation en haut (avec transition circulaire respectant `prefers-reduced-motion`) et un sélecteur à trois états dans Appearance ; les sept autres apparences gardent leur palette fixe.

| Apparence | Description |
|---|---|
| Calendrier | Une colonne par jour. Chaque fichier apparaît à sa date d’enterrement ou de suppression définitive. Faites-le glisser vers un autre jour pour prolonger sa durée de vie, ou cliquez sur l’en-tête d’un jour pour tout sélectionner et prolonger, enterrer, ressusciter ou supprimer définitivement par lot depuis la barre capsule en bas (avec confirmations distinctes). À partir de quatre entrées d’une même règle récursive dans une colonne, elles se replient en capsule de groupe (sélection groupée, actions par lot ou dépliage) avec plafonds d’affichage par colonne pour garder 500–1 000 éléments fluides. Faites glisser les bords de colonne pour ajuster leur largeur indépendamment (110–480 px, mémorisé par vue), double-cliquez sur une poignée pour réinitialiser une colonne, utilisez `Shift+glisser` pour redimensionner toutes les colonnes ensemble ou `Shift+double-clic` pour tout réinitialiser ; élargir une colonne affiche le nom complet, et les colonnes étroites conservent préfixe, extension et emojis ZWJ sans couper les premiers caractères CJK. |
| Une ligne | Une seule ligne de saisie, tout au clavier : cherchez un fichier et appuyez sur Entrée pour le ressusciter ou prolonger sa durée de vie. |
| Tunnel | Le temps est représenté par un tunnel en 3D : plus le fichier est proche, plus son échéance est imminente. Faites défiler pour parcourir les dates. |
| Veille | Fond sombre avec une lampe par fichier. Plus elle est faible, plus l’échéance est proche. |
| Avis | Une page de nécrologie en colonnes avec une police à empattements ; un tampon apparaît à la résurrection. |
| Horizon | Les fichiers suivis sont au-dessus du sol, le cimetière en dessous. |
| Mica | L’aspect natif de Windows 11 avec une barre latérale. |
| Nuit | Un thème sombre et discret avec une barre supérieure. |

## Menu contextuel

`obit init` installe par défaut le menu contextuel de l’Explorateur pour l’utilisateur courant uniquement. Faites un clic droit sur un fichier ou un dossier, puis choisissez « Add to FileTomb » :

- **1 jour / 7 jours / 30 jours** : l’élément est enterré à l’échéance ; vous pouvez l’utiliser normalement jusque-là.
- **Épargner (garder toujours / Spare)** : annule le compte à rebours en cours et protège le fichier contre le nettoyage automatique des règles de dossier.
- **Bury now (recoverable)** : l’élément part immédiatement au cimetière et reste récupérable pendant le délai de conservation (sept jours par défaut).

Vous pouvez ajouter plusieurs fichiers en une fois. Une notification indique le nombre d’ajouts réussis, la date d’enterrement et le nombre d’échecs. Sous Windows 11 avec le mode développeur activé, `obit init` enregistre l’entrée « FileTomb » directement au premier niveau du menu contextuel sans droits d’administrateur (pour les éléments sélectionnés comme pour l’arrière-plan d’un dossier, tout en supprimant automatiquement les doublons du menu classique). Si le mode développeur est désactivé, FileTomb bascule automatiquement vers le menu classique (« Afficher plus d’options » ou Maj+clic droit), et les Paramètres proposent un raccourci direct vers les options pour développeurs de Windows pour l’activer puis actualiser le menu. `obit init --dry-run` liste les entrées et leurs commandes ; `obit doctor` vérifie l’installation.

Après une mise à niveau, si tous les libellés du menu de l’Explorateur sont dans une autre langue prise en charge, le menu reste utilisable. `obit doctor` le signale à titre informatif (JSON : `installation: label-language-mismatch`). `obit init --context-menu --yes` applique la langue actuelle de l’interface.

Dans Finder, ouvrez Actions rapides ; dans Nautilus, Scripts → FileTomb. Dolphin transmet la même cible pour une zone vide et pour un seul dossier sélectionné : aucune action FileTomb dans ces deux cas. Dans Dolphin, le sous-menu reste disponible pour un fichier ou une sélection multiple, et une règle de dossier nécessite au moins deux dossiers sélectionnés. Pour un seul dossier sélectionné, utilisez la ligne de commande ou Nautilus. Mettez à jour un menu existant avec `obit init --context-menu --yes`.

## Icônes et menus

`obit init` configure ces éléments par défaut. Chacun possède un réglage dans Settings → Integration → Icons and menus :

| Réglage | Effet |
|---|---|
| Icône de notification | Icône FileTomb dans la zone de notification. Le nettoyage continue même si elle est masquée. |
| Icône de la barre des tâches | Détermine si la fenêtre occupe une place dans la barre des tâches lorsqu’elle est ouverte. |
| Menu Démarrer | Entrée « FileTomb » dans Démarrer. |
| Raccourci du bureau | "FileTomb" sur le bureau |
| Menu contextuel | Entrée « Add to FileTomb » dans l’Explorateur. |

Si vous n’en voulez pas dès l’installation, ajoutez `obit init --no-context-menu` pour omettre le menu contextuel ou `--no-shortcuts` pour omettre les raccourcis du menu Démarrer et du Bureau. Les mêmes options valent à la désinstallation : `obit init --uninstall --no-shortcuts` laisse en place les raccourcis existants et retire le reste comme d’habitude, et `--no-context-menu` fait de même pour le menu contextuel.

Les dates d’enterrement affichées dans l’Explorateur sont expliquées dans [Règles de dossier](./folder-policies#dates-in-explorer).
