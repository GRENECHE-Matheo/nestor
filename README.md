<div align="center">

<img src="backend/resources/images/icon-192x192.png" alt="Nestor" width="96" />

# Nestor

**Ton serveur maison, simplement.** · _Your home server, simply._

**[nestor.fanixstudio.com](https://nestor.fanixstudio.com)** : le site, avec le film de 44 secondes · _the website, with a 44-second film_

</div>

> [!NOTE]
> **En cours d'amélioration (bêta).** Nestor marche déjà, mais il change vite.
> Un souci, une idée ? [Signalez-le ou proposez-la ici](https://github.com/GRENECHE-Matheo/nestor/issues/new/choose).
> _**Work in progress (beta).** Nestor already works but changes fast.
> Found a problem or have an idea? [Tell us here](https://github.com/GRENECHE-Matheo/nestor/issues/new/choose)._

## Français

Nestor gère ton serveur maison depuis une interface web simple, en français et dans 23 autres langues.

- **Accueil façon tableau de bord** : une tuile par appli, trouvée toute seule dans Docker, avec son icône ;
  widgets (heure, météo, serveur, conteneurs, notes) et recherche rapide (`/` ou Ctrl+K).
- **Serveurs de jeu** (Minecraft…) affichés avec l'adresse à donner aux joueurs.
- **Gérer une appli au même endroit** : démarrer, arrêter, redémarrer, et régler sa mémoire et son processeur,
  sans la redémarrer.
- **Accéder de partout** : Nestor rejoint tout seul ton réseau privé Tailscale, et t'ouvre tes applis hors de chez toi en
  HTTPS, sans rien ouvrir sur Internet.
- **Mettre un site en ligne** : lâche le dossier de ton site sur l'accueil, Nestor l'affiche chez toi ; une nouvelle version se
  lâche pareil, et tu peux revenir à celle d'avant.
- **Partage de fichiers** : les dossiers de ton serveur s'ouvrent sur Windows, Mac, Linux, iPhone et Android, avec un nom et
  un mot de passe par personne.
- **Appli de bureau** pour Windows et Linux : elle trouve ton serveur toute seule et se met à jour.
- **Appli Android** : tes applis et leur état, tes PC à allumer depuis l'écran d'accueil, et une alerte en cas de souci.
- Le reste d'un gestionnaire Docker complet (piles Compose, images, volumes, réseaux, journaux, mises à jour),
  rangé dans « Avancé ».

### Installer

**Chez toi**, sur un PC, un mini-PC ou un Raspberry Pi sous Linux (64 bits). Nestor s'ouvre depuis les appareils de ta
maison, sans nom de domaine :

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh
```

**Avec un nom de domaine et HTTPS automatique**, sur un serveur loué (VPS) ou chez toi. Le nom doit pointer vers le serveur,
et les ports 80 et 443 être ouverts :

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
```

S'il manque Docker, le script propose de l'installer. Le script installe Nestor dans `/opt/nestor`, puis affiche l'adresse et le **code d'installation**. Ce code est demandé
quand on crée le premier compte : seule la personne qui a accès au serveur peut donc le créer.
Pour le retrouver plus tard : `cd /opt/nestor && docker compose logs nestor | grep setupCode`.

Tu préfères tout faire à la main ? Les fichiers [`install/compose.maison.yaml`](install/compose.maison.yaml) (chez toi) et
[`install/compose.yaml`](install/compose.yaml) (avec un nom de domaine) expliquent chaque étape.

**L'appli de bureau** (Windows, Linux) se télécharge dans les [versions](https://github.com/GRENECHE-Matheo/nestor/releases),
comme **l'appli Android** (`Nestor-Android.apk`). Dans Nestor, ton compte → « Téléphones reliés » montre le code à scanner.

### La commande nestor

Pour les habitués du terminal, les scripts et les automatismes : installer une appli depuis son dépôt, la mettre à jour,
revenir à une version d'avant. Chaque [version](https://github.com/GRENECHE-Matheo/nestor/releases/latest) contient la
commande pour Linux, macOS et Windows (fichiers `nestor-cli-…`). Par exemple, sous Linux :

```sh
curl -fL https://github.com/GRENECHE-Matheo/nestor/releases/latest/download/nestor-cli-linux-amd64 -o nestor
sudo install nestor /usr/local/bin/nestor
```

Crée une clé API dans Nestor, sur la page de ton compte, puis donne-la à la commande (elle te la demande sans l'afficher) :

```sh
nestor config set server-url http://192.168.1.50:3552
nestor config set api-key
```

Il ne reste qu'à donner l'adresse d'un projet :

```sh
nestor deploy https://github.com/example/app
```

Nestor construit l'appli, la lance, attend que sa page réponde, puis donne son adresse. La même commande la met à jour plus
tard, sans toucher à ses réglages ni à ses données. Si la nouvelle version ne démarre pas, celle d'avant revient.
Options, codes de retour, sortie JSON et exemple pour GitHub Actions : [le mode d'emploi complet](cli/README.md) (en anglais).

## English

Nestor manages your home server from a simple web interface: a home page with a tile for each app found in Docker,
widgets and quick search; game servers shown with the address players join; one place per app to start, stop and
set its memory and CPU limits without a restart; websites put online at home by dropping their
folder on the home page; a desktop app for Windows and Linux that finds your server by itself
and updates itself; an Android app that shows your apps, turns your PCs on and warns you when something is wrong; and a full
Docker manager (Compose stacks, images, volumes, networks, logs, updates) under "Advanced".

**Install at home**, on a PC, a mini PC or a Raspberry Pi running 64-bit Linux. Nestor opens from the devices of your home
network, with no domain name:

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo NESTOR_LANG=en sh
```

**Install with a domain name and automatic HTTPS**, on a rented server (VPS) or at home. The name must point to the server,
with ports 80 and 443 open:

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo NESTOR_LANG=en sh -s -- nestor.example.com
```

The script prints the address and a **setup code**, asked for when the first account is created, so only
whoever runs the server can create it. The desktop app and the Android app are in the [releases](https://github.com/GRENECHE-Matheo/nestor/releases).

**The nestor command** installs apps from their repository, updates them and manages the server from a terminal, a script or
your CI: see [its manual](cli/README.md).

## Sécurité · Security

- Garde Nestor sur ton réseau local, sur ton réseau privé (« Accéder de partout ») ou derrière un proxy inverse en HTTPS :
  il contrôle Docker.
  _Keep Nestor on your local network, on your private network ("Access from anywhere") or behind an HTTPS reverse proxy:
  it controls Docker._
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
