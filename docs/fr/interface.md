# L'interface

*[English](../en/interface.md) · Français* · [Index de la documentation](README.md)

La page tient sur un écran : le formulaire à gauche, les résultats à droite. Chaque changement du
formulaire demande un nouveau plan au serveur ; rien n'est enregistré. **Reset** (en haut à
droite) remet le formulaire, les hypothèses et la comparaison à leurs valeurs par défaut.

L'interface est en anglais. **EN | FR** dans l'en-tête la passe en français, chiffres, unités et
explications du serveur compris ; le choix est gardé par le navigateur, et `?lang=fr` dans un lien
ouvre la page en français. Cette page cite les libellés en anglais, tels qu'ils s'affichent à
l'ouverture ; l'aide intégrée donne leurs équivalents français.

**Help** (« Aide » en français) dans l'en-tête ouvre un panneau à droite qui décrit l'écran et
chacun de ses panneaux, dans la langue de la page ; le **?** à côté du titre d'un panneau l'ouvre à
sa section. Le panneau d'aide reste ouvert d'une visite à l'autre jusqu'à sa fermeture (son × ou
Échap) et mène à cette page.

Sous le titre, un bandeau rappelle que chaque chiffre est une estimation et dit quels prix
s'appliquent. Il est suivi, quand ils ont lieu d'être, de :

- un bandeau disant que le formulaire a été **prérempli depuis un lien** (Aerospike Wellness renvoie
  ici avec les paramètres d'un cluster analysé), avec un lien de retour quand cette page est locale ;
- un bandeau par saisie que le serveur a **ramenée dans ses bornes**, disant ce que l'estimation a
  retenu à la place.

## Workload (charge)

Ce que le cluster doit contenir et servir.

| Champ | Sens |
| --- | --- |
| Average record size | Octets d'un enregistrement tel que stocké. Si le chiffre n'est que la charge utile, ajoutez le surcoût d'enregistrement dans les hypothèses. |
| Records | Enregistrements maîtres (une copie chacun) ; les répliques découlent du facteur de réplication. |
| Reads/s, Writes/s | Transactions par seconde à la charge d'aujourd'hui ; l'hypothèse de croissance s'y ajoute. Une sous-transaction batch compte comme une transaction. |
| Reads that find a record | Part des lectures qui trouvent un enregistrement existant. Seules celles-ci lisent des blocs sur le disque ; une lecture sans résultat s'arrête à l'index primaire. Toute lecture coûte du CPU et du réseau. |
| Replication factor | Copies stockées, RF1 à RF3 sur les boutons, 1 à 8 par un lien ; 0 est lu 1, au-delà de 8 le sizer en planifie 8. |
| Storage engine | **Device (NVMe)** : enregistrements sur disque, index primaire en RAM ou sur flash. **Memory** : enregistrements en mémoire, dans des blocs d'écriture préalloués (7.0+), index primaire en mémoire. |
| Persisted on a device | Moteur mémoire : les enregistrements sont aussi écrits sur NVMe. |
| Records in memory / on device, Reads from device, Writes to device | Un cluster mixte (namespaces en mémoire et sur disque), tel qu'Aerospike Wellness l'envoie : la part des octets d'enregistrements placée en mémoire et sur disque, et la part des lectures et des écritures que chaque côté sert. Cachés tant qu'un lien ne les donne pas ; **Place by the engine** les retire. |
| Shadow drives | Chaque disque NVMe reflété sur un volume réseau persistant d'au moins sa taille, tarifé avec le nœud dans la comparaison de coûts. Affiché quand des enregistrements atteignent un disque. |
| Primary index | Moteur device : **In RAM** (64 o par copie d'enregistrement) ou **On flash** (all-flash : sprigs de 4 Kio sur le disque, 10 o de RAM par sprig). |
| Secondary index entries | Entrées qu'un enregistrement apporte à l'ensemble des index secondaires : une par bin scalaire indexé, une par élément distinct d'un bin liste ou map. |
| Secondary indexes | En RAM ou sur flash, quand il y a des entrées. |
| Set indexes | 16 o par copie d'enregistrement. |

## Compression

Le panneau porte la mention **Enterprise** : chaque compression est une fonction de l'édition
Enterprise. Chaque compression économise une part des octets auxquels elle s'applique, 30 à 60 % sur des
données comparables (lz4 le moins, zstd le plus) ; le curseur fixe la part.

- **Storage compression** (lz4, snappy, zstd ; sur disque et en mémoire à partir de 7.0) : les
  enregistrements pèsent moins sur le stockage, en mémoire, sur les IO disque et sur les écritures
  de réplique entre nœuds, qui les transportent tels que stockés.
- **Replica-write compression** (8.2+, zstd ou delta-zstd sur le fabric) : les écritures de réplique
  qui traversent les zones de disponibilité. Un enregistrement compressé au repos traverse tel que
  stocké. Multi-AZ seulement.
- **XDR compression** (zstd sur les enregistrements expédiés entre régions). Multi-région seulement.

La compression des migrations et de la synchronisation SMD ne déplace que du trafic transitoire,
que l'estimation n'inclut pas.

## Hypotheses (hypothèses)

Les hypothèses de l'estimation, toutes modifiables. Le badge **what-if** s'affiche tant qu'elles
diffèrent des valeurs par défaut ; **Default hypotheses** les rétablit (la compression de stockage,
réglée dans le panneau Compression, n'est pas touchée).

| Champ | Défaut | Sens |
| --- | --- | --- |
| Storage fill | 50 % | Usage disque maximal par nœud (le defrag-lwm-pct par défaut). |
| RAM fill | 70 % | Part maximale de la RAM restant après la réserve OS. |
| CPU ceiling | 60 % | Usage CPU maximal en pointe. |
| IO ceiling | 100 % | Part maximale des IOPS soutenues utilisée en pointe. |
| OS reserve | 5 Gio et 10 % de la RAM | Mémoire gardée pour l'OS et le processus : la plus grande des deux. |
| Transactions per vCPU | 15 000/s | Ce qu'un vCPU soutient à 100 %. |
| Keep the ceilings after the loss of | One node | Aucune perte, un nœud (N+1) ou un rack (demande des zones rack-aware dans une seule région). |
| Growth | 30 % | Appliquée aux enregistrements et au débit, trafic de réplication compris. |
| Primary index | 64 o par copie | Peut être un chiffre effectif sous 64 o quand un lien en envoie un. |
| Write-block overhead | 0 % | Espace disque en plus des enregistrements. |
| Defrag | 1,3 × | Amplification des écritures disque par la défragmentation. |
| Reads served by a cache | 0 % | Le cache_read_pct d'un cluster en service ; Aerospike n'a pas de cache de lecture par défaut. |
| Record overhead | 0 o | Ajouté à la taille d'enregistrement quand elle n'est que la charge utile. |
| Sprig fill, RAM per sprig | 50 %, 10 o | Index primaire all-flash. |
| Secondary index entry, sparseness | 14 o, 1,5 × | Octets par entrée et dispersion du B-tree (1,5 en moyenne, 2 au pire). |

Les champs à partir de Growth sont sous **Growth, index, overheads, cache**, replié jusqu'à son
ouverture. Les plafonds vont de 5 à 100 %. Voir [Le modèle de dimensionnement](sizing-model.md) pour leur
usage.

## Résultats : nœuds

Le grand chiffre est le nombre de nœuds sur le **nœud générique** dont les quatre champs sont juste
dessous (vCPU, RAM, NVMe brut, IOPS soutenues). Les IOPS soutenues sont les blocs de 4 Kio qu'un
nœud lit et écrit au plus chaque seconde : pour le gabarit d'un type d'instance, saisir la moitié de
ses IOPS d'écriture aléatoire publiées, comme le fait le catalogue. Le badge nomme ce
qui le détermine : stockage, RAM, CPU, IOPS, le plancher de topologie (RF+1) ou l'équilibre des
racks. L'explication détaille la demande, ce qu'un nœud offre à son plafond et la perte planifiée ;
des remarques suivent quand le nombre est serré ou insuffisant.

**Recommended per provider** rappelle, à côté du nombre de nœuds, la configuration que la
comparaison de coûts recommande pour chaque fournisseur : nœuds × type d'instance, vCPU, Gio et coût mensuel, avec son
badge d'adéquation quand elle n'est pas confortable et **lowest cost** sur la moins chère. Un type
d'instance plus gros que le nœud générique demande moins de nœuds, un plus petit davantage.

Quatre cartes suivent, une par ressource : la demande et ses parts, les nœuds nécessaires, ce qu'un
nœud offre à son plafond, et une jauge de l'usage en pointe avec tous les nœuds en service, le
plafond marqué dessus.

**Placement** dessine les nœuds sur les racks (un rack par zone de disponibilité en rack-aware), ou
sur les régions avec XDR, où chaque région détient une copie complète. Le paragraphe dessous est la
formule de l'estimation.

## Network & replication (réseau et réplication)

Le déploiement pour lequel le trafic est estimé, et son coût par fournisseur. Voir
[Réseau et réplication](network.md).

- **Single region · multi-AZ** : 1 à 3 zones de disponibilité (davantage par un lien, 12 au plus),
  rack-aware (un rack ID par AZ), Active Rack (EE 7.2+), Local read, placement des clients et
  lectures inter-AZ résiduelles quand les clients sont dans la zone du rack actif.
- **Multi-region · XDR** : 2 à 4 régions (8 au plus) en maillage actif-actif ou en étoile (hub and
  spoke).

Le tableau donne le trafic mensuel, le tarif par Go de chaque fournisseur, modifiable, et le coût
mensuel. Des avertissements signalent les topologies qui perdent des données sur une panne ou les
options qui ne s'engagent pas.

## Cost comparison (comparaison de coûts)

La configuration recommandée de chaque fournisseur, les configurations ajoutées, leur adéquation,
leur usage en pointe, leur prix par nœud et par heure et leur coût mensuel. Voir
[Comparaison de coûts](cost-comparison.md) pour la règle et les prix.

- **Prices** : à la demande (AWS et Azure lus en direct dans la région choisie, référence sinon) ou
  engagement d'un an (prix de référence en US East). Une région par fournisseur pour sa
  recommandation.
- Chaque ligne : le type d'instance, son gabarit, sa région, ses **Nodes** (modifiables : une
  recommandation modifiée devient une configuration à part), son badge d'adéquation et ses
  remarques, ses jauges d'usage, son prix avec sa source (**live**, **reference**, ou un indicateur
  d'attente pendant la recherche ; ↻ relance la recherche d'un prix live), son coût (calcul, volumes
  shadow, réseau, par an) et ✕ pour la retirer.
- Badges : **recommended**, **comfortable alternative** (le type le moins cher qui tient
  confortablement avec autant de nœuds, sous une ligne serrée ou insuffisante), **N per rack** (une
  option plus dense à au moins 3 nœuds par rack, sous une recommandation qui en compte moins de 2)
  et **lowest cost**.
- La **ligne d'ajout** compose une configuration : fournisseur, région, type d'instance et un nombre
  de nœuds que le sizer propose pour le type choisi (le plus petit nombre qui tient
  confortablement, sinon qui tient les plafonds) ; la ligne dessous dit si le nombre proposé tient
  confortablement ou tient seulement les plafonds.
- Des notes suivent le tableau : région ou type inconnu, type non offert dans une région, aucun type
  adapté à la charge, placement de l'index corrigé, perte d'un rack planifiée comme celle d'un nœud.

## Préremplissage par un lien

Chaque champ peut être posé par l'URL, un paramètre par champ nommé comme dans l'API :
`/?workload.objects=4e9&workload.index_on=flash&hypotheses.growth=0.2`. `source` nomme l'origine
des valeurs et `back` (une URL locale) y renvoie. Voir [L'API](api.md#préremplir-le-formulaire-par-lurl).

## En-tête

L'en-tête renvoie vers Aerospike Wellness (<http://127.0.0.1:7300>, qui répond quand Wellness tourne
sur cette machine), ouvre l'aide, change la langue (**EN | FR**) et affiche la version du
serveur.
