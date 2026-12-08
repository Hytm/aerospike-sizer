# Comparaison de coûts

*[English](../en/cost-comparison.md) · Français* · [Index de la documentation](README.md)

La comparaison liste, pour chaque fournisseur, la configuration que le sizer recommande pour la
charge, puis les configurations ajoutées. Chacune est dimensionnée selon
[le modèle de dimensionnement](sizing-model.md), notée et tarifée. Le plan vit dans `internal/plan`,
les prix dans `internal/pricing`, le catalogue dans `internal/catalog`.

## Le catalogue

Les mêmes types d'instances et les mêmes chiffres qu'Aerospike Wellness, tenus égaux par un test
de parité :

| Fournisseur | Familles | Régions |
| --- | --- | --- |
| AWS | i4i, i7ie, i8g, i3en, r6id, im4gn | us-east-1, us-west-2, eu-west-1, eu-west-3, eu-central-1, ap-southeast-1, ap-southeast-3, ap-northeast-1, sa-east-1 |
| Google Cloud | C4A, C3, Z3 | us-central1, us-east1, us-west1, europe-west1, europe-west3, asia-southeast1, asia-southeast2, asia-northeast1, southamerica-east1 |
| Microsoft Azure | Lsv3, Lasv3 | eastus, westus2, westeurope, francecentral, germanywestcentral, southeastasia, japaneast, brazilsouth |

Chaque type a ses vCPU, sa RAM, ses disques, ses IOPS de planification (la moitié des IOPS d'écriture
aléatoire publiées ; 60 000 par disque pour les Azure Lsv3 et Lasv3), les régions qui l'offrent et
ses prix de référence. Les types Arm (i8g, im4gn, C4A) sont marqués arm64.

## La recommandation

Pour chaque fournisseur, parmi les types offerts dans la région choisie sous **Prices**, la
recommandation est la configuration confortable (chaque charge à 85 % de son plafond ou moins ; à
défaut, une qui tient) de plus petit score :

```
score = prix de référence sur la base choisie × nœuds × (1 + nœuds ÷ 50)
```

À égalité, le moins de nœuds, puis le nom. Les 2 % par nœud empêchent des dizaines de petits nœuds
de l'emporter sur un cluster raisonnable. C'est la règle qu'Aerospike Wellness applique aussi ;
Wellness classe au prix d'un engagement d'un an en US East et transmet sa base et ses régions au
sizer.

Une recommandation suit le formulaire. Changer son nombre de nœuds en fait une configuration à part,
gardée telle quelle ; la retirer supprime la recommandation de ce fournisseur jusqu'à **Reset**.

### Alternative et option dense

- Une configuration **tight** ou **insufficient** reçoit, quand il en existe un, le type d'instance
  le moins cher qui tient confortablement avec autant de nœuds : la **comfortable alternative**.
- Aerospike recommande au moins 2 nœuds par rack, idéalement 3, pour que la perte d'un nœud emporte
  une part plus petite du cluster et que les redémarrages roulants restent légers. Une configuration
  dont le rack le moins garni compte moins de 2 nœuds reçoit une remarque, sans changement de statut.
  Une recommandation qui en compte moins de 2 par rack reçoit une **option dense** : la même règle
  avec un plancher de 3 nœuds par rack (plus de nœuds, plus petits). La recommandation elle-même
  reste le meilleur score.

### La ligne d'ajout

La ligne d'ajout compose une configuration : fournisseur, région, type d'instance et nombre de
nœuds. Le sizer propose le plus petit nombre de nœuds du type choisi qui tient confortablement,
compté comme la recommandation le compte, sinon le plus petit qui tient les plafonds ; quand aucun
nombre du type ne convient à la charge, le nombre générique reste. Un nombre saisi tient jusqu'au
changement de type.

## Prix

La base se choisit sous **Prices** :

- **On demand** : les prix AWS (liste de prix AWS) et Azure (API Retail Prices) sont lus en direct
  dans la région choisie, en tâche de fond : la première réponse montre le prix de référence avec
  un indicateur d'attente, l'interface redemande jusqu'à l'arrivée du prix. Les prix sont gardés
  12 heures ; une recherche échouée est retentée après 10 minutes ; ↻ force une recherche. Google
  Cloud n'a pas de source publique gratuite : le prix de référence s'applique. `SIZER_OFFLINE=1`
  coupe les recherches live.
- **1-year commitment** : les prix de référence en US East, quelle que soit la région : AWS Standard
  Reserved Instance, 1 an, sans acompte (ou EC2 Instance Savings Plan là où AWS ne vend pas
  d'instance réservée : i7ie, i8g) ; Azure Reserved VM Instance, 1 an ; Google Cloud remise sur
  engagement d'usage par ressource, 1 an. Aucune source live ne les publie.

Les prix de référence sont les prix publics en US East relevés le 2026-11-19, identiques dans les
deux catalogues. La source de chaque prix est affichée à côté : **live** ou **reference**.

```
coût mensuel = prix par nœud-heure × nœuds × 730 × clusters + volumes shadow + réseau
```

avec un cluster par région sous XDR. Le coût annuel est de 12 mois.

## Shadow drives

Avec **Shadow drives** activé dans la charge, chaque disque NVMe d'un nœud est reflété sur un volume
réseau persistant au moins aussi grand, en Gio entiers (le shadow device d'Aerospike) : EBS gp3 chez
AWS, Hyperdisk Balanced chez Google Cloud, Premium SSD v2 chez Azure. Le volume est tarifé sur sa
capacité au prix de référence US East du fournisseur par Gio-mois (0,08, 0,09 et 0,0803, relevés le
2026-11-24) et ajouté au prix du nœud dans le score de la recommandation, si bien qu'un type ayant
plus de NVMe que la charge n'en demande perd face à un plus sobre. La performance de base que ces
volumes incluent (3 000 IOPS et 125 Mo/s par volume ; 140 Mio/s pour Hyperdisk Balanced) est
supposée couvrir les écritures qu'un disque reflète, sans être vérifiée contre la charge ; la
performance provisionnée au-delà n'est pas tarifée. Aucun nombre de nœuds ne change. Sans disque
(moteur mémoire non persisté), l'option s'éteint, avec une note.

## Lire une ligne

| Colonne | Contenu |
| --- | --- |
| Configuration | Type d'instance, badges, vCPU · Gio · disques × Go NVMe · IOPS · arm64, région |
| Nodes | Nombre de nœuds, modifiable |
| Fit | OK, Tight ou Insufficient, avec les remarques |
| Usage at peak | Une jauge par ressource, le plafond marqué |
| Price | $ par nœud et par heure, avec sa source |
| Cost | $ par mois : total, calcul (× clusters), volumes shadow, réseau, et par an |

**Lowest cost** marque la configuration la moins chère parmi celles qui tiennent confortablement,
alternatives et options denses comprises.
