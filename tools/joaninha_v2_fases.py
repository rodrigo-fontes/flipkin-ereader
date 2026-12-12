# Joaninha em pixel puro (padrao do sapo v2): 5 fases x 7 estados, grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): ovos, larva, pupa, jovem, joaninha (sete pintas).
# Fase 1 (ovos) e fase 2 (larva) so 'parado'. A larva tem rosto no app ('e' e 'm'); a pupa nao (sem rosto, so estados de corpo).
# Elitras: trama xadrez (era vermelho) e pintas pretas; contorno continuo; comer e ler so mostram o rosto.
# Uso: python3 tools/joaninha_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/joaninha_v2)
import os, sys
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import sapo_v2_fases as S
from sapo_v2_fases import Cv, elipse, olho, boca, sobre, disco, para_imagem, X, Y, XADD, GW, GH, ESTADOS

FASES = ['ovos', 'larva', 'pupa', 'jovem', 'joaninha']
NOME = {'ovos': 'Ovos', 'larva': 'Larva', 'pupa': 'Pupa', 'jovem': 'Joaninha jovem', 'joaninha': 'Joaninha 7 pintas'}

def mancha(c, cx, cy, r):
    c.g[elipse(cx, cy, r, r)] = 0

def antenas(c, cx, y, dx, dy, curta=False):
    n = 3 if curta else 4      # curta: 1 ponto a menos, para caber no quadro em feliz/evoluir da adulta
    for s in (-1, 1):
        for k in range(n):
            c.px(cx + s * (dx + k // 2 * 1), y - k)
        c.px(cx + s * (dx + 2), y - n); c.px(cx + s * (dx + 3), y - n); c.px(cx + s * (dx + 3), y - n + 1)

def olho_j(c, cx, cy, r, est, lado, fora=None, gota=True):
    """Olho com ajustes: dormindo em arco U fechado; triste com gota unica afastada para fora."""
    if est == 'dormindo':
        k = r - 2
        for i in range(-k, k + 1): c.px(cx + i, cy + (1 if abs(i) < k else 0))
    elif est == 'triste':
        k = r - 2
        for i in range(-k, k + 1): c.px(cx + i, cy - 2)
        for j in range(0, k): c.px(cx, cy - 1 + j)
        if gota:
            s = -lado if fora is None else fora      # lado<0 = olho esquerdo: gota para a esquerda
            tx, ty = cx + s * (r - 2), cy + r + 1
            c.pts([(tx, ty), (tx, ty + 1), (tx - 1, ty + 2), (tx, ty + 2), (tx + 1, ty + 2), (tx, ty + 3)])
            c.px(tx - 1, ty + 2, 255) if False else None
    else:
        S.olho(c, cx, cy, r, est, lado, gota_fora=0)

def boca_dorme(c, cx, y, w=3):
    for x in range(cx - w // 2, cx + w // 2 + 1): c.px(x, y)

def perna(c, cx, by, rx, ry, dy, s):
    """Perna de 2 segmentos: coxa de 1 ponto encosta no contorno e sai para fora; canela de 2 pt desce com vao branco do contorno; pe."""
    def borda_x(d): return rx * (max(0.0, 1 - (d / ry) ** 2)) ** 0.5
    y0 = by + dy
    xe = int(round(borda_x(dy))) + 1                 # primeiro ponto fora do contorno
    xj = int(round(max(borda_x(dy + k) for k in range(0, 6)))) + 3   # canela com 1+ ponto de vao
    xj = max(xj, xe + 2)
    for x in range(xe, xj + 1): c.px(cx + s * x, y0)
    for j in range(1, 5):
        c.px(cx + s * xj, y0 + j); c.px(cx + s * (xj + 1), y0 + j)
    for i in range(0, 3): c.px(cx + s * (xj + i - 1), y0 + 5); c.px(cx + s * (xj + i - 1), y0 + 6)

def f_ovos(c, est, dy=0):
    # folha embaixo e ovos em pe
    c.parte(elipse(30, 40, 24, 4), trama=XADD & (Y > 41))
    for cx, cy in [(17, 33), (30, 31), (43, 33), (23, 22), (37, 22), (30, 13)]:
        c.parte(elipse(cx, cy, 5.5, 7.5), trama=XADD & (X > cx + 1) & (Y > cy))
        c.g[cy - 4:cy - 2, cx - 3:cx - 1] = 255
    return 5

def f_larva(c, est, dy=0):
    # vista de lado, cabeca a direita; corpo 2 pt acima, pernas grossas, trama no corpo
    cy = 27
    for cx in (9, 18, 27, 36):
        r = 7 + (1 if cx in (18, 27) else 0)
        c.parte(elipse(cx, cy, 6.5, r), trama=XADD & ((Y > cy) | (X > cx + 2)))
    for cx, y0 in [(9, 23), (18, 21), (27, 21), (36, 23)]: mancha(c, cx, y0, 1.5)
    for cx in (9, 18, 27, 36):
        for d in (-2, 2):
            for yy in range(cy + 7, cy + 13): c.px(cx + d, yy); c.px(cx + d + (1 if d > 0 else -1), yy) if yy >= cy + 11 else None
    c.parte(elipse(46, 25, 10, 10), trama=XADD & ((Y > 30) | (X > 52)))
    e = 'susto' if est == 'evoluir' else est
    c.g[elipse(48, 21, 4.5, 4.5)] = 0; c.g[elipse(48, 21, 3.2, 3.2)] = 255
    for yy, xx in [(21, 48), (22, 48), (21, 49), (22, 49)]: c.px(xx, yy)
    c.px(47, 20, 255)
    # duas antenas de 5 pontos com bulbo
    for k in range(5): c.px(42 - k // 2, 15 - k); c.px(43 - k // 2, 15 - k)
    for k in range(5): c.px(52 + k // 2, 15 - k); c.px(51 + k // 2, 15 - k)
    c.px(40, 9); c.px(41, 9); c.px(54, 9); c.px(55, 9)
    boca(c, 49, 29, 6, e)
    return 8

def f_pupa(c, est, dy=0):
    # capsula de casulo: pontas arredondadas, topo mais estreito, base mais larga; listras em segmentos; fio de seda; sem rosto
    top, bot, cap = 11 + dy, 44 + dy, 9.0
    u = np.clip((Y - top) / float(bot - top), 0, 1)
    e = np.minimum(Y - top, bot - Y).astype(float)
    f = np.sqrt(np.clip(1 - ((cap - np.minimum(e, cap)) / cap) ** 2, 0, 1))
    larg = (9.5 + 2.5 * u) * f
    m = (np.abs(X - 30) <= larg) & (Y >= top) & (Y <= bot)
    c.parte(m, trama=XADD & (X > 31))
    # listras em segmentos por todo o corpo, levemente arqueadas
    for y0 in (17, 22, 27, 32, 37):
        for x in range(18, 43):
            y = y0 + dy + (abs(x - 30) ** 2) // 60
            if m[y, x] and m[y, x - 1] and m[y, x + 1]: c.px(x, y)
    # fio de seda ate o topo do quadro, com um no
    for y in range(0, top): c.px(30, y)
    c.px(29, 3); c.px(31, 3)
    return top

def corpo_joaninha(c, est, dy, esc, pintas):
    cx = 30
    if esc == 1:    # adulta
        by, rx, ry, hy, hrx, hry, er, ex, ey, my, mw = 31, 22, 15, 15, 17, 11, 4, 8, 13, 20, 8
    else:           # jovem
        by, rx, ry, hy, hrx, hry, er, ex, ey, my, mw = 32, 17, 12, 18, 13, 10, 4, 6, 15, 21, 6
    by += dy; hy += dy
    # pernas de 2 segmentos (tracos grossos), por tras do corpo
    for sd in (-1, 1):
        for dyl in ([-10, -1, 8] if esc == 1 else [-5, 4]):
            perna(c, cx, by, rx, ry, dyl, sd)
    # corpo: elitras com trama inteira (adulta) ou so sombra (jovem)
    spots = [(-12, -3, 3), (-15, 6, 2.5), (-7, 7, 2.5), (12, -3, 3), (15, 6, 2.5), (7, 7, 2.5), (0, -1, 3)]
    if pintas:
        tr = XADD & (Y > by - 12)
        for sx, sy, r in spots: tr = tr & ~elipse(cx + sx, by + sy, r + 1.6, r + 1.6)   # halo de 1 ponto
        brilho = []   # sem brilho: nao ficou legivel ao lado das pintas; fica so o realce do contorno
        bm = np.zeros_like(tr)
        for sd in (-1, 1):
            for bx, byy in brilho: pass
        tr = tr & ~bm
    else:
        tr = XADD & (Y > by + 3)
    c.parte(elipse(cx, by, rx, ry), trama=tr)
    if pintas:    # brilho: curva branca de 5 pontos, rodeada por trama cheia (anel de 1 ponto)
        for sd in (-1, 1):
            for bx, byy in brilho:
                for ddy in (-1, 0, 1):
                    for ddx in (-1, 0, 1):
                        yy, xx = by + byy + ddy, cx + sd * bx + ddx
                        if c.g[yy, xx] == 255 and elipse(cx, by, rx - 1, ry - 1)[yy, xx]: c.g[yy, xx] = 150
            for bx, byy in brilho:
                c.g[by + byy, cx + sd * bx] = 255; c.g[by + byy + 1, cx + sd * bx] = 255   # 2 pontos de espessura
    for y in range(hy + 5, int(by + ry) - 1): c.px(cx, y)       # divisao das elitras
    c.px(cx, int(by + ry) - 1, 0)
    if pintas:
        for sx, sy, r in spots[:6]: mancha(c, cx + sx, by + sy, r)
        mancha(c, cx, by - 1, 3)
    # cabeca por cima
    c.parte(elipse(cx, hy, hrx, hry), trama=XADD & (Y > hy + hry - 3))
    antenas(c, cx, int(hy - hry + 1), 4 if esc == 1 else 3, 0, curta=(esc == 1 and est in ('feliz', 'susto')))
    rr = er + (1 if est == 'susto' else 0)
    for sx in (-ex, ex): disco(c, cx + sx, ey + dy, rr); olho_j(c, cx + sx, ey + dy, rr, est, 1 if sx < 0 else -1)
    if est == 'dormindo': boca_dorme(c, cx, my + dy, 3)
    else: boca(c, cx, my + dy - ((2 if esc == 1 else 1) if est == 'triste' else 0), mw, est, curta=True)
    return int(hy - hry) - 4

def f_jovem(c, est, dy=0): return corpo_joaninha(c, est, dy, 0, False)
def f_joaninha(c, est, dy=0): return corpo_joaninha(c, est, dy, 1, True)

FN = {'ovos': f_ovos, 'larva': f_larva, 'pupa': f_pupa, 'jovem': f_jovem, 'joaninha': f_joaninha}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0)
    if fase == 'joaninha' and est == 'feliz': dy = -1   # antenas curtas + 1 ponto: topo em y=1, corpo inteiro no quadro
    topo = FN[fase](c, e, dy) if fase not in ('ovos', 'larva') else FN[fase](c, e)
    if est == 'dormindo' and fase in ('jovem', 'joaninha'):   # ZZZ afastado da cabeca
        for dx, dy2 in [(4, 6), (10, 0)]:
            x, y = 49 + dx - 4, 1 + dy2
            c.pts([(x + i, y) for i in range(4)] + [(x + 3 - i, y + i) for i in range(4)] + [(x + i, y + 3) for i in range(4)])
    elif est in ('dormindo', 'feliz', 'evoluir'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/joaninha_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fi < 2 and est != 'parado': continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
