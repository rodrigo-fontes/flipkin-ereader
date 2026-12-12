# Joaninha em pixel puro (padrao do sapo v2): 5 fases x 7 estados, grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): ovos, larva, pupa, jovem, joaninha (sete pintas).
# Fase 1 (ovos) e fase 2 (larva) so 'parado'. A larva tem rosto no app ('e' e 'm'); a pupa nao, aqui ganha rosto como no sapo.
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

def antenas(c, cx, y, dx, dy):
    for s in (-1, 1):
        for k in range(4):
            c.px(cx + s * (dx + k // 2 * 1), y - k)
        c.px(cx + s * (dx + 2), y - 4); c.px(cx + s * (dx + 3), y - 4); c.px(cx + s * (dx + 3), y - 3)

def f_ovos(c, est, dy=0):
    # folha embaixo e ovos em pe
    c.parte(elipse(30, 40, 24, 4), trama=XADD & (Y > 41))
    for cx, cy in [(17, 33), (30, 31), (43, 33), (23, 22), (37, 22), (30, 13)]:
        c.parte(elipse(cx, cy, 5.5, 7.5), trama=XADD & (X > cx + 1) & (Y > cy))
        c.g[cy - 4:cy - 2, cx - 3:cx - 1] = 255
    return 5

def f_larva(c, est, dy=0):
    # vista de lado, cabeca a direita
    for cx in (9, 18, 27, 36):
        r = 7 + (1 if cx in (18, 27) else 0)
        c.parte(elipse(cx, 29, 6.5, r), trama=XADD & (Y > 32))
    for cx, cy in [(9, 25), (18, 23), (27, 23), (36, 25)]: mancha(c, cx, cy, 1.5)
    for cx in (9, 18, 27, 36):
        for d in (-1, 1): c.px(cx + d, 38); c.px(cx + d, 39)
    c.parte(elipse(46, 27, 10, 10), trama=XADD & (Y > 32) & (X > 46))
    # olho
    e = 'susto' if est == 'evoluir' else est
    c.g[elipse(48, 23, 4.5, 4.5)] = 0; c.g[elipse(48, 23, 3.2, 3.2)] = 255
    for yy, xx in [(23, 48), (24, 48), (23, 49), (24, 49)]: c.px(xx, yy)
    c.px(47, 22, 255)
    for k in range(3): c.px(48 + k, 14 - k)
    for k in range(3): c.px(43 - k, 15 - k // 2) if False else None
    boca(c, 49, 31, 6, e)
    return 14

def f_pupa(c, est, dy=0):
    c.parte(elipse(30, 28 + dy, 15, 19), trama=XADD & ((Y > 36 + dy) | (X > 40)))
    # segmentos (listras) abaixo do rosto
    for y0, w in [(33, 13), (38, 11)]:
        for x in range(30 - w, 30 + w + 1): c.px(x, y0 + dy)
    for cx, cy in [(21, 35), (39, 35), (30, 41)]: c.px(cx, cy + dy)
    rr = 5 if est != 'susto' else 6
    for cx in (23, 37): disco(c, cx, 18 + dy, rr); olho(c, cx, 18 + dy, rr, est, 1 if cx < 30 else -1)
    boca(c, 30, 27 + dy, 8, est, curta=True)
    return 9 + dy

def corpo_joaninha(c, est, dy, esc, pintas):
    cx = 30
    if esc == 1:    # adulta
        by, rx, ry, hy, hrx, hry, er, ex, ey, my, mw = 31, 22, 15, 15, 17, 11, 4, 8, 13, 20, 8
    else:           # jovem
        by, rx, ry, hy, hrx, hry, er, ex, ey, my, mw = 32, 17, 12, 18, 13, 10, 4, 6, 15, 21, 6
    by += dy; hy += dy
    # pernas
    for s in (-1, 1):
        for ly, lx in ([(by - 5, rx + 2), (by + 2, rx + 3), (by + 8, rx)] if esc == 1 else [(by - 3, rx + 2), (by + 3, rx + 2), (by + 8, rx - 1)]):
            c.parte(elipse(cx + s * lx, ly, 3.5, 2.2))
    # corpo: elitras com trama inteira (adulta) ou so sombra (jovem)
    tr = (XADD & (Y > by - 12)) if pintas else (XADD & (Y > by + 3))
    c.parte(elipse(cx, by, rx, ry), trama=tr)
    for y in range(hy + 5, int(by + ry) - 1): c.px(cx, y)       # divisao das elitras
    c.px(cx, int(by + ry) - 1, 0)
    if pintas:
        for sx, sy, r in [(-12, -3, 3), (-15, 6, 2.5), (-7, 7, 2.5), (12, -3, 3), (15, 6, 2.5), (7, 7, 2.5)]:
            mancha(c, cx + sx, by + sy, r)
        mancha(c, cx, by - 6, 2)
    # cabeca por cima
    c.parte(elipse(cx, hy, hrx, hry), trama=XADD & (Y > hy + hry - 3))
    antenas(c, cx, int(hy - hry + 1), 4 if esc == 1 else 3, 0)
    rr = er + (1 if est == 'susto' else 0)
    for sx in (-ex, ex): disco(c, cx + sx, ey + dy, rr); olho(c, cx + sx, ey + dy, rr, est, 1 if sx < 0 else -1, gota_fora=0)
    boca(c, cx, my + dy - (1 if est == 'triste' else 0), mw, est, curta=True)
    return int(hy - hry) - 4

def f_jovem(c, est, dy=0): return corpo_joaninha(c, est, dy, 0, False)
def f_joaninha(c, est, dy=0): return corpo_joaninha(c, est, dy, 1, True)

FN = {'ovos': f_ovos, 'larva': f_larva, 'pupa': f_pupa, 'jovem': f_jovem, 'joaninha': f_joaninha}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0)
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
