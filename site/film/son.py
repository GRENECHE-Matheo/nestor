"""Le son du film : une musique et des bruitages téléchargés, posés sur les battements de film.js.

    python site/film/son.py <sortie.wav>          (il faut numpy et ffmpeg, ou son chemin dans FFMPEG)

Musique : « Rockets », Ketsa, Free Music Archive, licence CC BY 4.0 : il faut citer le titre, l'artiste et
la licence partout où le film est montré, et dire qu'elle est modifiée (ici coupée, ralentie et étouffée).
    https://freemusicarchive.org/music/Ketsa/cc-by-free-to-use-for-anything/rockets/
    https://creativecommons.org/licenses/by/4.0/deed.fr
À télécharger depuis sa page et à poser dans sons/rockets.mp3.
Bruitages : Mixkit (licence Sound Effects Free), qui permet de s'en servir dans une vidéo, pas de les
redistribuer seuls : les fichiers restent donc hors du dépôt.
"""
import os
import re
import subprocess
import sys
import urllib.request
from pathlib import Path

import numpy as np

FFMPEG = os.environ.get("FFMPEG", "ffmpeg")
SONS = Path(__file__).parent / "sons"
F = 48000
BATTEMENT = 60 / 121
PREMIER_TEMPS = 0.05  # le premier temps de « Rockets », mesuré
MER, PLOUF, PETIT_PLOUF, PLONGEON, FOND, BULLES = 1195, 1198, 1311, 1180, 1209, 1321
GOUTTE, POP, CLIC, SOUFFLE, ELAN, MARCHE, RATE, REUSSI = 1317, 2358, 1113, 1489, 1461, 2574, 2575, 2865


def m(mesure, temps=0.0):
    return (mesure * 4 + temps) * BATTEMENT


DUREE = m(24, 2.5)
TAILLE = round(DUREE * F)
# Sous l'eau : de la plongée au retour à la surface.
PLONGEES = ((m(10), m(12)), (m(18), m(22)))


def lire(nom):
    fichier = SONS / (f"s{nom}.mp3" if isinstance(nom, int) else nom)
    if not fichier.exists():
        if not isinstance(nom, int):
            sys.exit(f"Il manque {fichier} : voir en haut de ce fichier où le télécharger.")
        SONS.mkdir(exist_ok=True)
        adresse = f"https://assets.mixkit.co/active_storage/sfx/{nom}/{nom}-preview.mp3"
        demande = urllib.request.Request(adresse, headers={"User-Agent": "Mozilla/5.0"})
        fichier.write_bytes(urllib.request.urlopen(demande).read())
    commande = [FFMPEG, "-v", "error", "-i", str(fichier), "-ac", "2", "-ar", str(F), "-f", "f32le", "-"]
    brut = subprocess.run(commande, capture_output=True, check=True).stdout
    return np.frombuffer(brut, np.float32).reshape(-1, 2).astype(np.float64)


def filtre(son, coupe, raide=2):
    """Coupe les aigus, en douceur."""
    frequences = np.fft.rfftfreq(len(son), 1 / F)
    gain = 1 / np.sqrt(1 + (frequences / coupe) ** (2 * raide))
    return np.fft.irfft(np.fft.rfft(son, axis=0) * gain[:, None], len(son), axis=0)


def courbe(points):
    temps, valeurs = zip(*points)
    return np.interp(np.arange(TAILLE) / F, temps, valeurs)[:, None]


def lisible(son, places):
    return np.stack([np.interp(places, np.arange(len(son)), son[:, c]) for c in (0, 1)], axis=1)


banque = {}
piste = np.zeros((TAILLE, 2))
bulles = np.zeros((TAILLE, 2))


def poser(numero, quand, volume, ton=1.0, cote=0.0, coupe=None, ou=piste):
    """Pose un bruit pour que sa crête tombe à `quand`. `ton` le rend plus grave ou plus aigu, `cote` va de -1 à 1."""
    if numero not in banque:
        banque[numero] = lire(numero)
    son = banque[numero]
    if ton != 1:
        son = lisible(son, np.arange(0, len(son) - 1, ton))
    if coupe:
        son = filtre(son, coupe)
    son = son / np.abs(son).max() * volume * np.array([min(1, 1 - cote), min(1, 1 + cote)])
    debut = round(quand * F) - int(np.abs(son).sum(1).argmax())
    avant = max(0, -debut)
    fin = min(TAILLE, debut + len(son))
    ou[debut + avant : fin] += son[avant : fin - debut]


# ——— La musique : des morceaux entiers de mesures, recousus sur les premiers temps ———
rockets = lire("rockets.mp3")
titre = np.zeros((TAILLE, 2))
# (mesure du film, mesure du morceau, volume) : chaque reprise dure jusqu'à la suivante.
MONTAGE = ((0, 6, 0.8), (2, 8, 1), (10, 14, 1), (12, 16, 1), (18, 40, 1.25), (22, 44, 1), (24, 46, 1))
COUTURE = round(0.006 * F)
for i, (film, morceau, volume) in enumerate(MONTAGE):
    debut = max(0, round(m(film) * F) - COUTURE)
    fin = TAILLE if i + 1 == len(MONTAGE) else round(m(MONTAGE[i + 1][0]) * F)
    de = round((PREMIER_TEMPS + m(morceau)) * F) - (round(m(film) * F) - debut)
    extrait = rockets[de : de + fin - debut] * volume
    if i:
        extrait[:COUTURE] *= np.linspace(0, 1, COUTURE)[:, None]
    extrait[-COUTURE:] *= np.linspace(1, 0, COUTURE)[:, None]
    titre[debut:fin] += extrait

# Le disque meurt : la musique ralentit et s'éteint, comme une platine qu'on arrête.
debut, fin = round(m(9, 2) * F), round(m(10) * F)
u = np.arange(fin - debut) / (fin - debut)
source = rockets[round((PREMIER_TEMPS + m(15, 2)) * F) :][: fin - debut + 2]
ralenti = lisible(source, (u - u**2 / 2) * (fin - debut))
titre[debut:fin] = ralenti * np.minimum(1, (1 - u) * 5)[:, None]

# Le dernier coup, puis son écho.
coup = round(m(24) * F)
queue = titre[coup:].copy()
queue *= np.exp(-np.arange(len(queue)) / F / 0.16)[:, None]
fini = queue.copy()
for n in range(1, 6):
    retard = round(n * BATTEMENT / 2 * F)
    if retard < len(queue):
        fini[retard:] += filtre(queue, 2600 / n)[: len(queue) - retard] * 0.42**n * np.array([1, 0.7] if n % 2 else [0.7, 1])
titre[coup:] = fini
piste += 0.62 * titre

# ——— La mer, en surface ———
mer = np.tile(lire(MER), (2, 1))[:TAILLE]
piste += mer * courbe([(0, 0), (0.25, 0.5), (m(1), 0.3), (m(2), 0.1), (m(4), 0.06), (m(22) - 0.05, 0.06), (m(22), 0.2), (m(23), 0.1), (DUREE - 0.05, 0.02), (DUREE, 0)])

# ——— Les bruits, à l'image près ———
poser(PETIT_PLOUF, m(0, 1.5), 0.14, 0.8, 0.3)  # il replonge
poser(PLOUF, m(0, 2) + 0.05, 0.62, cote=0.3)
poser(PETIT_PLOUF, m(1, 3) + 0.33, 0.28, 0.9, 0.3)
poser(PETIT_PLOUF, m(2) + 0.02, 0.3, 1.05, -0.4)
for quand, cote in ((m(2), 0.3), (m(7), 0.3), (m(8, 3), 0.35), (m(14), 0.5), (m(14, 1), 0), (m(16), 0.1), (m(17), 0.55)):  # quelque chose sort de l'eau
    poser(SOUFFLE, quand, 0.18, 1.0, cote)
    poser(PETIT_PLOUF, quand + 0.02, 0.24, 0.8, cote)
for quand in (m(3, 3), m(6, 3), m(8, 2.3), m(13, 3), m(15, 2.65), m(17, 3)):  # et y retourne
    poser(PETIT_PLOUF, quand + 0.3, 0.15, 0.7, 0.35)
for i, (cote, ton) in enumerate(zip((0.0, 0.35, -0.35, 0.6, 0.15, 0.5, -0.2, 0.75), (1.0, 1.12, 1.26, 1.33, 1.0, 1.12, 1.26, 1.5))):  # les applis tombent
    poser(GOUTTE, m(4, i), 0.5, ton, cote)
    poser(PETIT_PLOUF, m(4, i) + 0.02, 0.22, 0.9 + i * 0.04, cote)
poser(CLIC, m(8), 0.45, cote=0.4)
poser(ELAN, m(8, 1), 0.2, 0.9, 0.2)
poser(GOUTTE, m(8, 2), 0.5, 1.0, -0.2)
poser(PETIT_PLOUF, m(8, 2) + 0.02, 0.26, 1.0, -0.2)
poser(POP, m(9), 0.32, 0.9, 0.35)
poser(RATE, m(9, 2), 0.5, 0.7, 0.25)
poser(PLOUF, m(10), 0.8, 0.9, 0.25)
poser(PLONGEON, m(10) + 0.06, 0.7, 0.9, 0.1)
poser(PETIT_PLOUF, m(10) + 0.28, 0.3, 0.8, -0.4)
poser(SOUFFLE, m(11), 0.3, 0.9, 0.3)
poser(CLIC, m(11, 2), 0.8, cote=0.3)
poser(ELAN, m(11, 3.2), 0.4, 0.8)
poser(PLOUF, m(12), 0.8, 1.0)
poser(PETIT_PLOUF, m(12) + 0.04, 0.3, 1.1, -0.4)
poser(REUSSI, m(12, 1), 0.16, 1.0, 0.1)
for i, cote in enumerate((-0.15, 0, 0.2, 0.4, 0.6, 0.8)):  # elles retombent, toutes
    poser(GOUTTE, m(12, 2 + i / 2), 0.42, 1 + i * 0.09, cote)
    poser(PETIT_PLOUF, m(12, 2 + i / 2) + 0.02, 0.18, 0.95 + i * 0.04, cote)
poser(CLIC, m(14, 3), 0.36, 1.1, 0.45)
poser(ELAN, m(14, 3.7), 0.22, 1.1, 0.2)
poser(MARCHE, m(15), 0.36, 1.0, -0.1)
poser(PLOUF, m(18), 0.62, 0.92, -0.35)
poser(PLONGEON, m(18) + 0.06, 0.75, 0.85, -0.2)
poser(SOUFFLE, m(20), 0.34, 0.8, 0.3)
poser(POP, m(20, 2), 0.4, 1.2, 0.3)  # l'adresse se colle
poser(CLIC, m(20, 3), 0.8, cote=0.3)
poser(POP, m(21), 0.6, 0.8, -0.1)
poser(ELAN, m(21, 3.2), 0.45, 0.75)
poser(PLOUF, m(22), 0.85, 0.92, -0.25)
poser(PLONGEON, m(22) + 0.05, 0.3, 1.1, -0.2)
poser(POP, m(23), 0.3, cote=0.2)
poser(PETIT_PLOUF, m(24) + 0.02, 0.3, 1.0, -0.25)
for quand, volume, ton in ((m(10) + 0.25, 0.6, 0.9), (m(10, 2), 0.42, 1.1), (m(11, 0.5), 0.36, 0.85), (m(11, 2.6), 0.55, 1.25), (m(18) + 0.25, 0.6, 0.8), (m(18, 3), 0.4, 1.0), (m(19, 2), 0.34, 0.85), (m(20, 1), 0.3, 1.1), (m(21, 1), 0.34, 0.9), (m(21, 2.8), 0.55, 1.2)):
    poser(BULLES, quand, volume, ton, 0.2 if ton > 1 else -0.2, 2600, bulles)


# ——— Sous l'eau : tout le son, musique et bruits ———
def sous_l_eau(son):
    """Grave et bouché, avec une bosse près de la coupure, un flottement lent et un écho court."""
    temps = np.arange(TAILLE) / F
    # Le filtre se ferme en un tiers de seconde à la plongée, puis ondule.
    coupe = np.full(TAILLE, 18000.0)
    for entree, sortie in PLONGEES:
        dedans = (temps >= entree - 0.02) & (temps < sortie + 0.1)
        t = temps[dedans] - entree
        houle = 470 * (1 + 0.16 * np.sin(2 * np.pi * 0.62 * t))
        coupe[dedans] = houle * (18000 / 470) ** np.clip(1 - t / 0.32, 0, 1) ** 1.6
    # Le son flotte : il avance et recule de quelques millisecondes.
    son = lisible(son, np.arange(TAILLE) - 0.0035 * F * (1 + np.sin(2 * np.pi * 0.85 * temps)))
    n, pas = 2048, 512
    fenetre = np.hanning(n + 1)[:-1] ** 0.5
    frequences = np.fft.rfftfreq(n, 1 / F)
    dehors = np.zeros((TAILLE + n, 2))
    for entree, sortie in PLONGEES:
        for debut in range(int((entree - 0.1) * F), min(TAILLE - n, int((sortie + 0.1) * F)), pas):
            c = coupe[debut + n // 2]
            x = frequences / c
            ferme = min(1, np.log2(18000 / c) / 4)
            gain = 1 / np.sqrt(1 + x**5) * (1 + 0.9 * ferme * np.exp(-((np.log2(np.maximum(x, 1e-3)) / 0.45) ** 2)))
            trame = np.fft.rfft(son[debut : debut + n] * fenetre[:, None], axis=0) * gain[:, None]
            dehors[debut : debut + n] += np.fft.irfft(trame, n, axis=0) * fenetre[:, None] / 2
    dehors = dehors[:TAILLE]
    # Un peu de grain : les basses gardent des harmoniques, qu'un téléphone peut jouer.
    dehors = np.tanh(dehors * 2.2) / 1.7
    for retard, force in ((0.113, 0.34), (0.197, 0.27), (0.331, 0.2), (0.487, 0.14)):
        d = round(retard * F)
        dehors[d:] += filtre(dehors, 700)[:-d, ::-1] * force
    return dehors


dessous = sous_l_eau(piste)
fond = filtre(np.tile(lire(FOND), (2, 1)), 1400)
fond = np.concatenate([fond] * (TAILLE // len(fond) + 1))[:TAILLE]
# On y entre avec la vague, et on en sort d'un coup, sur le temps.
etapes = [(0, 0)]
for entree, sortie in PLONGEES:
    etapes += [(entree - 0.02, 0), (entree, 1), (sortie - 0.014, 1), (sortie - 0.002, 0)]
immerge = courbe([*etapes, (DUREE, 0)])
piste = piste * (1 - immerge) + (dessous * 0.8 + 1.1 * bulles + fond * 0.26) * immerge


# ——— Le niveau final : -14 LUFS, sans écrêter ———
def ecrire(filtres, sortie):
    commande = [FFMPEG, "-y", "-hide_banner", "-f", "f32le", "-ar", str(F), "-ac", "2", "-i", "-", "-af", filtres, *sortie]
    return subprocess.run(commande, input=piste.astype(np.float32).tobytes(), capture_output=True, check=True).stderr.decode()


mesure = float(re.findall(r"I:\s+(-?[\d.]+) LUFS", ecrire("ebur128", ["-f", "null", "-"]))[-1])
ecrire(f"volume={-14 - mesure:.2f}dB,alimiter=limit=0.84:level=false:attack=2:release=60", ["-c:a", "pcm_s24le", "-ar", str(F), sys.argv[1]])
print(f"{sys.argv[1]} : {DUREE:.2f} s, {mesure:.1f} LUFS ramenés à -14")
