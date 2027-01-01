export default {
	langue: 'fr',
	autre: { langue: 'en', nom: 'English' },
	titre: 'Nestor, votre serveur à la maison, sans être informaticien',
	description:
		'Vos photos, vos films et vos fichiers restent chez vous. Nestor installe les applis de votre serveur, les sauvegarde et les met à jour en un clic. Gratuit et libre.',
	saut: 'Aller au contenu',
	menu: {
		nom: 'Menu',
		semaine: 'Une semaine avec Nestor',
		installer: 'Installer',
		questions: 'Questions'
	},
	hero: {
		titre: ['Votre serveur à la maison,', 'sans être informaticien.'],
		texte:
			'Vos photos, vos films et vos fichiers restent chez vous, sur un ordinateur à vous. Nestor y installe vos applis, les sauvegarde, et les met à jour en un clic.',
		installer: 'Installer Nestor',
		film: 'Voir le film',
		note: 'Gratuit, libre, et encore en bêta.',
		haut: 'En surface, l’affichage simple',
		bas: 'Sous l’eau, tout le reste',
		curseur: 'Hauteur de l’eau, entre l’affichage simple et l’affichage avancé',
		valeur: 'affichage avancé visible à %',
		simple:
			'L’accueil de Nestor en affichage simple : les applis de la maison rangées par groupes, l’état du serveur et les mises à jour.',
		avance: 'La page des conteneurs en affichage avancé, sur fond sombre.'
	},
	envies: {
		titre: 'Qu’aimeriez-vous garder chez vous ?',
		liste: [
			['Les photos du téléphone', 'immich', 'Immich'],
			['les films pour la télé', 'jellyfin', 'Jellyfin'],
			['la musique', 'navidrome', 'Navidrome'],
			['les fichiers à partager', 'nextcloud', 'Nextcloud'],
			['les mots de passe', 'vaultwarden', 'Vaultwarden'],
			['les papiers scannés', 'paperless-ngx', 'Paperless'],
			['les lumières du salon', 'home-assistant', 'Home Assistant'],
			['et même un Minecraft entre amis', 'minecraft', 'Minecraft']
		],
		suite:
			'Derrière chaque icône, il y a une vraie appli. Le catalogue en compte plus de 130 : vous cliquez sur « Ajouter », Nestor fait l’installation.'
	},
	film: {
		titre: 'Nestor en % secondes',
		lire: 'Lancer le film',
		son: 'Avec du son.',
		musique: 'Musique :',
		morceau: '« Rockets »',
		licence: 'https://creativecommons.org/licenses/by/4.0/deed.fr',
		modifiee: 'coupée et étouffée pour le film.'
	},
	semaine: {
		titre: 'Une semaine avec Nestor',
		texte: 'Une fois installé : sept jours, et pas une ligne de commande.',
		jours: [
			{
				nom: 'Lundi',
				vue: 'lundi',
				pose: 'take',
				phrase: 'Il vous faut un endroit pour vos photos.',
				texte:
					'Vous tapez « photo », vous choisissez une appli, vous cliquez sur « Ajouter ». Nestor règle tout seul ce qui est technique. S’il lui manque une réponse, il vous la demande.',
				image: 'Le catalogue d’applis de Nestor, avec une recherche sur le mot « photo ».'
			},
			{
				nom: 'Mardi',
				vue: 'mardi',
				pose: 'happy',
				phrase: 'Un même dossier, sur tous vos appareils.',
				texte:
					'Vous partagez un dossier du serveur, et il s’ouvre sur Windows, Mac, Linux, iPhone et Android comme un disque de plus. Chaque personne a son nom, son mot de passe et ses droits.',
				image:
					'La page de partage de fichiers : trois dossiers partagés et les étapes pour les ouvrir sous Windows.'
			},
			{
				nom: 'Mercredi',
				vue: 'mercredi',
				pose: 'wave',
				phrase: 'Un serveur Minecraft qui n’attend pas votre PC.',
				texte:
					'Vous le créez, vous donnez l’adresse aux joueurs. Nestor montre qui est en ligne, et copie le monde sans couper la partie.',
				image: 'La page Minecraft : un serveur en ligne avec trois joueurs, un autre à l’arrêt.'
			},
			{
				nom: 'Jeudi',
				vue: 'jeudi',
				pose: 'idle',
				phrase: 'Un accès pour Lina, un autre pour Sam.',
				texte:
					'Un nom, un mot de passe facile à dicter, et seulement les applis que vous choisissez. Les réglages et les mots de passe des applis restent entre vos mains.',
				image: 'La page des comptes : Alex gère tout, Lina et Sam n’ont que certaines applis.'
			},
			{
				nom: 'Vendredi',
				vue: 'vendredi',
				pose: 'oops',
				phrase: 'Une appli ne marche plus.',
				texte:
					'Vous revenez à la copie d’hier en un clic. Nestor garde d’abord l’état actuel : si vous vous êtes trompé de jour, ce retour s’annule aussi.',
				image: 'Les copies de l’appli Immich, une par jour, avec un bouton pour revenir à chacune.'
			},
			{
				nom: 'Samedi',
				vue: 'samedi',
				pose: 'search',
				phrase: 'Vous êtes loin, et le PC est éteint.',
				texte:
					'Vous l’allumez depuis votre téléphone. Nestor passe par votre réseau privé Tailscale, avec un compte gratuit : rien n’est ouvert sur Internet, et la box n’a besoin d’aucun réglage.',
				image:
					'La carte du réseau de la maison : le serveur, la box, et les ordinateurs qu’on peut allumer d’un clic.'
			},
			{
				nom: 'Dimanche',
				vue: 'dimanche',
				pose: 'sleep',
				phrase: 'Rien à faire.',
				texte:
					'À 3 heures du matin, Nestor a copié chaque appli, parce que vous le lui avez demandé une fois. Si une copie rate, l’accueil vous le dit, avec des mots simples.',
				image: 'La page des sauvegardes : toutes les applis ont été copiées dans la nuit.'
			}
		]
	},
	installer: {
		titre: 'Installer Nestor',
		texte:
			'Il faut un ordinateur qui reste allumé, avec Linux en 64 bits : un vieux PC, un mini-PC ou un Raspberry Pi. Pas encore de Linux ? %1 et %2 sont gratuits et s’installent avec une clé USB.',
		choix: 'Où sera votre serveur ?',
		maison: 'Chez vous',
		domaine: 'Avec un nom de domaine',
		copier: 'Copier',
		copie: 'Copié',
		champ: 'Votre nom de domaine',
		exemple: 'nestor.mondomaine.fr',
		etapesMaison: [
			'Sur cet ordinateur, ouvrez un terminal et collez cette ligne.',
			'À la fin, une adresse s’affiche. Ouvrez-la depuis n’importe quel appareil de la maison.',
			'Tapez le code d’installation affiché à côté : il prouve que ce serveur est bien le vôtre.'
		],
		etapesDomaine: [
			'Faites pointer ce nom vers votre serveur, et ouvrez ses ports 80 et 443.',
			'Sur le serveur, ouvrez un terminal et collez cette ligne. Le HTTPS se met en place tout seul.',
			'Ouvrez l’adresse affichée, et tapez le code d’installation.'
		],
		docker: 'Si Docker manque, le programme propose de l’installer. %, avant de le lancer.',
		lireScript: 'Vous pouvez le lire en entier',
		appareils: 'Et sur vos appareils',
		appareilsTexte:
			'L’appli de bureau trouve votre serveur toute seule et se met à jour. Le navigateur marche aussi bien.',
		windows: 'Pour Windows',
		windowsNote:
			'Windows peut demander une confirmation : l’appli n’a pas de certificat Microsoft.',
		linux: 'Pour Linux',
		telephone: 'Téléphone et Mac',
		telephoneNote:
			'Ouvrez Nestor dans le navigateur, puis ajoutez-le à l’écran d’accueil ou au Dock.'
	},
	questions: {
		titre: 'À savoir avant de commencer',
		liste: [
			[
				'C’est vraiment gratuit ?',
				'Oui. Nestor est un logiciel libre, sans version payante et sans publicité. Vous payez l’ordinateur et son électricité.'
			],
			[
				'C’est terminé ?',
				'Non, c’est une bêta. Nestor marche déjà, mais il change vite. Gardez toujours une copie de vos fichiers importants ailleurs que sur le serveur.'
			],
			[
				'Où vont mes données ?',
				'Nulle part. Elles restent dans des dossiers de votre ordinateur, que vous pouvez ouvrir sans Nestor. Nestor n’envoie pas de statistiques sur vous.'
			],
			[
				'Et si Nestor s’arrête ?',
				'Vos applis continuent de tourner : elles ne passent pas par lui. Vous perdez seulement ses pages, le temps de le relancer.'
			],
			[
				'J’ai déjà des applis dans Docker.',
				'Nestor les trouve tout seul et les affiche. Il ne change rien sans vous le demander.'
			],
			[
				'Mes amis peuvent rejoindre mon Minecraft de chez eux ?',
				'Chez vous, l’adresse suffit. De plus loin, il faut soit ouvrir un port sur votre box, soit les inviter sur votre réseau privé Tailscale.'
			],
			[
				'Et sur un serveur Windows ou Mac ?',
				'Le serveur doit tourner sous Linux. Vous l’ouvrez ensuite depuis tout ce que vous voulez : Windows, Mac, téléphone ou tablette.'
			]
		]
	},
	docker: {
		titre: 'Tout au fond, il y a Docker',
		texte:
			'Si ce mot vous parle, passez en affichage avancé : conteneurs, images, volumes, réseaux, journaux et terminal sont là. Sinon, vous n’aurez jamais à descendre jusqu’ici.',
		image: 'Le fichier Compose de l’appli Nextcloud, ouvert dans l’éditeur de Nestor.',
		points: [
			[
				'Des fichiers Compose, rien de caché',
				'Chaque appli est un dossier avec son compose.yaml. Sans Nestor, « docker compose up » suffit à la relancer.'
			],
			[
				'Un code pour le premier compte',
				'Il n’est affiché que sur le serveur. Personne d’autre ne peut s’inscrire avant vous.'
			],
			[
				'Des droits appli par appli',
				'Voir, démarrer ou tout gérer. Sans le droit de modifier une appli, on ne voit ni ses fichiers ni ses mots de passe.'
			],
			[
				'Plusieurs serveurs, et Git',
				'Un seul Nestor peut gérer d’autres serveurs, et déployer vos applis depuis un dépôt Git.'
			]
		],
		conseil:
			'Nestor commande Docker, donc toute la machine. N’ouvrez pas son port sur Internet : utilisez « Accéder de partout », ou un nom de domaine en HTTPS.'
	},
	pied: {
		remonter: 'Remonter à la surface',
		code: 'Code source',
		versions: 'Nouveautés',
		idee: 'Un souci, une idée ?',
		securite: 'Signaler une faille',
		mentions: 'Mentions légales',
		studio: 'Un projet de Fanix Studio.',
		notes: [
			'Nestor est un logiciel libre sous licence BSD, basé sur %. Il n’est pas affilié à ce projet.',
			'Les captures montrent un vrai Nestor, rempli avec des exemples. Les noms et les logos des applis appartiennent à leurs auteurs.',
			'Ce site n’a ni cookie ni mesure d’audience. Il tourne sur un serveur à la maison, géré par Nestor.'
		]
	},
	perdu: { titre: 'Cette page n’existe pas.', lien: 'Revenir à l’accueil' }
};
