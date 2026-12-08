# L'API

*[English](../en/api.md) · Français* · [Index de la documentation](README.md)

L'interface est un client d'une API JSON que tout programme local peut utiliser. Le serveur ne
répond qu'aux noms de la boucle locale et à l'hôte de `SIZER_ADDR`, et les requêtes `POST` doivent
porter `Content-Type: application/json` (un corps de requête fait 1 Mio au plus). Une requête pour
un autre hôte reçoit 421, un `POST` sans ce type de contenu 415, un corps qui n'est pas du JSON
valide 400. Chaque texte d'une réponse vient aussi comme message avec un code stable et ses valeurs,
pour qu'un appelant puisse le rédiger dans sa langue.

## Points d'entrée

| Point d'entrée | Effet |
| --- | --- |
| `GET /api/defaults` | Le formulaire d'ouverture (`request`), le catalogue (`providers`), les fournisseurs que ce serveur tarife en direct (`live_prices`), les dates des prix et tarifs de référence (`prices_as_of`, `shadow_as_of`, `rates_as_of`), la région et les conditions des prix de référence (`prices_region`, `prices_terms`), les seuils du modèle (`thresholds` : `tight` 0,85, `tolerance` 1e-12, `min_per_rack` 2, `best_per_rack` 3) et la `version` du serveur. |
| `POST /api/plan` | Dimensionne le formulaire entier en une requête et répond par le plan. |
| `POST /api/refresh` | `{"provider","region","instance"}` : oublie un prix live en cache pour que le prochain plan le recherche à nouveau. Répond 204. |
| `GET /health` | `{"status":"ok","pid":…,"version":…,"slot":…}`. |

## La requête

Un champ absent garde la valeur du formulaire d'ouverture (`GET /api/defaults`). Les parts se
donnent en nombres de 0 à 1 (0,3 = 30 %).

```json
{
  "workload": {
    "object_size": 1024, "objects": 500000000, "reads_per_sec": 200000, "writes_per_sec": 40000,
    "reads_found": 1, "rf": 2, "engine": "device", "persist": false, "shadow": false,
    "index_on": "ram", "sindex_entries": 0, "sindex_on": "ram", "set_index": false,
    "memory_share": null, "device_share": null, "reads_from_device": null, "writes_to_device": null
  },
  "node": { "vcpu": 16, "ram_gib": 128, "storage_tb": 3.75, "iops": 200000 },
  "hypotheses": {
    "growth": 0.3, "index_bytes": 64, "record_overhead": 0, "write_overhead": 0, "compression": 1,
    "defrag_mult": 1.3, "cache_hit": 0, "storage_fill": 0.5, "ram_fill": 0.7,
    "os_reserve_gib": 5, "os_reserve_pct": 0.1, "io_target": 1, "ops_per_vcpu": 15000,
    "cpu_target": 0.6, "loss": "node", "sprig_fill": 0.5, "sprig_ram_bytes": 10,
    "sindex_entry_bytes": 14, "sindex_sparseness": 1.5
  },
  "network": {
    "mode": "az", "azs": 3, "rack_aware": true, "active_rack": false, "local_read": true,
    "client_placement": "distributed", "residual_read": 0.03,
    "regions": 2, "xdr_topology": "mesh", "xdr_compression": true, "compression_gain": 0.5,
    "replication_compression": false, "replication_compression_gain": 0.5,
    "rates": { "aws": 0.02, "gcp": 0.01, "azure": 0 },
    "region_rates": { "aws": 0.02, "gcp": 0.02, "azure": 0.02 }
  },
  "pricing": { "basis": "on_demand", "regions": { "aws": "eu-west-3", "gcp": "europe-west1", "azure": "francecentral" } },
  "auto": ["aws", "gcp", "azure"],
  "rows": [ { "id": "r1", "provider": "aws", "region": "eu-west-3", "instance": "i4i.2xlarge", "nodes": 6 } ],
  "draft": { "provider": "aws", "region": "eu-west-3", "instance": "i8g.4xlarge" }
}
```

- `workload.engine` : `device` ou `memory` ; `index_on`, `sindex_on` : `ram` ou `flash`.
- `workload.reads_found` : absent (`null`), chaque lecture trouve son enregistrement.
- `workload.memory_share`, `device_share`, `reads_from_device`, `writes_to_device` : absents
  (`null`), ils suivent le moteur ; voir [Le modèle de dimensionnement](sizing-model.md).
- `hypotheses.compression` : la part des octets des enregistrements qui est stockée après
  compression (1 : pas de compression ; 0,6 : 40 % économisés).
- `hypotheses.loss` : `none`, `node` ou `rack`.
- `network.mode` : `az` ou `region` ; `client_placement` : `distributed` ou `single` ;
  `xdr_topology` : `mesh` ou `hub`.
- Toute autre valeur de ces choix est lue, sans note, comme `device`, `ram`, `node`, `az`,
  `distributed` et `mesh`.
- `pricing.basis` : `on_demand` ou `commitment_1y` ; `pricing.regions` : la région de la
  recommandation de chaque fournisseur. Une base ou une région inconnue est remplacée par celle par
  défaut, avec une note.
- `auto` : les fournisseurs dont la configuration recommandée est listée.
- `rows` : les configurations à dimensionner, avec l'`id` que l'appelant leur donne.
- `draft` : une configuration à dimensionner avant son ajout (la ligne d'ajout de l'interface) ;
  facultatif.

## La réponse

La réponse à la requête ci-dessus, sur un serveur qui utilise les prix de référence
(`SIZER_OFFLINE=1`), abrégée là où `…` le montre :

```json
{
  "generic": {
    "nodes": 6, "binding": "cpu", "rounded": true,
    "demand": { "storage": 1331200000000, "ram": 83200000000, "cpu": 20.8, "iops": 293800, "tps": 312000, "data": 1331200000000, "index": 83200000000, "read_iops": 260000, "write_iops": 33800, "blocks_per_read": 1, … },
    "node": { "storage": 3750000000000, "ram": 137438953472, "cpu": 16, "iops": 200000 },
    "usable": { "storage": 1875000000000, "ram": 86586540687.36, "cpu": 9.6, "iops": 200000 },
    "need": { "storage": 2, "ram": 2, "cpu": 4, "iops": 3, "topology": 3 },
    "load": { "storage": …, "ram": …, "cpu": …, "iops": … }, "utilization": { … },
    "explain": "CPU drives the sizing: 312,000 transactions/s at the horizon (30% growth) need 20.8 vCPU at 15,000 per vCPU, 9.6 vCPU usable per node (60% CPU). …",
    "explain_messages": [ { "code": "explain.cpu", "text": "…", "args": { "resource": "cpu", "tps": 312000, "growth": 0.3, "demand": 20.8, "ops_per_vcpu": 15000, "usable": 9.6, "fill": 0.6 } }, … ],
    "checks": [], "check_messages": []
  },
  "layout": { "rf": 2, "azs": 3, "racks": 3, "per_rack": 0 },
  "workload": { … }, "hypotheses": { … }, "settings": { … }, "pricing": { … },
  "network": {
    "bytes_per_sec": { "write": …, "read": … }, "monthly_gb": 466452.48,
    "costs": { "aws": 9329.0496, "gcp": 4664.5248, "azure": 0 }, "clusters": 1,
    "note": "Rack-aware: each write ships one replica to 1 other rack(s), one per rack. …",
    "note_messages": [ { "code": "net.rack_aware", "text": "…", "args": { "cross_racks": 1 } }, … ],
    "warnings": null, "warning_messages": null
  },
  "rows": [
    {
      "id": "auto-aws", "auto": true, "provider": "aws", "region": { "id": "eu-west-3", "label": "eu-west-3 · Paris" },
      "instance": { "name": "i8g.xlarge", "family": "i8g", "arch": "arm64", "vcpu": 4, "ram_gib": 32, "drives": 1, "drive_gb": 937, "iops": 41250, "price_hour": 0.3432, "reserved_1y_hour": 0.2225, "reserved_via": "savings-plan", "regions": [ … ] },
      "nodes": 12,
      "fit": { "status": "ok", "checks": [ "Comfortable margin on storage, RAM, CPU and IOPS." ], "messages": [ { "code": "check.comfortable", "text": "…" } ], "load": { … }, "utilization": { … } },
      "price": { "hourly": 0.3432, "source": "reference", "basis": "on_demand" },
      "cost": { "compute": 3006.432, "shadow": 0, "network": 9329.0496, "total": 12335.4816, "clusters": 1 }
    },
    { "id": "auto-gcp", …, "dense": { "id": "auto-gcp/dense", … } },
    { "id": "auto-azure", … },
    { "id": "r1", "auto": false, …, "nodes": 6, "fit": { "status": "insufficient", … }, "alternative": { "id": "r1/alt", … } }
  ],
  "draft": { "provider": "aws", "region": "eu-west-3", "instance": "i8g.4xlarge", "nodes": 6, "status": "ok" },
  "pending": false,
  "notes": [], "note_messages": [],
  "clamps": []
}
```

- `generic` : l'estimation sur le nœud générique. `binding` vaut `storage`, `ram`, `cpu`, `iops`,
  `topology` ou `racks` ; `nodes` vaut 0 quand aucun nombre ne convient. `need` donne les nœuds que
  chaque ressource demande et `topology` le plancher de la disposition ; `rounded` dit que le nombre
  a été arrondi à un multiple des racks. `load` est la demande rapportée à ce que les nœuds restant
  après la perte planifiée offrent à leurs plafonds (1 : au plafond) ; `utilization` est la part de
  la capacité brute utilisée avec tous les nœuds en service.
- `workload`, `hypotheses`, `settings` et `pricing` reviennent normalisés. `settings` est le
  `network` de la requête, les options que leurs prérequis excluent éteintes ; `network` est le
  trafic estimé. `hypotheses.ram_fill` revient comme le plafond que la demande appelle, plus bas que
  celui donné quand des enregistrements sont gardés en mémoire.
- `network.warnings` et `network.warning_messages` valent `null` quand il n'y a aucun avertissement.
- `rows` : les recommandations listées (`auto`, d'ids `auto-<fournisseur>`) viennent d'abord, dans
  l'ordre des fournisseurs, puis les configurations envoyées, dans l'ordre d'envoi. Les `nodes`
  d'une configuration envoyée sont gardés entre 1 et 10 000, sans entrée dans `clamps`.
- `rows[].shadow`, `alternative` et `dense` ne sont présents que lorsqu'ils s'appliquent. `shadow`
  décrit les volumes shadow d'un nœud : `type`, `label`, `gib_month`, `iops`, `mbps`, `volumes`,
  `gib`, `hourly` et `as_of`. `alternative` et `dense` sont des lignes aussi, d'ids `<id>/alt` et
  `<id>/dense`.
- `price.source` : `live`, `reference` ou `pending` (un prix live est en cours de recherche :
  `pending` en tête de réponse dit de redemander sous peu).
- `draft` : le type de la ligne d'ajout dimensionné, au plus petit nombre de nœuds qui tient
  confortablement ou, à défaut, qui tient ; `nodes` vaut 0 et `status` `insufficient` quand aucun
  nombre ne tient. Absent quand le type est inconnu ou non offert dans la région.
- `clamps` : chaque saisie ramenée dans ses bornes, `{"field","given","used","note"}`.

## Messages et codes

`generic.explain_messages`, `generic.check_messages`, `rows[].fit.messages`, `note_messages`,
`network.note_messages` (les phrases de la note réseau, que `note` joint par des espaces) et
`network.warning_messages` portent les mêmes textes que `explain`, `checks`, `notes`, `note` et
`warnings`, sous la forme `{code, text, args, parts}` : `code` est stable, `text` est l'anglais,
`args` les valeurs citées (nombres et chaînes) et `parts` les éléments que la phrase liste. Un code
ne change jamais de sens ; un texte nouveau reçoit un code nouveau. La liste fermée des codes, de
leurs arguments et de leur anglais est consignée dans les décisions T22 et T32 (les codes réseau `net.*` et `warn.*`) de
[`decisions.md`](../decisions.md), et un test la tient complète. Aerospike Wellness rédige les codes
de T22 en français et en anglais ; l'interface rédige chaque code en français depuis
`static/i18n/fr.json`.

Les natures des arguments : une `resource` (`storage`, `ram`, `cpu`, `iops`) ; une quantité de cette
ressource (`demand`, `needed`, `usable` : octets, vCPU ou IOPS) ; `bytes` ; des nombres (`count`,
`tps`, `rf`, `nodes`, `racks`, `cross_racks`, `extra`, `regions`, `one_in`, …) ; des parts, 1 pour
100 % (`growth`, `fill`, `load`, `os_reserve_pct`, `share`, `hit`, `stored`, `gain` ; `found` au
dixième) ; `os_reserve_gib` ; des noms écrits tels quels (`provider`, `region`, `region_label`,
`default_region`, `default_region_label`, `instance`, `basis`).

## Préremplir le formulaire par l'URL

`GET /?<chemin>=<valeur>…` pose n'importe quel champ du formulaire, un paramètre par champ nommé par
son chemin dans la requête : `workload.objects=4e9`, `workload.index_on=flash`,
`hypotheses.growth=0.2`, `network.azs=3`, `pricing.basis=commitment_1y`,
`pricing.regions.aws=us-east-1`. Les booléens prennent `1`/`true`. `source` nomme l'origine des
valeurs ; `back` renvoie à cette page quand c'est une URL `http://` d'un service local (toute
adresse de boucle locale ou `localhost`). Une valeur hors des choix d'un groupe de boutons reçoit
son propre bouton ; une valeur hors de ses bornes est dimensionnée à la borne, avec un bandeau.

## Exemple

```bash
curl -s -H 'Content-Type: application/json' -d '{"workload":{"objects":4e9,"rf":3},"auto":["aws"]}' http://127.0.0.1:7310/api/plan
```
