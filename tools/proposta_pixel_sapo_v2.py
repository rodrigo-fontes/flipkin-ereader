# Proposta v2: sapo leitor em pixel art (pontos nítidos, sem anti-aliasing), grade 60 x 46, livro aberto do motor encostado no corpo.
# Uso: python3 tools/proposta_pixel_sapo_v2.py <sapo.png> [<tela.png>]
# O sapo sai sem depender de nada fora do repo; a tela usa o layout de tools/tela_v2.py (troca só o pet).
import sys
import numpy as np
from PIL import Image

GW, GH, D = 60, 46, 10   # 600 x 460 px

def elipse(cx, cy, rx, ry):
    y, x = np.mgrid[0:GH, 0:GW]
    return ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 <= 1.0

def borda(m):
    p = np.pad(m, 1)
    viz = p[1:-1, :-2] & p[1:-1, 2:] & p[:-2, 1:-1] & p[2:, 1:-1]
    return m & ~viz

def sapo_grade():
    g = np.full((GH, GW), 255, np.uint8)
    cobre = np.zeros((GH, GW), bool)
    def parte(m, trama=None, lim=None):
        b = borda(m)
        g[m] = 255
        if trama is not None:
            g[m & trama & ~b] = 150
        g[b] = 0
        cobre[m] = True
    y, x = np.mgrid[0:GH, 0:GW]
    xadd = (x + y) % 2 == 0
    # patas traseiras (coxas) atrás do corpo
    for cx in (8, 44):
        parte(elipse(cx, 35, 7, 6), trama=xadd & (y > 36))
    corpo = elipse(26, 27, 20, 14)
    parte(corpo, trama=xadd & ((y > 35) | ((x > 38) & (y > 29))))
    # barriga clara: nada (branco); sombra em trama já acima
    # patas dianteiras
    for cx in (15, 37):
        parte(elipse(cx, 41, 7, 4), trama=xadd & (x > cx))
        # dedos
        for dx in (-3, 0, 3):
            g[44, cx + dx] = 0
    # olhos
    for cx in (15, 37):
        parte(elipse(cx, 12, 7, 7))
        g[9:11, cx - 3:cx - 1] = 255
        g[11:15, cx - 1:cx + 3] = 0   # pupila 4x4
        g[10:12, cx + 2:cx + 3] = 0 if False else g[10:12, cx + 2:cx + 3]
        g[11:13, cx:cx + 1] = 0
    # brilho nos olhos
    for cx in (15, 37):
        g[11, cx - 1] = 255
    # narinas
    g[24, 24] = g[24, 28] = 0
    # boca: sorriso em degraus
    boca = [(14,30),(15,31),(16,32),(17,32),(18,33),(19,33),(20,33),(21,33),(22,33),(23,33),(24,33),(25,33),(26,33),(27,33),(28,33),(29,33),(30,33),(31,33),(32,33),(33,33),(34,32),(35,32),(36,31),(37,30)]
    for (px, py) in boca:
        g[py, px] = 0
    # bochechas em trama
    for (px, py) in [(10,28),(12,28),(11,29),(41,28),(43,28),(42,29)]:
        g[py, px] = 150
    # livro aberto do motor (['##.##','#.#.#','#.#.#','#####']) ampliado 3x, encostado no corpo à direita
    liv = ['##.##', '#.#.#', '#.#.#', '#####']
    bx, by = 44, 31   # canto do livro; o corpo vai até x=46 nessa altura
    lm = np.zeros((GH, GW), bool)
    lm[by:by + 12, bx:bx + 15] = True
    parte(lm)
    # miolo: duas páginas brancas, lombada preta, linhas de texto cinza
    g[by + 2:by + 9, bx + 2:bx + 7] = 255; g[by + 2:by + 9, bx + 8:bx + 13] = 255
    g[by + 1:by + 10, bx + 7] = 0
    for r in (by + 3, by + 5, by + 7):
        g[r, bx + 3:bx + 6] = 150; g[r, bx + 9:bx + 12] = 150
    # mão apoiada no livro
    g[by + 9:by + 11, bx - 2:bx + 1] = 0
    return g

def sapo_pixel():
    g = sapo_grade()
    im = Image.fromarray(g).resize((GW * D, GH * D), Image.NEAREST)
    # alfa: tudo que não é fundo branco externo; preenche por inundação a partir das bordas
    a = np.array(im) < 255
    from collections import deque
    h, w = a.shape; ext = np.zeros_like(a); q = deque()
    for i in range(w): q += [(0, i), (h - 1, i)]
    for j in range(h): q += [(j, 0), (j, w - 1)]
    while q:
        j, i = q.popleft()
        if j < 0 or i < 0 or j >= h or i >= w or ext[j, i] or a[j, i]: continue
        ext[j, i] = True; q += [(j+1,i),(j-1,i),(j,i+1),(j,i-1)]
    return im, Image.fromarray(((~ext) * 255).astype(np.uint8))

if __name__ == '__main__':
    im, m = sapo_pixel()
    out = Image.merge('LA', (im, m)); out.save(sys.argv[1] if len(sys.argv) > 1 else '/tmp/pixel-sapo-v2.png')
    print(out.size)
    if len(sys.argv) > 2:   # tela completa: roda tela_v2.py trocando só o bloco do pet
        import os
        src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'tela_v2.py')).read()
        a = src.index('from pet_sapo import sapo'); b = src.index("W_, H_ =")
        novo = ("from proposta_pixel_sapo_v2 import sapo_pixel\n_i, _m = sapo_pixel()\npw = _i.width; ph = _i.height\n"
                "pet_img = _i; pet_mask = _m\n\n")
        src = src[:a] + novo + src[b:]
        src = src.replace("PET_Y + pw + 14", "PET_Y + ph + 12").replace("PET_Y = 500", "PET_Y = 480")
        sys.argv = [sys.argv[0], sys.argv[2]]
        exec(compile(src, 'tela_v2', 'exec'), {'__file__': os.path.join(os.path.dirname(os.path.abspath(__file__)), 'tela_v2.py'), '__name__': '__main__'})
