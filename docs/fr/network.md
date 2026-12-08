# Réseau et réplication

*[English](../en/network.md) · Français* · [Index de la documentation](README.md)

Le panneau réseau estime le trafic que la réplication envoie à travers les frontières de
facturation, sur les lectures et les écritures à l'horizon de planification (croissance comprise), et
ce qu'il coûte chaque mois chez chaque fournisseur. Le modèle vit dans `internal/network`.

Deux déploiements sont modélisés : une région dont les nœuds se répartissent sur des zones de
disponibilité, ou un cluster par région, reliés entre eux par XDR.

## Une région, plusieurs zones de disponibilité

Chaque écriture est un saut du client au maître et RF − 1 écritures de réplique du maître vers les
répliques ; chaque lecture est un saut du client vers un nœud. Un saut qui aboutit dans une autre
zone est facturé.

Sans rack-awareness, le placement ignore les zones : chaque saut aboutit dans une autre zone avec la
probabilité `(AZ − 1) ÷ AZ`, quel que soit le placement des clients.

Avec le **rack-awareness** (un rack ID par zone), chaque écriture expédie une réplique vers
`min(RF, AZ) − 1` autres racks, une par rack ; les copies au-delà d'une par rack vont sur des nœuds au hasard,
dans une autre zone `(AZ − 1) ÷ AZ` du temps. Le maître est placé par hachage, si bien que le saut
client → maître traverse les zones pour `(AZ − 1) ÷ AZ` des écritures, à moins qu'Active Rack ne le
fixe.

- **Active Rack** (Enterprise 7.2+) fixe tous les maîtres sur un même rack. Il ne s'engage que si chaque
  rack détient une copie complète (AZ ≤ RF) ; sinon le trafic est calculé sans lui, avec un
  avertissement. Avec les clients dans la zone du rack actif (**placement des clients** : l'AZ du
  rack actif), le saut client → maître reste local et, côté lectures, seules les **lectures inter-AZ
  résiduelles** (repli et rééquilibrage, 3 % par défaut) sont facturées ; les écritures de réplique
  vers les autres racks traversent toujours les zones. Avec des clients dans chaque zone, ils
  atteignent le maître à travers les zones `(AZ − 1) ÷ AZ` du temps.
- **Local read** : un client lit la réplique de son propre rack quand elle existe, `min(1, RF ÷ AZ)`
  du temps ; les autres lectures traversent les zones. Désactivé, les lectures vont au maître,
  `(AZ − 1) ÷ AZ` d'entre elles dans une autre zone.

Une zone unique ne facture rien : les répliques protègent d'une panne de nœud, pas d'une panne de
zone, ce qu'un avertissement dit.

### Ce que transporte une écriture de réplique

Une écriture de réplique transporte l'enregistrement tel que stocké. Un enregistrement compressé au
repos (compression de stockage) traverse le fabric sous cette forme, que la compression des
écritures de réplique laisse telle quelle. Un enregistrement stocké en clair est compressé sur le
réseau quand la **compression des écritures de réplique** (Aerospike 8.2,
`replication-compression-mode` zstd ou delta-zstd) est active, de la part que son curseur
économise. Le saut client → maître et les lectures transportent l'enregistrement entier.

### Avertissements

- Pas de rack-awareness sur plusieurs zones : le placement par hachage met toutes les copies
  d'environ un enregistrement sur `AZ^(RF−1)` dans la même zone, qu'une panne de zone perd. Posez un
  rack ID par zone.
- Active Rack avec plus de zones que de copies : il ne s'engage pas.
- RF supérieur au nombre de zones : une zone détient deux copies de certains enregistrements, si bien
  qu'une panne perd plus d'une copie.

## Plusieurs régions, XDR

Un cluster par région ; chaque région reçoit chaque écriture.

```
volume XDR = écritures/s × taille d'enregistrement × (régions − 1)
```

- **Maillage actif-actif** : chaque région expédie ses écritures à chaque autre région.
- **Hub and spoke** : le hub expédie chaque écriture à chaque spoke et relaie les écritures d'un spoke
  aux autres ; le volume est le même.
- **Compression XDR** (zstd) économise la part que son curseur fixe (50 % par défaut).

Le coût de calcul est compté pour un cluster dans chaque région, chacun dimensionné pour les lectures/s et
écritures/s saisies (saisissez les lectures qu'une région sert si elles diffèrent). La réplication
inter-AZ à l'intérieur de chaque région n'est pas comprise.

## Tarifs et coût

```
Go/mois = octets/s × 730 × 3 600 ÷ 10⁹
coût    = Go/mois × tarif
```

Les tarifs se modifient par fournisseur ; leurs valeurs par défaut sont les prix publics relevés le
2026-11-11 :

| Fournisseur | Inter-AZ ($/Go) | Inter-région ($/Go) |
| --- | --- | --- |
| AWS | 0,02 (0,01 dans chaque sens, les deux facturés) | 0,02 |
| Google Cloud | 0,01 (sortie seulement ; facturé 0,01 $ par Gio, saisi ici par Go) | 0,02 (par Gio) |
| Microsoft Azure | 0 (gratuit depuis mai 2024) | 0,02 |

Les tarifs inter-région sont ceux de deux régions du même continent ; les autres paires coûtent
plus cher. Vérifiez la facturation en vigueur chez votre fournisseur.

## Ce que l'estimation laisse de côté

Les migrations, la synchronisation SMD et le trafic de rééquilibrage (transitoires), le trafic
intra-zone, et le trafic inter-AZ à l'intérieur de chaque région d'un déploiement XDR.
