# Besouro em pixel puro (padrao do sapo v2 e das *_v2): grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): ovo, larva, pupa, jovem, besouro-rinoceronte.
# Rosto no app: ovo = nenhum (so parado); larva = olhos+boca ('e','m'); pupa, jovem e besouro = so olhos ('e'), sem boca.
# Fases 2 a 5 com os sete estados (pupa, jovem e besouro sem boca). Comer, ler: so rosto, sem livro.
# Uso: python3 tools/besouro_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/besouro_v2)
import os, sys
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import olho, boca, disco, Cv, elipse, sobre, para_imagem, X, Y, XADD, GW, GH, ESTADOS
from borboleta_v2_fases import rosto, linha

FASES = ['ovo', 'larva', 'pupa', 'jovem', 'besouro']
NOME = {'ovo': 'Ovo', 'larva': 'Larva', 'pupa': 'Pupa', 'jovem': 'Besourinho', 'besouro': 'Besouro-rinoceronte'}

def f_ovo(c, est, dy=0):
    cx, cy = 30, 24
    c.parte(elipse(cx, cy, 13, 16), trama=XADD & ((X > cx + 5) | (Y > cy + 10)))
    c.pts([(cx - 7, cy - 9), (cx - 7, cy - 8), (cx - 6, cy - 10), (cx - 5, cy - 11)], 255)
    for sx in (-5, 5): c.pts([(cx + sx, cy - 3), (cx + sx, cy + 3)])
    return 0

def gota(c, gx, gy):
    # gota 3 x 5, ponta em cima e base redonda, so contorno
    c.pts([(gx, gy), (gx - 1, gy + 1), (gx + 1, gy + 1), (gx - 1, gy + 2), (gx + 1, gy + 2), (gx - 1, gy + 3), (gx + 1, gy + 3), (gx, gy + 4)])

def rosto2(c, est, cx, ey, ex, er, my=0, mw=0, boca_on=False, gd=-1):
    rr = er + (1 if est == 'susto' else 0)
    for s in (-1, 1):
        disco(c, cx + s * ex, ey, rr)
        olho(c, cx + s * ex, ey, rr, est, -s, 0, 0, -100 if est == 'triste' else 0)
        if est == 'triste': gota(c, cx + s * (ex + gd), ey + rr + 2)
    if boca_on: boca(c, cx, my, mw, est, curta=True)

def f_larva(c, est, dy=0):
    # larva gorda em arco (C deitado): cauda baixa a esquerda, cabeca erguida a direita, perninhas
    seg = [(9, 35, 6), (18, 34, 8), (28, 31, 9), (37, 26, 9)]
    for x, y, r in seg[1:]:
        for xx in (x - 3, x + 3): linha(c, xx, y + dy + r - 1, xx, y + dy + r + 2)
    for x, y, r in seg:
        y += dy
        c.parte(elipse(x, y, r, r), trama=XADD & ((Y > y + 3) | (X > x + 4)))
    hx, hy = 45, 20 + dy
    c.parte(elipse(hx, hy, 13, 12), trama=XADD & ((Y > hy + 9) | (X > hx + 10)))
    rosto2(c, est, hx, hy - 3, 5, 3, hy + 4, 4, True, gd=0)
    return hy - 12

def f_pupa(c, est, dy=0):
    cx, top = 30, 8 + dy
    m = elipse(cx, top + 17, 13, 17) | elipse(cx, top + 29, 8, 6)
    c.parte(m, trama=XADD & ((X > cx + 7) | (Y > top + 30)))
    for yy in (top + 26, top + 30):      # faixas do casulo
        for xx in range(cx - 13, cx + 14):
            if m[yy, xx] and m[yy, xx - 1] and m[yy, xx + 1]: c.px(xx, yy)
    c.parte(elipse(cx, top - 1, 3, 3))   # ponta do chifre em formacao
    rosto2(c, est, cx, top + 10, 6, 4)
    return top - 4

def perna(c, cx, y, s, dx0, dx1, dyp):
    linha(c, cx + s * dx0, y, cx + s * dx1, y + dyp)
    linha(c, cx + s * dx1, y + dyp, cx + s * dx1, y + dyp + 2)

def f_jovem(c, est, dy=0):
    cx, hy = 30, 15 + dy
    by = 32 + dy
    for k, y in enumerate((by - 5, by + 1, by + 6)):     # pernas
        for s in (-1, 1): perna(c, cx, y, s, 13 + (k == 1), 17 + (k == 1), 2)
    c.parte(elipse(cx, by, 14, 11), trama=XADD & ((X > cx + 8) | (Y > by + 6)))
    for yy in range(hy + 8, by + 11): c.px(cx, yy)                  # divisao dos elitros
    c.pts([(cx - 8, by - 6), (cx - 8, by - 5), (cx + 8, by - 6), (cx + 8, by - 5)], 255)
    c.parte(elipse(cx, hy - 10, 3, 3))                              # nubinha do chifre
    c.parte(elipse(cx, hy, 12, 11), trama=XADD & ((Y > hy + 8) | (X > cx + 9)))
    rosto2(c, est, cx, hy - 2, 6, 3)
    return hy - 12

def _morf(m, r, dilatar):
    # dilatacao (dilatar=True) ou erosao por disco de raio r; fora da grade conta como vazio
    H, W = m.shape
    p = np.pad(m, r)
    acc = np.zeros(m.shape, bool) if dilatar else np.ones(m.shape, bool)
    for dy in range(-r, r + 1):
        for dx in range(-r, r + 1):
            if dx * dx + dy * dy <= r * r:
                sub = p[r + dy:r + dy + H, r + dx:r + dx + W]
                acc = (acc | sub) if dilatar else (acc & sub)
    return acc

def f_besouro(c, est, dy=0):
    cx, hy = 30, 26 + dy
    by = 35 + dy
    for k, y in enumerate((by - 5, by - 1, by + 3)):
        for s in (-1, 1): perna(c, cx, y, s, 15 + (k == 1), 19 + (k == 1), 2)
    c.parte(elipse(cx, by, 16, 8), trama=XADD & ((X > cx + 10) | (Y > by + 4)))
    for yy in range(hy + 9, by + 8): c.px(cx, yy)
    c.pts([(cx - 9, by - 3), (cx - 9, by - 2), (cx + 9, by - 3), (cx + 9, by - 2)], 255)
    # chifre: haste reta e vertical, centrada em cx (3 px no alto, 5 px na base, simetrica), visivel
    # por uns 7 pontos acima da testa. Forquilha: dois dentes curtos e iguais (3 px), em V aberto.
    # Concordancia com a testa: fechamento morfologico de raio 2 so na faixa da junçao (igual nos dois lados).
    head = elipse(cx, hy, 13, 10)
    ht = hy - 10                                   # topo da cabeca
    horn = np.zeros(X.shape, bool)
    for yy in range(ht - 7, ht + 3):               # haste: do topo da forquilha ate dentro da testa
        hw = 1 + (yy - (ht - 7)) / 7
        horn |= (np.abs(X - cx) <= hw) & (Y == yy)
    for s in (-1, 1):                              # dentes: saem do topo da haste e abrem para fora
        for i in range(21):
            t = i / 20
            horn |= elipse(cx + s * (1 + 3 * t), ht - 7 - 5 * t, 1.5, 1.5)
    both = head | horn
    fech = _morf(_morf(both, 2, True), 2, False)   # fechamento: preenche so os cantos da junçao
    faixa = (Y >= ht - 4) & (Y <= ht + 5) & (np.abs(X - cx) <= 6)
    mask = both | (fech & faixa)
    # sombra: a cabeca mantem o lado direito; chifre (dos dois lados) com a mesma trama
    c.parte(mask, trama=XADD & ((head & ((Y > hy + 7) | (X > cx + 10))) | (mask & ~head)))
    ey = hy - 2 + (2 if est == 'susto' else 0)     # evoluir: olhos recuados para baixo, longe do contorno
    rosto2(c, est, cx, ey, 6, 3)
    return ht - 12

FN = {'ovo': f_ovo, 'larva': f_larva, 'pupa': f_pupa, 'jovem': f_jovem, 'besouro': f_besouro}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -1, 'triste': 1}.get(est, 0) if fase in ('larva', 'pupa') else 0
    if fase == 'larva' and est == 'triste': dy = 0
    topo = FN[fase](c, e, dy)
    if fase == 'larva' and est == 'dormindo':       # Z a esquerda, longe da cabeca
        for zx, zy in [(6, 14), (12, 6)]:
            c.pts([(zx + i, zy) for i in range(4)] + [(zx + 3 - i, zy + i) for i in range(4)] + [(zx + i, zy + 3) for i in range(4)])
    elif fase == 'larva' and est == 'evoluir':
        for sx, sy in [(4, 4), (55, 4), (5, 16)]:
            c.pts([(sx, sy + k) for k in range(-2, 3)] + [(sx + k, sy) for k in (-2, -1, 1, 2)])
    elif est in ('dormindo', 'feliz', 'evoluir'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/besouro_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fase == 'ovo' and est != 'parado': continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
