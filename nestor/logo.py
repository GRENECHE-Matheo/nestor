# Nestor : dessine le logo (un nœud papillon) et écrit tous les fichiers d'image de l'appli.
#   python nestor/logo.py
# Les SVG gardent la couleur repère #6d28d9 : le serveur la remplace par la couleur d'accent choisie.
from pathlib import Path
from PIL import Image, ImageDraw

RACINE = Path(__file__).resolve().parent.parent
IMAGES = RACINE / "backend" / "resources" / "images"

# Nœud papillon dans un carré 100×100 : deux ailes (avec un pli) et le nœud au centre.
AILE_G = [(10, 25), (37, 40), (37, 60), (10, 75), (17, 50)]
AILE_D = [(100 - x, y) for x, y in AILE_G]
NOEUD = (42, 37, 58, 63)  # x1, y1, x2, y2, coins arrondis
RAYON_NOEUD = 6
EPAISSEUR = 6  # trait qui arrondit les pointes des ailes

POLICE = "Inter, 'Segoe UI', system-ui, -apple-system, sans-serif"


def poly(points):
    return " ".join(f"{x},{y}" for x, y in points)


def marque(classe="st0", decalage=""):
    x1, y1, x2, y2 = NOEUD
    return (
        f'<g{decalage}>'
        f'<polygon class="{classe} aile" points="{poly(AILE_G)}"/>'
        f'<polygon class="{classe} aile" points="{poly(AILE_D)}"/>'
        f'<rect class="{classe} noeud" x="{x1}" y="{y1}" width="{x2 - x1}" height="{y2 - y1}" rx="{RAYON_NOEUD}"/>'
        f"</g>"
    )


STYLE = (
    ".st0{fill:#6d28d9;stroke:#6d28d9;stroke-linejoin:round}"
    f".aile{{stroke-width:{EPAISSEUR}}}.noeud{{stroke-width:0}}"
)
ANIME = (
    "@keyframes traceDraw{0%{opacity:0;transform:scale(.6)}100%{opacity:1;transform:scale(1)}}"
    "@keyframes traceDrawLoop{0%,100%{transform:scale(1)}50%{transform:scale(.92)}}"
    ".anim{transform-origin:50px 50px;animation: traceDraw 1.7s ease both;}"
    "@media (prefers-reduced-motion:reduce){.anim{animation:none}}"
)
TEXTE = (
    f'<text x="114" y="68" class="st0 texte" font-family="{POLICE}" font-size="54" font-weight="700" '
    'letter-spacing="-1" stroke-width="0">Nestor</text>'
)


def svg(largeur, contenu, style):
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{largeur}" height="100" viewBox="0 0 {largeur} 100">'
        f"<title>Nestor</title><style>{style}</style>{contenu}</svg>\n"
    )


def ecrire_svg():
    (IMAGES / "logo.svg").write_text(svg(100, marque(), STYLE), encoding="utf-8")
    (IMAGES / "logo-animated.svg").write_text(svg(100, marque(decalage=' class="anim"'), STYLE + ANIME), encoding="utf-8")
    (IMAGES / "logo-full.svg").write_text(svg(310, marque() + TEXTE, STYLE), encoding="utf-8")
    (IMAGES / "logo-full-animated.svg").write_text(
        svg(310, marque(decalage=' class="anim"') + TEXTE, STYLE + ANIME), encoding="utf-8"
    )


def dessiner(taille, fond, couleur):
    """Icône carrée : fond arrondi + nœud papillon, dessinée en grand puis réduite (bords lisses)."""
    g = 8
    t = taille * g
    im = Image.new("RGBA", (t, t), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((0, 0, t - 1, t - 1), radius=int(t * 0.22), fill=fond)
    # le nœud occupe 70 % de l'icône (marge pour les icônes « maskable »)
    k = t * 0.70 / 100
    o = t * 0.15

    def p(x, y):
        return (o + x * k, o + y * k)

    for aile in (AILE_G, AILE_D):
        pts = [p(x, y) for x, y in aile]
        d.polygon(pts, fill=couleur)
        r = EPAISSEUR / 2 * k
        for i, a in enumerate(pts):  # pointes arrondies comme dans le SVG
            b = pts[(i + 1) % len(pts)]
            d.line([a, b], fill=couleur, width=int(r * 2))
            d.ellipse((a[0] - r, a[1] - r, a[0] + r, a[1] + r), fill=couleur)
    x1, y1, x2, y2 = NOEUD
    d.rounded_rectangle((*p(x1, y1), *p(x2, y2)), radius=RAYON_NOEUD * k, fill=couleur)
    return im.resize((taille, taille), Image.LANCZOS)


def ecrire_png(dossier, fond, couleur):
    dossier.mkdir(parents=True, exist_ok=True)
    for f in dossier.glob("icon-*x*.png"):
        n = int(f.stem.split("x")[-1])
        dessiner(n, fond, couleur).save(f, optimize=True)
    grand = dessiner(256, fond, couleur)
    grand.save(dossier / "favicon.ico", sizes=[(16, 16), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])


if __name__ == "__main__":
    ecrire_svg()
    ecrire_png(IMAGES, fond=(24, 24, 27, 255), couleur=(139, 92, 246, 255))  # violet par défaut
    ecrire_png(IMAGES / "development", fond=(24, 24, 27, 255), couleur=(245, 158, 11, 255))  # orange = version de dev
    print("Logo Nestor écrit dans", IMAGES)
