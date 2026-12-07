# Documentation d'Aerospike Sizer

*[English](../en/README.md) · Français*

Aerospike Sizer dimensionne un cluster Aerospike à partir d'un profil de charge : nombre de nœuds,
trafic de réplication et comparaison de coûts entre AWS, Google Cloud et Microsoft Azure. Ces pages
décrivent comment le lancer, ce que montre l'écran, comment les chiffres sont calculés et comment
travailler sur le code.

| Page | Contenu |
| --- | --- |
| [Démarrage](getting-started.md) | Construire, lancer, installer le service, commandes, environnement, fichiers |
| [L'interface](interface.md) | Chaque panneau de l'écran, champ par champ, et ce que montrent les résultats |
| [Le modèle de dimensionnement](sizing-model.md) | Comment le nombre de nœuds est calculé : demande, plafonds, perte, topologie, arrondi |
| [Réseau et réplication](network.md) | Trafic inter-AZ et XDR, options, tarifs et avertissements |
| [Comparaison de coûts](cost-comparison.md) | La règle de recommandation, les prix et leurs sources, les shadow drives, les nœuds par rack |
| [L'API](api.md) | Points d'entrée, requête et réponse, codes des messages, bornes, pré-remplissage par l'URL |
| [Développement](development.md) | Organisation du code, vérifications, tests, conventions, comment changer le modèle ou le catalogue |

Les décisions techniques sont consignées dans [`decisions.md`](../decisions.md) : à relire avant de
changer le modèle, le catalogue ou l'API.
