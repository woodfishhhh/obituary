# Politique de signature du code

[SignPath.io](https://about.signpath.io/) fournit gratuitement le service de signature de code. Le certificat est fourni par la [SignPath Foundation](https://signpath.org/).

## Ce qui est signé

- Les exécutables `obit.exe`, `obitd.exe` et `obit-gui.exe` fournis dans les archives de distribution.
- Le workflow de publication de GitHub Actions ([`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)) compile automatiquement ces programmes, uniquement à partir des commits étiquetés de ce dépôt. Les scripts de compilation et la configuration de la CI se trouvent dans le même dépôt.
- Chaque demande de signature est approuvée manuellement par une personne habilitée, indiquée ci-dessous.
- Les propriétés du fichier, sous Détails, indiquent le nom du produit « FileTomb 文件墓碑 » et sa version.

## Signature ad-hoc macOS et vérification SHA-256

- Le DMG universel macOS (`FileTomb-<version>-darwin-universal.dmg`) et `FileTomb.app` utilisent actuellement une signature ad-hoc (`codesign --sign -`), sans certificat Apple Developer ID ni notarisation.
- Avant d’ouvrir ou de mettre à jour, téléchargez `checksums.txt` sur la même page de version et vérifiez l’empreinte SHA-256 du DMG avec `shasum -a 256 -c` ; la mise à jour atomique intégrée effectue la même vérification automatiquement.
- Au premier lancement, autorisez l’app via Réglages Système → Confidentialité et sécurité → Ouvrir quand même (voir le [guide bureau](desktop#premiere-ouverture-d-une-app-non-signee)). Comme le condensat CDHash d’une signature ad-hoc change à chaque version, macOS peut redemander la confirmation des permissions TCC sur les dossiers après une mise à jour.

## Rôles de l'équipe

| Rôle | Membres |
| --- | --- |
| Personnes qui intègrent et relisent les modifications | [woodfishhhh](https://github.com/woodfishhhh) |
| Personnes habilitées à approuver les signatures | [woodfishhhh](https://github.com/woodfishhhh) |

Un responsable du projet vérifie toute modification proposée par une personne extérieure à l’équipe avant de la fusionner. Tous les membres utilisent l’authentification multifacteur sur GitHub.

## Confidentialité

Les statistiques d’utilisation et la recherche automatique de mises à jour peuvent être désactivées séparément. Consultez la [politique de confidentialité](privacy).
