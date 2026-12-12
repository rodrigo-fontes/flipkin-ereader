# Borboleta em pixel puro (padrao do sapo v2, joaninha v2, agua-viva v2): grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): ovo, lagarta, crisalida, jovem, borboleta.
# Rosto no app: ovo = nenhum (so parado); lagarta = olhos+boca; crisalida = so olhos; jovem = so olhos; borboleta = olhos+boca.
# Fases 2 a 5 com os sete estados (crisalida e jovem sem boca). Comer, ler: so rosto, sem livro.
# Uso: python3 tools/borboleta_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/borboleta_v2)
import os, sys
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import Cv, elipse, olho, boca, sobre, disco, para_imagem, X, Y, XADD, GW, GH, ESTADOS

FASES = ['ovo', 'lagarta', 'crisalida', 'jovem', 'borboleta']
NOME = {'ovo': 'Ovo', 'lagarta': 'Lagarta', 'crisalida': 'Crisalida', 'jovem': 'Borboleta jovem', 'borboleta': 'Borboleta monarca'}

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

def f_ovo(c, est, dy=0):
    # ovo unico centralizado (OVO do app: casca oval com 2 pintas de cada lado)
    cx, cy = 30, 24
    m = elipse(cx, cy, 13, 16)
    c.parte(m, trama=XADD & ((X > cx + 5) | (Y > cy + 10)))
    c.pts([(cx - 7, cy - 9), (cx - 7, cy - 8), (cx - 6, cy - 10), (cx - 5, cy - 11)], 255)   # brilho
    for sx in (-5, 5):                                                                     # pintas (como no OVO do app)
        c.pts([(cx + sx, cy - 3), (cx + sx, cy + 3)])
    return 0

def f_lagarta(c, est, dy=0):
    for i, x in enumerate((9, 18, 27, 36)):
        yy = 34 + dy
        for xx in (x - 2, x + 2): linha(c, xx, yy + 6, xx, yy + 9)       # perninhas
        c.parte(elipse(x, yy, 7, 7), trama=XADD & ((Y > yy + 2) | (X > x + 3)))
        c.pts([(x - 1, yy - 3), (x, yy - 3), (x - 1, yy), (x, yy)] if i % 2 else [(x - 1, yy - 3), (x, yy - 3)])   # marca do segmento
    hx, hy = 46, 28 + dy
    antenas(c, hx, hy - 10, 4, 6)
    c.parte(elipse(hx, hy, 12, 12), trama=XADD & ((Y > hy + 9) | (X > hx + 9)))
    rosto(c, est, hx, hy - 4, 6, 4, hy + 4, 6, gdx=-1)
    return hy - 18

def f_crisalida(c, est, dy=0):
    cx = 30
    top = 12 + dy
    for y in range(0, top): c.px(cx, y)                        # fio
    c.parte(elipse(cx, top - 1, 4, 2))                          # almofada
    m = elipse(cx, top + 17, 12, 17) | (elipse(cx, top + 30, 5, 5))
    c.parte(m, trama=XADD & ((X > cx + 6) | (Y > top + 31)))
    for yy in (top + 27, top + 31):                           # faixas do casulo
        for xx in range(cx - 12, cx + 13):
            if m[yy, xx] and not (xx < GW and (not m[yy, xx - 1] or not m[yy, xx + 1])): c.px(xx, yy)
    rosto(c, est, cx, top + 11, 5, 4, 0, 0, boca_on=False)
    return 0

def asa(c, cx, cy, rx, ry, tr, pintas=()):
    m = elipse(cx, cy, rx, ry)
    c.parte(m, trama=tr)
    for px_, py_, r in pintas:
        c.parte(elipse(px_, py_, r, r))
    return m

def asa_rot(c, cx, cy, rx, ry, ang, tr, pinta):
    t = np.radians(ang)
    u = (X - cx) * np.cos(t) + (Y - cy) * np.sin(t)
    v = -(X - cx) * np.sin(t) + (Y - cy) * np.cos(t)
    m = (u / rx) ** 2 + (v / ry) ** 2 <= 1.0
    c.parte(m, trama=tr)
    c.parte(elipse(pinta[0], pinta[1], 2, 2))
    return m

def f_jovem(c, est, dy=0):
    cx, hy = 30, 16 + dy
    for s in (-1, 1):      # asas curtas abertas em V, cada uma com uma pinta
        asa_rot(c, cx + s * 11, hy + 17, 6, 9, -s * 35, XADD & ((Y > hy + 20) | (s * (X - cx) > 14)), (cx + s * 12, hy + 15))
    c.parte(elipse(cx, hy + 19, 4, 11), trama=XADD & (X > cx + 1))
    antenas(c, cx, hy - 9, 4, 5)
    c.parte(elipse(cx, hy, 11, 10), trama=XADD & ((Y > hy + 7) | (X > cx + 8)))
    rosto(c, est, cx, hy - 1, 5, 4, 0, 0, boca_on=False)
    return hy - 17

def f_borboleta(c, est, dy=0):
    cx, hy = 30, 19 + dy
    folga = ~elipse(cx, hy, 15, 13)      # recorta a asa de cima: 1 ponto de branco em volta da cabeca
    for s in (-1, 1):
        tr = XADD & ((s * (X - cx) > 17) | (Y > hy + 11))
        m = elipse(cx + s * 15, hy + 5, 10, 9) & folga
        c.parte(m, trama=tr)
        c.parte(elipse(cx + s * 19, hy + 4, 2, 2))      # asa de cima
        asa(c, cx + s * 11, hy + 17, 9, 7, XADD & (Y > hy + 19), [(cx + s * 13, hy + 17, 2)])      # asa de baixo
    c.parte(elipse(cx, hy + 17, 3.5, 9), trama=XADD & (X > cx + 1))
    antenas(c, cx, hy - 11, 4, 6)
    c.parte(elipse(cx, hy, 13, 11), trama=XADD & ((Y > hy + 8) | (X > cx + 10)))
    rosto(c, est, cx, hy - 3, 6, 4, hy + 3, 6, gdx=-1, gota5=True)
    return hy - 17

FN = {'ovo': f_ovo, 'lagarta': f_lagarta, 'crisalida': f_crisalida, 'jovem': f_jovem, 'borboleta': f_borboleta}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0) if fase != 'ovo' else 0
    if fase in ('jovem', 'borboleta') and est == 'feliz': dy = 0
    if fase == 'borboleta' and est == 'triste': dy = 0      # antenas ja encostam no topo
    topo = FN[fase](c, e, dy)
    if fase == 'borboleta' and est == 'dormindo':      # Z solto, longe do contorno das asas
        for zx, zy in [(52, 7), (48, 1)]:
            c.pts([(zx + i, zy) for i in range(4)] + [(zx + 3 - i, zy + i) for i in range(4)] + [(zx + i, zy + 3) for i in range(4)])
    elif est in ('dormindo', 'feliz', 'evoluir'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/borboleta_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0 and True: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fase == 'ovo' and est != 'parado': continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
