# Agua-viva em pixel puro (padrao do sapo v2 e da joaninha v2): 5 fases x 7 estados, grade 60 x 46, 10 px por ponto.
# Fases do app (especies.mjs): planula, polipo, efira, jovem, medusa. O app mostra rosto em TODAS:
#   planula so tem olhos ('e', sem boca); polipo, efira, jovem e medusa tem olhos e boca ('m').
# Por isso as 5 fases tem os sete estados (planula so com olhos). Comer, ler: so rosto, sem livro.
# Trama xadadrez (era degrade); contorno continuo; tentaculos em traco contiguo.
# Uso: python3 tools/agua_viva_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/agua_viva_v2)
import os, sys, math
import numpy as np
from PIL import Image, ImageDraw
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import Cv, elipse, olho, boca, sobre, disco, para_imagem, X, Y, XADD, GW, GH, ESTADOS

FASES = ['planula', 'polipo', 'efira', 'jovem', 'medusa']
NOME = {'planula': 'Planula', 'polipo': 'Polipo', 'efira': 'Efira', 'jovem': 'Medusa jovem', 'medusa': 'Agua-viva sabia'}

def tent(c, x0, y0, n, amp=2.0, fase=0.0, grosso=1, onda=0.8):
    """Tentaculo ondulado de n pontos, traco contiguo (preenche degraus laterais)."""
    px_ = None
    for k in range(n):
        x = x0 + int(round(amp * math.sin(k * onda + fase) * min(1, k / 2.0)))
        if px_ is not None:
            for xx in range(min(x, px_), max(x, px_) + 1):
                for g in range(grosso): c.px(xx + g, y0 + k)
        for g in range(grosso): c.px(x + g, y0 + k)
        px_ = x
    # ponta engrossada
    c.px(px_ + (grosso - 1) // 2, y0 + n)

def sino(c, cx, base, rx, ry, tx=0.45):
    """Sino: meia-elipse em cima, saia reta de 3 pontos com cantos aparados; trama a direita e na saia."""
    m = (elipse(cx, base, rx, ry) & (Y <= base)) | ((np.abs(X - cx) <= rx) & (Y > base) & (Y <= base + 3))
    m &= ~((np.abs(X - cx) >= rx) & (Y == base + 3))
    c.parte(m, trama=XADD & ((X > cx + rx * tx) | (Y >= base - 1)))
    return m

def rosto(c, est, cx, ey, ex, er, my, mw, boca_on=True, gdx=0, gdy=0, susto_mais=1):
    rr = er + (susto_mais if est == 'susto' else 0)
    for s in (-1, 1):
        disco(c, cx + s * ex, ey, rr)
        olho(c, cx + s * ex, ey, rr, est, -s, 0, gdx, gdy)
    if boca_on: boca(c, cx, my - (1 if est == 'triste' else 0), mw, est, curta=True)

def f_planula(c, est, dy=0):
    cx, cy, r = 30, 25 + dy, 16
    tent(c, 24, cy + r - 1, 5, 1.0, 0.0, 1, 0.6); tent(c, 36, cy + r - 1, 5, 1.0, 3.0, 1, 0.6)
    c.parte(elipse(cx, cy, r, r), trama=XADD & ((Y > cy + 7) | (X > cx + 8) & (Y > cy - 4)))
    rosto(c, est, cx, cy - 3, 8, 4, 0, 0, boca_on=False)
    return cy - r

def f_polipo(c, est, dy=0):
    cx = 30
    c.parte(elipse(cx, 42 + dy, 13, 3.5), trama=XADD & (X > cx))
    c.parte((np.abs(X - cx) <= 3.5) & (Y >= 27 + dy) & (Y <= 40 + dy), trama=XADD & (X > cx))
    for x, a in [(21, -1.5), (25, -0.5), (30, 0), (35, 0.5), (39, 1.5)]:
        n = 8 if x in (21, 39) else 9
        for k in range(n):
            xx = x + int(round(a * k / 3.0)); c.px(xx, 11 + dy - k); c.px(xx + 1, 11 + dy - k)
    c.parte(elipse(cx, 19 + dy, 12, 10), trama=XADD & ((Y > (26 if est == 'triste' else 24) + dy) | (X > cx + (8 if est == 'triste' else 6))))
    rosto(c, est, cx, 16 + dy, 6, 3, 22 + dy, 5, gdx=1 if est == 'triste' else 0)
    return 2 + dy

def f_efira(c, est, dy=0):
    cx, cy, rx, ry = 30, 24 + dy, 19, 11
    for k in range(10):    # lobos ao redor do disco, atras
        a = 2 * math.pi * (k + 0.5) / 10
        x, y = cx + (rx + 1.5) * math.cos(a), cy + (ry + 1.5) * math.sin(a)
        c.parte(elipse(int(round(x)), int(round(y)), 3.2, 3.2), trama=XADD & (Y > y))
    for x in (18, 30, 42):       # braquinhos curtos embaixo; o central fica em 1 ponto (2 pontos viravam preto chapado)
        tent(c, x, cy + ry + 3, 5, 1.2, x, 1)
    c.parte(elipse(cx, cy, rx, ry), trama=XADD & ((Y > cy + (8 if est == 'triste' else 5)) | (X > cx + 10)))
    # canais radiais: 4 tracinhos nas bordas do disco (formato de estrela da efira)
    for sx in (-1, 1):
        for k in range(3): c.px(cx + sx * (14 + k), cy - 4 - k * 1 + 3 * 0, 150)
    rosto(c, est, cx, cy - (3 if est == 'triste' else 2), 7, 4, cy + 4, 6, gdx=1 if est == 'triste' else 0)
    return cy - ry - 3

def f_jovem(c, est, dy=0):
    cx, base, rx, ry = 30, 31 + dy, 20, 19
    for i, x in enumerate([14, 22, 38, 46]): tent(c, x, base + 3, 9 + (i % 2) * 2, 1.0, i * 2.1, 2, 0.3)
    for x, f in ((27, 0.0), (33, 3.0)): tent(c, x, base + 3, 8, 1.0, f, 2, 0.3)
    sino(c, cx, base, rx, ry)
    rosto(c, est, cx, base - 12, 7, 4, base - 6, 6)
    return base - ry

def f_medusa(c, est, dy=0):
    cx, base, rx, ry = 29, 33 + dy, 22, 21
    if est == 'susto': rx, ry = 25, 26   # sino maior: sobra branco entre o aro (raio 5) e o contorno
    # 6 tentaculos: 4 finos (1 ponto) nas pontas e 2 de 2 pontos no centro; vao >= 3 pontos entre todos
    for i, x in enumerate([12, 20, 38, 46]): tent(c, x, base + 3, 8 + (i % 2) * 2, 1.0, i * 1.9, 1, 0.3)
    for x, f in ((26, 0.0), (32, 3.0)): tent(c, x, base + 3, 8, 1.0, f, 2, 0.3)
    sino(c, cx, base, rx, ry, tx=0.78)   # trama lateral mais afastada: pinta e gota ficam em branco
    # marca da sabia: gema em losango entre os olhos e duas pintas nas bochechas (tudo por dentro do contorno)
    if est == 'susto':   # losango 3x3 vazado: sobra 2 pontos de branco de cada lado ate os aros
        c.pts([(cx, base - 15), (cx - 1, base - 14), (cx + 1, base - 14), (cx, base - 13)])
    else:
        c.pts([(cx, base - 17), (cx - 1, base - 16), (cx + 1, base - 16), (cx - 2, base - 15), (cx + 2, base - 15),
               (cx - 1, base - 14), (cx + 1, base - 14), (cx, base - 13)])   # losango 5x5 vazado
    for sx in (-1, 1):
        c.pts([(cx + sx * 15 - 1 + i, base - 6 + j) for i in (0, 1) for j in (0, 1)])
    ey_, ex_ = base - 14, 9
    rosto(c, est, cx, ey_, ex_, 5, base - 7, 8, susto_mais=0)   # susto: raio 5 como os outros
    if est == 'susto':   # presenca: pupila 3x3 cheia no centro do anel
        for s_ in (-1, 1):
            c.pts([(cx + s_ * 9 + i, base - 14 + j) for i in (-1, 0, 1) for j in (-1, 0, 1)])
    return base - ry

FN = {'planula': f_planula, 'polipo': f_polipo, 'efira': f_efira, 'jovem': f_jovem, 'medusa': f_medusa}

def quadro(fase, est):
    c = Cv()
    e = 'susto' if est == 'evoluir' else est
    dy = {'feliz': -2, 'triste': 1}.get(est, 0)
    topo = FN[fase](c, e, dy)
    if est in ('dormindo', 'feliz', 'evoluir'): sobre(c, est, 30, topo)
    return c.g

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/agua_viva_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
