# Discussion facultative de Nestor

Dans « Demander à Nestor », les raccourcis fonctionnent sans modèle génératif. Le guide léger classe les demandes en français ou en anglais dans le navigateur. Les informations sur Minecraft viennent de la liste des serveurs de Nestor et décrivent leur état actuel.

## Utiliser votre clé API

Dans « Demander à Nestor », choisissez « Choisir mon IA ». Sélectionnez OpenAI, Anthropic, Gemini ou Mistral puis un modèle accessible à votre compte. Des frais peuvent s’appliquer.

Dans le panneau de bureau, votre clé est envoyée au fournisseur directement depuis ce PC. Sous Windows, cochez « Mémoriser sur ce PC » pour enregistrer la clé et le modèle dans le coffre de votre compte Windows au démarrage de la discussion. Sur un compte Windows partagé, laissez cette case décochée. Pour supprimer l’entrée, sélectionnez le fournisseur puis « Oublier ma clé ». La fermeture du panneau efface la discussion et les clés temporaires.

Dans le navigateur, sur HTTPS ou localhost, votre serveur Nestor relaie la clé vers le fournisseur pour charger les modèles et discuter. Utilisez uniquement un serveur de confiance. La clé reste temporaire. Sur HTTP distant, utilisez l’application de bureau ou un moteur configuré sur le serveur.

## Proposer un moteur aux administrateurs

La discussion est désactivée par défaut. Le gestionnaire Nestor lit les variables suivantes au démarrage. Configurez un moteur ou les deux. Seuls les administrateurs globaux voient les modes configurés.

| Variable du gestionnaire  | Valeur                                                                                                          |
| ------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `NESTOR_CHAT_LOCAL_URL`   | URL HTTP complète sur la boucle locale du gestionnaire, par exemple `http://127.0.0.1:8080/v1/chat/completions` |
| `NESTOR_CHAT_LOCAL_MODEL` | Identifiant du modèle chargé dans ce moteur                                                                     |
| `NESTOR_CHAT_LOCAL_KEY`   | Jeton facultatif du moteur local                                                                                |
| `NESTOR_CHAT_API_URL`     | URL HTTPS complète du fournisseur de confiance, sans paramètres ni identifiants dans l’URL                      |
| `NESTOR_CHAT_API_MODEL`   | Identifiant du modèle distant                                                                                   |
| `NESTOR_CHAT_API_KEY`     | Jeton obligatoire, à fournir par le gestionnaire de secrets du déploiement                                      |

Les moteurs doivent accepter un POST au format Chat Completions avec `messages`, `model`, `temperature` et `max_tokens`, puis répondre en JSON avec `choices[0].message.content`. Les redirections sont refusées. Dans un conteneur, la boucle locale désigne son propre espace réseau. Le moteur local doit être joignable depuis cet espace. Le gestionnaire ne télécharge et ne démarre aucun moteur.

## Utilisation et confidentialité

1. Ouvrez « Demander à Nestor » et activez le guide léger. Les modes de discussion disponibles apparaissent alors.
2. Choisissez un mode pour la conversation libre. En mode API, vérifiez le nom du fournisseur affiché avant d’écrire. Des frais peuvent s’appliquer.
3. Un second clic sur le mode choisi ou la fermeture du panneau efface la conversation en mémoire. Le mode API doit être réactivé à chaque ouverture.

Une demande reconnue par le guide ouvre un résultat intégré. En mode discussion, toute phrase que le guide ne reconnaît pas peut être transmise au moteur choisi avec jusqu’à dix échanges précédents. Vous pouvez envoyer plus de dix messages. Le coût peut augmenter avec la longueur du contexte. Ne saisissez aucun secret ni donnée sensible. Le fournisseur peut conserver les messages selon ses propres règles. Nestor n’ajoute ni inventaire, ni journal, ni données de joueurs au contexte. Aucun autre moteur ne prend le relais en cas de panne. Les réponses sont affichées en texte brut et ne déclenchent aucune action.

## Retrait

« Retirer le guide du navigateur » supprime le classifieur de ce compte sur cet appareil. Pour désactiver la discussion sur le gestionnaire, retirez les variables du moteur concerné puis redémarrez le gestionnaire. Les fichiers d’un moteur installé séparément restent sous votre contrôle.
