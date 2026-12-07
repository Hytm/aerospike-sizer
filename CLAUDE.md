# Aerospike Sizer — consignes du projet

Outil local de dimensionnement d'un cluster Aerospike à partir d'un profil de charge : nombre de nœuds,
trafic réseau de réplication (multi-AZ ou XDR) et comparaison de coûts AWS / GCP / Azure. Binaire Go
unique, interface web en anglais avec bascule en français et aide intégrée, service launchd à deux exemplaires, sur le modèle
d'aerospike-wellness. Calculateur seul : rien n'est enregistré sur disque.

- **Décisions techniques** : [`docs/decisions.md`](docs/decisions.md). À relire avant toute implémentation ;
  une nouvelle décision s'y ajoute.
- **Dépôt** : `git@github.com:Hytm/aerospike-sizer.git` (**public** ; branche par défaut `main`). Aucune
  donnée client dans le dépôt.

## Workflow

Le workflow global (`~/.claude/DEV-WORKFLOW.md`) s'applique : une branche par demande depuis `main` à jour
(`feat/…`, `fix/…`, `refactor/…`, `chore/…`, `docs/…`), commits Conventional Commits, `make ci` vert avant
chaque push et chaque merge `--no-ff` dans `main`, puis `make deploy`. Pas de CI GitHub : la vérification est
locale (`make ci`), et on n'en ajoute pas.

## Conventions

- Go standard library d'abord ; pas de JS/TS côté serveur ; front en HTML/CSS/JS vanilla embarqué
  (`internal/web/static`).
- Interface en anglais par défaut, bascule en français côté client (`static/i18n/fr.json`, T32) ;
  l'API reste en anglais, chaque texte accompagné de son code.
- Aide intégrée : panneau à droite décrivant l'écran (`internal/web/static/help/{en,fr}.html`, T33),
  tenu à jour avec l'interface, dans les deux langues.
- **Crédibilité** : le dimensionnement est une estimation ; ses hypothèses sont affichées et modifiables.
  Un prix indique sa source (live, référence).
- **Interface unifiée avec aerospike-wellness** (décision T8) : reprendre ses jetons et composants
  (`internal/web/static/app.css`) plutôt qu'en inventer.
- **Sizing shared between aerospike-sizer and aerospike-wellness**: for the same instance type and the
  same assumptions, both tools give the same node count (sizer T11; wellness T31).
  Common conventions:
  - default assumptions: growth 30%, storage 50% with no write overhead, RAM 70% after an OS
    reserve of max(5 GiB, 10% of the RAM), CPU 60% of 15,000 transactions/s per vCPU, IO 100% of the
    planning IOPS, defragmentation 1.3, no read cache, loss of one node (sizer T5, T9, T15, T18;
    wellness T6, T22, T30, T31, T43);
  - assumptions bounded the same way: ceilings from 5 to 100%, cache of at most 100%, growth from 0 to
    +10,000%, write overhead from 0 to 10, defragmentation from 1 to 100, 100 to 10,000,000
    transactions per vCPU, OS reserve of at most 1,000,000 GiB and 90% of the RAM (sizer T14, T18;
    wellness T31);
  - growth applied to the records and to the throughput, at the same rate (sizer T11; wellness T31);
  - floor of RF + 1 nodes; RF = stored copies, from 1 to 8: 0 read as 1, above 8 the sizer plans 8
    and wellness notes it (sizer T11, T17, T18; wellness T31);
  - loss to survive: none, one node (default) or one rack (nodes − ⌈nodes ÷ racks⌉, never fewer
    nodes than for one node; without racks, that of one node); racks = rack-aware AZs, 12 at most;
    nodes rounded to a multiple of the racks (sizer T5, T9, T11, T14; wellness T6, T31);
  - instance type unfit when a resource needs more than 10,000 nodes in service (sizer T18;
    wellness T44);
  - throughput: a batch sub-transaction counts as one transaction (sizer T18; wellness T44);
  - disk IO in 4 KiB blocks: a read of ⌈stored size ÷ 4 KiB⌉ blocks on the reads that find a record
    only, outside the cache, no block without a master record having bytes on the drive (device
    engine, objects > 0, stored size > 0), every read counting for the CPU and the network; a write
    of the bytes of each copy × defragmentation (sizer T12, T17, T18; wellness T31, T34, T46);
  - read cache zero by default, prefilled with the measured `cache_read_pct`, to the tenth (sizer T15,
    T16; wellness T43);
  - records in memory (7.0+) at the storage ceiling, index at the RAM ceiling (sizer T15;
    wellness T43);
  - mixed cluster (namespaces in memory and on drives): bytes of the records placed by shares, the
    memory share and the drive share sent by wellness (`memory_share`, `device_share`), drawn from the
    engine when missing; reads and writes counted where each namespace serves them, shares sent by
    wellness (`reads_from_device`, `writes_to_device`): no block read for a namespace served from
    memory, none written for an in-memory-only namespace; without them, the engine decides the reads
    and every write reaches the drive (sizer T25 to T27; wellness T59 to T61);
  - primary index: effective bytes per copy (all its bytes ÷ master objects × RF, without a 64 B
    floor), each index placed as one block where most of its bytes are, never on flash with the
    memory engine, pmem planned in memory (sizer T18; wellness T46);
  - primary index on flash planned as the guide does: sprig blocks of 4 KiB filled to 50%, sprigs per
    partition as a power of two from 256 to 2²⁸ drawn from the master records at the horizon at the
    largest number of copies, 10 B of RAM per sprig, IO of the index (sizer T9, T20; wellness T48);
  - planning IOPS: half the published random-write IOPS (sizer rule T13); 60,000 per drive for Azure
    Lsv3 and Lasv3 (sizer T13, T15, T16, T19; wellness T43, T44, T47);
  - one catalog in both tools: same types and same figures (instance type, planning IOPS, reference
    prices read in US East), kept equal by a parity test on each side (sizer T19; wellness T47);
  - usage shown: share of the raw capacity, RAM net of the OS reserve, all the nodes in service
    (sizer T5; wellness T22);
  - ratios rounded up within 10⁻¹² (sizer T18; wellness T46);
  - bounds never silent: every value the sizer brings back within its bounds comes back in `clamps`,
    which wellness tells in its panel (sizer T18; wellness T46);
  - choice of the machine, a single rule: per provider, among the types offered in the region, the
    comfortable configuration (each load at most 85% of its ceiling, else the one that holds) with the
    smallest score reference price × nodes × (1 + nodes ÷ 50), on a tie the fewest nodes then the
    name; wellness ranks at the 1-year commitment price in US East and sends it to the sizer
    (`pricing`); only the sizer opens to the on-demand price (sizer T5, T21; wellness T23, T49);
  - shadow drives (option, off by default): one persistent network volume per local drive, in whole
    GiB, at least as large as the drive (⌈GB × 10⁹ ÷ 2³⁰ − 0.01⌉), at the US East reference price per
    GiB-month of a balanced SSD volume (AWS EBS gp3 0.08, Google Hyperdisk Balanced 0.09, Azure
    Premium SSD v2 0.0803, read again on 2026-11-24), capacity only; the hourly rate of the score and
    of the alternative becomes base rate + GiB × price ÷ 730; the cost gains the volumes; no node
    count changes; without a device (unpersisted memory), the option turns off with a note; wellness
    prefills it when the cluster configuration has shadow devices (sizer T23; wellness T54);
  - nodes per rack: at least 2 recommended, 3 preferably; the recommendation remains the best score,
    even at one node per rack; every configuration whose least-filled rack (nodes ÷ racks rounded
    down, on more than one rack) counts fewer than 2 nodes carries the remark `check.sparse_racks`
    without changing status; a recommendation with fewer than 2 per rack receives a dense option
    (`dense`), the same rule with a floor of 3 nodes per rack, which wellness shows (sizer T24;
    wellness T58);
  - sizer texts: every explanation, check and note of the API carries a code and its values, which
    wellness words in French and in English (fallback to the sizer's English for an unknown code); a
    code never changes meaning (sizer T22; wellness T50);
  - A change of convention is made in both tools (`~/work/aerospike-sizer` and
    `~/work/aerospike-wellness`) and recorded in both `docs/decisions.md`; this list is the
    same in both `CLAUDE.md`.

## Commandes

```bash
make ci        # gofmt, vet, staticcheck, tests (-race), build
make build     # bin/sizer
make run       # serveur local au premier plan sur 127.0.0.1:7311 (sans toucher au service)
make deploy    # installe/relève le service launchd (deux exemplaires, sans coupure)
./bin/sizer status | uninstall | version
```

- `SIZER_OFFLINE=1` : prix de référence seulement, aucune recherche live (repris par `make deploy`).
- Modèle : `internal/sizing` (nœuds, adéquation, recommandation), `internal/network` (trafic multi-AZ et
  XDR), `internal/pricing` (prix live), `internal/plan` (réponse de l'API) ; front dans `internal/web`.

## Déploiement

« Déployer » = `make deploy` depuis `main` à jour : construit le binaire et le passe à `sizer deploy`, qui
relève le service launchd sans coupure (décision T2). Interface : http://127.0.0.1:7310.
