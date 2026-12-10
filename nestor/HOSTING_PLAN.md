# Nestor Hosting — plan d'action

État au 10 décembre 2026. Ce document décrit les travaux à réaliser pour héberger des applications sur une machine locale, leur attribuer des ressources et y accéder à distance. Une ligne « à faire » n'est pas une fonctionnalité disponible.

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

## Première tranche : préparer un projet d'hébergement

La première PR commence H01, H05 et H10 avec une préparation authentifiée accessible depuis l'API et la CLI des projets. Elle génère le Compose d'une application à service unique, avec des plafonds CPU/RAM explicites et une limite totale mémoire+swap égale à la RAM demandée. Le résultat est destiné au parcours existant de création/déploiement des projets.

Lors d'une modification de la RAM par le parcours existant, la politique de swap explicite du Compose reste cohérente avec la nouvelle limite mémoire.

Un volume de données nommé est facultatif. Son éventuel budget de stockage est affiché comme indicatif : cette préparation ne crée pas de quota disque. Aucun port de l'hôte n'est publié par défaut ; l'option de publication locale se lie uniquement à l'adresse de boucle locale. Il n'y a pas d'ouverture distante automatique.

Cette tranche produit une configuration validée, pas un espace persistant ni une réservation de ressources. Les limites prennent effet seulement lors d'un déploiement réussi sur un hôte compatible. L'admission globale, les quotas, l'interface et l'URL privée restent les étapes suivantes. La validation sous charge sur Docker et l'accès depuis un réseau extérieur ne doivent pas être déduits de la seule génération du Compose.

L'API est `POST /api/agents/{id}/projects/hosting/preview`, avec la permission `projects:create` sur la destination. Le manager et la CLI doivent être construits depuis cette branche. Exemple pour la destination locale `0` :

```bash
arcane --agent 0 projects prepare-hosting \
  --name demo-test --image nginx:alpine \
  --cpus 1 --memory-mib 512 \
  --container-port 80 --host-port 8088 > compose.yaml
```

Après relecture du fichier, la création et le démarrage restent deux actions explicites :

```bash
arcane --agent 0 projects create --name demo-test -f compose.yaml
arcane --agent 0 projects up demo-test
```

L'adresse candidate est alors `http://127.0.0.1:8088` sur l'hôte Docker, seulement après démarrage réussi. Elle n'est pas accessible depuis un autre appareil. Omettre `--host-port` évite toute publication de port. Voir le [guide CLI](../cli/README.md#prepare-a-local-hosting-project) pour la compilation, les options de volume et la sortie JSON.

## H02 — Enregistrer les espaces et leurs projets

La deuxième tranche ajoute les espaces persistants à l'API et à la CLI, dans la même branche. La [PR de travail](https://github.com/GRENECHE-Matheo/nestor/pull/2) contient les résultats de qualification de la révision publiée.

Chaque espace possède un identifiant stable, un nom unique sur l'hôte, une description, un usage (`development`, `test`, `production`), des budgets demandés et une révision. La destination est la base de l'agent sélectionné : les espaces de deux hôtes ne sont pas mélangés dans la base du manager. La migration 131 ajoute les tables d'espaces et de rattachements, avec un retour arrière qui préserve les projets existants.

Les champs `cpuBudget`, `memoryBudgetMiB` et `storageBudgetMiB` sont des intentions enregistrées. Zéro signifie « non renseigné » ; `budgetsEnforced` reste `false`. Le contrôle des capacités, la réservation et l'application de ces budgets appartiennent à H01/H03.

Un projet existant appartient à zéro ou un espace sur son hôte. Le rattachement ne déplace ni fichier, ni volume, ni conteneur. Détacher conserve le projet. Supprimer un projet par le parcours existant supprime uniquement son rattachement en cascade. L'archivage et la suppression d'un espace exigent qu'il soit vide ; restaurer un espace archivé restaure ses métadonnées.

Toutes les modifications exigent la révision courante, y compris les rattachements. Une révision dépassée produit un conflit `409` ; une répétition sans changement, avec la révision courante, conserve la révision et la date de modification. La révision protège les mutations de l'API des espaces ; le nettoyage automatique d'un rattachement après suppression d'un projet ne l'incrémente pas. Les contraintes de base empêchent les doubles rattachements et la suppression d'un espace encore référencé.

Les permissions `projects:list/read/create/update/archive/delete` sont requises à la portée de l'environnement ou globale. Un droit sur un seul projet ne donne aucun droit de gestion de tous les espaces. `ownerId` enregistre l'acteur authentifié sur la destination, sans lui accorder de droits supplémentaires. Sur un agent distant, cet acteur peut être l'identité technique de l'agent ; il ne constitue pas une preuve de l'identité humaine ayant appelé le manager. L'attribution de droits propres à chaque espace reste H04.

Exemple avec le manager et la CLI construits depuis cette branche :

```bash
arcane --agent 0 projects spaces create --name demo-test --usage test \
  --cpu-budget 2 --memory-budget-mib 2048 --storage-budget-mib 10240 --json
arcane --agent 0 projects spaces list
arcane --agent 0 projects spaces get <space-id>
arcane --agent 0 projects spaces attach <space-id> <project-id> --revision 1
arcane --agent 0 projects spaces projects <space-id>
```

L'identifiant et la révision proviennent de la réponse réelle ; après une modification, utiliser la nouvelle révision retournée. Les listes sont paginées, avec au plus 100 éléments par requête. Le préfixe API est `/api/agents/{id}/projects/hosting/spaces`. Le [guide CLI](../cli/README.md) décrit les commandes de modification, détachement, archivage et suppression. L'interface Hosting relève de H06.

## H01 — Lire les capacités de l'hôte sélectionné

Le diagnostic est accessible avec la permission `system:read` à portée globale ou sur l'environnement sélectionné :

```bash
arcane --agent 0 system hosting-capabilities
arcane --agent 0 system hosting-capabilities --json
```

La route `GET /api/agents/{id}/system/hosting/capabilities` lit les informations du moteur compatible Docker de cette destination. Elle retourne la date d'observation, la source `docker-info`, les totaux CPU/RAM annoncés, le système, les cgroups, le mode rootless annoncé et le pilote de stockage. Elle ne remplace pas ces valeurs par les ressources du processus Nestor : le moteur peut se trouver sur un autre hôte. Un moteur désactivé ou indisponible produit une réponse `503` ; un agent absent ne provoque aucun repli sur le moteur local.

`reported` signifie que le moteur annonce une capacité, sans preuve de son application à une charge réelle. Une information absente reste `unknown` ou `null`. Les totaux ne sont ni des ressources libres, ni des budgets déjà admis. Le nom du pilote de stockage ne suffit pas à déduire une capacité libre ou un quota : les capacités disque restent inconnues et `storageQuota` vaut `unconfigured`. Les champs `admissionReady` et `budgetsEnforced` restent `false`.

Les raisons structurées expliquent les informations manquantes et les étapes non réalisées. En mode rootless, les prérequis de contrôle des ressources dépendent notamment des cgroups et de la délégation des contrôleurs ; voir la [documentation Docker](https://docs.docker.com/engine/security/rootless/tips/#limiting-resources). Ce diagnostic ne crée aucun conteneur, ne réserve aucune ressource et ne modifie aucun espace.

La qualification API/CLI et ses limites sont consignées dans la PR. Des réponses moteur simulées permettent de vérifier les cas incomplets et contradictoires, mais ne valident pas un moteur réel, Windows/WSL2, une limite sous charge ou un quota. Ces vérifications restent requises avant de valider les critères correspondants du MVP.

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

| ID  | Priorité | Travail                                                               | Dépendances                              | État                                                                                 |
| --- | -------- | --------------------------------------------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------ |
| H01 | P0       | Contrats Hosting, validation et diagnostic des capacités de l'hôte    | Services Docker et permissions existants | Implémenté : préparation et diagnostic API/CLI ; qualification sur hôte réel à faire |
| H02 | P0       | Création, modification, archivage et rattachement des espaces/projets | H01                                      | Implémenté : API/CLI et budgets indicatifs ; qualification dans la PR                |
| H03 | P0       | Admission des budgets et application des plafonds CPU/RAM/stockage    | H01, H02                                 | À faire ; limites par conteneur déjà présentes                                       |
| H04 | P0       | Réseaux, volumes, secrets et permissions propres à chaque espace      | H02                                      | À faire                                                                              |
| H05 | P0       | Déploiement d'une application dans un espace via le moteur existant   | H03, H04                                 | Commencé : génération du Compose ; moteur existant réutilisé                         |
| H06 | P0       | Parcours Hosting dans l'interface et intégration à l'accueil          | H01–H05                                  | À faire ; gestion des applications déjà présente                                     |
| H07 | P0       | Routage HTTP/HTTPS par application avec proxy inverse                 | H04, H05                                 | À faire                                                                              |
| H08 | P0       | Accès distant Tailscale, puis Cloudflare Tunnel/Access                | H07                                      | À faire                                                                              |
| H09 | P1       | Déploiement depuis GitHub et mises à jour reproductibles              | H05 ; GitOps existant                    | À faire                                                                              |
| H10 | P1       | Commandes Hosting dans la CLI existante                               | H02, H05, H08                            | Commencé : diagnostic, préparation et espaces ; orchestration complète à faire       |
| H11 | P1       | Vue consommation/budgets/plafonds, alertes et historique              | H03, H05                                 | À faire ; mesures Docker existantes                                                  |
| H12 | P1       | Sauvegarde/restauration d'espace et retour à une version              | H02, H05 ; sauvegardes existantes        | À faire                                                                              |
| H13 | P1       | Espaces de test temporaires, expiration et arrêt automatique          | H05, H12                                 | À faire                                                                              |
| H14 | P2       | Isolation par VM pour les usages qui la nécessitent                   | MVP Docker qualifié                      | À étudier                                                                            |
| H15 | P2       | Placement et gestion d'espaces sur plusieurs hôtes                    | H01–H12 ; agents existants               | À faire                                                                              |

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
- Ajouter les commandes au CLI du dépôt avec authentification, sélection de destination, sortie JSON, codes d'erreur et attente du résultat réel.
- Commencer par un dépôt avec Dockerfile/Compose ; la détection automatique des frameworks est un travail ultérieur.
- **Acceptation :** même commit redéployable ; secret Git absent des journaux ; une commande crée/déploie dans l'espace et retourne une URL seulement après confirmation de son routage. La commande `nestor deploy` n'est pas disponible tant que cette étape n'est pas livrée et distribuée.

### H11–H13 — Exploitation et tests temporaires

- H11 : réutiliser les statistiques Docker, agréger par espace, dater les mesures et alerter sur dépassement, données périmées, disque et tunnel indisponible.
- H12 : sauvegarder la configuration et les données de façon cohérente, vérifier une restauration sur un espace distinct et documenter la conservation. Le retour à une image précédente ne restaure pas automatiquement une base migrée.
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
- [ ] Sauvegarde restaurée dans un autre espace avant d'héberger des données importantes.
- [ ] Commandes de formatage/lint du dépôt et vérification ciblée documentées avec leurs résultats réels.

Une étape passe à « validée » après une preuve d'exécution correspondant à ses critères. Une compilation, une relecture ou une maquette seule ne valide ni une limite noyau, ni un quota disque, ni un accès depuis Internet.
