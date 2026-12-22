# Hosting — intégration et préparation durable

Tranches H03 de planification et de préparation durable du 12 décembre 2026, sur `drenship/hosting-foundation`. Cette note décrit son périmètre et les vérifications reproductibles ; les résultats liés à chaque révision sont consignés dans la PR et les manifestes, sans qualification de production implicite.

## Historique vérifiable

La divergence de 12 commits par branche correspond à `main` au commit `1dd03e4f9b989f4b58f57dadb23902331d5edd79` (0.2.9) et Hosting au commit `4e75c8f76568cec9fd22c8a3b5785e316050ef46`, avec la base commune `f497b4b96ed8afe66de4238a340021848cc9a2a3`.

Au début de la reconstruction, `main` était à `b173f2a6afeb8aeaab67bd41ab07f8818e0aee62` (0.4.14), face à Hosting `4e75c8f76` : 49 commits propres à main et 12 à Hosting. La fusion `b1eb12dbca74c82b5686797a4220f5eaf16f2934` conserve les deux historiques. Les quatre conflits textuels concernent la version et le bureau ; ils reprennent les fonctionnalités et versions de main 0.4.14.

La base de cette tranche est `4e61a339a06a15feda6f4628adca4d4cef74c120`, dont le parent est `b1eb12dbc`. Ce commit isole plusieurs tests des services externes, complète le plan Hosting et conserve des sorties de formatage. La comparaison de `main` `b173f2a6a` avec `4e61a339a` donne **0 commit propre à main et 14 propres à Hosting** ; les comptes 49/12 décrivent donc le point de départ.

Les correctifs du diagnostic Sans limite, le plan H03 en lecture seule et leurs scénarios sont ajoutés sur cette base. Les résultats CI de `4e61a339a` ne valident pas ces ajouts. Leur qualification exige des résultats rattachés au commit qui les contient et aux binaires construits depuis ce commit.

Les anciens commits d'application durable non publiés n'ont pas pu être récupérés. Leurs résultats d'application et d'interruption ne sont pas repris comme validation du code actuel ; cette tranche nécessite ses propres preuves.

La fusion `8928c119e` intègre ensuite `main` au commit `b2d1fe1e0c1bf83802ea8714ef5c1463a8a0d8bb` (Nestor 0.4.15), après l'ajout du journal `53f2c0016`. Elle conserve les correctifs de l'updater et de gestion des applications externes. Les deux conflits de fichiers de version reprennent 0.4.15 avec le formatage de la branche ; leur contenu JSON est identique à main. Il s'agit d'une intégration dans la branche Hosting, sans nouvelle version ni publication de release.

La fusion `124652533` inclut main `6cfd56a272f89d14b9f3273b8622736e84d621d0` (Nestor 0.4.16) et ses améliorations de l'assistant. Les deux fichiers JSON de version conservent là encore le contenu de main avec le formatage de la branche. Les validations suivantes doivent couvrir cette intégration.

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
| CPU annoncé seulement en quota/période                                                | Quota divisé par la période                   |
| CPU ou RAM absent, nul, négatif, égal ou supérieur au total, conteneur en marche      | Usage mesuré plus marge, `external_estimated` |
| Même cas, conteneur arrêté                                                            | Non compté, `external_uncounted`              |
| Conteneur marqué interne                                                              | Même comptabilité, aucune exemption par label |

L'usage mesuré est un relevé à un instant donné, avec une marge ; il n'est pas imposé par Docker et peut être dépassé. Seules les limites relues sur le moteur sont présentées comme des plafonds.

## Périmètre H03 en lecture seule

Le plan d'application en lecture seule est raccordé à l'API, à la CLI et au registre de commandes agent. Il contrôle les révisions, la réservation, la source, le projet et la cible Docker, puis propose CPU/RAM/swap. Les 30 secondes entre `plannedAt` et `expiresAt` incluent l'attente du verrou et bornent l'observation ; elles ne garantissent pas la stabilité de l'hôte. Le contenu et les empreintes sont destinés à la revue ; ils ne constituent pas un jeton d'application. Aucune route d'application n'est fournie ; `budgetsEnforced`, `runtimeChanged` et `composeChanged` restent `false`.

La source doit être un fichier régulier d'au plus 1 MiB, unique parmi les six noms Compose existants : `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`, `podman-compose.yaml` et `podman-compose.yml`. Les sources absentes ou ambiguës, les surcharges et les symlinks sont refusés. Le plan recharge la proposition avec Compose et refuse une conversion CPU qui ne restitue pas exactement les nanoCPU réservés ; il ne modifie ni n'arrondit le registre pour compenser cette représentation.

Le conteneur candidat reste compté dans l'inventaire externe et la réservation de l'espace reste occupée séparément. Ce cumul conservateur est volontaire pendant la préparation ; le transfert de comptabilité devra être explicite et atomique lors de l'application future.

Le journal de préparation décrit ci-dessous est ajouté à ce plan. L'écriture du Compose, la modification Docker, la vérification d'un état appliqué, le retrait et la reprise entre ces effets restent à construire et à qualifier. Les parcours de Nestor 0.4.14 élargissent les points à coordonner : ressources ordinaires, édition/redéploiement/suppression, écritures de workspace, GitOps, sauvegardes, transferts et « Confier à Nestor ». Protéger seulement le service de conteneurs ne couvrirait pas tous ces chemins.

Le partage de packs Minecraft crée un assistant avec 128 MiB de mémoire, sans plafond CPU explicite. Son CPU est compté par son usage mesuré ; le cacher grâce à son label fausserait le bilan. Les assistants temporaires et les répliques forment les tranches suivantes de H03.

## Journal de préparation

Le journal utilise deux états réellement implémentés : `prepared` et `cancelled`. Il ne contient aucun état annoncé comme « appliqué ». La création reprend le plan et ses vérifications, puis enregistre ses références et retient la réservation dans une transaction. Il n'enregistre aucun contenu Compose. Son identifiant est un UUID fourni par le client ; les répétitions identiques retournent le même enregistrement sans consulter de nouveau Docker, y compris après annulation. Une répétition avec un projet, un espace ou des révisions différents est refusée.

Préfixe : `/api/agents/{id}/projects/hosting/spaces/{spaceId}/application`.

| Méthode et suffixe                      | Opération                                                                           |
| --------------------------------------- | ----------------------------------------------------------------------------------- |
| `POST /prepare`                         | Créer une préparation avec `operationId`, `projectId`, `revision`, `policyRevision` |
| `GET /operations`                       | Retrouver les opérations de l'espace, avec pagination et historique annulé          |
| `GET /operations/{operationId}`         | Lire la préparation ou son historique annulé                                        |
| `POST /operations/{operationId}/check`  | Relire et comparer le projet, les chemins, les contenus, le moteur et le conteneur  |
| `POST /operations/{operationId}/cancel` | Annuler avec la révision initiale du journal, sans libérer la réservation           |

Ces routes demandent les trois permissions de lecture du plan, à portée environnement ou globale ; préparer/annuler ajoute `projects:update`. Une portée limitée au projet ne suffit pas. Le registre de commandes agent conserve des noms distincts et ne permet pas de flux sur ces routes.

La révision du journal passe de 1 à 2 lors de l'annulation ; la révision de l'espace avance à chacune de ces deux transitions. La création réserve la marge de révision nécessaire à l'annulation. Le même verrou de capacité sérialise préparations et mutations Hosting. Les index uniques partiels empêchent plusieurs préparations actives pour un espace, un projet ou le même moteur/conteneur. Une préparation active bloque les mutations de son espace et la configuration de la politique ; elle ne bloque pas la réservation d'un autre espace. Elle n'expire pas seule. Annuler lève ces blocages, conserve la réservation et laisse un historique indépendant des suppressions ultérieures du projet/espace.

`check` ne modifie pas le journal. Son empreinte de conteneur comprend l'ID complet, l'image, le hash de configuration et les valeurs brutes NanoCPU/RAM/swap. Elle ne représente pas une empreinte de toutes les propriétés Docker. Le contrôle réutilise la validation du plan et compare aussi le chemin Compose et ses empreintes ; son résultat reste une observation ponctuelle, sans jeton d'exécution. Les éditions ordinaires restent possibles et peuvent invalider une préparation.

### Coordination des mutations ordinaires

`UpdateServiceResourceLimits` conserve `ProjectService.LockProject` pendant le callback du service conteneur. Ce callback acquiert le verrou sur l'ID exact inspecté, relit la cible et son propriétaire, persiste le Compose, appelle Docker et lit les limites résultantes avant de libérer les deux verrous. Le signal de modification de fichiers est publié après la libération du verrou projet, afin que la synchronisation GitOps déclenchée par ce signal puisse l'acquérir.

Les mutations de conteneur résolvent leur référence puis réinspectent le même ID sous verrou. Le redéploiement d'un conteneur appartenant à un projet libère son verrou conteneur avant la délégation Compose ; le projet recontrôle l'ID et le service sous son propre verrou. Cela conserve l'ordre projet puis conteneur utilisé par les sauvegardes, sans ajouter de verrou projet réentrant aux opérations de démarrage et d'arrêt.

Le scan détient déjà `syncMu`, tandis qu'un import peut détenir un verrou projet avant de demander `syncMu`. Ses mises à jour et suppressions prennent donc le verrou projet avec `TryLock` et reportent les projets occupés. Le nettoyage relit l'identité et le rattachement en transaction, et revérifie une source disparue avant de supprimer la ligne. Les paramètres de résolution sont lus avant la transaction, pour rester utilisables avec une seule connexion SQL. GitOps garde le verrou du projet existant pendant la préparation, la validation, la promotion et le rollback ; l'écriture des métadonnées exige encore le même rattachement.

Les adoptions GitOps, dans les trois modes, prennent le verrou du projet avant leur transaction. Les modifications et suppressions prennent l'admission de la synchronisation avant les verrous des projets triés ; les lignes et les rattachements sont relus avant les écritures conditionnelles. `EnsureGitOpsProjectLinked` relit le projet et la synchronisation sous verrou et refuse une identité ou un rattachement modifié. En mode répertoire, la création attribue un ID avant de le verrouiller, puis prend `syncMu` et crée et lie le projet dans une transaction qui exige encore la synchronisation attendue. La promotion des fichiers et son éventuelle annulation restent sous ces verrous, pour empêcher le scan de s'approprier le dossier entre promotion et commit. Cette création ne dépend plus d'une reliaison après commit susceptible d'échouer alors que le projet existe déjà. En mode fichier unique, `CreateProject` crée d'abord le projet puis la liaison est vérifiée et écrite atomiquement ; un refus conserve le projet et signale l'échec de synchronisation.

Les réconciliations GitOps de démarrage s'exécutent avant le moteur Francis ; elles utilisent les verrous projet et les transactions conditionnelles sans attendre une admission de ce moteur. La reprise globale des renommages verrouille le projet, relit la clé KV et vérifie la paire nom/chemin. Les appels internes déjà verrouillés conservent leur chemin sans nouvelle acquisition. Les statuts interrompus sont relus sous verrou et leur mise à jour est conditionnelle. La reprise des redéploiements conteneur verrouille l'ancien ID et l'ID de remplacement dans l'ordre trié, puis relit journal et inspections ; une identité remplacée ou un journal retiré interdit de poursuivre avec l'observation ancienne.

Ces verrous sont locaux au manager ; ils ne constituent pas une garde durable liée au journal. Une préparation n'interdit pas les éditions ordinaires et `check` continue de détecter leur dérive. Une erreur Docker après la persistance Compose laisse la source modifiée, comme auparavant. Les transferts, sauvegardes/restaurations, la prise en charge d'applications existantes et l'ID neuf d'une recréation autonome restent à coordonner avec l'application future. Les commandes Docker externes ne prennent aucun de ces verrous. Le transfert atomique de comptabilité reste ouvert.

## Préservation

- Migrations 131/132 conservées depuis `4e75c8f76`, la fusion `b1eb12dbc` et la base `4e61a339a` ; migration 133 pour le journal de préparation.
- Fonctionnalités main 0.4.14 et correctifs 0.4.15/0.4.16 intégrés : bureau, mode simple, ressources, catalogue, Minecraft, Mes PC, assistant, updater et prise en charge d'applications existantes.
- Aucun changement fonctionnel du mode Sans limite ordinaire ; sa description OpenAPI indique maintenant correctement l'absence de redémarrage.
- `budgetsEnforced=false` ; aucun quota disque ni accès public ajouté.

## Vérification reproductible

Les recettes de dépôt restent `just format all`, `just lint all`, `just test backend` et `just test cli`. Le test de service `TestHostingAdmissionRejectsUnlimitedContainerResources` couvre dix cas et l'intégrité des cinq tables Hosting. Les commandes et scénarios ci-dessous décrivent le périmètre à vérifier ; ils ne constituent pas un relevé de résultats. La PR doit préciser le commit, les commandes exécutées, leurs résultats et les limites restantes.

Les tests de migration existants se lancent depuis `backend` :

```bash
go test ./internal/database \
  -run '^(TestMigration00131_HostingSpacesUpDown|TestMigration00132_HostingAdmissionUpDown|TestMigration00133_HostingApplicationsUpDown)$' \
  -count=1 -v
```

Ils utilisent SQLite : montée, descente et remontée, avec conservation des projets pour 131 et des espaces/budgets demandés pour 132. Le test 133 vérifie les contraintes et unicités du journal, le refus de descente avant annulation, la conservation de la réservation et la remontée. Le test `TestSQLiteMigrations_DownUpRoundTrip` couvre aussi le parcours de migration complet en SQLite. Ces tests Go ne qualifient pas le SQL PostgreSQL.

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

### Scénario du journal

`scripts/hosting/journal_smoke.py` utilise le même manager, la même CLI et le même harnais isolé. Il contrôle création/liste/relecture/annulation, répétitions identiques ou contradictoires, concurrence dans un même manager, révisions et contraintes, permissions, réservations retenues et détection de dérive. Il arrête brutalement son propre manager **après une préparation confirmée**, puis le relance sur la même base pour relire/rejouer l'opération. Ce scénario prouve la persistance d'une préparation déjà commise ; il ne simule pas une coupure au milieu d'une transaction SQL ou d'une écriture Compose/Docker.

Après cet arrêt brutal, Francis conserve l'enregistrement de l'ancien hôte pendant 150 secondes et accorde 180 secondes à son démarrage. Le harnais attend au maximum 210 secondes et consigne la durée de chaque démarrage dans la provenance, sans modifier ces délais de production.

Le scénario exécute aussi le SQL de descente 133 dans une transaction privée systématiquement annulée : refus en présence d'une préparation active, suppression de la table après annulation des préparations. Ce contrôle porte sur le SQL SQLite/PostgreSQL et la préservation des données par rollback ; il ne qualifie pas le changement de version Goose sur PostgreSQL.

```bash
python scripts/hosting/journal_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-journal-sqlite

python scripts/hosting/journal_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-journal-postgres \
  --postgres-bin /usr/lib/postgresql/17/bin \
  --postgres-share /usr/share/postgresql/17
```

Les comparaisons portent sur les cinq tables Hosting, les fichiers de projet et les mutations Docker observées. Elles ne couvrent pas les métadonnées ordinaires d'authentification, comme la dernière utilisation d'une clé API. La fixture Docker reste une simulation HTTP ; elle ne qualifie ni les plafonds noyau ni l'application future d'un budget.

### Scénario de coordination

`scripts/hosting/coordination_smoke.py` utilise les mêmes binaires, le même contrôle de provenance et une base SQLite ou PostgreSQL privée. L'authentification normale reste active. Il prépare un projet, bloque explicitement la réponse Docker à une modification de ressources, puis demande une édition du projet. L'activité serveur prouve l'arrivée de cette seconde requête ; les fichiers doivent rester inchangés jusqu'à la libération de la réponse Docker et de la lecture finale des limites.

Un conteneur autonome vérifie ensuite la coordination des références par nom, ID court et ID complet, sans verrou de projet susceptible de masquer une erreur. Deux variantes remplacent la cible pendant l'attente : les requêtes doivent échouer sur l'ancien ID et laisser le remplaçant inchangé. Le journal préparé reste lisible et inchangé après les éditions ordinaires, mais son `check` doit refuser la dérive.

Le scénario utilise aussi un vrai dépôt Git de test, servi en lecture seule sur loopback. Il demande une adoption GitOps pendant une modification de ressources suspendue, puis vérifie la réussite de la synchronisation après libération. Une modification de configuration et un détachement sont ensuite demandés pendant l'inspection d'un archivage qui détient le verrou projet. La barrière exige le filtre Docker exact du projet, pour exclure les lectures globales du watcher. Le conteneur étant encore démarré, cet archivage est refusé ; les opérations GitOps doivent attendre ce refus. Le scénario vérifie les deux côtés du rattachement, les fichiers et le registre Hosting. L'arrivée de l'adoption est observée dans le journal du service ; l'arrivée des modifications et suppressions au mécanisme d'admission est observée en lecture seule dans la base privée. Le processus Git et ses fichiers restent propres à l'exécution et sont nettoyés à sa fin.

Les barrières HTTP attendent hors du verrou de la fixture. Une inspection concurrente doit obtenir sa réponse pendant qu'une mutation est suspendue ; le simulateur ne peut donc pas produire à lui seul la sérialisation recherchée. Les compteurs, séquences de requêtes, barrières atteintes et libérées et maximum de mises à jour simultanées sont enregistrés dans `evidence.json`. La fenêtre d'observation d'une requête en attente est bornée à 0,5 seconde, après preuve de son arrivée côté manager ; elle ne constitue pas un test de charge.

```bash
python scripts/hosting/coordination_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-coordination-sqlite

python scripts/hosting/coordination_smoke.py \
  --manager /tmp/nestor-manager --cli /tmp/arcane \
  --source-dir "$hosting_source_dir" --source-revision "$hosting_revision" \
  --evidence-dir /tmp/nestor-hosting-coordination-postgres \
  --postgres-bin /usr/lib/postgresql/17/bin \
  --postgres-share /usr/share/postgresql/17
```

Ce scénario contrôle des mutations dans un seul manager. Il ne valide ni une exclusion entre plusieurs managers, ni la reprise après interruption, ni des plafonds noyau ou des commandes Docker externes. Les tests Go existants de scan et de rollback GitOps vérifient séparément le report d'un projet occupé, sa reprise au scan suivant et la conservation du verrou pendant la promotion et la restauration des fichiers. Les tests de reprise existants sont étendus aux journaux supprimés pendant une attente, identités divergentes, statuts déjà terminés ou archivés et remplacement arrêté ou changé ; leurs résultats et leur périmètre restent consignés par révision dans la PR.

### Qualification API dans GitHub Actions

Le job indépendant `Hosting API` de `Nestor checks` construit une fois le manager et la CLI avec l'authentification normale, puis exécute les trois scénarios ci-dessus sur SQLite et PostgreSQL, soit six exécutions séquentielles. Il utilise le commit de tête de la PR, tandis que les autres contrôles conservent le checkout habituel du résultat de fusion. Les binaires, l'environnement Python, les clusters privés et les preuves restent hors du checkout. Les scénarios suivants sont tentés même si l'un échoue ; un échec rend le job non valide. Sa durée maximale est de 30 minutes, y compris les reprises Francis.

Le runner Ubuntu 26.04 fournit Git et PostgreSQL ; aucun service Docker réel ni secret du dépôt n'est nécessaire. Python 3.12.16, PyYAML 6.0.4 et psycopg 3.3.10 sont épinglés. PostgreSQL est sélectionné via `pg_config` et sa version réelle figure dans chaque manifeste : l'image du runner examinée fournit **18.7**, distinct de **17.12** utilisé dans les essais locaux précédents. Ces versions ne doivent pas être confondues dans les résultats.

L'étape de résumé imprime une ligne `HOSTING_RESULT` par combinaison avec les assertions, les comparaisons d'état, le nettoyage, la provenance des sources et binaires, la version PostgreSQL, l'arrêt du Git de test et les refus d'archivage observés. Les résultats absents, les comparaisons invalides ou les erreurs de nettoyage font échouer ce résumé. Seuls `result.json` et `evidence.json` sont conservés sept jours dans l'artefact `hosting-api-evidence` ; les bases, les journaux bruts et les identifiants temporaires restent exclus. La présence de ce job ne vaut pas réussite : les résultats et leur révision doivent être lus après son exécution. Le périmètre reste une API Docker simulée, sans qualification des quotas noyau.
