export default {
	langue: 'en',
	autre: { langue: 'fr', nom: 'Français' },
	titre: 'Nestor, your own server at home, no IT degree needed',
	description:
		'Your photos, movies and files stay at home. Nestor installs the apps on your server, backs them up and updates them in one click. Free and open source.',
	saut: 'Skip to content',
	menu: {
		nom: 'Menu',
		semaine: 'A week with Nestor',
		installer: 'Install',
		questions: 'Questions'
	},
	hero: {
		titre: ['Your own server at home,', 'no IT degree needed.'],
		texte:
			'Your photos, movies and files stay at home, on a computer you own. Nestor installs your apps on it, backs them up, and updates them in one click.',
		installer: 'Install Nestor',
		film: 'Watch the film',
		note: 'Free, open source, and still in beta.',
		haut: 'At the surface, the simple view',
		bas: 'Underwater, everything else',
		curseur: 'Water level, between the simple view and the advanced view',
		valeur: 'advanced view showing at %',
		simple:
			'Nestor’s home page in the simple view: the apps in groups, how the server is doing and the updates available.',
		avance: 'The containers page in the advanced view, on a dark background.'
	},
	envies: {
		titre: 'What would you like to keep at home?',
		liste: [
			['Phone photos', 'immich', 'Immich'],
			['movies for the TV', 'jellyfin', 'Jellyfin'],
			['music', 'navidrome', 'Navidrome'],
			['files to share', 'nextcloud', 'Nextcloud'],
			['passwords', 'vaultwarden', 'Vaultwarden'],
			['scanned papers', 'paperless-ngx', 'Paperless'],
			['the living room lights', 'home-assistant', 'Home Assistant'],
			['and even Minecraft with friends', 'minecraft', 'Minecraft']
		],
		suite:
			'Behind each icon is a real app. The catalogue has more than 130 of them: you click “Add”, and Nestor does the installing.'
	},
	film: {
		titre: 'Nestor in % seconds',
		lire: 'Play the film',
		son: 'With sound.',
		musique: 'Music:',
		morceau: '“Rockets”',
		licence: 'https://creativecommons.org/licenses/by/4.0/',
		modifiee: 'cut and muffled for the film.'
	},
	semaine: {
		titre: 'A week with Nestor',
		texte: 'Once it is installed: seven days, and not one command to type.',
		jours: [
			{
				nom: 'Monday',
				vue: 'lundi',
				pose: 'take',
				phrase: 'You need somewhere to keep your photos.',
				texte:
					'You type “photo”, pick an app and click “Add”. Nestor sorts out the technical part by itself. If it needs an answer from you, it asks.',
				image: 'Nestor’s app catalogue, searched for the word “photo”.'
			},
			{
				nom: 'Tuesday',
				vue: 'mardi',
				pose: 'happy',
				phrase: 'One folder, on all your devices.',
				texte:
					'You share a folder from the server, and it opens on Windows, Mac, Linux, iPhone and Android like one more drive. Each person gets a name, a password and their own rights.',
				image: 'The file sharing page: three shared folders and the steps to open them on Windows.'
			},
			{
				nom: 'Wednesday',
				vue: 'mercredi',
				pose: 'wave',
				phrase: 'A Minecraft server that does not wait for your PC.',
				texte:
					'You create it and give the address to the players. Nestor shows who is online, and copies the world without stopping the game.',
				image: 'The Minecraft page: one server online with three players, another one stopped.'
			},
			{
				nom: 'Thursday',
				vue: 'jeudi',
				pose: 'idle',
				phrase: 'One account for Lina, another for Sam.',
				texte:
					'A name, a password that is easy to read out, and only the apps you choose. The settings and the apps’ passwords stay in your hands.',
				image:
					'The accounts page: Alex manages everything, Lina and Sam only have some of the apps.'
			},
			{
				nom: 'Friday',
				vue: 'vendredi',
				pose: 'oops',
				phrase: 'An app stops working.',
				texte:
					'You go back to yesterday’s copy in one click. Nestor keeps the current state first, so if you picked the wrong day, you can undo that too.',
				image: 'The copies of the Immich app, one a day, each with a button to go back to it.'
			},
			{
				nom: 'Saturday',
				vue: 'samedi',
				pose: 'search',
				phrase: 'You are away, and the PC is off.',
				texte:
					'You turn it on from your phone. Nestor goes through your private Tailscale network, with a free account: nothing is opened to the Internet, and your router needs no setup.',
				image:
					'The map of the home network: the server, the router, and the computers you can turn on with one click.'
			},
			{
				nom: 'Sunday',
				vue: 'dimanche',
				pose: 'sleep',
				phrase: 'Nothing to do.',
				texte:
					'At 3 in the morning, Nestor copied every app, because you asked it to once. If a copy fails, the home page tells you, in plain words.',
				image: 'The backups page: every app was copied during the night.'
			}
		]
	},
	installer: {
		titre: 'Install Nestor',
		texte:
			'You need a computer that stays on, running 64-bit Linux: an old PC, a mini PC or a Raspberry Pi. No Linux yet? %1 and %2 are free and install from a USB stick.',
		choix: 'Where will your server be?',
		maison: 'At home',
		domaine: 'With a domain name',
		copier: 'Copy',
		copie: 'Copied',
		champ: 'Your domain name',
		exemple: 'nestor.example.com',
		etapesMaison: [
			'On that computer, open a terminal and paste this line.',
			'At the end, it shows an address. Open it from any device in your home.',
			'Type the setup code shown next to it: it proves this server is yours.'
		],
		etapesDomaine: [
			'Point this name to your server, and open its ports 80 and 443.',
			'On the server, open a terminal and paste this line. HTTPS sets itself up.',
			'Open the address shown, and type the setup code.'
		],
		docker: 'If Docker is missing, the script offers to install it. % before you run it.',
		lireScript: 'You can read all of it',
		appareils: 'And on your devices',
		appareilsTexte:
			'The desktop app finds your server by itself and keeps itself up to date. A browser works just as well.',
		windows: 'For Windows',
		windowsNote: 'Windows may ask you to confirm: the app has no Microsoft certificate.',
		linux: 'For Linux',
		telephone: 'Phone and Mac',
		telephoneNote: 'Open Nestor in the browser, then add it to your home screen or your Dock.'
	},
	questions: {
		titre: 'Good to know before you start',
		liste: [
			[
				'Is it really free?',
				'Yes. Nestor is open source, with no paid version and no ads. You pay for the computer and its electricity.'
			],
			[
				'Is it finished?',
				'No, it is a beta. Nestor already works, but it changes fast. Always keep a copy of your important files somewhere other than the server.'
			],
			[
				'Where does my data go?',
				'Nowhere. It stays in folders on your computer, which you can open without Nestor. Nestor sends no statistics about you.'
			],
			[
				'What if Nestor stops?',
				'Your apps keep running: they do not go through it. You only lose its pages until you start it again.'
			],
			[
				'I already have apps in Docker.',
				'Nestor finds them by itself and shows them. It changes nothing without asking you.'
			],
			[
				'Can my friends join my Minecraft from their homes?',
				'At your place, the address is enough. From further away, either open a port on your router or invite them to your private Tailscale network.'
			],
			[
				'What about a Windows or Mac server?',
				'The server has to run Linux. You can then open it from anything you like: Windows, Mac, phone or tablet.'
			]
		]
	},
	docker: {
		titre: 'At the very bottom, there is Docker',
		texte:
			'If that word means something to you, switch to the advanced view: containers, images, volumes, networks, logs and a terminal are all there. If not, you never have to come down here.',
		image: 'The Compose file of the Nextcloud app, open in Nestor’s editor.',
		points: [
			[
				'Compose files, nothing hidden',
				'Each app is a folder with its compose.yaml. Without Nestor, “docker compose up” is enough to start it again.'
			],
			[
				'A code for the first account',
				'It is only shown on the server. Nobody else can sign up before you.'
			],
			[
				'Rights for each app',
				'See it, start it or manage it. Without the right to change an app, you see neither its files nor its passwords.'
			],
			[
				'Several servers, and Git',
				'One Nestor can manage other servers, and deploy your apps from a Git repository.'
			]
		],
		conseil:
			'Nestor controls Docker, and so the whole machine. Do not open its port to the Internet: use “Access from anywhere”, or a domain name with HTTPS.'
	},
	pied: {
		remonter: 'Back up to the surface',
		code: 'Source code',
		versions: 'What’s new',
		idee: 'A problem, an idea?',
		securite: 'Report a vulnerability',
		mentions: 'Legal notice',
		studio: 'A Fanix Studio project.',
		notes: [
			'Nestor is open source under the BSD licence, based on %. It is not affiliated with that project.',
			'The screenshots show a real Nestor, filled with examples. App names and logos belong to their owners.',
			'This site has no cookies and no analytics. It runs on a server at home, managed by Nestor.'
		]
	},
	perdu: { titre: 'This page does not exist.', lien: 'Go to the home page' }
};
