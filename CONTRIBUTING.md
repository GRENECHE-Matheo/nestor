# Contribuer à Nestor

Plusieurs personnes travaillent sur Nestor, souvent avec une IA (Claude, ChatGPT…). Ces règles évitent qu'on se marche
dessus et que `main` casse. Les règles techniques détaillées, que les IA lisent aussi, sont dans [AGENTS.md](AGENTS.md).

## 1. Avant de commencer

- Il faut l'accès en écriture au dépôt : demandez-le à la personne qui gère Nestor.
- Outils : Git, Docker, [Go](https://go.dev/dl/) (version indiquée dans `backend/go.mod`),
  [Vite+](https://viteplus.dev) pour l'interface, [just](https://just.systems) et
  [golangci-lint](https://golangci-lint.run/docs/welcome/install/) v2.
- Dans le dépôt : `just deps install all` installe le reste.

## 2. Une tâche = une branche = une pull request

1. **Dites sur quoi vous travaillez** : ouvrez (ou prenez) une issue, ou une pull request en brouillon. Comme ça, deux
   personnes ne modifient pas les mêmes fichiers en même temps.
2. **Partez d'un `main` à jour** et créez votre branche :
   ```sh
   git switch main && git pull
   git switch -c prenom/sujet
   ```
3. Travaillez, puis vérifiez : `just format all`, `just lint all`, et les tests utiles (`just test backend`).
4. **Envoyez la branche** (`git push -u origin prenom/sujet`) et ouvrez une pull request vers `main`.
5. GitHub lance les vérifications (« Nestor checks »). Quand tout est vert, la pull request peut être fusionnée.
   **Personne ne pousse directement sur `main`.**

Si `main` a bougé pendant votre travail : `git pull --rebase origin main`, réglez les conflits s'il y en a, puis
`git push --force-with-lease` (seulement sur **votre** branche).

## 3. Avec une IA

- **Claude Code** lit `AGENTS.md` tout seul.
- **ChatGPT / Codex** lit `AGENTS.md` quand il travaille dans le dépôt. Dans ChatGPT sur le web, collez la partie
  « Read first: working on Nestor » d'`AGENTS.md` au début de la conversation.
- Relisez ce que l'IA a écrit avant de l'envoyer, et dites dans la pull request quelle IA a aidé.

## 4. Le dépôt est public

Jamais d'informations personnelles (vrais noms, adresses de serveurs ou de maison, e-mails) ni de secrets (mots de passe,
clés). Dans les exemples : `192.168.1.50`, `example.com`. Commitez avec votre adresse masquée GitHub
(`…@users.noreply.github.com`).

## 5. Versions

Toute personne qui a l'accès en écriture peut sortir une version : prévenez les autres avant, puis suivez la partie
« Releases and updates » d'[AGENTS.md](AGENTS.md). Tout est fabriqué et signé par GitHub, l'appli de bureau se met
ensuite à jour toute seule chez tout le monde.
