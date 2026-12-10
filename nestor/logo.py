# Nestor : dessine le logo et écrit tous les fichiers d'image de l'appli (serveur et appli de bureau).
#   python nestor/logo.py
# Le logo est un kéa perché : un perroquet de Nouvelle-Zélande dont le nom latin est justement Nestor.
# Les SVG gardent la couleur repère #6d28d9 : le serveur la remplace par la couleur d'accent choisie.
from pathlib import Path

from PIL import Image, ImageDraw

RACINE = Path(__file__).resolve().parent.parent
IMAGES = RACINE / "backend" / "resources" / "images"
ICONES_BUREAU = RACINE / "desktop" / "src-tauri" / "icons"

# Silhouette dans un carré 100×100, tournée vers la droite : (commande, points) comme dans un chemin SVG.
CORPS = [
    ("M", (58, 15)),
    ("C", (65, 9), (76, 9), (81, 15)),  # crâne
    ("C", (90, 18), (96, 31), (88, 43)),  # dessus du bec jusqu'à la pointe du crochet
    ("C", (87, 37), (85, 33), (80, 32)),  # dessous du crochet
    ("C", (80, 35), (78, 38), (74, 38)),  # mâchoire
    ("C", (80, 48), (78, 62), (68, 71)),  # poitrine
    ("C", (63, 75), (58, 77), (52, 78)),  # ventre
    ("C", (42, 82), (28, 90), (12, 97)),  # dessous de la queue
    ("C", (22, 84), (32, 70), (40, 56)),  # dessus de la queue et dos
    ("C", (45, 44), (50, 28), (53, 21)),
    ("C", (54, 18), (56, 16), (58, 15)),
]
PATTES = [((56, 74), (56, 88)), ((64, 72), (66, 88))]
EPAISSEUR_PATTE = 4
BRANCHE = (40, 86, 90, 91)  # x1, y1, x2, y2, bouts arrondis
AILE = [("M", (63, 31)), ("C", (58, 46), (50, 60), (36, 75))]  # trait creusé qui dessine l'aile
EPAISSEUR_AILE = 3
OEIL = (70, 21, 3.4)  # x, y, rayon (creusé)

POLICE = "Inter, 'Segoe UI', system-ui, -apple-system, sans-serif"


def chemin_svg(chemin):
    parties = []
    for commande, *points in chemin:
        parties.append(commande + " ".join(f"{x:g} {y:g}" for x, y in points))
    return "".join(parties)


def marque(decalage=""):
    """La silhouette ; l'œil et l'aile sont creusés par un masque pour rester d'une seule couleur."""
    x1, y1, x2, y2 = BRANCHE
    ox, oy, r = OEIL
    pattes = "".join(f"M{a[0]:g} {a[1]:g}L{b[0]:g} {b[1]:g}" for a, b in PATTES)
    return (
        '<defs><mask id="nestor-creux" maskUnits="userSpaceOnUse" x="0" y="0" width="100" height="100">'
        '<rect width="100" height="100" fill="#fff"/>'
        f'<path d="{chemin_svg(AILE)}" fill="none" stroke="#000" stroke-width="{EPAISSEUR_AILE}" stroke-linecap="round"/>'
        f'<circle cx="{ox:g}" cy="{oy:g}" r="{r:g}" fill="#000"/>'
        "</mask></defs>"
        f'<g{decalage}><g mask="url(#nestor-creux)">'
        f'<path class="st0 patte" d="{pattes}"/>'
        f'<rect class="st0 plein" x="{x1}" y="{y1}" width="{x2 - x1}" height="{y2 - y1}" rx="{(y2 - y1) / 2:g}"/>'
        f'<path class="st0 plein" d="{chemin_svg(CORPS)}Z"/>'
        "</g></g>"
    )


STYLE = (
    ".st0{fill:#6d28d9;stroke:#6d28d9}"
    f".plein{{stroke-width:0}}.patte{{fill:none;stroke-width:{EPAISSEUR_PATTE};stroke-linecap:round}}"
)
ANIME = (
    "@keyframes traceDraw{0%{opacity:0;transform:scale(.6)}100%{opacity:1;transform:scale(1)}}"
    "@keyframes traceDrawLoop{0%,100%{transform:scale(1)}50%{transform:scale(.92)}}"
    ".anim{transform-origin:50px 50px;animation: traceDraw 1.7s ease both;}"
    "@media (prefers-reduced-motion:reduce){.anim{animation:none}}"
)
TEXTE = (
    f'<text x="110" y="68" class="st0 plein" font-family="{POLICE}" font-size="54" font-weight="700" '
    'letter-spacing="-1">Nestor</text>'
)


def svg(largeur, contenu, style):
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{largeur}" height="100" viewBox="0 0 {largeur} 100">'
        f"<title>Nestor</title><style>{style}</style>{contenu}</svg>\n"
    )


def ecrire_svg():
    (IMAGES / "logo.svg").write_text(svg(100, marque(), STYLE), encoding="utf-8")
    (IMAGES / "logo-animated.svg").write_text(svg(100, marque(' class="anim"'), STYLE + ANIME), encoding="utf-8")
    (IMAGES / "logo-full.svg").write_text(svg(300, marque() + TEXTE, STYLE), encoding="utf-8")
    (IMAGES / "logo-full-animated.svg").write_text(svg(300, marque(' class="anim"') + TEXTE, STYLE + ANIME), encoding="utf-8")


def bezier(p0, p1, p2, p3, n=48):
    points = []
    for i in range(1, n + 1):
        t = i / n
        a, b, c, d = (1 - t) ** 3, 3 * (1 - t) ** 2 * t, 3 * (1 - t) * t**2, t**3
        points.append(
            (a * p0[0] + b * p1[0] + c * p2[0] + d * p3[0], a * p0[1] + b * p1[1] + c * p2[1] + d * p3[1])
        )
    return points


def points_du_chemin(chemin):
    points = []
    for commande, *suite in chemin:
        if commande == "C":
            points += bezier(points[-1], *suite)
        else:
            points.append(suite[0])
    return points


def dessiner(taille, fond, couleur):
    """Icône carrée : fond arrondi + kéa, dessinée en grand puis réduite (bords lisses)."""
    g = 8
    t = taille * g
    im = Image.new("RGBA", (t, t), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((0, 0, t - 1, t - 1), radius=int(t * 0.22), fill=fond)
    # le kéa occupe 70 % de l'icône (marge pour les icônes « maskable »)
    k = t * 0.70 / 100
    o = t * 0.15

    def p(x, y):
        return (o + x * k, o + y * k)

    def trait(points, epaisseur, teinte):
        pts = [p(x, y) for x, y in points]
        d.line(pts, fill=teinte, width=max(1, round(epaisseur * k)), joint="curve")
        r = epaisseur * k / 2
        for x, y in (pts[0], pts[-1]):
            d.ellipse((x - r, y - r, x + r, y + r), fill=teinte)

    for a, b in PATTES:
        trait([a, b], EPAISSEUR_PATTE, couleur)
    x1, y1, x2, y2 = BRANCHE
    d.rounded_rectangle((*p(x1, y1), *p(x2, y2)), radius=(y2 - y1) / 2 * k, fill=couleur)
    d.polygon([p(x, y) for x, y in points_du_chemin(CORPS)], fill=couleur)
    trait(points_du_chemin(AILE), EPAISSEUR_AILE, fond)
    ox, oy, r = OEIL
    d.ellipse((*p(ox - r, oy - r), *p(ox + r, oy + r)), fill=fond)
    return im.resize((taille, taille), Image.LANCZOS)


def ecrire_png(dossier, fond, couleur):
    dossier.mkdir(parents=True, exist_ok=True)
    for f in dossier.glob("icon-*x*.png"):
        n = int(f.stem.split("x")[-1])
        dessiner(n, fond, couleur).save(f, optimize=True)
    grand = dessiner(256, fond, couleur)
    grand.save(dossier / "favicon.ico", sizes=[(16, 16), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])


def ecrire_icones_bureau(fond, couleur):
    """Icônes de l'appli de bureau (Windows, Linux et macOS) attendues par tauri.conf.json."""
    for nom, taille in (("32x32.png", 32), ("64x64.png", 64), ("128x128.png", 128), ("128x128@2x.png", 256), ("icon.png", 512)):
        dessiner(taille, fond, couleur).save(ICONES_BUREAU / nom, optimize=True)
    dessiner(256, fond, couleur).save(
        ICONES_BUREAU / "icon.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
    )
    dessiner(1024, fond, couleur).save(ICONES_BUREAU / "icon.icns")


if __name__ == "__main__":
    violet, orange, fond = (139, 92, 246, 255), (245, 158, 11, 255), (24, 24, 27, 255)
    ecrire_svg()
    ecrire_png(IMAGES, fond=fond, couleur=violet)  # violet par défaut
    ecrire_png(IMAGES / "development", fond=fond, couleur=orange)  # orange = version de dev
    ecrire_icones_bureau(fond=fond, couleur=violet)
    print("Logo Nestor écrit dans", IMAGES, "et", ICONES_BUREAU)
