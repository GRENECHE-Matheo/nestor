<div align="center">

<img src="backend/resources/images/icon-192x192.png" alt="Nestor" width="96" />

# Nestor

**Ton serveur maison, simplement.** · _Your home server, simply._

</div>

> [!NOTE]
> Nestor est en développement : il n'y a pas encore de version à installer.
> _Nestor is under development: there is no release to install yet._

## Français

Nestor gère ton serveur maison depuis une interface web simple, en français et dans 23 autres langues :
conteneurs et piles Docker (Compose), images, volumes, réseaux, journaux et mises à jour.

À venir : un accueil avec des tuiles et des icônes pour tous tes services, des statistiques en direct,
des alertes, une appli pour PC et des mises à jour automatiques.

## English

Nestor manages your home server from a simple web interface: Docker containers and Compose stacks,
images, volumes, networks, logs and updates. Coming next: a home page with service tiles and icons,
live statistics, alerts, a desktop app and automatic updates.

## Sécurité · Security

- Garde Nestor sur ton réseau local, ou derrière un proxy inverse en HTTPS : il contrôle Docker.
  _Keep Nestor on your local network, or behind an HTTPS reverse proxy: it controls Docker._
- Donne-lui Docker au travers d'un proxy de socket filtrant plutôt que le socket brut.
  _Give it Docker through a filtering socket proxy rather than the raw socket._
- Une faille ? Signale-la en privé : onglet **Security** → **Report a vulnerability** (voir [SECURITY.md](SECURITY.md)).
  _Found a vulnerability? Report it privately from the **Security** tab (see [SECURITY.md](SECURITY.md))._

## Développement · Development

Outils : Go 1.27, Node 26, pnpm 12, [just](https://github.com/casey/just), golangci-lint v2.

```sh
pnpm install
just build single all
```

Nestor suit [Arcane](https://github.com/getarcaneapp/arcane) (remote `upstream`). Après chaque fusion :
_Nestor tracks Arcane (`upstream` remote). After each merge:_

```sh
node nestor/rebrand.mjs   # renomme les textes visibles · renames user-visible text
python nestor/logo.py     # redessine le logo et les icônes · redraws the logo and icons
```

## Licence · License

BSD 3-Clause ([LICENSE](LICENSE)). Nestor est basé sur Arcane et n'est pas affilié au projet Arcane : voir [NOTICE.md](NOTICE.md).
_Nestor is based on Arcane and is not affiliated with the Arcane project: see [NOTICE.md](NOTICE.md)._
