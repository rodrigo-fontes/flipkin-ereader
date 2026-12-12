# Gera a tela de descanso rica do FlipKin eReader com a Traça redesenhada em alta resolução (original, desenhada em código).
# Kindle Oasis 9 em pé: 1264 x 1680, cinza 8 bits. Uso: python3 tools/gerar_traca.py <saida.png>
import math, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFont

W, H = 1264, 1680
LW, LH = 150, 160
FONTES = '/tmp/'

def mascara(fn):
    im = Image.new('L', (LW, LH), 0)
    fn(ImageDraw.Draw(im))
    return np.array(im) > 127

def elipse(cx, cy, rx, ry, ang=0.0, n=120):
    a = math.radians(ang); pts = []
    for k in range(n):
        t = 2 * math.pi * k / n
        x, y = rx * math.cos(t), ry * math.sin(t)
        pts.append((cx + x * math.cos(a) - y * math.sin(a), cy + x * math.sin(a) + y * math.cos(a)))
    return pts

def el(cx, cy, rx, ry, ang=0.0):
    return mascara(lambda d: d.polygon(elipse(cx, cy, rx, ry, ang), fill=255))

def linha(pts, larg):
    return mascara(lambda d: d.line(pts, fill=255, width=larg, joint='curve'))

def espelha(m):
    return m[:, ::-1]

# --- partes: (nome, grupo, z, máscara, tom base 0..1) ---
asa_e = el(36, 88, 34, 48, -22)
asa_d = espelha(asa_e)
corpo = el(75, 104, 30, 36)
cabeca = el(75, 60, 27, 24)
partes = []
def parte(nome, grupo, z, m, tom, sombra=True, dentro=None):
    if dentro is not None: m = m & dentro
    partes.append(dict(nome=nome, grupo=grupo, z=z, m=m, tom=tom, sombra=sombra))

# livro embaixo
capa = mascara(lambda d: d.rounded_rectangle([22, 136, 128, 156], radius=4, fill=255))
paginas = mascara(lambda d: d.rectangle([28, 148, 122, 154], fill=255))
parte('capa', 'livro', 1, capa, 0.42)
parte('paginas', 'livro', 1, paginas, 0.97, sombra=False)
# asas
parte('asa_e', 'asa_e', 2, asa_e, 0.52)
parte('asa_d', 'asa_d', 2, asa_d, 0.52)
parte('asa_e_in', 'asa_e', 2, el(41, 92, 21, 33, -22), 0.82, dentro=asa_e)
parte('asa_d_in', 'asa_d', 2, espelha(el(41, 92, 21, 33, -22)), 0.82, dentro=asa_d)
for (x, y, r) in [(27, 70, 6), (46, 116, 5), (24, 98, 4)]:
    parte('pinta', 'asa_e', 2, el(x, y, r, r), 0.2, sombra=False, dentro=asa_e)
    parte('pinta', 'asa_d', 2, espelha(el(x, y, r, r)), 0.2, sombra=False, dentro=asa_d)
# antenas (atrás da cabeça)
ant_e = linha([(66, 40), (60, 26), (52, 16), (44, 14)], 3)
ant_d = espelha(ant_e)
parte('antena_e', 'antena', 3, ant_e, 0.1, sombra=False)
parte('antena_d', 'antena', 3, ant_d, 0.1, sombra=False)
for (x, y) in [(43, 13), (107, 13)]:
    parte('ponta', 'antena', 3, el(x, y, 4, 4), 0.1, sombra=False)
# corpo e barriga
parte('corpo', 'corpo', 4, corpo, 0.8)
parte('barriga', 'corpo', 4, el(75, 112, 19, 23), 0.97, dentro=corpo)
# pés
parte('pe_e', 'pe', 5, el(62, 136, 10, 5), 0.5)
parte('pe_d', 'pe', 5, el(88, 136, 10, 5), 0.5)
# cabeça, olhos fechados, bochechas
parte('cabeca', 'cabeca', 6, cabeca, 0.78)
for cx in (63, 87):
    arco = mascara(lambda d, cx=cx: d.arc([cx - 7, 54, cx + 7, 68], 15, 165, fill=255, width=3))
    parte('olho', 'cabeca', 6, arco, 0.0, sombra=False, dentro=cabeca)
parte('bochecha', 'cabeca', 6, el(54, 68, 6, 3), 0.42, sombra=False, dentro=cabeca)
parte('bochecha', 'cabeca', 6, el(96, 68, 6, 3), 0.42, sombra=False, dentro=cabeca)
parte('boca', 'cabeca', 6, mascara(lambda d: d.arc([71, 66, 79, 74], 20, 160, fill=255, width=2)), 0.0, sombra=False, dentro=cabeca)

# --- mapas de grupo (para contornos) e de parte (para tons) ---
gid = np.zeros((LH, LW), dtype=np.int32); gz = np.zeros((LH, LW), dtype=np.int32)
grupos = {}
tom = np.zeros((LH, LW)); prof = np.zeros((LH, LW)); luz_extra = np.zeros((LH, LW))
bayer = np.array([[0,8,2,10],[12,4,14,6],[3,11,1,9],[15,7,13,5]]) / 16.0
ys, xs = np.mgrid[0:LH, 0:LW]
luz = 1.0 - (xs / LW * 0.55 + ys / LH * 0.45)

def profundidade(m, maximo=12):
    p = np.zeros(m.shape); a = m.copy()
    for _ in range(maximo):
        if not a.any(): break
        p += a
        v = np.zeros_like(a)
        v[1:, :] |= ~a[:-1, :]; v[:-1, :] |= ~a[1:, :]; v[:, 1:] |= ~a[:, :-1]; v[:, :-1] |= ~a[:, 1:]
        a = a & ~v
    return p

for ordem, p in enumerate(sorted(partes, key=lambda p: p['z'])):
    g = grupos.setdefault(p['grupo'], len(grupos) + 1)
    m = p['m']
    gid[m] = g; gz[m] = p['z']
    pf = profundidade(m) if p['sombra'] else np.full(m.shape, 6.0)
    base = p['tom'] + 0.30 * (0.5 * np.clip(pf / 9.0, 0, 1) + 0.5 * luz - 0.5) * (1 if p['sombra'] else 0.3)
    tom[m] = base[m]

t = tom + (bayer[ys % 4, xs % 4] - 0.5) * 0.30
paleta = np.array([55, 115, 175, 230])
idx = np.clip((t * 4).astype(int), 0, 3)
pix = paleta[idx].astype(np.uint8)
pix[tom > 0.955] = 255
pix[tom < 0.12] = 0
obj = gid > 0
pix[~obj] = 255

# contornos: pixel de fundo ao lado de objeto, e pixel de grupo inferior ao lado de grupo superior
cont = np.zeros((LH, LW), dtype=bool)
for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
    vz = np.roll(gz, (dy, dx), axis=(0, 1)); vg = np.roll(gid, (dy, dx), axis=(0, 1))
    cont |= (vg != gid) & (vz > gz) & (vg > 0)
cont2 = cont.copy()
for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
    cont2 |= np.roll(cont, (dy, dx), axis=(0, 1)) & ~obj             # engrossa só para fora
pix[cont2] = 0

# --- composição ---
img = Image.new('L', (W, H), 255); d = ImageDraw.Draw(img)
F = lambda n, s: ImageFont.truetype(FONTES + n + '.ttf', s)
silk, silk4, russo, inter = F('silkscreen-latin-700-normal', 38), F('silkscreen-latin-400-normal', 30), F('russo-one-latin-400-normal', 150), F('inter-latin-600-normal', 34)

def caixa(x0, y0, x1, y1, u=8, sombra=10, preench=255):
    def forma(ax, ay, bx, by, cor):
        d.rectangle([ax + u, ay, bx - u, by], fill=cor); d.rectangle([ax, ay + u, bx, by - u], fill=cor)
    if sombra: forma(x0 + sombra, y0 + sombra, x1 + sombra, y1 + sombra, 0)
    forma(x0, y0, x1, y1, 0); forma(x0 + u, y0 + u, x1 - u, y1 - u, preench)

def centro(cx, y, txt, f, fill=0, esp=0):
    if esp:
        larg = sum(d.textlength(c, font=f) + esp for c in txt) - esp; x = cx - larg / 2
        for c in txt:
            d.text((x, y), c, font=f, fill=fill); x += d.textlength(c, font=f) + esp
    else:
        d.text((cx - d.textlength(txt, font=f) / 2, y), txt, font=f, fill=fill)

caixa(120, 70, W - 120, 160, sombra=0)
centro(W / 2, 94, 'LENDO: NOITES BRANCAS', silk4, esp=3)
caixa(70, 200, W - 90, 400, u=10, sombra=12)
centro(W / 2 - 10, 250, 'SÓ MAIS UMA PÁGINA...', silk, esp=4)
centro(W / 2 - 10, 318, 'DEPOIS EU DURMO.', silk, esp=4)
d.polygon([(W / 2 - 40, 400), (W / 2 + 10, 400), (W / 2 - 10, 440)], fill=0)
d.polygon([(W / 2 - 28, 400), (W / 2 - 2, 400), (W / 2 - 12, 420)], fill=255)

P = 5.4
pw, ph = int(LW * P), int(LH * P)
ox, oy = (W - pw) // 2, 450
d.ellipse([ox + pw * 0.10, oy + ph - 20, ox + pw * 0.90, oy + ph + 30], fill=205)
d.ellipse([ox + pw * 0.20, oy + ph - 10, ox + pw * 0.80, oy + ph + 20], fill=165)
pet = Image.fromarray(pix).resize((pw, ph), Image.NEAREST)
mask = Image.fromarray(np.where(obj | cont2, 255, 0).astype(np.uint8)).resize((pw, ph), Image.NEAREST)
img.paste(pet, (ox, oy), mask)

# Zzz em pixel
def zeta(x, y, s, e):
    d.line([(x, y), (x + s, y), (x, y + s), (x + s, y + s)], fill=0, width=e)
zeta(ox + pw - 120, oy + 20, 34, 8); zeta(ox + pw - 70, oy - 30, 48, 10); zeta(ox + pw - 10, oy - 90, 62, 12)

centro(W / 2, 1300, 'TRAÇA LEITORA', silk, esp=6)
centro(W / 2, 1352, 'Última sincronização: 11/12/2026', inter)
caixa(40, 1440, W - 40, 1640, u=10, sombra=0)
centro(W / 2, 1462, 'FLIPKIN', russo, esp=10)
for i, cor in enumerate([235, 180, 120, 60]):
    d.polygon([(250 + i * 190, 1612), (250 + i * 190 + 150, 1612), (250 + i * 190 + 138, 1626), (250 + i * 190 - 12, 1626)], fill=cor)
img.save(sys.argv[1]); print(img.mode, img.size)
