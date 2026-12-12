# Hosting — intégration de Nestor 0.4.14

Tranche H03 en lecture seule du 12 décembre 2026, sur `drenship/hosting-foundation`. Cette note décrit son périmètre et les vérifications reproductibles ; les résultats liés à chaque révision sont consignés dans la PR et les manifestes, sans qualification de production implicite.

## Historique vérifiable

La divergence de 12 commits par branche correspond à `main` au commit `1dd03e4f9b989f4b58f57dadb23902331d5edd79` (0.2.9) et Hosting au commit `4e75c8f76568cec9fd22c8a3b5785e316050ef46`, avec la base commune `f497b4b96ed8afe66de4238a340021848cc9a2a3`.

Au début de la reconstruction, `main` était à `b173f2a6afeb8aeaab67bd41ab07f8818e0aee62` (0.4.14), face à Hosting `4e75c8f76` : 49 commits propres à main et 12 à Hosting. La fusion `b1eb12dbca74c82b5686797a4220f5eaf16f2934` conserve les deux historiques. Les quatre conflits textuels concernent la version et le bureau ; ils reprennent les fonctionnalités et versions de main 0.4.14.

La base de cette tranche est `4e61a339a06a15feda6f4628adca4d4cef74c120`, dont le parent est `b1eb12dbc`. Ce commit isole plusieurs tests des services externes, complète le plan Hosting et conserve des sorties de formatage. La comparaison de `main` `b173f2a6a` avec `4e61a339a` donne **0 commit propre à main et 14 propres à Hosting** ; les comptes 49/12 décrivent donc le point de départ.

Les correctifs du diagnostic Sans limite, le plan H03 en lecture seule et leurs scénarios sont ajoutés sur cette base. Les résultats CI de `4e61a339a` ne valident pas ces ajouts. Leur qualification exige des résultats rattachés au commit qui les contient et aux binaires construits depuis ce commit.

Les anciens commits d'application durable non publiés n'ont pas pu être récupérés. Leurs résultats d'application et d'interruption ne sont pas repris comme validation du code actuel ; cette tranche nécessite ses propres preuves.

### Les 12 commits propres à main au point 0.2.9

| Commit      | Changement                                             |
| ----------- | ------------------------------------------------------ |
| `bda4f6fb9` | Installation des mises à jour du bureau à sa fermeture |
| `e832be968` | Bouton de commentaires dans l'interface                |
| `0cd26b2f8` | Reprise des envois du bureau dans la CI                |
| `552e48d09` | Lien vers les commentaires dans les notes              |
| `90df03ff3` | Signalement d'une mise à jour du bureau prête          |
| `b0f8a352c` | Bouton de mise à jour dans l'interface                 |
| `a36dbd7e2` | PR #10 : Sans limite appliqué sans redémarrage         |
| `5bbf9aea9` | Mes PC et réveil sur le réseau domestique              |
| `95d0e52ec` | Mode simple et assistant de bienvenue                  |
| `bb47e082c` | Températures CPU/GPU à l'accueil                       |
| `96a02700a` | Catalogue d'applications dès le premier lancement      |
| `1dd03e4f9` | Version 0.2.9 et ses notes                             |

### Les 12 commits propres à Hosting au point initial `4e75c8f76`

| Commit      | Changement                                       |
| ----------- | ------------------------------------------------ |
| `3a9e31cd1` | Formatage du dépôt                               |
| `ce4a13371` | Préparation de projets bornés et roadmap Hosting |
| `b88d26a46` | Conservation de la politique swap explicite      |
| `c5c00e255` | Routage de la préparation vers l'agent choisi    |
| `e3961d440` | Espaces persistants et budgets demandés          |
| `e41b43536` | Intégration de main avant le diagnostic          |
| `a956bad1b` | Formatage des sources du bureau                  |
| `fb27878e0` | Diagnostic des capacités de l'hôte sélectionné   |
| `f1c6dd3c3` | Alignement des champs du diagnostic              |
| `2f87b6a44` | Corrections de lint du diagnostic                |
| `525edeeb8` | Intégration de main jusqu'à 0.2.3                |
| `4e75c8f76` | Registre de réservation CPU/RAM                  |

Ces nombres sont des comptes de commits, comprenant notamment des fusions et du formatage ; ils ne représentent pas douze fonctionnalités indépendantes de chaque côté.

## PR #2 et PR #10

[PR #2](https://github.com/GRENECHE-Matheo/nestor/pull/2) est la fondation Hosting : budget demandé, capacité réservée et plafonds effectivement appliqués sont distincts. [PR #10](https://github.com/GRENECHE-Matheo/nestor/pull/10) conserve le même conteneur lorsqu'une limite est levée. Elle envoie les totaux CPU/RAM de l'hôte à Docker et présente ces valeurs comme « Sans limite » ; le Compose d'un projet Nestor est adapté pour le déploiement suivant.

Hosting additionne les plafonds déclarés de tous les conteneurs, arrêtés compris. Une capacité couvrant tout l'hôte ne peut coexister avec sa réserve hôte strictement positive. Les anciennes inégalités de capacité empêchaient déjà ce cas ; aucune surallocation n'est déduite de la seule PR #10. Le correctif distingue explicitement cette sémantique et améliore le diagnostic, sans convertir ces conteneurs en consommation nulle et sans modifier le mode Sans limite ordinaire.

| État observé                                                                          | Résultat Hosting                              |
| ------------------------------------------------------------------------------------- | --------------------------------------------- |
| NanoCPUs positif et inférieur à la capacité hôte, RAM positive et inférieure au total | Somme exacte dans la réserve externe          |
| CPU absent, nul, négatif, égal ou supérieur au total                                  | `container_cpu_unbounded`                     |
| RAM absente, nulle, négative, égale ou supérieure au total                            | `container_memory_unbounded`                  |
| CPU annoncé seulement en quota/période                                                | `container_cpu_limit_unsupported`             |
| Conteneur arrêté ou marqué interne                                                    | Même comptabilité, aucune exemption par label |

La lecture de politique reste disponible avec une observation nulle et `admissionReady=false`. Les mutations de configuration/réservation échouent avant modification du registre.

## Périmètre H03 en lecture seule

Le plan d'application en lecture seule est raccordé à l'API, à la CLI et au registre de commandes agent. Il contrôle les révisions, la réservation, la source, le projet et la cible Docker, puis propose CPU/RAM/swap. Les 30 secondes entre `plannedAt` et `expiresAt` incluent l'attente du verrou et bornent l'observation ; elles ne garantissent pas la stabilité de l'hôte. Le contenu et les empreintes sont destinés à la revue ; ils ne constituent pas un jeton d'application. Aucune route d'application n'est fournie ; `budgetsEnforced`, `runtimeChanged` et `composeChanged` restent `false`.

La source doit être un fichier régulier d'au plus 1 MiB, unique parmi les six noms Compose existants : `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`, `podman-compose.yaml` et `podman-compose.yml`. Les sources absentes ou ambiguës, les surcharges et les symlinks sont refusés. Le plan recharge la proposition avec Compose et refuse une conversion CPU qui ne restitue pas exactement les nanoCPU réservés ; il ne modifie ni n'arrondit le registre pour compenser cette représentation.

Le conteneur candidat reste compté dans l'inventaire externe et la réservation de l'espace reste occupée séparément. Ce cumul conservateur est volontaire pendant la préparation ; le transfert de comptabilité devra être explicite et atomique lors de l'application future.

L'application durable, le journal, la vérification d'un état appliqué, le retrait et la reprise après arrêt brutal restent à construire et à qualifier. Les parcours de Nestor 0.4.14 élargissent les points à coordonner : ressources ordinaires, édition/redéploiement/suppression, écritures de workspace, GitOps, sauvegardes, transferts et « Confier à Nestor ». Protéger seulement le service de conteneurs ne couvrirait pas tous ces chemins.

Le partage de packs Minecraft crée un assistant avec 128 MiB de mémoire, sans plafond CPU explicite. Cet assistant reste donc refusé par l'admission stricte ; le cacher grâce à son label fausserait le bilan. Les assistants temporaires et les répliques forment les tranches suivantes de H03.

## Préservation

- Migrations 131/132 conservées depuis `4e75c8f76`, la fusion `b1eb12dbc` et la base `4e61a339a` ; aucune migration 133 dans cette tranche.
- Fonctionnalités main 0.4.14 intégrées : bureau, mode simple, ressources, catalogue, Minecraft, Mes PC, assistant et prise en charge d'applications existantes.
- Aucun changement fonctionnel du mode Sans limite ordinaire ; sa description OpenAPI indique maintenant correctement l'absence de redémarrage.
- `budgetsEnforced=false` ; aucun quota disque ni accès public ajouté.

## Vérification reproductible

Les recettes de dépôt restent `just format all`, `just lint all`, `just test backend` et `just test cli`. Le test de service `TestHostingAdmissionRejectsUnlimitedContainerResources` couvre dix cas et l'intégrité des quatre tables Hosting. Les commandes et scénarios ci-dessous décrivent le périmètre à vérifier ; ils ne constituent pas un relevé de résultats. La PR doit préciser le commit, les commandes exécutées, leurs résultats et les limites restantes.

Les tests de migration existants se lancent depuis `backend` :

```bash
go test ./internal/database \
  -run '^(TestMigration00131_HostingSpacesUpDown|TestMigration00132_HostingAdmissionUpDown)$' \
  -count=1 -v
```

Ils utilisent SQLite : montée, descente et remontée, avec conservation des projets pour 131 et des espaces/budgets demandés pour 132. Le test `TestSQLiteMigrations_DownUpRoundTrip` couvre aussi le parcours de migration complet en SQLite. Ces tests Go ne qualifient pas le SQL PostgreSQL.

Le scénario `scripts/hosting/integration_smoke.py` exécute le vrai manager et la vraie CLI avec une API Docker simulée, sur une base neuve. Il vérifie les réponses HTTP, les permissions, le mode Sans limite ordinaire, les sorties CLI JSON/texte, les sources et CPU refusées, et l'absence de modifications du registre, des fichiers et de Docker lors d'un plan. PostgreSQL est démarré dans un cluster privé neuf lorsque ses chemins sont fournis.

Le scénario exige un checkout propre et un SHA complet via `--source-revision`. Les deux binaires doivent annoncer cette même révision Git avec `vcs.modified=false` ; construire avec `-buildvcs=true` et conserver les sources inchangées jusqu'à la fin des scénarios. Go doit rester disponible pour lire les métadonnées des binaires. Les répertoires d'évidence doivent être neufs et hors du checkout.

```bash
# Depuis la racine d'un checkout propre du commit à qualifier.
hosting_source_dir="$(pwd)"
hosting_revision="$(git rev-parse HEAD)"
(cd backend && go build -buildvcs=true -tags=exclude_frontend -o /tmp/nestor-manager ./cmd)
(cd cli && go build -buildvcs=true -o /tmp/arcane .)

# Depuis la racine ; Python avec PyYAML, et psycopg pour PostgreSQL.
python scripts/hosting/integration_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-sqlite

python scripts/hosting/integration_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-postgres \
  --postgres-bin /usr/lib/postgresql/17/bin \
  --postgres-share /usr/share/postgresql/17
```

`evidence.json` consigne les assertions, le commit et l'arbre Git avant/après, les versions Go, les paramètres et empreintes des binaires, les états comparés et les erreurs de nettoyage. `result.json` n'annonce un succès que si les assertions, la provenance et le nettoyage réussissent. L'option `--admission-only` réduit le périmètre à l'admission et au mode Sans limite ordinaire.

Le bloc `finally` tente séparément la suppression des identifiants CLI temporaires et l'arrêt du manager, de l'API simulée et du cluster PostgreSQL privé. Les erreurs sont consignées ; ce nettoyage reste un effort de récupération, sans garantie après `SIGKILL` ou une panne du processus. Les journaux sont expurgés des secrets de test connus, mais les bases et fichiers de la fixture restent privés ; seuls les résultats et manifestes relus doivent accompagner la PR.

Ces scénarios ne prouvent pas les contraintes noyau Docker, les performances sous charge, les quotas disque, un agent distant réel ou le comportement complet du bureau. La qualification sous vrai Docker reste ouverte.
