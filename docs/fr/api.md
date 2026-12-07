# L'API

*[English](../en/api.md) · Français* · [Index de la documentation](README.md)

L'interface est un client d'une API JSON que tout programme local peut utiliser. Le serveur ne
répond qu'aux noms de la boucle locale et à l'hôte de `SIZER_ADDR`, et les requêtes `POST` doivent
porter `Content-Type: application/json` (un corps de requête fait 1 Mio au plus). Chaque texte d'une
réponse vient aussi comme message avec un code stable et ses valeurs, pour qu'un appelant puisse le
rédiger dans sa langue.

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
- `workload.reads_found`, `memory_share`, `device_share`, `reads_from_device`, `writes_to_device` :
  absents (`null`), ils suivent le moteur ; voir [Le modèle de dimensionnement](sizing-model.md).
- `hypotheses.loss` : `none`, `node` ou `rack`.
- `network.mode` : `az` ou `region` ; `client_placement` : `distributed` ou `single` ;
  `xdr_topology` : `mesh` ou `hub`.
- `pricing.basis` : `on_demand` ou `commitment_1y` ; `pricing.regions` : la région de la
  recommandation de chaque fournisseur.
- `auto` : les fournisseurs dont la configuration recommandée est listée.
- `rows` : les configurations à dimensionner, avec l'`id` que l'appelant leur donne.
- `draft` : une configuration à dimensionner avant son ajout (la ligne d'ajout de l'interface) ;
  facultatif.

## La réponse

```json
{
  "generic": {
    "nodes": 26, "binding": "cpu",
    "demand": { "storage": …, "ram": …, "cpu": …, "iops": …, "data": …, "index": …, "tps": …, "sprigs_per_partition": …, "blocks_per_read": … },
    "node": { "storage": …, "ram": …, "cpu": …, "iops": … },
    "usable": { "storage": …, "ram": …, "cpu": …, "iops": … },
    "need": { "storage": 3, "ram": 7, "cpu": 26, "iops": 4 },
    "load": { … }, "utilization": { … },
    "explain": "CPU drives the sizing: …", "explain_messages": [ { "code": "explain.cpu", "text": "…", "args": { … } } ],
    "checks": [], "check_messages": []
  },
  "layout": { "rf": 2, "azs": 3, "racks": 3 },
  "workload": { … }, "hypotheses": { … }, "settings": { … }, "pricing": { … },
  "network": { "bytes_per_sec": { "write": …, "read": … }, "monthly_gb": …, "costs": { "aws": …, "gcp": …, "azure": … }, "clusters": 1, "note": "…", "note_messages": [ { "code": "net.rack_aware", "text": "…", "args": { "cross_racks": 2 } }, … ], "warnings": [], "warning_messages": [] },
  "rows": [
    {
      "id": "…", "auto": true, "provider": "aws", "region": { "id": "eu-west-3", "label": "eu-west-3 · Paris" },
      "instance": { "name": "i8g.12xlarge", "family": "i8g", "arch": "arm64", "vcpu": 48, "ram_gib": 384, "drives": 3, "drive_gb": 3750, "iops": …, "regions": [ … ], … },
      "nodes": 11,
      "fit": { "status": "ok", "checks": [ "Comfortable margin on storage, RAM, CPU and IOPS." ], "messages": [ { "code": "check.comfortable", "text": "…" } ], "load": { … }, "utilization": { … } },
      "price": { "hourly": 4.68, "source": "reference", "basis": "on_demand" },
      "cost": { "compute": …, "shadow": 0, "network": …, "total": …, "clusters": 1 },
      "shadow": null, "alternative": null, "dense": null
    }
  ],
  "draft": { "provider": "aws", "region": "eu-west-3", "instance": "i8g.4xlarge", "nodes": 31, "status": "ok" },
  "pending": false,
  "notes": [], "note_messages": [],
  "clamps": []
}
```

- `generic` : l'estimation sur le nœud générique. `binding` vaut `storage`, `ram`, `cpu`, `iops`,
  `topology` ou `racks` ; `nodes` vaut 0 quand aucun nombre ne convient. `workload`, `hypotheses`,
  `settings` et `pricing` reviennent normalisés.
- `rows` : une par recommandation listée (`auto`) et par configuration envoyée, dans l'ordre des
  fournisseurs ; `alternative` et `dense` sont des lignes aussi, d'ids `<id>/alt` et `<id>/dense`.
- `price.source` : `live`, `reference` ou `pending` (un prix live est en cours de recherche :
  `pending` en tête de réponse dit de redemander sous peu).
- `draft` : le type de la ligne d'ajout dimensionné ; absent quand le type est inconnu ou non offert
  dans la région.
- `clamps` : chaque saisie ramenée dans ses bornes, `{"field","given","used","note"}`.

## Messages et codes

`generic.explain_messages`, `generic.check_messages`, `rows[].fit.messages`, `note_messages`,
`network.note_messages` (les phrases de la note réseau, que `note` joint par des espaces) et
`network.warning_messages` portent les mêmes textes que `explain`, `checks`, `notes`, `note` et
`warnings`, sous la forme `{code, text, args, parts}` : `code` est stable, `text` est l'anglais, `args` les valeurs citées (nombres et chaînes) et
`parts` les éléments que la phrase liste. Un code ne change jamais de sens ; un texte nouveau reçoit
un code nouveau. La liste fermée des codes, de leurs arguments et de leur anglais est consignée dans
les décisions T22 et T32 (les codes réseau `net.*` et `warn.*`) de
[`decisions.md`](../decisions.md), et un test la tient complète. Aerospike Wellness rédige les codes
de T22 en français et en anglais ; l'interface rédige chaque code en français depuis
`static/i18n/fr.json`.

Les natures des arguments : une `resource` (`storage`, `ram`, `cpu`, `iops`) ; une quantité de cette
ressource (`demand`, `needed`, `usable` : octets, vCPU ou IOPS) ; `bytes` ; des nombres (`count`,
`tps`, `rf`, `nodes`, `racks`, `cross_racks`, `extra`, `regions`, `one_in`, …) ; des parts, 1 pour
100 % (`growth`, `fill`, `load`, `os_reserve_pct`, `share`, `hit`, `stored`, `gain` ; `found` au
dixième) ; `os_reserve_gib` ; des noms écrits tels quels (`provider`,
`region`, `region_label`, `instance`, `basis`).

## Pré-remplir le formulaire par l'URL

`GET /?<chemin>=<valeur>…` pose n'importe quel champ du formulaire, un paramètre par champ nommé par
son chemin dans la requête : `workload.objects=4e9`, `workload.index_on=flash`,
`hypotheses.growth=0.2`, `network.azs=3`, `pricing.basis=commitment_1y`,
`pricing.regions.aws=us-east-1`. Les booléens prennent `1`/`true`. `source` nomme l'origine des
valeurs ; `back` renvoie à cette page quand elle est locale (toute adresse de boucle locale ou
`localhost`). Une valeur hors des choix d'un groupe de boutons reçoit son propre bouton ; une valeur
hors de ses bornes est dimensionnée à la borne, avec un bandeau.

## Exemple

```bash
curl -s -H 'Content-Type: application/json' -d '{"workload":{"objects":4e9,"rf":3},"auto":["aws"]}' http://127.0.0.1:7310/api/plan
```
