# Aerospike Sizer

*[English](README.md) · Version française*

Aerospike Sizer est un outil local qui dimensionne un cluster Aerospike à partir d'un profil de
charge. Des enregistrements, du débit et de la topologie décrits, il donne :

- **le nombre de nœuds** qu'un gabarit de nœud générique demande, avec la ressource qui le
  détermine (stockage, mémoire, CPU ou IOPS disque) et les hypothèses sur lesquelles il repose,
  toutes affichées et modifiables ;
- **le trafic de réplication** qui franchit les frontières de facturation, entre les zones de
  disponibilité d'une région ou entre régions par XDR, et ce qu'il coûte chez chaque fournisseur ;
- **une comparaison de coûts** entre AWS, Google Cloud et Microsoft Azure : le type d'instance et le
  nombre de nœuds recommandés pour chaque fournisseur, les configurations ajoutées, leur adéquation,
  leur usage et leur coût mensuel, aux prix live ou de référence.

C'est un binaire Go unique à interface web embarquée, en anglais avec une bascule en français et une aide intégrée. Sur
macOS il tourne en arrière-plan comme service launchd et écoute sur <http://127.0.0.1:7310>. Il
n'enregistre rien : chaque chiffre est calculé depuis le formulaire, à chaque changement.

Aerospike Sizer partage ses conventions de dimensionnement et son catalogue d'instances avec
[Aerospike Wellness](https://github.com/Hytm/aerospike-wellness), qui analyse un cluster en service
et renvoie ici avec les paramètres du cluster analysé.

## Démarrage rapide

Nécessite Go 1.27.

```bash
make run       # serveur au premier plan sur http://127.0.0.1:7311
```

```bash
make deploy    # installe ou met à jour le service launchd sur http://127.0.0.1:7310, sans coupure
```

```bash
make ci        # vérifications locales : gofmt, vet, staticcheck, tests, build
```

`SIZER_OFFLINE=1` empêche le serveur de rechercher les prix : prix de référence seulement.

## Documentation

La documentation se trouve dans [`docs/en`](docs/en/README.md) (anglais) et
[`docs/fr`](docs/fr/README.md) (français).

| Page | Contenu |
| --- | --- |
| [Démarrage](docs/fr/getting-started.md) | Construire, lancer, installer le service, commandes, environnement, fichiers |
| [L'interface](docs/fr/interface.md) | Chaque panneau de l'écran, champ par champ, et ce que montrent les résultats |
| [Le modèle de dimensionnement](docs/fr/sizing-model.md) | Comment le nombre de nœuds est calculé : demande, plafonds, perte, topologie, arrondi |
| [Réseau et réplication](docs/fr/network.md) | Trafic inter-AZ et XDR, options, tarifs et avertissements |
| [Comparaison de coûts](docs/fr/cost-comparison.md) | La règle de recommandation, les prix et leurs sources, les shadow drives, les nœuds par rack |
| [L'API](docs/fr/api.md) | Points d'entrée, requête et réponse, codes des messages, bornes, pré-remplissage par l'URL |
| [Développement](docs/fr/development.md) | Organisation du code, vérifications, tests, conventions, comment changer le modèle ou le catalogue |

Les décisions techniques sont consignées dans [`docs/decisions.md`](docs/decisions.md).

## Prudence

Chaque chiffre est une estimation qui repose sur les hypothèses affichées dans l'interface. Vérifiez
les prix et les tarifs réseau sur le calculateur officiel de votre fournisseur avant toute décision
budgétaire.
