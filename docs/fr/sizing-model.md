# Le modèle de dimensionnement

*[English](../en/sizing-model.md) · Français* · [Index de la documentation](README.md)

Le sizer suit le guide de planification de capacité d'Aerospike et partage ses conventions avec
Aerospike Wellness : pour un même gabarit de nœud et les mêmes hypothèses, les deux outils donnent le
même nombre de nœuds. Le modèle vit dans `internal/sizing` ; ses décisions sont consignées dans
[`decisions.md`](../decisions.md).

## Demande à l'horizon

L'hypothèse de croissance (30 % par défaut) s'applique aux enregistrements et au débit : les
enregistrements, les lectures/s et les écritures/s sont multipliés par 1 + croissance avant tout
dimensionnement. Le trafic de réplication suit la même croissance.

Un enregistrement pèse `taille + surcoût d'enregistrement` octets ; stocké, il pèse cela ×
compression (1 sans compression de stockage). RF copies sont stockées (1 à 8 ; 0 est lu 1, au-delà de
8 le sizer en planifie 8).

## Stockage

```
enregistrements sur disque = taille stockée × enregistrements × RF × (1 + croissance) × (1 + surcoût de bloc d'écriture)
```

plus, avec l'index primaire sur flash, les blocs de l'index (voir plus bas) et, avec les index
secondaires sur flash, leurs octets. Le stockage se compte en unités décimales (To), comme les
disques se vendent.

Avec le moteur mémoire, les enregistrements remplissent des blocs d'écriture préalloués en mémoire
(7.0+), planifiés au plafond de stockage comme un disque ; rien n'est sur disque sauf si le namespace
est persisté.

Un cluster mixte (namespaces en mémoire et sur disque) place les octets d'enregistrements par parts
qu'Aerospike Wellness envoie : une part en mémoire, une part sur disque, un enregistrement pouvant
être des deux côtés. Sans elles, le moteur décide.

## Mémoire

La mémoire se compte en unités binaires (Gio), comme les fournisseurs la publient.

- Index primaire en RAM : `octets d'index par copie (64 o) × enregistrements × RF`.
- Index primaire sur flash : 10 o de RAM par sprig (voir all-flash plus bas).
- Index secondaires : `entrées par enregistrement × enregistrements × 14 o × dispersion × RF`.
- Index de sets : 16 o par copie d'enregistrement.
- Enregistrements en mémoire (moteur mémoire, ou part en mémoire d'un cluster mixte), au plafond de
  stockage.

La RAM utilisable d'un nœud est la RAM restant après la réserve OS, `max(5 Gio, 10 % de la RAM)`,
au plafond RAM (70 %). Quand des enregistrements sont en mémoire, le plafond de la demande mémoire
est la moyenne harmonique pondérée du plafond RAM (pour les index) et du plafond de stockage (pour
les enregistrements).

## Index primaire all-flash

Avec l'index primaire sur flash, l'index est fait de sprigs : des blocs de 4 Kio de 64 entrées au
plus, remplis au taux de remplissage des sprigs (50 %). Les sprigs par partition
(`partition-tree-sprigs`) sont la puissance de deux, entre 256 et 2²⁸, qui contient les
enregistrements maîtres à l'horizon à ce remplissage ; au-delà de 2¹⁵ la référence de configuration
demande aux titulaires d'une licence Enterprise de consulter le support Aerospike, ce que l'explication dit.

- Sur disque : `sprigs par partition × 4 096 partitions × RF × 4 Kio`, plus 5 o de racines par sprig.
- En RAM : 10 o par sprig.
- IO : un bloc d'index lu par lecture, un bloc lu et un bloc écrit pour chaque copie qu'une
  écriture stocke (RF par écriture).

Le moteur mémoire garde son index primaire en mémoire : un index demandé sur flash est planifié en
RAM, avec une note. Un index sur pmem est planifié en RAM aussi, aucune instance du catalogue n'ayant
de pmem.

## CPU

```
vCPU = (lectures/s + écritures/s) × (1 + croissance) ÷ transactions par vCPU (15 000)
```

au plafond CPU (60 %). Toute lecture compte, qu'elle trouve ou non un enregistrement.

## IOPS disque

Les IO disque se comptent en blocs de 4 Kio, l'unité des IOPS de planification du nœud générique
et du catalogue ; comptées en blocs, elles bornent aussi la bande passante du disque.

- Lectures : `lectures/s × lectures qui trouvent un enregistrement × (1 − cache) × ⌈taille stockée ÷ 4 Kio⌉`,
  avec le moteur device et des enregistrements ayant des octets. Une lecture sans résultat s'arrête
  à l'index primaire. Une lecture servie par un cache ou par la mémoire ne lit aucun bloc.
- Écritures : `écritures/s × RF × taille stockée ÷ 4 Kio × défragmentation (1,3)` dès que des
  enregistrements atteignent un disque (ils remplissent des blocs d'écriture de 8 Mio : le disque
  écrit leurs octets).
- Index flash : un bloc lu par lecture, une lecture et une écriture par copie écrite (RF par
  écriture).

Le tout × (1 + croissance), au plafond IO (100 % des IOPS soutenues). Les IOPS soutenues d'un nœud
sont ses IOPS de planification, en blocs de 4 Kio, que lectures et écritures se partagent : pour
une instance du catalogue, la moitié de ses IOPS d'écriture aléatoire publiées (60 000 par disque
pour les Azure Lsv3 et Lasv3) ; pour le nœud générique, le chiffre saisi.

Un cluster mixte compte les lectures et les écritures là où chaque namespace les sert : aucun bloc
lu pour un namespace servi par la mémoire, aucun bloc écrit pour un namespace en mémoire seule.

## Nœuds

Pour chaque ressource :

```
nœuds = ⌈demande ÷ (ce qu'un nœud offre à son plafond)⌉ sur les nœuds restant après la perte planifiée,
        plus les nœuds perdus
```

- **Perte** : aucune, un nœud (défaut : N+1) ou un rack (`nœuds − ⌈nœuds ÷ racks⌉` servent ; jamais
  moins de nœuds que pour la perte d'un nœud ; sans racks, la perte d'un nœud).
- **Plancher de topologie** : au moins RF + 1 nœuds.
- **Racks** : avec des zones rack-aware, le nombre est arrondi au multiple supérieur du nombre de
  racks (12 au plus), pour que chaque rack en compte autant.
- **Gabarit inadapté** : un gabarit qui demande plus de 10 000 nœuds en service pour une ressource
  (avant l'ajout des nœuds perdus) ne convient pas.

La ressource qui demande le plus de nœuds détermine le dimensionnement : la ressource **binding** du
résultat, nommée sur le badge et détaillée dans l'explication. Une demande qui est un multiple exact
d'un nœud prend exactement ce nombre de nœuds : les ratios ne sont arrondis par excès qu'au-delà de
l'erreur de calcul en virgule flottante (10⁻¹² en relatif).

## Usage et adéquation

- **L'usage en pointe** est la demande rapportée à la capacité de tous les nœuds en service (RAM
  hors réserve OS), en part de la capacité brute ; la jauge marque le plafond.
- **La charge** est la demande rapportée à la capacité utilisable (aux plafonds) des nœuds restant
  après la perte planifiée. Au-delà de 100 % une configuration est **insufficient** ; au-delà de
  85 % elle est **tight** ; à 85 % ou moins sur chaque ressource elle est **confortable** (OK).
- Les remarques disent quelle ressource manque ou est serrée, un nombre sous RF + 1, moins de nœuds
  que de zones de disponibilité, un nombre qui ne se répartit pas également sur les racks, et moins
  de 2 nœuds par rack.

## Bornes

Chaque saisie a des bornes : plafonds de 5 à 100 %, cache d'au plus 100 %, croissance de 0 à
+10 000 %, surcoût d'écriture de 0 à 10, défragmentation de 1 à 100, 100 à 10 000 000 transactions
par vCPU, réserve OS d'au plus 1 000 000 Gio et 90 % de la RAM, enregistrement d'au plus 8 Mio, le
plus grand qu'Aerospike stocke, 8 copies au plus. Les autres bornes ne font que garder chaque chiffre
fini : 10¹⁵ enregistrements, 10⁹ lectures et 10⁹ écritures par seconde, 10⁹ entrées d'index
secondaire par enregistrement, 1 Mio pour les octets d'index par copie, la RAM par sprig et une
entrée d'index secondaire, une dispersion de 1 à 100, une part stockée de 5 à 100 % et des gains de
compression d'au plus 90 %, 1 à 12 zones, 2 à 8 régions, et un nœud générique d'au plus
100 000 vCPU, 1 000 000 Gio, 100 000 To et 10⁹ IOPS. Une valeur hors de ses bornes est dimensionnée
à la borne la plus proche et la réponse le dit : les bornes ne sont jamais silencieuses.
