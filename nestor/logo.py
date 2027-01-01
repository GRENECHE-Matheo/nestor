# Nestor : dessine le logo et écrit tous les fichiers d'image de l'appli (serveur et appli de bureau).
#   python nestor/logo.py
# Le logo est une loutre vue de face : tête large, petites oreilles basses, museau, moustaches et cou.
# Les SVG gardent la couleur repère #6d28d9 : le serveur la remplace par la couleur d'accent choisie.
from pathlib import Path

from PIL import Image, ImageDraw

RACINE = Path(__file__).resolve().parent.parent
IMAGES = RACINE / "backend" / "resources" / "images"
ICONES_BUREAU = RACINE / "desktop" / "src-tauri" / "icons"
RES_ANDROID = RACINE / "android" / "app" / "src" / "main" / "res"

# Repère 100×100 ; (commande, points) comme dans un chemin SVG. Tête et cou d'un seul tenant, jusqu'en bas.
TETE = [
    ("M", (50, 20)),
    ("C", (72, 20), (92, 31), (92, 49)),
    ("C", (93, 61), (87, 69), (80, 73)),  # joue droite
    ("C", (83, 82), (89, 91), (95, 100)),  # épaule droite
    ("L", (5, 100)),
    ("C", (11, 91), (17, 82), (20, 73)),  # épaule gauche
    ("C", (13, 69), (7, 61), (8, 49)),  # joue gauche
    ("C", (8, 31), (28, 20), (50, 20)),
]
OREILLES = [(11, 40, 6.2), (89, 40, 6.2)]  # x, y, rayon
MOUSTACHES = [((12, 58), (1, 55)), ((13, 63), (1, 64.5)), ((88, 58), (99, 55)), ((87, 63), (99, 64.5))]
EPAISSEUR_MOUSTACHE = 2.2
# Creusés (couleur du fond) : intérieur des oreilles, yeux, points des moustaches, truffe, bouche, menton.
CREUX_RONDS = [(11.3, 40.3, 2.6), (88.7, 40.3, 2.6), (35, 43, 4.6), (65, 43, 4.6),
               (33, 60, 1.6), (30, 64.5, 1.6), (35, 65.5, 1.6), (67, 60, 1.6), (70, 64.5, 1.6), (65, 65.5, 1.6)]
TRUFFE = [
    ("M", (39, 54)),
    ("C", (39, 49.5), (61, 49.5), (61, 54)),
    ("C", (61, 58.5), (54.5, 61.5), (50, 61.5)),
    ("C", (45.5, 61.5), (39, 58.5), (39, 54)),
]
TRAITS_CREUX = [
    [("M", (50, 61)), ("L", (50, 65.5))],
    [("M", (50, 65.5)), ("C", (48, 69.5), (43, 70.5), (40, 67.5))],
    [("M", (50, 65.5)), ("C", (52, 69.5), (57, 70.5), (60, 67.5))],
    [("M", (27, 75)), ("C", (38, 83), (62, 83), (73, 75))],  # menton
]
EPAISSEUR_CREUX = 2.6

POLICE = "Inter, 'Segoe UI', system-ui, -apple-system, sans-serif"


def chemin_svg(chemin):
    parties = []
    for commande, *points in chemin:
        parties.append(commande + " ".join(f"{x:g} {y:g}" for x, y in points))
    return "".join(parties)


def marque(decalage=""):
    """La loutre ; les détails sont creusés par un masque pour rester d'une seule couleur."""
    ronds = "".join(f'<circle cx="{x:g}" cy="{y:g}" r="{r:g}" fill="#000"/>' for x, y, r in CREUX_RONDS)
    traits = "".join(chemin_svg(t) for t in TRAITS_CREUX)
    moustaches = "".join(f"M{a[0]:g} {a[1]:g}L{b[0]:g} {b[1]:g}" for a, b in MOUSTACHES)
    oreilles = "".join(f'<circle class="st0 plein" cx="{x:g}" cy="{y:g}" r="{r:g}"/>' for x, y, r in OREILLES)
    return (
        '<defs><mask id="nestor-creux" maskUnits="userSpaceOnUse" x="0" y="0" width="100" height="100">'
        '<rect width="100" height="100" fill="#fff"/>'
        f"{ronds}"
        f'<path d="{chemin_svg(TRUFFE)}Z" fill="#000"/>'
        f'<path d="{traits}" fill="none" stroke="#000" stroke-width="{EPAISSEUR_CREUX}" stroke-linecap="round"/>'
        "</mask></defs>"
        f'<g{decalage}><g mask="url(#nestor-creux)">'
        f'<path class="st0 trait" d="{moustaches}"/>'
        f"{oreilles}"
        f'<path class="st0 plein" d="{chemin_svg(TETE)}Z"/>'
        "</g></g>"
    )


STYLE = (
    ".st0{fill:#6d28d9;stroke:#6d28d9}"
    f".plein{{stroke-width:0}}.trait{{fill:none;stroke-width:{EPAISSEUR_MOUSTACHE};stroke-linecap:round}}"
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
    """Icône carrée : fond arrondi + loutre, dessinée en grand puis réduite (bords lisses)."""
    g = 8
    t = taille * g
    im = Image.new("RGBA", (t, t), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((0, 0, t - 1, t - 1), radius=int(t * 0.22), fill=fond)
    # la loutre occupe 70 % de l'icône (marge pour les icônes « maskable »)
    k = t * 0.70 / 100
    o = t * 0.15

    def p(x, y):
        return (o + x * k, o + y * k)

    def rond(x, y, r, teinte):
        d.ellipse((*p(x - r, y - r), *p(x + r, y + r)), fill=teinte)

    def trait(points, epaisseur, teinte):
        pts = [p(x, y) for x, y in points]
        d.line(pts, fill=teinte, width=max(1, round(epaisseur * k)), joint="curve")
        r = epaisseur * k / 2
        for x, y in (pts[0], pts[-1]):
            d.ellipse((x - r, y - r, x + r, y + r), fill=teinte)

    for a, b in MOUSTACHES:
        trait([a, b], EPAISSEUR_MOUSTACHE, couleur)
    for oreille in OREILLES:
        rond(*oreille, couleur)
    d.polygon([p(x, y) for x, y in points_du_chemin(TETE)], fill=couleur)
    for creux in CREUX_RONDS:
        rond(*creux, fond)
    d.polygon([p(x, y) for x, y in points_du_chemin(TRUFFE)], fill=fond)
    for chemin in TRAITS_CREUX:
        trait(points_du_chemin(chemin), EPAISSEUR_CREUX, fond)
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


def cercle(x, y, r):
    return f"M{x - r:g} {y:g}a{r:g} {r:g} 0 1 0 {2 * r:g} 0a{r:g} {r:g} 0 1 0 {-2 * r:g} 0Z"


def ruban(points, epaisseur):
    """Le contour d'un trait, pour le creuser dans une forme pleine (Android n'a pas de masque)."""
    gauche, droite = [], []
    for i, (x, y) in enumerate(points):
        (ax, ay), (bx, by) = points[max(0, i - 1)], points[min(len(points) - 1, i + 1)]
        longueur = ((bx - ax) ** 2 + (by - ay) ** 2) ** 0.5
        nx, ny = (ay - by) / longueur * epaisseur / 2, (bx - ax) / longueur * epaisseur / 2
        gauche.append((x + nx, y + ny))
        droite.append((x - nx, y - ny))
    return "M" + "L".join(f"{x:.2f} {y:.2f}" for x, y in gauche + droite[::-1]) + "Z"


def vecteur_android(nom, cote, echelle, decalage, chemins):
    (RES_ANDROID / "drawable").mkdir(parents=True, exist_ok=True)
    (RES_ANDROID / "drawable" / f"{nom}.xml").write_text(
        "<!-- Écrit par nestor/logo.py -->\n"
        '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
        '    xmlns:tools="http://schemas.android.com/tools" tools:ignore="VectorPath"'
        f' android:width="{cote}dp" android:height="{cote}dp"\n'
        f'    android:viewportWidth="{cote}" android:viewportHeight="{cote}">\n'
        f'    <group android:scaleX="{echelle:g}" android:scaleY="{echelle:g}"'
        f' android:translateX="{decalage[0]:g}" android:translateY="{decalage[1]:g}">\n'
        + "".join(f"        <path {attributs} />\n" for attributs in chemins)
        + "    </group>\n</vector>\n",
        encoding="utf-8",
        newline="\n",
    )


def ecrire_android(couleur, encre):
    """Icône adaptative de l'appli Android, sa version d'une seule couleur, et l'icône des notifications."""
    moustaches = "".join(f"M{a[0]:g} {a[1]:g}L{b[0]:g} {b[1]:g}" for a, b in MOUSTACHES)
    plein = "".join(cercle(*o) for o in OREILLES)

    def trait(chemin, epaisseur, teinte):
        return (
            f'android:pathData="{chemin}" android:strokeColor="{teinte}" android:strokeWidth="{epaisseur:g}"'
            ' android:strokeLineCap="round" android:strokeLineJoin="round"'
        )

    def forme(chemin, teinte, creux=""):
        return f'android:fillColor="{teinte}" android:pathData="{chemin}"' + creux

    en_couleur = [
        trait(moustaches, EPAISSEUR_MOUSTACHE, couleur),
        forme(plein, couleur),
        forme(chemin_svg(TETE) + "Z", couleur),
        forme("".join(cercle(*c) for c in CREUX_RONDS) + chemin_svg(TRUFFE) + "Z", encre),
        trait("".join(chemin_svg(t) for t in TRAITS_CREUX), EPAISSEUR_CREUX, encre),
    ]
    # D'une seule couleur, les détails sont des trous : la bouche devient un seul ruban, pour que rien ne se recouvre.
    gauche, droite = (points_du_chemin(t) for t in TRAITS_CREUX[1:3])
    trous = [[(50, 61.5), (50, 64.3)], gauche[::-1] + droite[1:], points_du_chemin(TRAITS_CREUX[3])]
    creuse = (
        "".join(cercle(*c) for c in CREUX_RONDS[2:])
        + chemin_svg(TRUFFE)
        + "Z"
        + "".join(ruban(t, EPAISSEUR_CREUX) for t in trous)
    )
    blanc = "#FFFFFFFF"
    seule = [
        trait(moustaches, EPAISSEUR_MOUSTACHE, blanc),
        forme("".join(cercle(*o) for o in OREILLES), blanc),
        forme(chemin_svg(TETE) + "Z" + creuse, blanc, ' android:fillType="evenOdd"'),
    ]
    # Android ne montre que le milieu (72 sur 108) : les épaules descendent sous le bord de l'icône.
    vecteur_android("ic_launcher_foreground", 108, 0.58, (25, 34.5), en_couleur)
    vecteur_android("ic_launcher_monochrome", 108, 0.58, (25, 34.5), seule)
    vecteur_android("ic_notification", 24, 0.24, (0, -1.5), seule)


if __name__ == "__main__":
    turquoise, orange, fond = (0, 190, 172, 255), (245, 158, 11, 255), (24, 24, 27, 255)
    ecrire_svg()
    ecrire_png(IMAGES, fond=fond, couleur=turquoise)  # turquoise = couleur de Nestor
    ecrire_png(IMAGES / "development", fond=fond, couleur=orange)  # orange = version de dev
    ecrire_icones_bureau(fond=fond, couleur=turquoise)
    ecrire_android(couleur="#00BEAC", encre="#0C1716")
    print("Logo Nestor écrit dans", IMAGES, ",", ICONES_BUREAU, "et", RES_ANDROID)
