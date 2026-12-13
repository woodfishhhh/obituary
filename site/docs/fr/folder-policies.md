# Règles de dossier

Une règle de dossier attribue une durée de vie à chaque élément qui y arrive. Le dossier Téléchargements en est un exemple courant :

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (adds --clean-empty-dirs for safe leaf empty-folder cleanup)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

Sous macOS et Linux, après approbation, chaque élément directement présent dans le dossier a sa propre durée de vie, calculée par défaut à partir de sa première détection. Le dossier surveillé reste protégé. Les sous-dossiers expirés donnent uniquement lieu à une proposition et les fichiers de téléchargement temporaires sont ignorés.

Par défaut, un fichier ordinaire doit rester inchangé dix minutes après expiration. Si sa taille ou sa date de modification change ou si le fichier est ouvert, le délai repart de zéro. Windows bloque les écritures pendant le déplacement. Sous macOS et Linux, un processus peut ouvrir le fichier entre la vérification et le renommage.

Le mode automatique doit pouvoir examiner tous les processus du propriétaire du fichier. Il ne peut ignorer les processus inaccessibles d’autres utilisateurs, y compris root, que si le fichier vous appartient et que ni le groupe ni les autres ne peuvent y écrire. Choisissez `propose` pour examiner chaque fichier. L’approbation accepte les lacunes de la liste des processus. Un fichier ouvert reste en place et le motif est affiché.

Pour approuver chaque fichier, réglez `file_expiry = "propose"` dans `[watch]`. Consultez les propositions avec `obit proposals` et approuvez avec `obit approve <ID>`. Les sous-dossiers expirés donnent toujours lieu à une proposition et restent en place même après approbation sous macOS et Linux.

```sh
obit watch "$HOME/Downloads" 2w
```

## Conditions d’application

- **La règle doit être approuvée.** `obit watch` crée une proposition. La règle prend effet une fois que vous l’avez approuvée avec `obit approve` ou sur la page « Pour vous » de la petite fenêtre.
- **Le fichier doit être resté intact dix minutes.** Il n’est enterré que si sa durée de vie a expiré et s’il n’a pas été modifié au cours des dix dernières minutes.
- **Chaque sous-dossier fait l’objet d’une proposition distincte.** À son expiration, une proposition est créée. Il n’est enterré qu’après votre accord.
- **Une modification de durée ne s’applique par défaut qu’aux nouveaux fichiers (recalcul des éléments existants en option).** Changer la durée ou la base d’âge d’une règle de dossier laisse intactes les dates déjà fixées. Pour recalculer aussi les éléments actifs existants, cochez l’option dans les paramètres (si des échéances sont raccourcies, un aperçu chiffré et une confirmation sont demandés) ou ajoutez `--apply-existing` en ligne de commande (appliqué après approbation). Les durées modifiées manuellement ne sont jamais écrasées, les fichiers raccourcis conservent au moins 10 minutes de calme et les sous-dossiers restent soumis à approbation.
- **Protéger certains sous-dossiers (`--ignore-dir`).** Indiquez des chemins relatifs, des chemins absolus dans le dossier surveillé ou des motifs `.gitignore` (comme `deps`, `/top-only`, `android/ndk/deps`, `cache/*/deps`, `**/vendor` ; passez `""` pour vider), ou choisissez des sous-dossiers dans l’application sous « Protection & filters ». Les dossiers correspondants et tout leur contenu sont exclus de l’analyse et ne sont jamais enterrés par la règle, tandis que leurs dossiers parents s’explorent de façon transparente pour que les éléments frères expirent normalement. L’ajout est immédiat, la suppression demande confirmation, et un `obit bury` ou `obit mark` explicite reste possible.
- **Bureau/Captures, dossiers de réception d’apps, filtres et analyses asynchrones.** En plus de Téléchargements, Bureau (qui exempte automatiquement `.lnk`, `.url`, `.desktop`, `.appref-ms` et les métadonnées `desktop.ini`, `.DS_Store`, `Thumbs.db`) et Captures d’écran, l’application détecte en lecture seule les dossiers de réception fréquents (dossiers mensuels WeChat `FileStorage/File` et `xwechat_files/*/msg/file`, QQ `FileRecv`, captures `Captures`, Telegram Desktop, Feishu/Lark, en excluant strictement bases de discussion et configurations). Utilisez `--ignore-ext`, `--only-ext`, `--min-size` et `--max-size` pour filtrer extensions et tailles ; l’ajout d’une règle sur un grand dossier s’enregistre aussitôt et s’analyse en arrière-plan sans figer la fenêtre (annulation immédiate en cas de suppression).
- Retirer une règle de dossier annule les durées de vie qu’elle a enregistrées.

## Critère d’âge et portée d’analyse

- **Suivi par entrées directes (unités de premier niveau)** : Par défaut, une règle de dossier enregistre et décompte séparément chaque fichier ou sous-dossier direct contenu dans le dossier surveillé (`--scope top-level`). Seuls les dossiers parents situés au-dessus d’un sous-dossier protégé (`--ignore-dir`) s’explorent de manière transparente afin que les éléments frères continuent d’expirer normalement.
- **Mode récursif optionnel et nettoyage sûr des dossiers vides (`--scope recursive` / `--clean-empty-dirs`)** : Pour suivre individuellement les fichiers imbriqués, passez `--scope recursive` (ou sélectionnez Sous-dossiers récursifs dans Settings → Cleanup & policies), avec `--max-depth` (1–8, 8 par défaut) et `--max-items` (1–1000, 500 par défaut). Au-delà du plafond, une fenêtre glissante traite d’abord les fichiers les plus anciennement modifiés et intègre les suivants au fur et à mesure des enterrements ; l’analyse ignore strictement les dépôts `.git` et worktrees imbriqués (si la racine de la règle elle-même se trouve dans un dépôt Git, seuls `.git` et les fichiers suivis par Git sont ignorés), liens symboliques/jonctions/points d’analyse, autres règles et cimetières. Par défaut seuls les fichiers sont gérés ; avec `--clean-empty-dirs` (ou l’option dédiée dans les réglages), seuls les **sous-dossiers feuilles vides** (sans sous-dossier, sans `desktop.ini` d’icône personnalisée et sans fichier réel, n’autorisant que `.DS_Store` / `Thumbs.db` à lien unique et ≤ 1 Mio) sont suivis à partir de `EmptySince` (premier instant continu où ils sont observés vides), regroupés dans une carte d’approbation par règle, retirés automatiquement s’ils reçoivent de nouveaux fichiers avant validation et traités de bas en haut un niveau par cycle. Changer de portée, activer le nettoyage de dossiers vides ou relever les limites exige confirmation ; les fonctions récursives sauvegardent le registre avant de le passer en v20 (les utilisateurs non récursifs restent en v18/v19).
- **Différence entre `first-seen` et `modified`** : Le mode par défaut `first-seen` (depuis la première détection) lance le compte à rebours dès que FileTomb repère l’élément ; **les modifications ultérieures d’un fichier ou du contenu d’un sous-dossier ne prolongent pas l’échéance** (les fichiers ordinaires attendent tout de même 10 minutes d’inactivité après expiration avant d’être enterrés, et les sous-dossiers expirés attendent votre accord). Si vous souhaitez que les dossiers actifs souvent modifiés soient automatiquement prolongés, choisissez `modified` (depuis la dernière modification, ou `--age modified` en ligne de commande).
- **Résurrection sûre multiplateforme** : Les enterrements issus de règles récursives reconstruisent en toute sécurité les dossiers parents supprimés sous Windows, macOS et Linux. Les enregistrements non récursifs conservent intacte la vérification stricte des inodes d’origine sur toute la chaîne, tandis que les enregistrements récursifs portant une ancre vérifiée (`WatchRootID`) reconstruisent les parents manquants via `openat`/`mkdirat` et contrôle de même volume uniquement si la racine est intacte, qu’aucun ancêtre manquant n’était un lien symbolique, que la profondeur est ≤ 8 et que Guard l’autorise, en revérifiant juste avant le renommage atomique. La résurrection par lot restaure les dossiers avant les fichiers, et la restauration d’un dossier surveillé purement vide sur un dossier ordinaire existant le réutilise et purge proprement la tombe vide (les dossiers contenant des fichiers réels ou `desktop.ini` gardent la protection `(resurrected)`).

## Pourquoi il n’existe pas de mode selon le dernier accès (`atime`) ? {#why-not-atime}

La sécurité passe avant tout : FileTomb choisit délibérément de ne pas proposer un décompte basé sur l’heure du dernier accès du système de fichiers (`atime`) :

- **Windows désactive par défaut la mise à jour de l’heure d’accès** : Sur les volumes NTFS de grande taille, Windows 10 et 11 désactivent `LastAccessTime` par défaut ; des dépendances ou fichiers utilisés chaque jour peuvent donc conserver leur date de téléchargement vieille de plusieurs mois et être signalés à tort pour nettoyage.
- **Les autres systèmes et analyses d’arrière-plan faussent `atime`** : Les options de montage Linux courantes (`relatime` / `noatime`) et les mises à jour différées d’APFS sur macOS n’actualisent pas l’heure à chaque lecture, tandis que les antivirus, indexeurs système et aperçus de vignettes peuvent modifier `atime` à votre insu.
- **Alternative plus sûre** : Pour les caches ou dossiers de dépendances (Gradle, Maven, npm, etc.), associez `modified` aux sous-dossiers protégés (`--ignore-dir`) afin d’exempter les dépendances essentielles, et confiez le nettoyage interne fin à l’outil de compilation lui-même.

## Dates dans l’Explorateur de fichiers {#dates-in-explorer}

Dans Téléchargements, sur le Bureau et dans les dossiers soumis à une règle, l’Explorateur affiche les éléments suivis sous la forme « name (11-13 burial) ». Le nom réel du fichier ne change pas. Le libellé suit la langue de FileTomb : si l’interface est en chinois simplifié, il prend la forme « name（11-13 下葬） » ; sinon, il reste en anglais.

- Les dates proviennent du fichier caché `desktop.ini` du dossier.
- Dans la section `[explorer]` de `config.toml`, utilisez `enabled = false` pour masquer les dates ou `everywhere = true` pour les afficher partout.
- La suppression d’une règle de dossier, l’élagage des sous-dossiers ignorés (`--ignore-dir`) ou le refus d’une proposition liée efface immédiatement les indications `desktop.ini` de l’Explorateur, les attributs lecture seule et les étiquettes Finder/Dolphin sans attendre le prochain cycle en arrière-plan.
- **Étiquettes désactivées pour les règles récursives** : Pour éviter les tempêtes d’écriture `desktop.ini` / xattr dans les arborescences profondes et empêcher un `desktop.ini` généré par FileTomb de bloquer la détection des dossiers vides, `--scope recursive` désactive les étiquettes Explorateur, Finder et Dolphin (et nettoie les anciennes lors du passage en récursif) ; consultez les dates dans le Calendrier, `obit list` et `obit watch --list`.
- L’Explorateur met les vues des dossiers en cache. Après une prolongation, l’ancienne date peut rester affichée dans la même fenêtre pendant une minute au maximum.

Finder et Dolphin affichent la date d’enterrement dans une étiquette sans renommer le fichier. Prolonger la durée de vie actualise la date. L’arrêt du suivi et la désinstallation ne retirent que les étiquettes ajoutées par FileTomb. Dans Nautilus, consultez `obit list`.
