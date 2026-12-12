# Sapo em pixel puro (estilo da proposta v2): 5 fases x 7 estados, grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): ovos, girino, girino com pernas, sapinho, sapo leitor.
# Estados do motor: parado, dormindo, comer, ler, feliz, triste, evoluir. Fase 1 (ovos) e fase 2 (girino) so 'parado'.
# Uso: python3 tools/sapo_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/sapo_v2)
import os, sys
from collections import deque
import numpy as np
from PIL import Image, ImageDraw

GW, GH, D = 60, 46, 10
ESTADOS = ['parado', 'dormindo', 'comer', 'ler', 'feliz', 'triste', 'evoluir']
FASES = ['ovos', 'girino', 'pernas', 'sapinho', 'sapo']
NOME = {'ovos': 'Ovos', 'girino': 'Girino', 'pernas': 'Girino c/ pernas', 'sapinho': 'Sapinho', 'sapo': 'Sapo leitor'}
Y, X = np.mgrid[0:GH, 0:GW]
XADD = (X + Y) % 2 == 0

def elipse(cx, cy, rx, ry):
    return ((X - cx) / rx) ** 2 + ((Y - cy) / ry) ** 2 <= 1.0

def borda(m):
    p = np.pad(m, 1)
    return m & ~(p[1:-1, :-2] & p[1:-1, 2:] & p[:-2, 1:-1] & p[2:, 1:-1])

class Cv:
    def __init__(s): s.g = np.full((GH, GW), 255, np.uint8)
    def parte(s, m, trama=None):
        b = borda(m); s.g[m] = 255
        if trama is not None: s.g[m & trama & ~b] = 150
        s.g[b] = 0
    def px(s, x, y, v=0):
        if 0 <= x < GW and 0 <= y < GH: s.g[y, x] = v
    def pts(s, lst, v=0):
        for x, y in lst: s.px(x, y, v)

# ---------- rosto ----------
def olho(c, cx, cy, r, est, lado=1):
    """Disco branco de raio r ja desenhado; aqui so pupila/pálpebra."""
    p = max(2, r - 3)
    h = p // 2
    if est in ('parado', 'comer0'):
        for j in range(p):
            for i in range(p): c.px(cx - h + i, cy - h + j + 1)
        c.px(cx - h, cy - h + 1, 255)
    elif est == 'ler':
        for j in range(p):
            for i in range(p): c.px(cx - h + i, cy - h + j + 2)
        c.px(cx - h, cy - h + 2, 255)
    elif est == 'dormindo':
        for i in range(-(r - 2), r - 1): c.px(cx + i, cy + 1 + (1 if abs(i) >= r - 2 and r > 3 else 0))
    elif est in ('feliz', 'comer'):
        for i in range(-(r - 2), r - 1):
            yy = cy + 2 - (r - 2 - abs(i)) * 2 // max(1, r - 2) + (1 if r >= 7 else 0)
            c.px(cx + i, yy)
            if r >= 5: c.px(cx + i, yy + 1)
    elif est == 'triste':
        for j in range(p):
            for i in range(p): c.px(cx - h + i, cy - h + j + 2)
        for i in range(-(r - 2), r - 1):      # sobrancelha caida para fora
            c.px(cx + i, cy - r + 2 + (i * lado + r - 2) * 2 // (2 * (r - 2) + 1))
        c.pts([(cx + lado * (r + 1), cy + r + 1), (cx + lado * (r + 1), cy + r + 2)])  # lagrima
    elif est == 'susto':
        q = max(1, p - 2)
        for j in range(q):
            for i in range(q): c.px(cx - q // 2 + i, cy - q // 2 + j)
        for i in range(-(r - 2), r - 1): c.px(cx + i, cy - r + 1)   # sobrancelha erguida
        if q > 1: c.px(cx - q // 2, cy - q // 2, 255)

def boca(c, cx, y, w, est):
    x0, x1 = cx - w // 2, cx + w // 2
    cur = 2 if w >= 11 else 1
    def linha(sinal):
        for x in range(x0, x1 + 1):
            t = (x - cx) / max(1, w / 2)
            c.px(x, y + int(round(sinal * cur * (1 - t * t))) * (1 if sinal > 0 else 1))
    if est in ('parado', 'ler'):
        for x in range(x0, x1 + 1):
            t = (x - cx) / max(1, w / 2); c.px(x, y + int(round(cur * (1 - t * t))))
        c.px(x0 - 1, y - 1); c.px(x1 + 1, y - 1)
    elif est == 'dormindo':
        for x in range(cx - w // 4, cx + w // 4 + 1): c.px(x, y + 1)
    elif est == 'triste':
        for x in range(x0, x1 + 1):
            t = (x - cx) / max(1, w / 2); c.px(x, y + cur - int(round(cur * (1 - t * t))) + 1)
        c.px(x0 - 1, y + cur + 2); c.px(x1 + 1, y + cur + 2)
    elif est == 'feliz':   # sorriso aberto em D
        for k in range(4):
            for x in range(x0 + k, x1 - k + 1): c.px(x, y + k, 0)
        for x in range(cx - 2, cx + 3): c.px(x, y + 2, 150)
    elif est == 'comer':   # boca aberta mastigando
        rx = max(2, w // 3)
        m = elipse(cx, y + 2, rx, 3); c.g[m] = 0
        c.px(cx, y + 3, 150); c.px(cx + 1, y + 3, 150)
    elif est == 'evoluir':   # "o" de surpresa
        m = elipse(cx, y + 2, 2.5, 3); c.g[m] = 0

def sobre(c, est, cx, topo, t=0):
    """ZZZ, coracao, estrelas nos cantos de cima (nunca cobrem o rosto)."""
    if est == 'dormindo':
        for dx, dy in [(0, 7), (6, 0)]:
            x, y = 49 + dx - 4, 2 + dy
            c.pts([(x + i, y) for i in range(4)] + [(x + 3 - i, y + i) for i in range(4)] + [(x + i, y + 3) for i in range(4)])
    elif est == 'feliz':
        for r, s in enumerate(['.##.##.', '#######', '#######', '.#####.', '..###..', '...#...']):
            for i, ch in enumerate(s):
                if ch == '#': c.px(52 + i, 2 + r)
    elif est == 'evoluir':
        for sx, sy in [(4, 4), (55, 4), (56, 22)]:
            c.pts([(sx, sy - 2), (sx, sy - 1), (sx, sy), (sx, sy + 1), (sx, sy + 2), (sx - 2, sy), (sx - 1, sy), (sx + 1, sy), (sx + 2, sy)])

def livro(c, bx, by, aberto=True):
    c.parte((X >= bx) & (X < bx + 15) & (Y >= by) & (Y < by + 12))
    c.g[by + 2:by + 9, bx + 2:bx + 7] = 255; c.g[by + 2:by + 9, bx + 8:bx + 13] = 255
    c.g[by + 1:by + 10, bx + 7] = 0
    for r in (by + 3, by + 5, by + 7):
        c.g[r, bx + 3:bx + 6] = 150; c.g[r, bx + 9:bx + 12] = 150

def disco(c, cx, cy, r):
    c.parte(elipse(cx, cy, r + .5, r + .5))

# ---------- fases ----------
def f_ovos(c, est):
    for cx, cy in [(15, 28), (28, 22), (41, 28), (21, 38), (35, 38)]:
        c.parte(elipse(cx, cy, 7, 6), trama=XADD & (X > cx + 2) & (Y > cy))
        c.g[cy - 1:cy + 1, cx - 1:cx + 1] = 0; c.px(cx - 1, cy - 1, 255)   # nucleo
    return 16

def f_girino(c, est, dy=0):
    for cx, cy, rx, ry in [(48, 31, 5, 2.5), (40, 30, 7, 3.5)]:
        c.parte(elipse(cx, cy + dy, rx, ry), trama=XADD & (Y > cy + dy))
    c.parte(elipse(21, 28 + dy, 15, 11), trama=XADD & (Y > 33 + dy))
    disco(c, 15, 23 + dy, 4); olho(c, 15, 23 + dy, 4, est)
    boca(c, 16, 32 + dy, 8, est)
    return 16 + dy

def f_pernas(c, est, dy=0, liv=False):
    for cx, cy, rx, ry in [(46, 32, 4, 2), (38, 30, 7, 3.5)]:
        c.parte(elipse(cx, cy + dy, rx, ry), trama=XADD & (Y > cy + dy))
    c.parte(elipse(29, 37 + dy, 6, 5), trama=XADD & (Y > 38 + dy))      # perna traseira
    c.parte(elipse(22, 27 + dy, 15, 11), trama=XADD & ((Y > 33 + dy) | (X > 31)))
    c.parte(elipse(14, 38 + dy, 5, 3.5), trama=XADD & (X > 14))          # perna dianteira
    for dx in (-2, 1): c.px(11 + dx + 2, 41 + dy)
    disco(c, 15, 21 + dy, 4); olho(c, 15, 21 + dy, 4, est)
    boca(c, 16, 31 + dy, 8, est)
    if liv: livro(c, 40, 33 + dy)
    return 14 + dy

def f_sapinho(c, est, dy=0, liv=False):
    for cx in (8, 41):
        c.parte(elipse(cx, 36 + dy, 7, 6), trama=XADD & (Y > 38 + dy))
    c.parte(elipse(24, 28 + dy, 17, 11), trama=XADD & ((Y > 34 + dy) | ((X > 34) & (Y > 30 + dy))))
    for cx in (15, 33):
        c.parte(elipse(cx, 41 + dy, 6, 3.5), trama=XADD & (X > cx))
        for d in (-2, 0, 2): c.px(cx + d, 44 + dy)
    for cx in (15, 33):
        disco(c, cx, 17 + dy, 5); olho(c, cx, 17 + dy, 5, est, 1 if cx < 24 else -1)
    c.pts([(23, 25 + dy), (26, 25 + dy)])
    boca(c, 24, 29 + dy, 16, est)
    if liv: livro(c, 43, 31 + dy)
    return 10 + dy

def f_sapo(c, est, dy=0, liv=False):
    for cx in (8, 44):
        c.parte(elipse(cx, 35 + dy, 7, 6), trama=XADD & (Y > 36 + dy))
    c.parte(elipse(26, 27 + dy, 20, 14), trama=XADD & ((Y > 35 + dy) | ((X > 38) & (Y > 29 + dy))))
    for cx in (15, 37):
        c.parte(elipse(cx, 41 + dy, 7, 4), trama=XADD & (X > cx))
        for d in (-3, 0, 3): c.px(cx + d, 44 + dy)
    for cx in (15, 37):
        disco(c, cx, 12 + dy, 7); olho(c, cx, 12 + dy, 7, est, 1 if cx < 26 else -1)
    c.pts([(24, 24 + dy), (28, 24 + dy)])
    boca(c, 26, 29 + dy, 22, est)
    for px_, py_ in [(10, 28), (12, 28), (11, 29), (41, 28), (43, 28), (42, 29)]: c.px(px_, py_ + dy, 150)
    if liv:
        livro(c, 44, 31 + dy); c.g[40 + dy:42 + dy, 42:45] = 0
    return 5 + dy

FN = {'ovos': f_ovos, 'girino': f_girino, 'pernas': f_pernas, 'sapinho': f_sapinho, 'sapo': f_sapo}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2 if fase == 'sapo' else -3, 'triste': 1}.get(est, 0)
    liv = est in ('ler', 'comer')
    f = FN[fase]
    if fase == 'ovos': topo = f(c, e)
    elif fase == 'girino': topo = f(c, e, dy)
    else: topo = f(c, e, dy, liv)
    if est in ('dormindo', 'feliz', 'evoluir'): sobre(c, est, 26 if fase != 'ovos' else 28, topo)
    return c.g

def para_imagem(g):
    im = Image.fromarray(g).resize((GW * D, GH * D), Image.NEAREST)
    a = np.array(im) < 255
    h, w = a.shape; ext = np.zeros_like(a); q = deque()
    for i in range(w): q += [(0, i), (h - 1, i)]
    for j in range(h): q += [(j, 0), (j, w - 1)]
    while q:
        j, i = q.popleft()
        if j < 0 or i < 0 or j >= h or i >= w or ext[j, i] or a[j, i]: continue
        ext[j, i] = True; q += [(j + 1, i), (j - 1, i), (j, i + 1), (j, i - 1)]
    return Image.merge('LA', (im, Image.fromarray(((~ext) * 255).astype(np.uint8))))

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/sapo_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fi < 2 and est != 'parado':
                continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
