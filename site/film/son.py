"""Le son du film : musique et bruitages téléchargés chez Mixkit, posés sur les battements de film.js.

    python site/film/son.py <sortie.wav>          (il faut numpy et ffmpeg, ou son chemin dans FFMPEG)

Musique : « Motivating Mornings », Ahjay Stelino (licence Mixkit Stock Music Free).
Bruitages : Mixkit (licence Sound Effects Free). Ces licences permettent de s'en servir dans une vidéo,
pas de les redistribuer seuls : les fichiers restent donc hors du dépôt.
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
MER, PLOUF, PETIT_PLOUF, PLONGEON, FOND, BULLES = 1195, 1198, 1311, 1180, 1209, 1321
GOUTTE, POP, BULLE, CLIC, SOUFFLE, ELAN, MARCHE, RATE, REUSSI = 1317, 2358, 2925, 1113, 1489, 1461, 2574, 2575, 2865


def m(mesure, temps=0.0):
    return (mesure * 4 + temps) * BATTEMENT


DUREE = m(22, 1)


def lire(numero, musique=False):
    fichier = SONS / f"{'m' if musique else 's'}{numero}.mp3"
    if not fichier.exists():
        SONS.mkdir(exist_ok=True)
        chemin = f"music/{numero}/{numero}.mp3" if musique else f"active_storage/sfx/{numero}/{numero}-preview.mp3"
        demande = urllib.request.Request(f"https://assets.mixkit.co/{chemin}", headers={"User-Agent": "Mozilla/5.0"})
        fichier.write_bytes(urllib.request.urlopen(demande).read())
    brut = subprocess.run([FFMPEG, "-v", "error", "-i", str(fichier), "-ac", "2", "-ar", str(F), "-f", "f32le", "-"], capture_output=True, check=True).stdout
    return np.frombuffer(brut, np.float32).reshape(-1, 2).astype(np.float64)


def filtre(son, coupe, raide=2):
    """Coupe les aigus, en douceur : le son entendu sous l'eau."""
    frequences = np.fft.rfftfreq(len(son), 1 / F)
    gain = 1 / np.sqrt(1 + (frequences / coupe) ** (2 * raide))
    return np.fft.irfft(np.fft.rfft(son, axis=0) * gain[:, None], len(son), axis=0)


def courbe(points):
    temps, valeurs = zip(*points)
    return np.interp(np.arange(round(DUREE * F)) / F, temps, valeurs)[:, None]


banque = {}
piste = np.zeros((round(DUREE * F), 2))


def poser(numero, quand, volume, ton=1.0, cote=0.0, coupe=None, crete=True):
    """Pose un bruit pour que sa crête (ou son début) tombe à `quand`. `ton` le rend plus grave ou plus aigu, `cote` va de -1 à 1."""
    if numero not in banque:
        banque[numero] = lire(numero)
    son = banque[numero]
    if ton != 1:
        places = np.arange(0, len(son) - 1, ton)
        son = np.stack([np.interp(places, np.arange(len(son)), son[:, c]) for c in (0, 1)], axis=1)
    if coupe:
        son = filtre(son, coupe)
    force = np.abs(son).max()
    son = son / force * volume * np.array([min(1, 1 - cote), min(1, 1 + cote)])
    debut = round(quand * F) - (int(np.abs(son).sum(1).argmax()) if crete else 0)
    avant = max(0, -debut)
    fin = min(len(piste), debut + len(son))
    piste[debut + avant : fin] += son[avant : fin - debut]


# ——— La musique : étouffée quand l'appli casse, puis sous l'eau ———
titre = lire(33, musique=True)[: len(piste)]
sourde = filtre(titre, 320)
clair = courbe([(0, 1), (m(10) - 0.02, 1), (m(10) + 0.12, 0), (m(12) - 0.25, 0), (m(12), 1), (m(16, 2), 1), (m(16, 3), 0), (m(18, 2), 0), (m(19), 1), (DUREE, 1)])
volume = courbe([(0, 0.75), (m(5, 3), 0.95), (m(6), 1), (m(21, 2), 1), (DUREE - 0.05, 0), (DUREE, 0)])
piste += 0.62 * volume * (clair * titre + (1 - clair) * sourde * 0.8)

# ——— La mer, puis le fond ———
mer = np.tile(lire(MER), (2, 1))[: len(piste)]
piste += mer * courbe([(0, 0.0), (0.25, 0.5), (m(1), 0.34), (m(2), 0.12), (m(4), 0.07), (m(16, 2), 0.07), (m(16, 3), 0), (m(18, 3), 0), (m(19), 0.16), (m(21), 0.1), (DUREE - 0.05, 0), (DUREE, 0)])
fond = np.tile(filtre(lire(FOND), 900), (4, 1))
fond = np.concatenate([np.zeros((round(m(16, 1) * F), 2)), fond])[: len(piste)]
fond = np.concatenate([fond, np.zeros((len(piste) - len(fond), 2))])
piste += fond * courbe([(0, 0), (m(16, 2), 0), (m(16, 3.5), 0.3), (m(18, 2), 0.3), (m(18, 3.6), 0), (DUREE, 0)])

# ——— Les bruits, à l'image près ———
poser(PLOUF, m(0, 2) + 0.13, 0.62, cote=0.3)
poser(PETIT_PLOUF, m(1, 3) + 0.33, 0.3, 0.9, 0.3)
poser(PETIT_PLOUF, m(2) + 0.05, 0.3, 1.05, -0.4)
for quand in (m(2), m(7), m(12), m(14)):  # une fenêtre sort de l'eau
    poser(SOUFFLE, quand + 0.1, 0.2, 1.0, 0.3)
    poser(PETIT_PLOUF, quand + 0.22, 0.2, 0.8, 0.35)
for quand in (m(3, 3), m(9, 2), m(13, 3), m(16, 1)):  # elle y retourne
    poser(PETIT_PLOUF, quand + 0.35, 0.16, 0.7, 0.35)
for i, (cote, ton) in enumerate(zip((0.0, 0.35, -0.35, 0.6, 0.15, 0.5, -0.2, 0.75), (1.0, 1.12, 1.26, 1.33, 1.0, 1.12, 1.26, 1.5))):  # les applis tombent
    poser(GOUTTE, m(4, i), 0.5, ton, cote)
    poser(PETIT_PLOUF, m(4, i) + 0.05, 0.2, 0.9 + i * 0.04, cote)
poser(CLIC, m(8, 2), 0.42, cote=0.4)
poser(ELAN, m(8, 2) + 0.3, 0.2, 0.9)
poser(GOUTTE, m(9), 0.5, 1.0, -0.2)
poser(PETIT_PLOUF, m(9) + 0.05, 0.26, 1.0, -0.2)
poser(RATE, m(10) + 0.05, 0.42, 0.7, 0.2)
poser(BULLES, m(10, 3), 0.5, 0.9, 0.2)
poser(BULLES, m(11, 1), 0.36, 1.1, 0.25)
poser(CLIC, m(12, 3), 0.42, cote=0.4)
poser(PLOUF, m(13) - 0.05, 0.34, 1.1, -0.1)
poser(REUSSI, m(13) + 0.12, 0.2, 1.0, -0.1)
poser(GOUTTE, m(13) + 0.6, 0.42, 1.0, -0.1)
poser(MARCHE, m(15, 2) + 0.1, 0.3, 1.0, 0.2)
poser(PLONGEON, m(16, 1) + 0.36, 0.6, 0.9, -0.2)
for quand, ton in ((m(16, 3), 0.8), (m(17, 1), 1.0), (m(18), 0.85)):
    poser(BULLES, quand, 0.42, ton, 0.2)
poser(SOUFFLE, m(18, 3), 0.3, 0.8)
poser(PLOUF, m(19) + 0.06, 0.75, 0.92, -0.25)
poser(PLONGEON, m(19) + 0.1, 0.34, 1.1, -0.2)
poser(POP, m(20) + 0.02, 0.34, cote=0.2)

# ——— Le niveau final : -14 LUFS, sans écrêter ———
def ecrire(filtres, sortie):
    commande = [FFMPEG, "-y", "-hide_banner", "-f", "f32le", "-ar", str(F), "-ac", "2", "-i", "-", "-af", filtres, *sortie]
    return subprocess.run(commande, input=piste.astype(np.float32).tobytes(), capture_output=True, check=True).stderr.decode()


mesure = float(re.findall(r"I:\s+(-?[\d.]+) LUFS", ecrire("ebur128", ["-f", "null", "-"]))[-1])
ecrire(f"volume={-14 - mesure:.2f}dB,alimiter=limit=0.84:level=false:attack=2:release=60", ["-c:a", "pcm_s24le", "-ar", str(F), sys.argv[1]])
print(f"{sys.argv[1]} : {DUREE:.2f} s, {mesure:.1f} LUFS ramenés à -14")
