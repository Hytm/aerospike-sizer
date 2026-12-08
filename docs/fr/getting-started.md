# Démarrage

*[English](../en/getting-started.md) · Français* · [Index de la documentation](README.md)

## Prérequis

- Go 1.27 pour construire. La bibliothèque standard de Go est la seule dépendance du binaire ;
  `staticcheck` est un outil Go du module, récupéré par `make lint`.
- macOS pour le service en arrière-plan : `sizer deploy`, `status` et `uninstall` pilotent launchd.
  Le serveur lui-même (`sizer serve`) est du Go ordinaire et tourne partout où Go le construit.

## Construire et lancer

```bash
make build
```

construit `bin/sizer`. La version embarquée dans le binaire est celle de `git describe` (ou `dev`).

```bash
make run
```

construit et lance le serveur au premier plan sur <http://127.0.0.1:7311> (`DEV_ADDR`). Un serveur
lancé ainsi ne prend jamais le trafic du service installé, qui écoute sur un autre port.

## Installer le service

```bash
make deploy
```

construit le binaire et l'installe comme agent launchd de l'utilisateur, à l'écoute sur
<http://127.0.0.1:7310>. À relancer après chaque changement : la nouvelle version prend le relais
sans coupure (voir plus bas).

```bash
make status
```

affiche l'état des deux exemplaires. `./bin/sizer uninstall` arrête les deux exemplaires et retire
les agents ; les binaires et les journaux restent.

## Commandes

| Commande | Effet |
| --- | --- |
| `sizer serve [-slot a\|b]` | Lance l'interface web ; `-slot` nomme l'exemplaire launchd (posé par le plist) |
| `sizer deploy` | Installe ce binaire comme service launchd, avec relève sans coupure |
| `sizer status` | Affiche l'état des deux exemplaires launchd |
| `sizer uninstall` | Retire les agents launchd |
| `sizer version` | Affiche la version |

## Environnement

| Variable | Sens | Défaut |
| --- | --- | --- |
| `SIZER_ADDR` | Adresse d'écoute | `127.0.0.1:7310` |
| `SIZER_STATE` | État du service : une copie du binaire par exemplaire | `~/Library/Application Support/sizer` |
| `SIZER_OFFLINE` | `1` : prix de référence seulement, aucune recherche live (toute autre valeur est ignorée) | non défini |
| `SIZER_SHARED_PORTS` | `1` : `SO_REUSEPORT` sur l'écoute, posé par le plist launchd seulement | non défini |

`make deploy` transmet `SIZER_OFFLINE` au service quand la variable est définie dans
l'environnement.

## Fichiers

| Chemin | Contenu |
| --- | --- |
| `~/Library/Application Support/sizer/a/sizer`, `…/b/sizer` | Le binaire de chaque exemplaire |
| `~/Library/LaunchAgents/fr.sizer.app.a.plist`, `….b.plist` | Les agents launchd |
| `~/Library/Logs/sizer/` | Les journaux des exemplaires |

Rien d'autre n'est écrit : le sizer est un calculateur. Aucun scénario n'est enregistré, aucune
requête conservée.

## Relève sans coupure

Deux agents launchd, `fr.sizer.app.a` et `fr.sizer.app.b`, partagent le port ; un seul est en
service à la fois. `sizer deploy` installe le nouveau binaire dans l'exemplaire libre et le démarre
sur le même port (`SO_REUSEPORT`, activé par `SIZER_SHARED_PORTS=1` dans le plist). Dès que
`/health` répond depuis le nouvel exemplaire (son `slot`, sous un autre pid que celui de l'ancien),
l'ancien reçoit `SIGTERM`, n'accepte plus de connexion, finit ses requêtes en cours (20 secondes au
plus) et sort sans être relancé. Si le nouvel exemplaire ne répond pas sous 30 secondes, il est
retiré et l'ancien reste en service.

## Ce que le serveur expose

- `GET /` est l'interface ; `GET /static/…` ses ressources.
- `GET /health` répond `{"status":"ok","pid":…,"version":…,"slot":…}`.
- `GET /api/defaults`, `POST /api/plan` et `POST /api/refresh` sont l'API que l'interface utilise ;
  voir [L'API](api.md).

Le serveur ne répond qu'aux requêtes pour les noms de la boucle locale (`localhost`, `127.0.0.1`,
`::1`) et pour l'hôte de `SIZER_ADDR`, afin qu'une page d'un autre domaine dont l'enregistrement
DNS pointe sur 127.0.0.1 ne puisse pas atteindre l'API. L'API n'accepte que du JSON.
