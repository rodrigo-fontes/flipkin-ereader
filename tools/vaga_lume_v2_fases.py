# Vaga-lume em pixel puro (padrao do sapo v2): 5 fases x 7 estados, grade 60 x 46, 10 px por ponto.
# Fases do app (app/pets/especies.mjs, vaga_lume): ovos (sem rosto: so 'parado'), larva (olho e e boca m),
# pupa, jovem e sabio (so olho e no app; a boca aqui segue o padrao do sapo v2).
# Uso: python3 -B tools/vaga_lume_v2_fases.py [pasta_saida]   (padrao: assets/tela-descanso/pets/vaga_lume_v2)
import os, sys
from collections import deque
import numpy as np
from PIL import Image, ImageDraw

GW, GH, D = 60, 46, 10
ESTADOS = ['parado', 'dormindo', 'comer', 'ler', 'feliz', 'triste', 'evoluir']
FASES = ['ovos', 'larva', 'pupa', 'jovem', 'vaga_lume']
NOME = {'ovos': 'Ovos', 'larva': 'Larva-lanterna', 'pupa': 'Pupa', 'jovem': 'Jovem', 'vaga_lume': 'Sabio'}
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
    def linha(s, x0, y0, x1, y1):
        n = max(abs(x1 - x0), abs(y1 - y0))
        for t in range(n + 1):
            s.px(round(x0 + (x1 - x0) * t / n), round(y0 + (y1 - y0) * t / n))

def disco(c, cx, cy, r):
    c.parte(elipse(cx, cy, r + .5, r + .5))

# ---------- rosto ----------
def olho(c, cx, cy, r, est, lado=1):
    """Disco branco ja desenhado; aqui so pupila, palpebra ou forma do estado."""
    grosso = 2 if r >= 5 else 1
    p = max(2, r - 2); h = p // 2
    if est == 'parado':
        for j in range(p):
            for i in range(p): c.px(cx - h + i, cy - h + j)
        c.px(cx - h, cy - h, 255)                       # brilho
    elif est == 'ler':                                   # olha para baixo, palpebra com trama
        lid = cy - 1
        for yy in range(cy - r, lid):
            for xx in range(cx - r, cx + r + 1):
                if (xx - cx) ** 2 + (yy - cy) ** 2 <= (r - .5) ** 2 and c.g[yy, xx] == 255 and (xx + yy) % 2 == 0:
                    c.px(xx, yy, 150)
        for g in range(grosso):
            for xx in range(cx - r + 1, cx + r): c.px(xx, lid - g)
        for j in range(p):
            for i in range(p): c.px(cx - h + i, cy + 1 + j)
        c.px(cx - h, cy + 1, 255)
    elif est == 'dormindo':                              # linha de olho fechado, pontas para baixo
        for i in range(-(r - 2), r - 1):
            y = cy + (1 if abs(i) >= r - 2 else 0)
            for g in range(grosso): c.px(cx + i, y + g)
    elif est == 'feliz':                                 # ^ ^
        for i in range(-(r - 2), r - 1):
            yy = cy + 2 - ((r - 2 - abs(i)) * 2) // max(1, r - 2)
            for g in range(grosso): c.px(cx + i, yy + g)
    elif est == 'comer':                                 # > <
        k = r - 2
        for j in range(k + 1):
            x = cx - k // 2 + j if lado > 0 else cx + k // 2 - j
            for g in range(grosso):
                c.px(x, cy - k + j + g); c.px(x, cy + k - j - g)
    elif est == 'triste':                                # T T
        k = r - 2
        for g in range(grosso):
            for i in range(-k, k + 1): c.px(cx + i, cy - 2 + g)
            for j in range(k + 1): c.px(cx + g - grosso // 2, cy - 1 + j)
    elif est == 'evoluir':                               # O (susto): anel preto, miolo branco
        ri = r - 1
        c.g[elipse(cx, cy, ri, ri) & ~elipse(cx, cy, ri - 1, ri - 1)] = 0

# formas da boca: '#' preto, '+' cinza, '.' vazio; largura 5 (comer: 4)
PAT = {
    'parado': ['#...#', '.###.'],                       # sorriso, pontas para cima
    'ler': ['#####'],                                    # linha reta
    'dormindo': ['..#..'],                               # respiracao pequena
    'feliz': ['#####', '#+++#', '.###.'],                # D aberto com lingua
    'triste': ['.###.', '#...#'],                        # frown, pontas para baixo
    'comer': ['.##.', '#..#', '.##.'],                   # 'o' de mastigacao
    'evoluir': ['.###.', '#...#', '#...#', '.###.'],     # 'O' de susto
}

def boca(c, cx, y, est):
    pat = PAT[est]
    x0 = cx - len(pat[0]) // 2
    for j, row in enumerate(pat):
        for i, ch in enumerate(row):
            if ch == '#': c.px(x0 + i, y + j, 0)
            elif ch == '+': c.px(x0 + i, y + j, 150)

def lagrima(c, x, y):
    """Gota de 3 de largura por 5 de altura, ponta em cima."""
    for j, row in enumerate(['.#.', '##.', '###', '###', '.#.']):
        for i, ch in enumerate(row):
            if ch == '#': c.px(x - 1 + i, y + j, 0)

SIMBOLO = {
    'Z': ['####', '..#.', '.#..', '####'],
    'z': ['###', '..#', '.#.', '###'],
    'coracao': ['.##.##.', '#######', '#######', '.#####.', '..###..', '...#...'],
}

def desenha(c, pat, x0, y0):
    for j, row in enumerate(pat):
        for i, ch in enumerate(row):
            if ch == '#': c.px(x0 + i, y0 + j, 0)

def estrela(c, sx, sy):
    c.pts([(sx, sy + k) for k in range(-2, 3)] + [(sx + k, sy) for k in range(-2, 3)])

def sobre(c, est):
    """Simbolos so nos cantos de cima, longe do contorno."""
    if est == 'dormindo':
        desenha(c, SIMBOLO['Z'], 49, 1)
        desenha(c, SIMBOLO['z'], 55, 7)
    elif est == 'feliz':
        desenha(c, SIMBOLO['coracao'], 52, 1)
    elif est == 'evoluir':
        for sx, sy in [(4, 4), (55, 4), (57, 13)]: estrela(c, sx, sy)

# ---------- fases ----------
def f_ovos(c, est, dy=0):
    for cx, cy in [(15, 28), (28, 22), (41, 28), (21, 38), (35, 38)]:
        c.parte(elipse(cx, cy, 7, 6), trama=XADD & (X > cx + 2) & (Y > cy))
        c.pts([(cx - 1, cy), (cx, cy), (cx - 1, cy + 1), (cx, cy + 1)])   # nucleo que brilha
        c.px(cx - 1, cy, 255)

def f_larva(c, est, dy=0):
    for x in (20, 28, 36):
        c.parte(elipse(x, 33 + dy, 2.5, 1.5))                             # patas curtas
    c.parte(elipse(12, 27 + dy, 5, 4))                                    # lanterna da cauda (clara)
    c.pts([(3, 23 + dy), (2, 27 + dy), (3, 31 + dy)])                     # brilhos afastados
    for x in (20, 28, 36):
        c.parte(elipse(x, 27 + dy, 5, 5), trama=XADD & (Y > 28 + dy))     # segmentos
    c.parte(elipse(46, 25 + dy, 9, 9), trama=XADD & (Y > 29 + dy))        # cabeca
    disco(c, 42, 22 + dy, 3); disco(c, 50, 22 + dy, 3)
    olho(c, 42, 22 + dy, 3, est, 1); olho(c, 50, 22 + dy, 3, est, -1)
    boca(c, 46, 29 + dy, est)

def f_pupa(c, est, dy=0):
    c.parte(elipse(30, 29 + dy, 13, 15), trama=XADD & (Y > 31 + dy))     # casulo
    for yy in (35 + dy, 40 + dy):
        c.g[(Y == yy) & elipse(30, 29 + dy, 9.5, 15)] = 0               # anéis de segmento
    c.parte(elipse(30, 16 + dy, 10, 8), trama=XADD & (Y > 20 + dy))      # cabeca
    disco(c, 25, 13 + dy, 3); disco(c, 35, 13 + dy, 3)
    olho(c, 25, 13 + dy, 3, est, 1); olho(c, 35, 13 + dy, 3, est, -1)
    boca(c, 30, 19 + dy, est)

def f_jovem(c, est, dy=0):
    c.linha(26, 8 + dy, 20, 2 + dy); c.linha(34, 8 + dy, 40, 2 + dy)     # antenas
    for x in (19, 41):
        c.parte(elipse(x, 27 + dy, 3, 6))                                 # asas (laterais)
    c.parte(elipse(30, 30 + dy, 11, 10), trama=XADD & (Y > 31 + dy))     # corpo
    c.parte(elipse(30, 36 + dy, 4, 2.5))                                 # lanterna (clara)
    c.pts([(24, 43 + dy), (30, 44 + dy), (36, 43 + dy)])                 # brilhos
    c.parte(elipse(30, 15 + dy, 10, 8), trama=XADD & (Y > 19 + dy))      # cabeca
    disco(c, 26, 12 + dy, 3); disco(c, 34, 12 + dy, 3)
    olho(c, 26, 12 + dy, 3, est, 1); olho(c, 34, 12 + dy, 3, est, -1)
    boca(c, 30, 19 + dy, est)

def f_sabio(c, est, dy=0):
    c.linha(25, 5 + dy, 17, 2 + dy); c.linha(35, 5 + dy, 43, 2 + dy)     # antenas longas
    c.parte(elipse(16, 28 + dy, 6, 11), trama=XADD & (X > 16) & (Y > 22 + dy))   # asa esquerda
    c.parte(elipse(44, 28 + dy, 6, 11), trama=XADD & (X < 44) & (Y > 22 + dy))   # asa direita
    c.parte(elipse(30, 30 + dy, 9, 11), trama=XADD & (Y > 31 + dy))     # corpo
    c.parte(elipse(30, 36 + dy, 4.5, 2.5))                               # lanterna (clara)
    c.pts([(23, 43 + dy), (30, 44 + dy), (37, 43 + dy)])                 # brilhos
    c.parte(elipse(30, 12 + dy, 10, 8), trama=XADD & (Y > 16 + dy))      # cabeca
    disco(c, 25, 11 + dy, 3); disco(c, 35, 11 + dy, 3)
    olho(c, 25, 11 + dy, 3, est, 1); olho(c, 35, 11 + dy, 3, est, -1)
    boca(c, 30, 16 + dy, est)

FN = {'ovos': f_ovos, 'larva': f_larva, 'pupa': f_pupa, 'jovem': f_jovem, 'vaga_lume': f_sabio}

def quadro(fase, est):
    c = Cv()
    if fase == 'ovos':
        f_ovos(c, 'parado'); return c.g                     # sem rosto no app: so parado
    e = est
    dy = {'feliz': -1, 'triste': 1}.get(est, 0)
    FN[fase](c, e, dy)
    sobre(c, est)
    return c.g

def para_imagem(g):
    from collections import deque as dq
    im = Image.fromarray(g).resize((GW * D, GH * D), Image.NEAREST)
    a = np.array(im) < 255
    h, w = a.shape; ext = np.zeros_like(a); q = dq()
    for i in range(w): q += [(0, i), (h - 1, i)]
    for j in range(h): q += [(j, 0), (j, w - 1)]
    while q:
        j, i = q.popleft()
        if j < 0 or i < 0 or j >= h or i >= w or ext[j, i] or a[j, i]: continue
        ext[j, i] = True; q += [(j + 1, i), (j - 1, i), (j, i + 1), (j, i - 1)]
    return Image.merge('LA', (im, Image.fromarray(((~ext) * 255).astype(np.uint8))))

def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, 'assets/tela-descanso/pets/vaga_lume_v2')
    os.makedirs(out, exist_ok=True)
    Z = 3; cw, ch = GW * Z, GH * Z; m = 6; ex, ey = 70, 24
    folha = Image.new('L', (ex + 5 * (cw + m), ey + 7 * (ch + m)), 255)
    d = ImageDraw.Draw(folha)
    for fi, fase in enumerate(FASES):
        d.text((ex + fi * (cw + m) + 4, 6), f'{fi + 1} {NOME[fase]}', fill=0)
        for si, est in enumerate(ESTADOS):
            if fi == 0: d.text((4, ey + si * (ch + m) + ch // 2), est, fill=0)
            if fi == 0 and est != 'parado':
                continue
            g = quadro(fase, est)
            para_imagem(g).save(os.path.join(out, f'fase{fi + 1}_{fase}_{est}.png'))
            im = Image.fromarray(g).resize((cw, ch), Image.NEAREST)
            folha.paste(im, (ex + fi * (cw + m), ey + si * (ch + m)))
            d.rectangle([ex + fi * (cw + m), ey + si * (ch + m), ex + fi * (cw + m) + cw - 1, ey + si * (ch + m) + ch - 1], outline=200)
    folha.save(os.path.join(out, 'folha.png')); print(folha.size)

if __name__ == '__main__': main()
