# Développement

*[English](../en/development.md) · Français* · [Index de la documentation](README.md)

## Organisation

| Chemin | Contenu |
| --- | --- |
| `cmd/sizer` | La commande : `serve`, `deploy`, `status`, `uninstall`, `version` |
| `internal/sizing` | Le modèle : demande, nombre de nœuds, adéquation, recommandation, messages à codes |
| `internal/network` | Trafic inter-AZ et XDR |
| `internal/plan` | La réponse de `POST /api/plan` : estimation générique, lignes, prix, notes, bornes |
| `internal/catalog` | Le catalogue d'instances (`catalog.json`), partagé avec Aerospike Wellness |
| `internal/pricing` | Prix live (liste de prix AWS, API Retail Prices d'Azure), cache, repli sur la référence |
| `internal/units` | Unités des textes : octets décimaux pour le stockage, binaires pour la mémoire |
| `internal/service` | Les deux exemplaires launchd, la relève et l'écoute partagée |
| `internal/config` | Les variables d'environnement |
| `internal/buildinfo` | La version inscrite dans le binaire à la construction |
| `internal/web` | Le serveur HTTP, `index.html` et les ressources embarquées (`static/app.js`, `static/app.css`, les dictionnaires `static/i18n/en.json` et `fr.json`, l'aide `static/help/en.html` et `fr.html`) |
| `docs/decisions.md` | Les décisions techniques ; à relire avant de changer le modèle, le catalogue ou l'API |

Bibliothèque standard de Go seulement ; le front est du HTML, CSS et JavaScript vanilla embarqué dans
le binaire (`//go:embed`), sans chaîne de construction. L'interface est en anglais ;
`static/i18n/fr.json` porte son français, que le sélecteur de l'en-tête active (décision T32).

## Vérifications

```bash
make ci
```

lance `gofmt`, `go vet`, `staticcheck`, les tests avec `-race` et le build. C'est la vérification qui
fait foi : il n'y a pas de CI GitHub. À lancer avant chaque push et chaque merge dans `main`.

Autres cibles : `make fmt`, `make lint`, `make test`, `make build`, `make run`, `make deploy`,
`make status`.

## Tests à connaître

- `internal/sizing` : le modèle, vecteur par vecteur ; `TestFlashIndexVectorsSharedWithWellness`
  tient les mêmes vecteurs all-flash que son jumeau chez Wellness ; `TestEveryCodeIsRecordedInT22OrT32`
  vérifie que les décisions T22 et T32 listent chaque code de message avec ses arguments.
- `internal/plan` : `TestEveryTextHasACode` s'assure que chaque texte d'une réponse vient avec son
  message et que chaque code est employé ; `TestEveryBoundedFieldHasALabel` que chaque champ borné
  par le serveur est nommé dans sa note comme la page le libelle ;
  `testdata/wellness-requests.jsonl` rejoue des requêtes
  que Wellness envoie.
- `internal/catalog` : `TestCatalogMatchesWellness` compare le catalogue à celui de Wellness quand
  son dépôt est à côté de celui-ci (`../aerospike-wellness`, ou `WELLNESS_CATALOG`) ; sauté sinon.
- `internal/web` : la page, ses ressources, l'API ; `TestFormBoundsAreTheServers` vérifie que chaque
  borne du formulaire est celle du serveur, hormis les planchers que le formulaire ajoute (un
  enregistrement a des octets, un nœud générique a des ressources) ; `TestTranslationsAreComplete` vérifie que le
  dictionnaire français traduit chaque texte de la page, du script et des messages du serveur, et
  rien d'autre.
- `internal/service` : le gestionnaire launchd avec un faux `launchctl`.

## Conventions partagées avec Aerospike Wellness

Pour un même gabarit de nœud et les mêmes hypothèses, les deux outils donnent le même nombre de
nœuds. Les conventions (valeurs par défaut, bornes, croissance, planchers, perte, IO en blocs de
4 Kio, sprigs all-flash, catalogue, règle de recommandation, shadow drives, nœuds par rack, codes
des messages) sont listées dans `CLAUDE.md` et dans les décisions des deux dépôts. Un changement de
convention se fait dans les deux outils et se consigne dans les deux `decisions.md`.

## Workflow

Une branche par changement depuis `main` à jour (`feat/…`, `fix/…`, `refactor/…`, `chore/…`,
`docs/…`), commits Conventional Commits, `make ci` vert avant chaque push et avant le merge `--no-ff`
dans `main`, puis `make deploy`. Toute décision qui change le modèle, le catalogue, l'API ou
l'interface se consigne dans `docs/decisions.md`.

## Comment faire

- **Ajouter un type d'instance** : l'ajouter à `internal/catalog/catalog.json` avec ses régions et
  ses prix de référence, et au catalogue de Wellness de même (le test de parité les compare). Les
  IOPS de planification sont la moitié des IOPS d'écriture aléatoire publiées.
- **Ajouter une hypothèse ou un champ de charge** : l'ajouter aux types de la requête dans
  `internal/sizing`, sa valeur par défaut et ses bornes (`Bounded`), au formulaire dans `index.html`
  avec les mêmes bornes (`data-path`, `data-scale`) et son français (`data-i18n`), son libellé dans
  `internal/plan/clamps.go` (`TestEveryBoundedFieldHasALabel`), son français sous `field.<chemin>`
  dans `static/i18n/fr.json`, avec son unité dans `CLAMP_UNITS` de `static/app.js` quand il en a
  une, et consigner la décision.
- **Ajouter un texte à une réponse** : lui donner un code dans `internal/sizing/message.go`
  (arguments et anglais ; un nom d'argument nouveau reçoit sa nature dans `argKinds`, et dans
  `KINDS` de `static/app.js`), le lister dans la décision T22 (T32 pour le réseau), le faire employer par
  un scénario de `TestEveryTextHasACode`, ajouter son français sous `msg.<code>` dans
  `static/i18n/fr.json`, et sa rédaction chez Wellness.
- **Ajouter un texte à la page** : l'anglais dans `index.html`, sur un élément portant
  `data-i18n="clé"` (`data-i18n-title`, `data-i18n-aria-label` pour un attribut) et aucun contrôle,
  et son français sous la clé dans `static/i18n/fr.json`, avec les mêmes balises.
- **Ajouter un texte que le script compose** : `t("clé", {valeurs})` dans `static/app.js`,
  l'anglais dans `static/i18n/en.json` et le français dans `fr.json`, avec les mêmes `{valeurs}` ;
  les nombres passent par `count`, `pct`, `si`, `iec` ou `usd`, qui suivent la langue.
- **Changer l'aide** : `static/help/en.html` et `fr.html`, une `<section data-section>` par panneau
  de l'écran, les mêmes sections dans les deux langues (`TestHelpDescribesEveryPanel`).
- **Changer les ressources** : `static/app.js` et `static/app.css` sont servis avec un paramètre de
  cache dérivé de leur contenu ; rien à incrémenter.
