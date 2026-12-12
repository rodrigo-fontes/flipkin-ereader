# Bicho-da-seda em pixel puro (padrao do sapo v2 e borboleta v2): grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs, 'bicho_da_seda'): ovos, larva, lagarta, casulo, mariposa.
# Rosto no app: ovo e casulo = nenhum (so parado); larvinha e lagarta = olhos+boca; mariposa = olhos+boca; ovos e casulo = nenhum.
# Uso: python3 tools/bicho_da_seda_v2_fases.py [pasta_saida]
import os, sys
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import Cv, borda, elipse, olho, boca, sobre, disco, para_imagem, X, Y, XADD, GW, GH, ESTADOS

FASES = ['ovos', 'larva', 'lagarta', 'casulo', 'mariposa']
NOME = {'ovos': 'Ovos', 'larva': 'Larvinha branca', 'lagarta': 'Lagarta leitora', 'casulo': 'Casulo', 'mariposa': 'Mariposa-da-seda'}

def rosto(c, est, cx, ey, ex, er, my, mw, boca_on=True, gdx=0, gota5=False):
    rr = er + (1 if est == 'susto' else 0)
    for s in (-1, 1):
        disco(c, cx + s * ex, ey, rr)
        olho(c, cx + s * ex, ey, rr, est, -s, 0, gdx, -100 if est == 'triste' else 0)
        if est == 'triste':   # gota de 3 pontos, longe do contorno, com branco em volta
            gx, gy = cx + s * ex, ey + rr + 2
            if gota5: c.g[max(0, gy - 1):gy + 4, max(0, gx - 2):gx + 3] = 255   # branco em volta da gota
            c.pts([(gx, gy), (gx, gy + 1), (gx - 1, gy + 2), (gx, gy + 2), (gx + 1, gy + 2)] if gota5 else [(gx, gy), (gx - 1, gy + 1), (gx, gy + 1)])
    if boca_on: boca(c, cx, my + (1 if est == 'triste' and not gota5 else 0), mw, est, curta=True)

def linha(c, x0, y0, x1, y1):
    n = max(abs(x1 - x0), abs(y1 - y0))
    for k in range(n + 1):
        c.px(int(round(x0 + (x1 - x0) * k / max(1, n))), int(round(y0 + (y1 - y0) * k / max(1, n))))

def antenas(c, cx, y, dx, h, ponta=True):
    for s in (-1, 1):
        linha(c, cx + s * dx, y, cx + s * (dx + 3), y - h)
        if ponta:
            for i in (0, 1):
                for j in (0, 1): c.px(cx + s * (dx + 3) - i + (1 if s > 0 else 0), y - h - 1 + j - 1 + 1)

def pena(c, cx, y, dx, h):
    # antena de polilla: haste com pares de dentes de pente (3 pontos nos de baixo, 2 no alto), colados na haste
    for s in (-1, 1):
        linha(c, cx + s * dx, y, cx + s * (dx + 3), y - h)
        for k, n in ((2, 3), (4, 3), (6, 2)):
            xs = dx + int(round(3 * k / h))
            for i in range(1, n + 1):
                c.px(cx + s * (xs + i), y - k)
                c.px(cx + s * (xs - i), y - k)

def rot(cx, cy, rx, ry, ang):
    t = np.radians(ang)
    u = (X - cx) * np.cos(t) + (Y - cy) * np.sin(t)
    v = -(X - cx) * np.sin(t) + (Y - cy) * np.cos(t)
    return (u / rx) ** 2 + (v / ry) ** 2 <= 1.0

def gota_m(cx, cy, r, tx, ty):
    # gota: disco + cauda afinando ate a ponta (tx, ty)
    m = elipse(cx, cy, r + .5, r + .5)
    n = 14
    for k in range(n + 1):
        f = k / n
        m = m | elipse(cx + (tx - cx) * f, cy + (ty - cy) * f, max(1.4, (r + .5) * (1 - f)), max(1.4, (r + .5) * (1 - f)))
    return m

def vizinho(m, r=1):
    p = np.pad(m, r); o = np.zeros_like(m)
    for dy in range(-r, r + 1):
        for dx in range(-r, r + 1):
            o |= p[r + dy:r + dy + GH, r + dx:r + dx + GW]
    return o

def brilho(c, m, pts):
    # brilho: pontos brancos com halo cinza em volta, so dentro da forma (sem tocar o contorno)
    dentro = m & ~borda(m)
    pm = np.zeros((GH, GW), bool)
    for x, y in pts: pm[y, x] = True
    p = np.pad(pm, 1)
    halo = (p[1:-1, :-2] | p[1:-1, 2:] | p[:-2, 1:-1] | p[2:, 1:-1]) & dentro & ~pm
    c.g[halo & (c.g == 255)] = 150
    for x, y in pts:
        if dentro[y, x]: c.g[y, x] = 255

def fundo_base(m):
    # fio de sombra: 1 linha de pontos logo acima do contorno da base
    return m & ~borda(m) & ~np.roll(m, -2, axis=0)

OVOS = [  # cx, cy, rx, ry, ang (do fundo para a frente), tamanhos e inclinacoes variados
    (30, 14, 6, 8, 12),
    (19, 24, 7, 9, -22), (42, 23, 6, 8, 20),
    (10, 36, 6, 7, -35), (28, 34, 8, 10, 6), (47, 36, 6, 7, 30),
    (19, 41, 5, 4, -10), (38, 42, 5, 4, 12),
]

def f_ovo(c, est, dy=0):
    # monte de 8 ovinhos de tamanhos e inclinacoes diferentes, ligados por fios de seda (app: fase 'ovos', sem rosto)
    for x in range(0, 14): c.px(30, x)              # fio que prende o monte, vindo de cima
    for x0, y0, x1, y1, sag in [(19, 25, 42, 24, 5), (10, 37, 28, 35, 5), (28, 35, 47, 37, 5), (19, 24, 30, 15, 0), (42, 23, 30, 15, 0)]:
        for k in range(0, 31):
            t = k / 30
            c.px(int(round(x0 + (x1 - x0) * t)), int(round(y0 + (y1 - y0) * t + sag * 4 * t * (1 - t))), 0)
    for cx, cy, rx, ry, ang in OVOS:
        m = rot(cx, cy, rx, ry, ang)
        c.parte(m, trama=XADD & (((X > cx + 2) & (Y > cy - 3)) | (Y > cy + ry // 2)))
        c.g[fundo_base(m)] = 150                         # fio de sombra na base de cada ovo
        brilho(c, m, [(cx - 4, cy), (cx - 3, cy - 3), (cx, cy - 5)] if ry > 5 else [(cx - 3, cy), (cx - 2, cy - 2), (cx + 1, cy - 2)])
    for x0, y0, x1, y1 in [(5, 34, 1, 26), (52, 34, 58, 26)]:   # fios soltos que saem do monte
        linha(c, x0, y0, x1, y1)
    for x, y in [(1, 25), (2, 24), (58, 25), (57, 24)]: c.px(x, y)
    return 0

def f_larva(c, est, dy=0):
    # larvinha branca: 2 gomos + cabeca com olhos e boca (app: larva)
    for x in (12, 25):
        yy = 34 + dy
        for xx in (x - 2, x + 2): linha(c, xx, yy + 6, xx, yy + 9)
        c.parte(elipse(x, yy, 7, 7), trama=XADD & ((Y > yy + 2) | (X > x + 3)))
        c.pts([(x - 1, yy - 3), (x, yy - 3)])
    hx, hy = 41, 28 + dy
    c.parte(elipse(hx, hy, 13, 12), trama=XADD & ((Y > hy + 9) | (X > hx + 9)))
    rosto(c, est, hx, hy - 3, 6, 4, hy + 5, 6, gdx=-1, gota5=True)
    return hy - 12

def f_lagarta(c, est, dy=0):
    # lagarta de seda: 4 gomos com marcas, cabeca a direita, chifrinho na cauda
    for i, x in enumerate((8, 17, 26, 35)):
        yy = 34 + dy
        for xx in (x - 2, x + 2): linha(c, xx, yy + 6, xx, yy + 9)
        c.parte(elipse(x, yy, 7, 7), trama=XADD & ((Y > yy + 2) | (X > x + 3)))
        c.pts([(x - 1, yy - 3), (x, yy - 3), (x - 1, yy), (x, yy)] if i % 2 else [(x - 1, yy - 3), (x, yy - 3)])
    linha(c, 6, 30 + dy, 3, 24 + dy); linha(c, 7, 30 + dy, 4, 24 + dy)
    hx, hy = 47, 28 + dy
    c.parte(elipse(hx, hy, 11, 11), trama=XADD & ((Y > hy + 8) | (X > hx + 8)))
    if est == 'triste': c.g[hy + 3:hy + 9, hx - 4:hx + 5][c.g[hy + 3:hy + 9, hx - 4:hx + 5] == 150] = 255   # branco em volta da boca, sem trama
    rosto(c, est, hx, hy - 3, 5, 4, hy + (4 if est == "triste" else 5), 5, gdx=-1, gota5=True)
    return hy - 11

BAYER = np.array([[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]) / 16.0

def f_casulo(c, est, dy=0):
    # casulo de seda: oval fechado, sombra em gradiente (base e direita), fios diagonais cruzados e curvos, brilho a esquerda
    cx = 30; top = 8
    for y in range(0, top): c.px(cx, y)
    c.parte(elipse(cx, top - 1, 4, 2))
    cy = top + 21
    m = elipse(cx, cy, 14.5, 21.5)
    c.parte(m)
    ini = m & ~borda(m)
    sh = np.clip(((X - cx) / 14.0 + 0.45) * 0.6 + np.clip((Y - (cy + 2)) / 20.0, 0, 1) * 0.6, 0, .8)   # 0 claro ... 1 escuro
    bay = BAYER[Y % 4, X % 4]
    c.g[ini & (sh > bay) & (sh > .15)] = 150
    # brilho a esquerda: dois traços brancos em arco com halo cinza
    claro = [(cx - 10, cy - 8 + i) for i in range(0, 7)] + [(cx - 9, cy - 11), (cx - 8, cy - 13), (cx - 6, cy - 15)]
    pm = np.zeros((GH, GW), bool)
    for x, y in claro: pm[y, x] = True
    p = np.pad(pm, 1)
    halo = (p[1:-1, :-2] | p[1:-1, 2:]) & ini & ~pm
    c.g[halo & (c.g == 255)] = 150
    for x, y in claro: c.g[y, x] = 255 if ini[y, x] else c.g[y, x]
    # fios diagonais cruzados, curvos e continuos
    inn = ini & ~borda(ini)
    ys = np.arange(top + 1, top + 42)
    for fam in (1, -1):
        for off in range(-40, 46, 13):
            for t in np.linspace(0, 1, 260):
                y = top + 2 + t * 38
                x = cx + off * 0.75 + fam * (y - cy) * 0.7 + fam * 1.6 * np.sin((y - top) / 7.0 + off)
                xi, yi = int(round(x)), int(round(y))
                if 0 <= xi < GW and 0 <= yi < GH and inn[yi, xi]: c.px(xi, yi, 0)
    return 0

def asa_rot(c, cx, cy, rx, ry, ang, tr, folga=None):
    t = np.radians(ang)
    u = (X - cx) * np.cos(t) + (Y - cy) * np.sin(t)
    v = -(X - cx) * np.sin(t) + (Y - cy) * np.cos(t)
    m = (u / rx) ** 2 + (v / ry) ** 2 <= 1.0
    if folga is not None: m = m & folga
    c.parte(m, trama=tr)
    return m

def asa_alta(cx, cy, rx, ry, ang, s):
    # asa anterior: ovalo com borda ondulada e ponta (apice) para fora e para cima
    t = np.radians(ang)
    u = (X - cx) * np.cos(t) + (Y - cy) * np.sin(t)
    v = -(X - cx) * np.sin(t) + (Y - cy) * np.cos(t)
    th = np.arctan2(v / ry, u / rx)
    base = (u / rx) ** 2 + (v / ry) ** 2 <= (1.0 + 0.10 * np.sin(4 * th)) ** 2
    return base | gota_m(cx + s * 4, cy - 1, 3, cx + s * 12, cy - 7)

def f_mariposa(c, est, dy=0):
    # mariposa-da-seda: corpo gordo, asas claras, antenas de pente; olhos e boca (app tem 'm')
    cx, hy = 30, 20 + dy
    for s in (-1, 1):   # asas de baixo: menores, afastadas do corpo, ponta em gota
        mb = gota_m(cx + s * 15, hy + 18, 4, cx + s * 21, hy + 23)
        c.parte(mb, trama=XADD & (Y > hy + 22) | (s * (X - cx) > 19))
        brilho(c, mb, [(cx + s * 15 - s * 2, hy + 18), (cx + s * 15 - s * 1, hy + 16)])
    for s in (-1, 1):
        ma = asa_alta(cx + s * 15, hy + 8, 11, 7, -s * 12, s)
        c.parte(ma, trama=XADD & ((s * (X - cx) > 22) | (Y > hy + 12)))
        brilho(c, ma, [(cx + s * 13 - s * 3, hy + 9), (cx + s * 13 - s * 1, hy + 7), (cx + s * 13 + s * 2, hy + 6)])
    c.parte(elipse(cx, hy + 19, 6, 11), trama=XADD & (X > cx + 2))
    c.parte(elipse(cx, hy, 12, 10), trama=XADD & (Y > hy + 7))
    pena(c, cx, hy - 10, 5, 7)
    rosto(c, est, cx, hy - 3, 5, 4, hy + 4, 5)
    return hy - 17

FN = {'ovos': f_ovo, 'larva': f_larva, 'lagarta': f_lagarta, 'casulo': f_casulo, 'mariposa': f_mariposa}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0) if fase in ('larva', 'lagarta') else 0
    topo = FN[fase](c, e, dy)
    zz = [(52, 7), (48, 1)] if fase != 'lagarta' else [(8, 9), (14, 3)]
    if est == 'dormindo' and fase in ('mariposa', 'larva', 'lagarta'):
        for zx, zy in zz:
            c.pts([(zx + i, zy) for i in range(4)] + [(zx + 3 - i, zy + i) for i in range(4)] + [(zx + i, zy + 3) for i in range(4)])
    elif est == 'evoluir' and fase in ('larva', 'lagarta'):
        for sx, sy in [(4, 4), (55, 4), (4, 16)]:
            c.pts([(sx, sy - 2), (sx, sy - 1), (sx, sy), (sx, sy + 1), (sx, sy + 2), (sx - 2, sy), (sx - 1, sy), (sx + 1, sy), (sx + 2, sy)])
    elif est == 'feliz' and fase in ('larva', 'lagarta'):   # coracao no canto de cima a esquerda, longe das antenas
        for r, s in enumerate(['.##.##.', '#######', '#######', '.#####.', '..###..', '...#...']):
            for i, ch in enumerate(s):
                if ch == '#': c.px(5 + i, 3 + r)
    elif est in ('feliz', 'evoluir') and fase in ('mariposa', 'larva', 'lagarta'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/bicho_da_seda_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0 and True: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fase in ('ovos', 'casulo') and est != 'parado': continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
