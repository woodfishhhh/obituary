# Conteneurs Docker et Podman, et volumes

Les conteneurs Docker et les conteneurs Podman autonomes démarrés dans une session d’agent peuvent également avoir une durée de vie.

```powershell
obit docker add web-1 3d       # register a container by name or ID; it expires in three days
obit docker list               # registered containers (--json works too)
obit resurrect <id>            # start a container that was stopped at expiry
```

## Fixer une durée de vie dès le lancement d’un conteneur

Les conteneurs temporaires restent souvent actifs parce qu’aucune échéance n’a été définie au démarrage. Comme `docker run -d` affiche l’ID complet sur la sortie standard, vous pouvez le transmettre aussitôt à `obit docker add` :

```powershell
# PowerShell
$cid = docker run -d --name tmp-redis redis:7
if ($LASTEXITCODE -eq 0) { obit docker add $cid 4h }
```

```bash
# Bash / zsh (no name required; pass the returned ID directly)
cid=$(docker run -d redis:7) && obit docker add "$cid" 4h
```

`obit docker add <name-or-id> <lifespan>` accepte un nom de conteneur, un ID court ou l’ID complet de 64 caractères, sans options `--at` ni `--note`. La commande affiche le numéro d’entrée et l’heure d’expiration (`#<id> docker:<name> (<12-char-id>)  expires <time>`). N’ajoutez pas `--rm` à `docker run` : Docker supprime un conteneur AutoRemove dès son arrêt, et `obit docker add` refuse donc de l’enregistrer. Avant expiration, utilisez le numéro affiché par `obit docker list` ou `obit list` avec `obit extend <id> <lifespan>` ou `obit spare <id>`.

## Consulter et ressusciter les conteneurs arrêtés pendant la conservation

Une fois arrivé à expiration et arrêté par `docker stop`, un conteneur quitte `obit docker list` (qui n’affiche que les conteneurs suivis encore actifs) et rejoint le cimetière pour `[graveyard] retention_days` (7 jours par défaut). Utilisez ces commandes pour inspecter ou relancer les conteneurs arrêtés pendant cette période :

```powershell
obit graveyard                 # list all restorable burials; containers show as docker:<name> (<12-char-id>) with purge countdown
obit graveyard --json          # machine-readable output; filter burials where kind == "container"
obit stats                     # total graveyard count and the next purge time
obit resurrect <id>            # start the stopped container by its numeric graveyard ID and stop tracking it
```

Les conteneurs enregistrés manuellement avec `obit docker add` ne sont liés à aucun répertoire de projet et n’apparaissent donc pas dans `obit graveyard --here` ; seuls les conteneurs enregistrés automatiquement ou approuvés via une proposition de projet correspondent à `--here`. Sur le bureau, le menu de la zone de notification indique le nombre d’entrées au cimetière ainsi que les 10 derniers enterrements (un clic suffit pour en ressusciter un), et la page Cimetière de la fenêtre permet de filtrer par nom, de consulter le compte à rebours et de ressusciter la sélection. Le processus d’arrière-plan n’envoie pas de notification système proactive à l’arrêt d’un conteneur ni à l’approche de sa suppression définitive ; vérifiez `obit graveyard` ou la page Cimetière lorsque vous souhaitez passer en revue les conteneurs arrêtés avant la fin du délai.

## Attribuer une durée à un volume ou l’enterrer immédiatement

Les volumes ne sont jamais enregistrés automatiquement. FileTomb ne traite que ceux que vous enregistrez ou enterrez explicitement et ne supprime ni les images ni les réseaux.

Avec `obit mark --docker-volume cache 3d` (ou `add`), le volume `cache` sera enterré dans trois jours. Pour l’enterrer maintenant, utilisez `obit bury --docker-volume -- cache`.

Docker doit être en mode conteneurs Linux. Seuls les volumes locaux utilisant le pilote `local` sans options supplémentaires sont pris en charge. Au premier usage, Docker télécharge une image Debian de version fixe si elle n’est pas déjà présente.

Prévoyez assez de place au cimetière pour une archive complète. Le volume n’est supprimé qu’après archivage et vérification. Si un conteneur, même arrêté, référence le volume, ou si son chemin recoupe un montage de type bind, il reste intact.

`obit resurrect <id>` recrée le volume sous son nom d’origine avec le label permanent `io.obituary.restore`. Si ce nom existe déjà, le volume n’est pas écrasé, même vide.

Les événements Docker sont vérifiés avant et après la suppression. Si celle-ci ne peut pas être confirmée, gardez l’archive vérifiée et consultez `obit doctor` ; ne considérez pas le volume comme enterré. Chaque avertissement `docker-volume-recovery` signale une entrée à vérifier. Suivez les indications pour examiner le volume sur le démon Docker d’origine. Ni `obit resurrect` ni `obit purge` ne prennent en charge une archive non inscrite au registre.

La protection reconnaît `docker volume rm`, `docker volume remove`, `docker volume prune`, `docker compose down -v` (ou `--volumes`) et `docker system prune --volumes`. Elle ne propose `obit bury --docker-volume` que pour un simple `docker volume rm` avec des noms explicites.

## À l’expiration, le conteneur s’arrête

- Après `docker stop`, le conteneur et sa couche accessible en écriture sont conservés. `obit resurrect <id>` lance `docker start`, puis met fin au suivi de sa durée de vie.
- Le conteneur n’est supprimé avec `docker rm` qu’après le délai de conservation (`[graveyard] retention_days`, 7 jours par défaut). Les options `-v` et `-f` ne sont jamais utilisées.
- Si vous démarrez le conteneur pendant la période de conservation, FileTomb le conserve et cesse de le suivre, même si vous l’arrêtez de nouveau. Les anciennes versions n’enregistraient pas l’heure de démarrage : ces conteneurs ne sont pas supprimés et restent récupérables avec `obit resurrect <id>`.
- Pour les conteneurs, `obit purge` et `--all` respectent également le délai de conservation. Le mode corbeille ne s’applique pas : les conteneurs sont d’abord arrêtés, puis supprimés après ce délai.

## Identification par l’ID complet

- Le nom ne sert qu’à l’affichage. Avant tout arrêt, démarrage ou retrait, FileTomb vérifie à nouveau l’ID complet et l’heure de création. Si l’un des deux ne correspond pas à l’enregistrement, il ne fait rien.
- FileTomb enregistre le contexte Docker et le démon dont dépend le conteneur. Il n’agit que sur ce démon : changer de `docker context` ne redirige pas ses opérations.
- Si vous supprimez un conteneur en dehors de FileTomb, la suppression externe est consignée et l’entrée de suivi retirée.
- Docker supprime à l’arrêt les conteneurs lancés avec `--rm` (AutoRemove). FileTomb refuse donc de les enregistrer.

## Enregistrement automatique des conteneurs d’une session

Par défaut, l’enregistrement automatique est désactivé : FileTomb ne recherche pas de conteneurs. Vous pouvez en enregistrer un avec `obit docker add`. Si vous activez l’option, FileTomb recherche en arrière-plan, à la fin de chaque session, les conteneurs créés pendant celle-ci. Seuls sont retenus ceux dont le répertoire de travail Compose ou un montage de type bind se trouve dans le projet. Les autres ont pu être lancés ailleurs et ne sont pas touchés. Les conteneurs retenus reçoivent une durée de vie de trois jours ; vous en êtes informé après coup. Si vous annulez avec `obit spare <id>`, la session n’enregistre plus ce conteneur. Si la session s’est déroulée hors d’un projet Git (dans votre répertoire personnel, par exemple), ou si plusieurs sessions revendiquent le même conteneur, son origine est incertaine : une proposition attend votre accord. Avec `[proposals] mode = "ask"`, il y a également une proposition et le suivi ne commence qu’après `obit approve`.

Un conteneur fait l’objet d’une proposition au maximum. Les hooks n’appellent jamais Docker. Si Docker n’est pas installé ou ne tourne pas, cette étape est ignorée sans notification ; `obit doctor` en indique la raison. Tant que Docker est arrêté, les propositions concernant les conteneurs ne peuvent pas être approuvées. `obit proposals` et la page des décisions de la fenêtre le signalent. Vous pourrez les approuver une fois Docker démarré.

## Conteneurs Podman autonomes

Les conteneurs Podman autonomes (hors Pod) suivent le même cycle de vie (`kind: "podman-container"`) et coexistent avec les conteneurs et volumes Docker dans le registre v18 sans casser la rétrocompatibilité.

```bash
obit podman add web-1 3d       # register a standalone Podman container by name or ID
obit podman list               # list tracked standalone Podman containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

`obit podman add <name-or-id> <lifespan>` accepte un nom de conteneur, un ID court ou l’ID complet de 64 caractères, sans options `--at` ni `--note`. La commande affiche `#<id> podman:<name> (<12-char-id>)  expires <time>`. Avant expiration, utilisez le numéro du registre avec `obit extend <id> <lifespan>` ou `obit spare <id>`.

- **Conteneurs autonomes hors Pod uniquement** : les membres d’un Pod, les conteneurs infra, les conteneurs de service `kube play` et ceux lancés avec `--rm` (AutoRemove) sont refusés à l’enregistrement et ne sont jamais proposés. Les Pods, images, volumes, caches de build et VM Podman Machine restent intacts.
- **À l’expiration, arrêt vérifié par ID complet et moteur épinglé** : à l’échéance, FileTomb exécute `podman stop` en conservant la couche accessible en écriture, et le conteneur entre au cimetière (`kind == "podman-container"` dans `obit graveyard --json`) pour `[graveyard] retention_days` (7 jours par défaut). Pendant ce délai, `obit resurrect <id>` le redémarre et arrête le suivi ; si vous le redémarrez vous-même, FileTomb le conserve et cesse de le suivre. Ce n’est qu’après la conservation qu’FileTomb exécute `podman rm` (sans `-v` ni `-f`). Le mode corbeille ne s’applique pas aux conteneurs. Chaque opération vérifie à nouveau l’ID complet de 64 caractères, la date de création ainsi que le moteur et le stockage Podman enregistrés (stockage local rootless/rootful ou connexion nommée Podman Machine par défaut sur Windows/macOS).
- **Découverte automatique et diagnostic** : lorsque l’enregistrement automatique est activé, la fin de session repère en arrière-plan les conteneurs Podman autonomes créés pendant la session via le répertoire de travail Compose (`com.docker.compose.project.working_dir` ou `io.podman.compose.working_dir`) ou un montage bind dans le projet (durée de vie de 3 jours, mêmes règles de proposition et d’approbation que Docker). Si Podman n’est pas installé ou reste indisponible, cette étape est ignorée discrètement et `obit doctor` signale `podman` en `INFO` (et vérifie `podman-targets` dès qu’il existe des entrées). Les propositions Podman ne peuvent être approuvées qu’une fois Podman démarré.

## Conteneurs nerdctl autonomes

Avec containerd ou Rancher Desktop, les conteneurs `nerdctl` autonomes (hors Compose et Kubernetes) suivent le même cycle de durée de vie (`kind: "nerdctl-container"`) :

```bash
obit nerdctl add web-1 3d      # enregistrer un conteneur nerdctl autonome par nom ou ID
obit nerdctl list              # lister les conteneurs nerdctl suivis (--json pris en charge)
obit resurrect <id>            # redémarrer un conteneur arrêté pendant la rétention
```

- **Conteneurs autonomes uniquement.** Les conteneurs Kubernetes (espace de noms `k8s.io`), Compose, de service ou lancés avec `--rm` (AutoRemove) sont refusés à l’enregistrement ; les volumes et les images restent intacts.
- **Expirer signifie arrêter, vérifié par ID complet et espace de noms.** À l’échéance, FileTomb arrête le conteneur en conservant sa couche inscriptible puis le place au cimetière pendant `[graveyard] retention_days` (7 jours par défaut). Pendant la rétention, `obit resurrect <id>` le redémarre ; après la rétention, la purge supprime le conteneur arrêté sans toucher aux volumes ni aux images. Chaque opération revérifie l’ID immuable sur 64 caractères, l’espace de noms et l’heure de création.
