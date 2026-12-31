// Le film, image par image :
//   node site/film/rendre.mjs vues fr <dossier> 500,1200,…   quelques instants, en PNG
//   node site/film/rendre.mjs film fr <sortie.mp4> [images par seconde]
// Il faut Playwright (celui de tests/), ffmpeg, et les chemins NAVIGATEUR et FFMPEG s'ils ne sont pas dans le PATH.
import { spawn } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { cpus } from 'node:os';
import { extname, join, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { loutre, mouvements } from '../loutre.mjs';
import TEXTES from './textes.mjs';

const SITE = fileURLToPath(new URL('..', import.meta.url));
const TYPES = {
	'.html': 'text/html; charset=utf-8',
	'.css': 'text/css',
	'.js': 'text/javascript',
	'.svg': 'image/svg+xml',
	'.avif': 'image/avif',
	'.webp': 'image/webp',
	'.woff2': 'font/woff2'
};
const poses = Object.fromEntries(
	['idle', 'search', 'happy', 'oops', 'wave'].map((p) => [p, loutre(p)])
);
const fabrique = {
	'/film/scenario.js': `export const ACTEURS = ${JSON.stringify(poses)};\nexport const TEXTES = ${JSON.stringify(TEXTES)};`,
	'/film/loutre.css': mouvements()
};

/** Sert le dossier du site, avec les poses de la loutre fabriquées à la volée. */
export async function servir(port = 0) {
	const serveur = createServer(async (demande, reponse) => {
		const chemin = decodeURIComponent(new URL(demande.url, 'http://x').pathname);
		const fichier = resolve(join(SITE, chemin.endsWith('/') ? `${chemin}index.html` : chemin));
		try {
			if (!fichier.startsWith(resolve(SITE) + sep)) throw new Error('hors du site');
			const corps = fabrique[chemin] ?? (await readFile(fichier));
			reponse
				.writeHead(200, { 'Content-Type': TYPES[extname(fichier)] ?? 'application/octet-stream' })
				.end(corps);
		} catch {
			reponse.writeHead(404).end();
		}
	});
	await new Promise((pret) => serveur.listen(port, '127.0.0.1', pret));
	return { serveur, adresse: `http://127.0.0.1:${serveur.address().port}/film/` };
}

const [action, langue, sortie, option] = process.argv.slice(2);
if (action === 'jouer') console.log((await servir(4321)).adresse);
else if (action) {
	const { chromium } = createRequire(new URL('../../tests/', import.meta.url))('playwright');
	const { serveur, adresse } = await servir();
	const navigateur = await chromium.launch({ executablePath: process.env.NAVIGATEUR });
	const ouvrir = async () => {
		const page = await navigateur.newPage({ viewport: { width: 1920, height: 1080 } });
		page.on('pageerror', (e) => console.error('erreur :', e.message));
		page.on('response', (r) => r.status() >= 400 && console.error(r.status(), r.url()));
		await page.goto(`${adresse}?l=${langue}`);
		await page.waitForFunction('window.duree');
		return page;
	};
	const capter = async (page, ms, format) => {
		await page.evaluate(
			(t) =>
				new Promise(
					(ok) => (window.aller(t), requestAnimationFrame(() => requestAnimationFrame(ok)))
				),
			ms
		);
		return page.screenshot(format);
	};
	if (action === 'vues') {
		mkdirSync(sortie, { recursive: true });
		const page = await ouvrir();
		console.log('durée', await page.evaluate('window.duree'));
		for (const ms of option.split(',').map(Number))
			await capter(page, ms, {
				path: join(sortie, `${langue}-${String(ms).padStart(5, '0')}.png`)
			});
	} else {
		const cadence = Number(option ?? 60);
		const pages = await Promise.all(
			Array.from({ length: Math.min(8, Math.max(2, cpus().length - 4)) }, ouvrir)
		);
		const total = Math.round(((await pages[0].evaluate('window.duree')) / 1000) * cadence);
		const ffmpeg = spawn(
			process.env.FFMPEG ?? 'ffmpeg',
			[
				'-y',
				'-v',
				'error',
				'-f',
				'image2pipe',
				'-framerate',
				String(cadence),
				'-c:v',
				'mjpeg',
				'-i',
				'-',
				'-c:v',
				'libx264',
				'-preset',
				'slow',
				'-crf',
				'14',
				'-vf',
				'scale=in_color_matrix=bt601:in_range=pc:out_color_matrix=bt709:out_range=tv',
				'-colorspace',
				'bt709',
				'-color_primaries',
				'bt709',
				'-color_trc',
				'bt709',
				'-pix_fmt',
				'yuv420p',
				sortie
			],
			{ stdio: ['pipe', 'inherit', 'inherit'] }
		);
		const attente = new Map();
		let suivante = 0;
		let ecrite = 0;
		const ecrire = async () => {
			while (attente.has(ecrite)) {
				const image = attente.get(ecrite);
				attente.delete(ecrite++);
				if (!ffmpeg.stdin.write(image)) await new Promise((ok) => ffmpeg.stdin.once('drain', ok));
				if (ecrite % 300 === 0) console.log(`${ecrite}/${total}`);
			}
		};
		let file = Promise.resolve();
		await Promise.all(
			pages.map(async (page) => {
				while (suivante < total) {
					const n = suivante++;
					attente.set(n, await capter(page, (n / cadence) * 1000, { type: 'jpeg', quality: 98 }));
					await (file = file.then(ecrire));
				}
			})
		);
		ffmpeg.stdin.end();
		await new Promise((fini) => ffmpeg.on('close', fini));
		console.log(`${sortie} : ${total} images`);
	}
	await navigateur.close();
	serveur.close();
}
