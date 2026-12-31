# Nestor Hosting — plan d'action

État au 12 décembre 2026. Ce document décrit les travaux à réaliser pour héberger des applications sur une machine locale, leur attribuer des ressources et y accéder à distance. Une ligne « à faire » n'est pas une fonctionnalité disponible.

## Objectif

Créer un espace nommé, par exemple `demo-test`, choisir ses plafonds CPU/RAM et son budget de stockage, puis y déployer une application avec ses dépendances. L'utilisateur doit voir les ressources demandées, celles effectivement limitées par l'hôte et celles consommées. Il choisit ensuite un accès local, privé à distance ou public.

La première cible est un hôte Linux avec Docker, pour des applications de confiance. La machine doit rester allumée, connectée et hors veille pour que ses applications restent accessibles. Windows avec Docker Desktop/WSL2 demande une qualification séparée : les ressources de la VM Linux ne correspondent pas automatiquement à celles de Windows.

## Point de départ dans le dépôt

Le commit `a59b422` fournit déjà les éléments suivants ; ils ne sont pas à réécrire :

- La gestion des applications depuis l'accueil : [app-manage-sheet.svelte](<../frontend/src/routes/(app)/home/components/app-manage-sheet.svelte>).
- La lecture et la modification des limites CPU/RAM d'un conteneur : `GetContainerResources` et `UpdateContainerResources` dans [container/service.go](../backend/internal/container/service.go), avec permissions dans [container/module.go](../backend/internal/container/module.go).
- L'enregistrement de ces limites dans le Compose d'un projet géré par Nestor : `SaveServiceResourceLimits` et [projects/yamledit.go](../backend/pkg/projects/yamledit.go).
- La création, le déploiement, les journaux et les sauvegardes des projets, ainsi que GitOps et les agents distants.

Ces limites portent sur un conteneur ou un service. Elles ne constituent pas encore un budget partagé par plusieurs projets, une réservation de capacité, un quota de volume ou une publication sur Internet. Le tunnel entre un agent et le manager n'est pas une URL publique d'application.

### Reprise et intégrations des 12 et 13 décembre

Le point de départ de la reconstruction opposait Hosting `4e75c8f` à `main` `b173f2a` (Nestor 0.4.14), soit 49 commits propres à main et 12 à Hosting. La fusion `b1eb12dbc` conserve ces deux historiques. Son successeur `4e61a339a`, qui isole plusieurs tests des services externes, constitue la base de cette tranche. À cette base, `main` `b173f2a` est entièrement inclus : 0 commit propre à main et 14 à Hosting.

Les commits `8958ac12d` à `cd132d338` ajoutent le diagnostic Sans limite et le plan d'application H03 en lecture seule. La tranche suivante ajoute le journal de préparation persistante décrit ci-dessous. Les anciens commits d'application durable non publiés n'ont pas été retrouvés ; leurs résultats ne qualifient pas cette reprise. Les résultats CI de `4e61a339a` concernent cette base, pas les ajouts H03. Les preuves de chaque révision doivent être consultées dans la [PR de travail](https://github.com/GRENECHE-Matheo/nestor/pull/2) et les manifestes des scénarios ; [HOSTING_INTEGRATION.md](HOSTING_INTEGRATION.md) décrit leur reproduction et leur périmètre sans annoncer de nouveaux résultats.

Les tests de clients Compose, de modèles, de vérification d'images et d'état des PC utilisent des simulations locales ou en mémoire pour éviter qu'une validation contacte un registre, un moteur Docker externe ou le réseau local. Cela ne remplace pas une qualification sur un hôte Docker réel.

La préparation durable est ajoutée dans `53f2c0016`. Les fusions `8928c119e` et `124652533` conservent ensuite main jusqu'à `6cfd56a27` (Nestor 0.4.16) sur cette même branche, dont les correctifs de l'updater et de l'assistant. Les validations de la préparation doivent donc correspondre au code incluant cette intégration ; les preuves des tranches précédentes restent historiques.

La reprise du 13 décembre intègre ensuite main `5694e4f44` (Nestor 0.4.18), avec la protection des stacks Compose externes lors des mises à jour et la conservation des configurations et secrets copiés par « Confier à Nestor ». Les nouveaux verrous Hosting et GitOps sont conservés dans cette fusion. Le job `Hosting API` qualifie séparément les trois scénarios API/CLI sur SQLite et sur le PostgreSQL du runner, avec des binaires à authentification normale ; ses résultats restent à lire par révision dans la PR. Les validations antérieures à cette intégration ne qualifient pas automatiquement cet arbre.

## Première tranche : préparer un projet d'hébergement

La première PR commence H01, H05 et H10 avec une préparation authentifiée accessible depuis l'API et la CLI des projets. Elle génère le Compose d'une application à service unique, avec des plafonds CPU/RAM explicites et une limite totale mémoire+swap égale à la RAM demandée. Le résultat est destiné au parcours existant de création/déploiement des projets.

Lors d'une modification de la RAM par le parcours existant, la politique de swap explicite du Compose reste cohérente avec la nouvelle limite mémoire.

Un volume de données nommé est facultatif. Son éventuel budget de stockage est affiché comme indicatif : cette préparation ne crée pas de quota disque. Aucun port de l'hôte n'est publié par défaut ; l'option de publication locale se lie uniquement à l'adresse de boucle locale. Il n'y a pas d'ouverture distante automatique.

Cette tranche produit une configuration validée, pas un espace persistant ni une réservation de ressources. Les limites prennent effet seulement lors d'un déploiement réussi sur un hôte compatible. L'admission globale, les quotas, l'interface et l'URL privée restent les étapes suivantes. La validation sous charge sur Docker et l'accès depuis un réseau extérieur ne doivent pas être déduits de la seule génération du Compose.

L'API est `POST /api/agents/{id}/projects/hosting/preview`, avec la permission `projects:create` sur la destination. Exemple pour la destination locale `0` :

```bash
nestor --agent 0 projects prepare-hosting \
  --name demo-test --image nginx:alpine \
  --cpus 1 --memory-mib 512 \
  --container-port 80 --host-port 8088 > compose.yaml
```

Après relecture du fichier, la création et le démarrage restent deux actions explicites :

```bash
nestor --agent 0 projects create --name demo-test -f compose.yaml
nestor --agent 0 projects up demo-test
```

L'adresse candidate est alors `http://127.0.0.1:8088` sur l'hôte Docker, seulement après démarrage réussi. Elle n'est pas accessible depuis un autre appareil. Omettre `--host-port` évite toute publication de port. Voir le [guide CLI](../cli/README.md#prepare-a-local-hosting-project) pour la compilation, les options de volume et la sortie JSON.

## H02 — Enregistrer les espaces et leurs projets

La deuxième tranche ajoute les espaces persistants à l'API et à la CLI, dans la même branche. La [PR de travail](https://github.com/GRENECHE-Matheo/nestor/pull/2) contient les résultats de qualification de la révision publiée.

Chaque espace possède un identifiant stable, un nom unique sur l'hôte, une description, un usage (`development`, `test`, `production`), des budgets demandés et une révision. La destination est la base de l'agent sélectionné : les espaces de deux hôtes ne sont pas mélangés dans la base du manager. La migration 131 ajoute les tables d'espaces et de rattachements, avec un retour arrière qui préserve les projets existants.

Les champs `cpuBudget`, `memoryBudgetMiB` et `storageBudgetMiB` sont des intentions enregistrées. Zéro signifie « non renseigné » ; `budgetsEnforced` reste `false`. La réservation CPU/RAM est une opération distincte décrite dans H03 ci-dessous ; la création seule d'un espace ne réserve rien. L'application des plafonds et les quotas disque restent à faire.

Un projet existant appartient à zéro ou un espace sur son hôte. Le rattachement ne déplace ni fichier, ni volume, ni conteneur. Détacher conserve le projet. Supprimer un projet par le parcours existant supprime uniquement son rattachement en cascade. L'archivage et la suppression d'un espace exigent qu'il soit vide et libèrent sa réservation éventuelle dans la même transaction ; restaurer un espace archivé restaure ses métadonnées sans réserver à nouveau. Un espace réservé refuse les rattachements tant que l'application des plafonds n'est pas raccordée.

Toutes les modifications exigent la révision courante, y compris les rattachements. Une révision dépassée produit un conflit `409` ; une répétition sans changement, avec la révision courante, conserve la révision et la date de modification. La révision protège les mutations de l'API des espaces ; le nettoyage automatique d'un rattachement après suppression d'un projet ne l'incrémente pas. Les contraintes de base empêchent les doubles rattachements et la suppression d'un espace encore référencé.

Les permissions `projects:list/read/create/update/archive/delete` sont requises à la portée de l'environnement ou globale. Un droit sur un seul projet ne donne aucun droit de gestion de tous les espaces. `ownerId` enregistre l'acteur authentifié sur la destination, sans lui accorder de droits supplémentaires. Sur un agent distant, cet acteur peut être l'identité technique de l'agent ; il ne constitue pas une preuve de l'identité humaine ayant appelé le manager. L'attribution de droits propres à chaque espace reste H04.

Exemple :

```bash
nestor --agent 0 projects spaces create --name demo-test --usage test \
  --cpu-budget 2 --memory-budget-mib 2048 --storage-budget-mib 10240 --json
nestor --agent 0 projects spaces list
nestor --agent 0 projects spaces get <space-id>
nestor --agent 0 projects spaces attach <space-id> <project-id> --revision 1
nestor --agent 0 projects spaces projects <space-id>
```

L'identifiant et la révision proviennent de la réponse réelle ; après une modification, utiliser la nouvelle révision retournée. Les listes sont paginées, avec au plus 100 éléments par requête. Le préfixe API est `/api/agents/{id}/projects/hosting/spaces`. Le [guide CLI](../cli/README.md) décrit les commandes de modification, détachement, archivage et suppression. L'interface Hosting relève de H06.

## H01 — Lire les capacités de l'hôte sélectionné

Le diagnostic est accessible avec la permission `system:read` à portée globale ou sur l'environnement sélectionné :

```bash
nestor --agent 0 system hosting-capabilities
nestor --agent 0 system hosting-capabilities --json
```

La route `GET /api/agents/{id}/system/hosting/capabilities` lit les informations du moteur compatible Docker de cette destination. Elle retourne la date d'observation, la source `docker-info`, les totaux CPU/RAM annoncés, le système, les cgroups, le mode rootless annoncé et le pilote de stockage. Elle ne remplace pas ces valeurs par les ressources du processus Nestor : le moteur peut se trouver sur un autre hôte. Un moteur désactivé ou indisponible produit une réponse `503` ; un agent absent ne provoque aucun repli sur le moteur local.

`reported` signifie que le moteur annonce une capacité, sans preuve de son application à une charge réelle. Une information absente reste `unknown` ou `null`. Les totaux ne sont ni des ressources libres, ni des budgets déjà admis. Le nom du pilote de stockage ne suffit pas à déduire une capacité libre ou un quota : les capacités disque restent inconnues et `storageQuota` vaut `unconfigured`. Les champs `admissionReady` et `budgetsEnforced` restent `false`.

Les raisons structurées expliquent les informations manquantes et les étapes non réalisées. En mode rootless, les prérequis de contrôle des ressources dépendent notamment des cgroups et de la délégation des contrôleurs ; voir la [documentation Docker](https://docs.docker.com/engine/security/rootless/tips/#limiting-resources). Ce diagnostic ne crée aucun conteneur, ne réserve aucune ressource et ne modifie aucun espace.

La qualification API/CLI et ses limites sont consignées dans la PR. Des réponses moteur simulées permettent de vérifier les cas incomplets et contradictoires, mais ne valident pas un moteur réel, Windows/WSL2, une limite sous charge ou un quota. Ces vérifications restent requises avant de valider les critères correspondants du MVP.

## H03 — Réserver CPU et RAM dans un registre durable

La première tranche H03 ajoute une politique de capacité par destination et un registre de réservations pour les espaces **actifs et vides**. Elle ne modifie aucun conteneur. Les montants demandés, les montants réservés et l'application réelle des plafonds restent séparés : `budgetsEnforced=false`.

La politique définit une enveloppe CPU/RAM, une réserve positive pour l'hôte et une réserve explicite pour les conteneurs existants. La capacité restante est l'enveloppe moins ces deux réserves et les réservations des espaces. Elle ne représente pas une mesure de CPU ou de mémoire libres. Les constructions, sauvegardes et processus hors conteneurs doivent être couverts par la réserve hôte.

Avant de configurer la politique ou de réserver, Nestor lit le moteur sélectionné et ses conteneurs. Il exige des totaux Linux positifs, le support annoncé des limites CPU/mémoire et une identité moteur. L'enveloppe ne peut pas dépasser les totaux observés. L'inventaire est borné à 256 conteneurs, arrêtés compris ; chacun compte pour ses limites CPU (`NanoCPUs`, ou quota/période) et mémoire. Un conteneur en marche sans limite compte pour ce qu'il utilise au moment du relevé, plus une marge : le double de son CPU (au moins 0,05 CPU) et un quart de mémoire en plus, plus 32 MiB. Cette estimation est signalée (`external_estimated`, `estimatedCpuNano`, `estimatedMemoryBytes`) et Docker ne l'impose pas. Un conteneur arrêté sans limite n'utilise rien : il est signalé (`external_uncounted`) et compté seulement quand il tourne. La réserve extérieure doit couvrir la somme.

Le mode « Sans limite » de Nestor utilise les totaux de l'hôte comme plafonds Docker pour conserver le conteneur en cours d'exécution. Hosting traite donc aussi un plafond égal ou supérieur au total comme une absence de limite, compté par son usage mesuré. Aucun conteneur n'est ignoré grâce à son label, y compris les assistants temporaires.

Le relevé possède une date de début, un délai borné et une durée de validité maximale de 30 secondes, attente du verrou comprise. L'identité du moteur et la liste des conteneurs sont relues pour détecter les changements pendant l'observation. Il s'agit toujours d'un relevé à un instant donné : une modification Docker extérieure peut intervenir ensuite. `admissionReady` sur la politique signifie que ce relevé permet une réservation dans le registre ; il ne valide pas les plafonds sous charge. Le diagnostic H01 ne consulte pas cette politique et conserve son propre `admissionReady=false`.

Exemple pour un moteur annonçant au moins 8 CPU et 16 GiB de RAM, dont les conteneurs existants tiennent dans 1 CPU et 1 GiB :

```bash
nestor --agent 0 projects hosting-capacity get --json
nestor --agent 0 projects hosting-capacity configure --revision 1 \
  --cpu-capacity 8 --memory-capacity-mib 16384 \
  --host-cpu-reserve 2 --host-memory-reserve-mib 2048 \
  --external-cpu-reserve 1 --external-memory-reserve-mib 1024 --json
nestor --agent 0 projects spaces reservation <space-id> --json
nestor --agent 0 projects spaces reserve <space-id> \
  --revision <space-revision> --policy-revision <policy-revision> \
  --cpu 2 --memory-mib 2048 --json
nestor --agent 0 projects spaces release <space-id> --revision <space-revision> --json
```

Utiliser les révisions réellement retournées. La politique initiale n'est pas configurée et porte la révision 1. Une réserve extérieure de zéro doit être fournie explicitement et ne convient que si l'observation ne trouve aucun conteneur à comptabiliser. Les routes sont `GET/PUT /api/agents/{id}/projects/hosting/capacity` et `GET/PUT/DELETE /api/agents/{id}/projects/hosting/spaces/{spaceId}/reservation`. La politique exige `environment-settings:read/update` ; les réservations exigent `projects:read/update`, à portée environnement ou globale.

La migration 132 ajoute le singleton de politique et les réservations en SQLite/PostgreSQL. Chaque mutation prend le verrou de la politique avant celui de l'espace. Les CPU sont comptés en entiers de milliardième de CPU, la mémoire en octets ; les conversions de capacité arrondissent vers le bas et celles des demandes/réserves vers le haut. Les deux révisions sont contrôlées dans la transaction. La révision de politique change seulement avec sa configuration, afin que deux espaces puissent réserver simultanément avec la même politique si leurs montants cumulés tiennent.

Réserver ou redimensionner met à jour le budget demandé CPU/RAM et la réservation ensemble. La modification ordinaire des budgets CPU/RAM d'un espace réservé est refusée ; utiliser `reserve` pour le redimensionner. Les métadonnées et le budget de stockage indicatif restent modifiables. Une répétition sans effet avec les révisions courantes conserve les révisions et dates. La réduction d'une politique sous les réservations existantes et son rattachement à un autre moteur alors que des réservations existent sont refusés.

Une réservation persiste après redémarrage. La libération fonctionne même si le moteur ne répond plus, rend la capacité une seule fois et conserve le budget demandé. La lecture de la politique reste disponible hors ligne, avec une observation indisponible et `admissionReady=false`. Le retour de migration vers 131 retire le registre et la politique, préserve les espaces/projets et leurs budgets demandés ; une remontée exige une nouvelle configuration et de nouvelles réservations.

### Plan d'application à un projet existant — lecture seule

Cette étape prépare les plafonds d'un projet existant à partir de la réservation d'un espace actif et vide :

```bash
nestor --agent 0 projects spaces application plan <space-id> \
  --project <project-id> --revision <space-revision> \
  --policy-revision <policy-revision> --json
```

La route `POST /api/agents/{id}/projects/hosting/spaces/{spaceId}/application/plan` exige `projects:read`, `containers:read` et `environment-settings:read` à portée environnement ou globale. Elle retourne les identités exactes, les révisions, les empreintes du moteur et du Compose, le contenu proposé et une expiration à 30 secondes, attente du verrou comprise. La CPU et la RAM viennent de la réservation ; la limite totale mémoire+swap proposée égale la RAM, sans allocation supplémentaire de swap. La proposition est rechargée par Compose : si sa représentation CPU ne restitue pas exactement les nanoCPU réservés, le plan est refusé. Le registre n'est pas arrondi pour rendre la proposition acceptable.

Cette tranche accepte un projet non archivé, non lié à GitOps, non rattaché à un espace, avec une seule source Compose littérale, un service et un conteneur existant. Les répliques, constructions, hooks/jobs, profils, sources Compose multiples, fichiers d'environnement non vides, `env_file`, `label_file`, configurations/secrets externes, interpolation et symlinks sont refusés. Les déclarations de réservations Compose ne peuvent pas dépasser les plafonds proposés. Les révisions, l'inventaire, la cible, la source et l'identité du projet sont relus avant la réponse.

Le répertoire du projet doit contenir exactement un fichier parmi les six noms déjà reconnus : `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`, `podman-compose.yaml` et `podman-compose.yml`. Il doit s'agir d'un fichier régulier d'au plus 1 MiB, sans fichier Compose de surcharge. Une source absente, ambiguë, non régulière ou trop volumineuse est refusée.

Les labels Compose du conteneur doivent désigner le même répertoire absolu et l'unique fichier Compose effectivement lu. Un autre répertoire, un chemin relatif, plusieurs fichiers ou des labels d'origine manquants sont refusés. Cette tranche ne déduit pas de correspondance entre des namespaces de chemins différents.

Le plan ne crée aucune liaison et ne change ni fichier, ni conteneur, ni réservation. Le candidat reste compté dans l'inventaire externe et la réservation de l'espace reste occupée séparément ; le transfert de comptabilité devra être explicite et atomique lors de l'application future. `budgetsEnforced`, `runtimeChanged` et `composeChanged` restent `false`. L'expiration borne l'observation, sans garantir que l'hôte reste inchangé pendant ce délai. Le plan et son empreinte ne sont pas un jeton d'application ; aucune route d'application n'est fournie et toutes les validations devront être reprises lors de cette future opération.

### Préparation durable et reprise du journal

La migration 133 ajoute `hosting_applications`. Une préparation enregistre les identités du projet, de la réservation, du moteur et du conteneur, le chemin Compose, les empreintes des contenus actuel/proposé et des limites Docker observées, ainsi que les révisions et budgets. Le contenu Compose et ses éventuelles valeurs sensibles ne sont pas copiés dans ce journal.

```bash
nestor --agent 0 projects spaces application prepare <space-id> \
  --operation <uuid> --project <project-id> \
  --revision <space-revision> --policy-revision <policy-revision> --json
nestor --agent 0 projects spaces application list <space-id> --json
nestor --agent 0 projects spaces application get <space-id> <uuid> --json
nestor --agent 0 projects spaces application check <space-id> <uuid> --json
nestor --agent 0 projects spaces application cancel <space-id> <uuid> --revision 1 --json
```

L'UUID, canonique, en minuscules et non nul, est choisi par le client avant l'envoi. Après une réponse perdue ou un redémarrage, renvoyer **le même UUID et la même demande** retourne l'enregistrement existant, même si le moteur ne répond plus. Si l'identifiant a été perdu, `list` permet de le retrouver dans l'historique paginé de l'espace. Une demande différente avec cet UUID est refusée ; rejouer une préparation annulée retourne son historique sans la réactiver. Cette relecture ne réactualise pas l'observation.

| Action    | Effet persistant                                                                       | Compose et Docker                   |
| --------- | -------------------------------------------------------------------------------------- | ----------------------------------- |
| `prepare` | Journal `prepared`, révision 1 ; révision de l'espace avancée ; réservation retenue    | Lecture et vérification uniquement  |
| `list`    | Aucun ; historique paginé, au plus 100 opérations par page                             | Aucun accès nécessaire au moteur    |
| `get`     | Aucun ; lit aussi l'historique annulé                                                  | Aucun accès nécessaire au moteur    |
| `check`   | Aucun ; compare une observation fraîche aux références préparées                       | Lecture uniquement ; dérive refusée |
| `cancel`  | Journal `cancelled`, révision 2 ; révision de l'espace avancée ; réservation conservée | Aucun accès nécessaire au moteur    |

Une préparation active est unique par espace, projet et couple moteur/conteneur. Les mutations Hosting prennent le même verrou de politique avant celui de l'espace : la préparation bloque la reconfiguration de cette politique et la modification, libération, suppression, archivage ou modification des rattachements de son espace. Elle empêche aussi de rattacher le projet préparé à un autre espace. Les réservations d'autres espaces restent possibles si la capacité suffit. L'annulation lève ce blocage ; la libération de la réservation reste une action séparée. Une préparation n'expire pas automatiquement et conserve donc sa réservation jusqu'à annulation explicite.

Toutes ces routes exigent `projects:read`, `containers:read` et `environment-settings:read` à portée globale ou environnement ; préparer/annuler exige aussi `projects:update`. La révision passée à `cancel` est celle du journal, pas celle de l'espace. Une nouvelle tentative d'annulation reprend la révision 1 de la demande initiale. La migration descendante refuse un journal contenant une préparation active ; après annulation, elle supprime le journal en conservant les espaces et réservations des migrations 131/132.

Les modifications ordinaires du projet ne sont pas gelées par cette préparation. `check` relit les références et refuse une source, un chemin, une identité ou des limites CPU/RAM/swap différents. Il ne prétend pas mesurer l'application physique des plafonds. Le budget reste compté dans la réservation et le conteneur dans l'inventaire externe ; aucun transfert de comptabilité n'est effectué. `budgetsEnforced`, `runtimeChanged` et `composeChanged` restent `false`.

### Coordination des opérations ordinaires

La modification CPU/RAM d'un service Nestor garde désormais le verrou du projet puis celui de l'ID exact du conteneur pendant la relecture, l'écriture du Compose, la mise à jour Docker et la lecture du résultat. Une édition du projet attend la fin de cette séquence. Les références par nom, ID court et ID complet convergent vers le même verrou ; une cible disparue ou remplacée pendant l'attente est refusée.

Le scan des projets ignore provisoirement les projets occupés, puis les reprend au passage suivant. Il relit l'identité et la présence de la source avant un nettoyage, sans attendre un verrou de projet alors qu'il détient son verrou global de scan. La synchronisation GitOps d'un projet existant garde le verrou depuis la préparation des fichiers jusqu'à leur promotion ou leur restauration après échec, et relit le rattachement avant de commencer.

Les adoptions GitOps prennent aussi ce verrou avant d'insérer la synchronisation et de rattacher le projet. Les modifications et suppressions prennent d'abord l'admission de la synchronisation, puis les verrous des projets concernés dans un ordre stable, et relisent les rattachements avant leur transaction. Une reliaison automatique refuse une synchronisation supprimée ou modifiée, un projet renommé entre-temps ou une ancienne référence qui désigne encore un projet existant. En mode répertoire, la création du projet et sa liaison sont atomiques ; la promotion du dossier et son éventuelle annulation sont également protégées contre le scan. En mode fichier unique, la création ordinaire précède une liaison atomique ; un refus de liaison conserve le projet créé sans le supprimer. Les réconciliations de démarrage utilisent les verrous de projet et les mêmes contrôles de base ; elles précèdent le démarrage du moteur de tâches.

La reprise des renommages relit chaque journal sous le verrou du projet et vérifie ensemble son ID, son nom et son chemin. La récupération des statuts relit le projet et conserve un statut déjà terminé ou un archivage intervenu pendant l'attente. La reprise d'un redéploiement de conteneur verrouille les IDs de l'ancien conteneur et du remplaçant dans un ordre stable, puis relit le journal et les inspections avant une restauration ou une suppression.

Cette coordination est locale au processus. Une préparation `prepared` n'empêche toujours pas une modification ordinaire ; son contrôle détecte ensuite la dérive. Un échec Docker après l'écriture du Compose conserve le comportement existant : le fichier proposé reste en place. La protection durable d'une application Hosting, sa reprise et son transfert de comptabilité restent à implémenter. Les résultats correspondant à cette tranche figurent dans la PR ; le scénario reproductible est décrit dans le guide d'intégration.

**Suite H03, dans l'ordre :**

1. Achever la coordination des transferts, sauvegardes/restaurations et « Confier à Nestor ». Prévoir les opérations qui créent un nouvel ID et les modifications Docker externes ; les verrous locaux ne les couvrent pas tous. Relier ensuite les chemins ordinaires déjà coordonnés à la garde durable d'application Hosting.
2. Étendre le journal à l'écriture du Compose et à la mise à jour Docker, puis vérifier les limites relues et transférer atomiquement la comptabilité. Traiter les interruptions entre ces étapes et le retrait en conservant la réservation jusqu'à confirmation.
3. Comptabiliser avant leur lancement les opérations temporaires, notamment Mes PC et le partage de packs Minecraft, puis répartir les plafonds entre plusieurs services et répliques.
4. Qualifier les plafonds sur un vrai moteur sous charge CPU/RAM et ajouter un fournisseur de quotas disque.

Les migrations 131/132 sont conservées sans modification ; la migration 133 ajoute le journal de préparation. La méthode de vérification et les limites de qualification sont décrites dans [HOSTING_INTEGRATION.md](HOSTING_INTEGRATION.md).

L'intégration de Nestor 0.4.14 ajoute trois contraintes à cette suite :

- Vérifier les valeurs brutes du moteur : l'interface peut afficher « sans limite » pour un plafond égal aux ressources totales de l'hôte.
- Protéger les modifications ordinaires des projets, les changements de ressources et la reprise d'applications externes pendant une application de budget ; la garde doit suivre l'identifiant exact du conteneur et couvrir l'écriture Compose puis l'opération moteur.
- Comptabiliser les conteneurs auxiliaires. Les fonctions de scan/réveil des PC et de partage de packs Minecraft ne définissent pas toutes un plafond CPU : elles sont comptées par leur usage mesuré pendant qu'elles tournent ; les étiquettes internes ne donnent aucune exemption.

## Décisions de conception

### Un espace est rattaché à un hôte

Un espace regroupe ses projets, ses réseaux, ses volumes, ses règles d'accès et ses allocations. Il possède un identifiant stable, un nom, une destination et un usage (`développement`, `test`, `production`). La destination locale conserve l'identifiant d'environnement existant `0` ; les espaces ne remplacent pas les environnements/agents d'Arcane.

Le domaine Hosting orchestre les services existants de projet, conteneur, GitOps et sauvegarde. Il ne lance pas un second moteur Compose. Les contrats partagés vont dans `types/`, les routes suivent Huma et `RegisterWithPermission`, et les droits restent vérifiés côté serveur.

### Budget, plafond et consommation sont distincts

| Valeur             | Signification                                    | Condition pour l'afficher comme appliquée                                                    |
| ------------------ | ------------------------------------------------ | -------------------------------------------------------------------------------------------- |
| Budget CPU         | Capacité acceptée par le planificateur de Nestor | Admission effectuée avec les autres allocations et la réserve de l'hôte                      |
| Plafond CPU        | Temps CPU maximal des processus concernés        | Valeur relue dans Docker/cgroups ; ce n'est pas un cœur dédié ni une garantie de performance |
| Budget RAM         | Capacité prévue pour l'espace                    | Admission transactionnelle, sans double allocation concurrente                               |
| Plafond RAM        | Limite mémoire imposée par le noyau              | Limite mémoire et politique de swap vérifiées sur l'hôte                                     |
| Budget de stockage | Capacité prévue pour les données                 | Comptabilisation des volumes, journaux, images et sauvegardes selon leur périmètre           |
| Quota de stockage  | Refus d'écriture au-delà d'une taille            | Mécanisme de quota du système de fichiers activé et vérifié                                  |
| Consommation       | Mesure observée à un instant donné               | Source, date et état de fraîcheur connus                                                     |

Les plafonds CPU/RAM s'appuient sur [Docker](https://docs.docker.com/engine/containers/resource_constraints/) et les contrôleurs [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html). Le contrôle d'admission doit garder une réserve pour le système, Nestor et les opérations de construction/sauvegarde. Il ne suffit pas de comparer une nouvelle allocation à la RAM momentanément libre.

Le stockage persistant demande un support explicite, par exemple des [quotas de projet XFS](https://docs.redhat.com/en/documentation/red_hat_enterprise_linux/7/html/storage_administration_guide/xfsquota) ou un [dataset ZFS avec quota](https://openzfs.github.io/openzfs-docs/man/7/zfsprops.7.html). L'option Docker `storage-opt size` concerne la couche inscriptible du conteneur et dépend du pilote ; elle ne plafonne pas les [volumes persistants](https://docs.docker.com/engine/storage/volumes/). Une plateforme sans quota disponible affiche « budget indicatif » et refuse toute promesse de quota strict.

Un espace contenant plusieurs services doit limiter leur ensemble. La première stratégie peut répartir des plafonds entre les services et toutes leurs répliques ; un cgroup parent nécessite une intégration hôte et une qualification propres. Les constructions, tâches ponctuelles et anciens conteneurs encore actifs doivent aussi être comptés.

### Accès distant privé par défaut

| Mode                          | Usage prévu                                                      | Dépendances et preuve attendue                                                                     |
| ----------------------------- | ---------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Local                         | Développement sur l'hôte ou le réseau local explicitement choisi | Liaison réseau contrôlée ; aucune ouverture Internet automatique                                   |
| Privé avec Tailscale          | Accès depuis ses appareils ou ceux de son équipe                 | Appareils inscrits au tailnet, règles d'accès et HTTPS ; essai depuis un autre réseau              |
| URL avec Cloudflare Access    | Tests via navigateur avec authentification                       | Domaine, Tunnel et politique Access ; refus d'un utilisateur non autorisé                          |
| Public avec Cloudflare Tunnel | Application destinée à Internet                                  | Publication explicite de cette application ; contrôle du routage et de son authentification propre |

[Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve) reste accessible au tailnet ; il ne rend pas une application publique. [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/) établit une connexion sortante et évite d'ouvrir un port entrant sur la box. Pour une URL de test protégée, [Access](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/) doit être configuré avant de publier la route. Un tunnel seul n'est pas une authentification.

L'administration Nestor reste privée. Une exposition d'application ne publie ni son socket Docker, ni sa base de données, ni les autres services de son espace. Le premier périmètre distant couvre les applications HTTP/HTTPS ; les serveurs de jeu et les protocoles TCP/UDP demandent un parcours séparé.

## Plan ordonné

Les statuts concernent la fonction complète décrite, pas la seule présence de fichiers. Les briques existantes sont mentionnées pour éviter de les compter comme nouveaux travaux.

| ID  | Priorité | Travail                                                               | Dépendances                              | État                                                                                             |
| --- | -------- | --------------------------------------------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------ |
| H01 | P0       | Contrats Hosting, validation et diagnostic des capacités de l'hôte    | Services Docker et permissions existants | Implémenté : préparation et diagnostic API/CLI ; qualification sur hôte réel à faire             |
| H02 | P0       | Création, modification, archivage et rattachement des espaces/projets | H01                                      | Implémenté : API/CLI et budgets indicatifs ; qualification dans la PR                            |
| H03 | P0       | Admission des budgets et application des plafonds CPU/RAM/stockage    | H01, H02                                 | En cours : réservation, plan et préparation durable ; application des plafonds et quotas à faire |
| H04 | P0       | Réseaux, volumes, secrets et permissions propres à chaque espace      | H02                                      | À faire                                                                                          |
| H05 | P0       | Déploiement d'une application dans un espace via le moteur existant   | H03, H04                                 | Commencé : génération du Compose ; moteur existant réutilisé                                     |
| H06 | P0       | Parcours Hosting dans l'interface et intégration à l'accueil          | H01–H05                                  | À faire ; gestion des applications déjà présente                                                 |
| H07 | P0       | Routage HTTP/HTTPS par application avec proxy inverse                 | H04, H05                                 | À faire                                                                                          |
| H08 | P0       | Accès distant Tailscale, puis Cloudflare Tunnel/Access                | H07                                      | À faire                                                                                          |
| H09 | P1       | Déploiement depuis GitHub et mises à jour reproductibles              | H05 ; GitOps existant                    | Fait en 0.4.42 : commit et images épinglés, retour à une version, journaux bornés                |
| H10 | P1       | Commandes Hosting dans la CLI existante                               | H02, H05, H08                            | Fait en 0.4.43 : `nestor deploy`, livré avec chaque version pour Linux, macOS et Windows         |
| H11 | P1       | Vue consommation/budgets/plafonds, alertes et historique              | H03, H05                                 | Fait en 0.4.39 : mesures datées, historique de 7 jours, alertes                                  |
| H12 | P1       | Sauvegarde/restauration d'espace et retour à une version              | H02, H05 ; sauvegardes existantes        | Fait en 0.4.40 : copie par groupe, version des images, copie avant chaque mise à jour            |
| H13 | P1       | Espaces de test temporaires, expiration et arrêt automatique          | H05, H12                                 | Fait en 0.4.41 : durée au choix, arrêt sans suppression, copie d'une appli à côté                |
| H14 | P2       | Isolation par VM pour les usages qui la nécessitent                   | MVP Docker qualifié                      | À étudier                                                                                        |
| H15 | P2       | Placement et gestion d'espaces sur plusieurs hôtes                    | H01–H12 ; agents existants               | À faire                                                                                          |

### H01 — Contrats et diagnostic

- Définir les demandes d'allocation, les capacités et les raisons de refus avec des unités explicites.
- Lire les capacités du Docker ciblé : système, CPU, mémoire, cgroups, mode rootless et restrictions connues. Une information absente reste inconnue.
- Distinguer une validation de demande, un aperçu et une opération appliquée. Une prévisualisation ne réserve aucune ressource.
- **Acceptation :** demande invalide refusée avant mutation ; hôte indisponible signalé ; réponse sans capacité inventée ; permissions cohérentes avec la destination.

### H02 — Espaces persistants

- Persister identité, destination, propriétaire, usage et budget avec migrations SQLite/PostgreSQL réversibles.
- Rattacher les projets par identifiant stable et interdire un rattachement incompatible avec la destination.
- Archiver sans supprimer les données. Refuser une suppression qui laisserait des ressources orphelines ; prévoir un parcours explicite pour les données.
- **Acceptation :** relecture après redémarrage, noms concurrents traités, droits de lecture/écriture séparés, migrations aller/retour vérifiées.

### H03 — Ressources réellement contrôlées

- Réserver atomiquement la capacité disponible après déduction de la réserve hôte et des allocations existantes ; libérer à la fin de l'opération prévue.
- Répartir les plafonds CPU/RAM entre les services et répliques ; définir le swap. Persister dans le Compose de référence pour conserver les choix après redéploiement.
- Ajouter le stockage en deux étapes : comptabilisation/budget, puis fournisseur de quotas pour un système de fichiers qualifié. Ne pas modifier le partitionnement ni formater de disque automatiquement.
- Détecter la dérive entre demande, configuration et état Docker. Une erreur laisse un état explicite et réconciliable.
- **Acceptation :** deux demandes simultanées ne dépassent pas la capacité ; charge CPU plafonnée ; pression RAM contenue ; répliques comptées ; refus d'écriture au quota de volume prouvé sur le fournisseur retenu.

### H04 — Isolation

- Réseaux et volumes propres à l'espace, secrets non retournés par les listes et journaux expurgés.
- Contrôler les chemins de montage, les ports et les privilèges du parcours Hosting. Une application ne reçoit pas le socket Docker.
- Conserver le modèle d'administration de confiance de Nestor ; ne pas présenter Docker seul comme une séparation équivalente à une VM pour du code hostile.
- **Acceptation :** un utilisateur ne lit/modifie pas l'espace auquel il n'a pas accès ; un service ne rejoint pas par défaut les données ou le réseau d'un autre espace ; ports inattendus absents.

### H05 — Déploiement

- Commencer par une image et/ou un Compose explicite. Réutiliser `ProjectService`, son espace de travail, ses verrous et ses opérations ; ne pas dupliquer `docker compose` dans Hosting.
- Valider, réserver, déployer, vérifier puis publier l'état. Définir la reprise après interruption de chaque étape et la libération des ressources après échec.
- Garder séparés la réussite du déploiement et l'état de santé de l'application.
- **Acceptation :** application et base de test démarrées dans un espace ; erreur reproductible expliquée ; relance sans doublon ; arrêt/redémarrage sans perte des volumes.

### H06 — Interface

- Ajouter « Hébergement » avec liste d'espaces, création, ressources et état. Réutiliser la gestion d'application et les composants partagés.
- Afficher clairement les valeurs proposées, les plafonds vérifiés, le stockage indicatif et les capacités indisponibles.
- Ajouter les traductions via Paraglide, attendre l'environnement sélectionné et invalider les données lors d'un changement d'hôte.
- **Acceptation :** parcours complet à l'écran avec preuves avant/après, erreurs serveur visibles, navigation cohérente sur mobile et changement d'hôte sans données mélangées.

### H07–H08 — URL et accès distant

- Qualifier un proxy inverse (Traefik proposé) avec noms d'hôtes uniques, routage explicite, HTTPS et prise en charge WebSocket.
- Commencer par l'accès privé Tailscale. Intégrer ensuite Tunnel/Access en conservant séparées connexion au fournisseur, route et politique d'authentification.
- Stocker les secrets fournisseur via le mécanisme de secrets existant. Prévoir révocation et fermeture d'une route sans détruire l'application.
- **Acceptation :** essai depuis une connexion extérieure ; certificat valable ; utilisateur autorisé accepté et utilisateur non autorisé refusé ; redémarrage du tunnel récupéré ; retrait de route effectif ; administration Nestor toujours privée.

### H09–H10 — Git et CLI

- Réutiliser les dépôts et synchronisations GitOps. Épingler le commit et l'image construite ; garder les journaux de construction et leur propre budget.
  - Une version est un commit. Les images construites portent son empreinte ; celles des deux versions précédentes restent sur le serveur, les autres se reconstruisent à la demande.
  - Ce que le dépôt a changé est reporté dans les fichiers de l'application ; ce que son propriétaire y a modifié garde le dernier mot. Une version qui ne tient pas ramène la précédente.
  - Ces applications ne changent jamais de version sans quelqu'un pour le demander.
- Ajouter les commandes au CLI du dépôt avec authentification, sélection de destination, sortie JSON, codes d'erreur et attente du résultat réel.
- Commencer par un dépôt avec Dockerfile/Compose ; la détection automatique des frameworks est un travail ultérieur.
- **Acceptation :** même commit redéployable ; secret Git absent des journaux ; une commande crée/déploie dans l'espace et retourne une URL seulement après confirmation de son routage.
  - `nestor deploy <adresse>` installe l'application d'un dépôt, ou l'amène à la dernière version de sa branche si elle est déjà là ; `--group` la range dans un espace, `--commit` demande une version précise. L'adresse n'est donnée qu'une fois la page confirmée.
  - Codes de retour distincts : élément manquant, dépôt illisible, construction ou démarrage en échec, délai dépassé. `--json` donne le même résultat à un script, échec compris.
  - Limite : le dépôt est lu et construit sur le serveur de Nestor lui-même (destination `0`) ; les autres hôtes relèvent de H15.

### H11–H13 — Exploitation et tests temporaires

- H11 : réutiliser les statistiques Docker, agréger par espace, dater les mesures et alerter sur dépassement, données périmées, disque et tunnel indisponible.
- H12 : sauvegarder la configuration et les données de façon cohérente, vérifier une restauration sur un espace distinct et documenter la conservation. Le retour à une image précédente ne restaure pas automatiquement une base migrée.
  - Chaque copie note l'image exacte de chaque service (empreinte et version). Un retour remet cette image avec les données de la même copie, en la téléchargeant par son empreinte si elle n'est plus là : revenir à une image sans ses données laisserait une base déjà migrée.
  - Conservation : les copies du planning suivent son réglage (7 par défaut) ; les copies faites avant une mise à jour sont gardées à part, 3 versions par application ; les copies de sécurité d'un retour servent à l'annuler pendant 7 jours.
  - Une image partagée avec une autre application, ou construite sur le serveur, garde sa version actuelle ; l'interface le dit.
- H13 : appliquer durée de vie et arrêt automatique seulement aux espaces explicitement temporaires ; conserver la politique de données, prévenir et distinguer arrêt de suppression.
- **Acceptation :** une alerte est observable ; une sauvegarde se restaure avec ses données ; l'expiration survit au redémarrage et n'affecte pas un espace de production.

### H14–H15 — Extensions

- H14 : décider du besoin de VM après qualification du MVP. Évaluer KVM, stockage, réseau et délégation sans ajouter un hyperviseur au premier lot.
- H15 : réutiliser les agents pour les hôtes distants ; répartir la capacité par destination, traiter les déconnexions et documenter les conditions de déplacement des données.
- **Acceptation :** aucun placement sur un hôte déconnecté ; budget et identité conservés ; transfert de données vérifié avant tout basculement.

## Conditions de validation du MVP

- [ ] Hôte Linux compatible identifié et capacités effectivement lues.
- [ ] Deux espaces isolés, chacun avec une application et des données persistantes.
- [ ] Budgets admis sans double allocation ; réserve hôte conservée.
- [ ] Plafonds CPU/RAM relus et comportement observé sous charge.
- [ ] Stockage affiché comme indicatif ou quota vérifié, sans confusion.
- [ ] Redéploiement et redémarrage conservent les ressources et données attendues.
- [ ] URL privée joignable hors du domicile, accès refusé aux personnes non autorisées.
- [ ] Publication publique facultative, sans exposition de l'administration ni des bases.
- [x] Sauvegarde restaurée dans un autre espace avant d'héberger des données importantes.
- [ ] Commandes de formatage/lint du dépôt et vérification ciblée documentées avec leurs résultats réels.

Une étape passe à « validée » après une preuve d'exécution correspondant à ses critères. Une compilation, une relecture ou une maquette seule ne valide ni une limite noyau, ni un quota disque, ni un accès depuis Internet.
