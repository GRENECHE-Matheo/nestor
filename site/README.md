# Le site de Nestor

Le site vitrine de [nestor.fanixstudio.com](https://nestor.fanixstudio.com), en français et en anglais. Des fichiers
simples, sans bibliothèque, sans cookie, sans mesure d'audience.

```sh
node site/build.mjs                          # construit site/dist
node site/build.mjs https://exemple.com      # pour une autre adresse
```

| Fichier                              | Rôle                                                                 |
| ------------------------------------ | -------------------------------------------------------------------- |
| `textes/`                            | Tous les textes, une langue par fichier                              |
| `page.mjs`, `style.css`, `script.js` | La page                                                              |
| `loutre.mjs`                         | La loutre, dessinée d'après le composant de l'appli                  |
| `images/`                            | Captures d'un Nestor d'essai rempli d'exemples, et icônes des applis |
| `nginx.conf`                         | Le serveur du site : sans droits, en lecture seule, sur le port 8080 |
| `film/`                              | Le film : le mouvement, les captures, les textes et le mixage        |

## Le film

Le film est une page web avancée image par image, calée sur la musique. Il faut Playwright (celui de `tests/`), ffmpeg et
Python avec numpy.

```sh
node site/film/rendre.mjs jouer                     # le regarder dans un navigateur, sans le son
node site/film/rendre.mjs vues fr captures 3000,43000   # quelques images
node site/film/rendre.mjs film fr film-fr.mp4 60    # toutes les images
python site/film/son.py son.wav                     # la musique et les bruits
```

Une fois le son ajouté, `film/nestor-fr.mp4`, `film/nestor-en.mp4` et `film/duree.txt` suffisent : le site les prend tout
seul. Les vidéos et les sons ne sont pas dans le dépôt.

## Ce qui vient d'ailleurs

- Musique du film : [« Rockets »](https://freemusicarchive.org/music/Ketsa/cc-by-free-to-use-for-anything/rockets/),
  Ketsa, [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.fr), coupée, ralentie et étouffée par endroits.
  Ce crédit suit le film partout où il est montré. Le fichier se télécharge depuis sa page, dans `film/sons/rockets.mp3`.
- Bruitages : [Mixkit](https://mixkit.co/license/), utilisables dans une vidéo mais pas redistribuables seuls.
- Icônes des applis : [Dashboard Icons](https://dashboardicons.com). Les noms et les logos appartiennent
  à leurs auteurs.
- Polices : voir `police/OFL.txt`.
