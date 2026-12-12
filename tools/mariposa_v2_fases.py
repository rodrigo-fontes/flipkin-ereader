# Mariposa em pixel puro (padrao do sapo v2 e borboleta v2): grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs, 'mariposa'): ovo, larvinha, lagarta, casulo, mariposa-atlas.
# Rosto no app: ovo e casulo = nenhum (so parado); larvinha e lagarta = olhos+boca; mariposa = so olhos (sem 'm').
# Uso: python3 tools/mariposa_v2_fases.py [pasta_saida]
import os, sys
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import Cv, elipse, olho, boca, sobre, disco, para_imagem, X, Y, XADD, GW, GH, ESTADOS

FASES = ['ovo', 'larvinha', 'lagarta', 'casulo', 'mariposa']
NOME = {'ovo': 'Ovo', 'larvinha': 'Larvinha', 'lagarta': 'Lagarta leitora', 'casulo': 'Casulo', 'mariposa': 'Mariposa-atlas'}

def rosto(c, est, cx, ey, ex, er, my, mw, boca_on=True, gdx=0, gota5=False):
    rr = er + (1 if est == 'susto' else 0)
    for s in (-1, 1):
        disco(c, cx + s * ex, ey, rr)
        olho(c, cx + s * ex, ey, rr, est, -s, 0, gdx, -100 if est == 'triste' else 0)
        if est == 'triste':   # gota de 3 pontos, longe do contorno, com branco em volta
            gx, gy = cx + s * ex, ey + rr + 2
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

def f_ovo(c, est, dy=0):
    # ovo unico centralizado (OVO do app: casca oval com pintas)
    cx, cy = 30, 24
    m = elipse(cx, cy, 13, 16)
    c.parte(m, trama=XADD & ((X > cx + 5) | (Y > cy + 10)))
    c.pts([(cx - 7, cy - 9), (cx - 7, cy - 8), (cx - 6, cy - 10), (cx - 5, cy - 11)], 255)
    for sx in (-5, 5):
        c.pts([(cx + sx, cy - 3), (cx + sx, cy + 3)])
    return 0

def f_larvinha(c, est, dy=0):
    # larvinha: 2 gomos + cabeca grande (app: 2 gomos e cabeca com olhos e boca)
    for i, x in enumerate((12, 25)):
        yy = 34 + dy
        for xx in (x - 2, x + 2): linha(c, xx, yy + 6, xx, yy + 9)
        c.parte(elipse(x, yy, 7, 7), trama=XADD & ((Y > yy + 2) | (X > x + 3)))
        c.pts([(x - 1, yy - 3), (x, yy - 3)])
    hx, hy = 41, 28 + dy
    antenas(c, hx, hy - 10, 4, 6)
    c.parte(elipse(hx, hy, 13, 12), trama=XADD & ((Y > hy + 9) | (X > hx + 9)))
    rosto(c, est, hx, hy - 4, 6, 4, hy + 4, 6, gdx=-1)
    return hy - 18

def f_lagarta(c, est, dy=0):
    # lagarta leitora: 4 gomos com marcas, cabeca a direita
    for i, x in enumerate((8, 17, 26, 35)):
        yy = 34 + dy
        for xx in (x - 2, x + 2): linha(c, xx, yy + 6, xx, yy + 9)
        c.parte(elipse(x, yy, 7, 7), trama=XADD & ((Y > yy + 2) | (X > x + 3)))
        c.pts([(x - 1, yy - 3), (x, yy - 3), (x - 1, yy), (x, yy)] if i % 2 else [(x - 1, yy - 3), (x, yy - 3)])
    hx, hy = 47, 28 + dy
    antenas(c, hx, hy - 10, 4, 6)
    c.parte(elipse(hx, hy, 11, 11), trama=XADD & ((Y > hy + 8) | (X > hx + 8)))
    rosto(c, est, hx, hy - 4, 5, 4, hy + 4, 5, gdx=-1)
    return hy - 17

def f_casulo(c, est, dy=0):
    # casulo: sem rosto no app, so parado; fio de seda em faixas
    cx = 30
    top = 8
    for y in range(0, top): c.px(cx, y)
    c.parte(elipse(cx, top - 1, 4, 2))
    m = elipse(cx, top + 19, 12, 19) | elipse(cx, top + 33, 5, 4)
    c.parte(m, trama=XADD & ((X > cx + 6) | (Y > top + 33)))
    for yy in (top + 12, top + 19, top + 26):     # fios cruzados
        for xx in range(cx - 10, cx + 11):
            if m[yy, xx] and m[yy, xx - 2] and m[yy, xx + 2] and (xx + yy) % 4 < 2: c.px(xx, yy)
    return 0

def asa_rot(c, cx, cy, rx, ry, ang, tr, folga=None):
    t = np.radians(ang)
    u = (X - cx) * np.cos(t) + (Y - cy) * np.sin(t)
    v = -(X - cx) * np.sin(t) + (Y - cy) * np.cos(t)
    m = (u / rx) ** 2 + (v / ry) ** 2 <= 1.0
    if folga is not None: m = m & folga
    c.parte(m, trama=tr)
    return m

def f_mariposa(c, est, dy=0):
    # mariposa-atlas: asas largas em leque, corpo peludo, antenas de pente; so olhos
    cx, hy = 30, 18 + dy
    for s in (-1, 1):
        asa_rot(c, cx + s * 16, hy + 8, 14, 8, s * 25, XADD & ((s * (X - cx) > 20) | (Y > hy + 14)))
        asa_rot(c, cx + s * 11, hy + 19, 9, 7, -s * 30, XADD & (Y > hy + 22))
        c.parte(elipse(cx + s * 19, hy + 11, 2, 2))      # janelinha da asa
    c.parte(elipse(cx, hy + 17, 4, 9), trama=XADD & (X > cx + 1))
    c.parte(elipse(cx, hy, 12, 10), trama=XADD & (Y > hy + 7))   # cabeca por cima das asas: um so contorno
    pena(c, cx, hy - 10, 5, 7)
    rosto(c, est, cx, hy - 1, 5, 4, 0, 0, boca_on=False)
    return hy - 17

FN = {'ovo': f_ovo, 'larvinha': f_larvinha, 'lagarta': f_lagarta, 'casulo': f_casulo, 'mariposa': f_mariposa}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0) if fase in ('larvinha', 'lagarta') else 0
    topo = FN[fase](c, e, dy)
    zz = [(52, 7), (48, 1)] if fase != 'lagarta' else [(8, 9), (14, 3)]
    if est == 'dormindo' and fase in ('mariposa', 'larvinha', 'lagarta'):
        for zx, zy in zz:
            c.pts([(zx + i, zy) for i in range(4)] + [(zx + 3 - i, zy + i) for i in range(4)] + [(zx + i, zy + 3) for i in range(4)])
    elif est == 'evoluir' and fase in ('larvinha', 'lagarta'):
        for sx, sy in [(4, 4), (55, 4), (4, 16)]:
            c.pts([(sx, sy - 2), (sx, sy - 1), (sx, sy), (sx, sy + 1), (sx, sy + 2), (sx - 2, sy), (sx - 1, sy), (sx + 1, sy), (sx + 2, sy)])
    elif est == 'feliz' and fase in ('larvinha', 'lagarta'):   # coracao no canto de cima a esquerda, longe das antenas
        for r, s in enumerate(['.##.##.', '#######', '#######', '.#####.', '..###..', '...#...']):
            for i, ch in enumerate(s):
                if ch == '#': c.px(5 + i, 3 + r)
    elif est in ('feliz', 'evoluir') and fase in ('mariposa', 'larvinha', 'lagarta'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/mariposa_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0 and True: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fase in ('ovo', 'casulo') and est != 'parado': continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
