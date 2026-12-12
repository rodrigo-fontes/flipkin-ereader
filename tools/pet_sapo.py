# Sapo em pé, v4: mais resolução (100 px), trama de meio-tom na sombra, brilhos, óculos de leitura (elemento próprio).
import sys
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena
import numpy as np

def trama(x, y):
    # meio-tom em xadrez, só onde se usa
    return np.where((x + y) % 2 == 0, -1, 0)

class Esc(Cena):
    """Cena que aceita coordenadas da grade base de 100 e desenha numa grade k vezes maior."""
    def __init__(self, k):
        super().__init__(round(100 * k), round(100 * k)); self.k = k
    def elipse(self, cx, cy, rx, ry, ang=0.0):
        k = self.k; return super().elipse(cx * k, cy * k, rx * k, ry * k, ang)
    def poli(self, pts):
        k = self.k; return super().poli([(x * k, y * k) for x, y in pts])
    def ret(self, x0, y0, x1, y1, r=0):
        k = self.k; return super().ret(x0 * k, y0 * k, x1 * k, y1 * k, r * k)
    def linha(self, pts, w=1):
        k = self.k; return super().linha([(x * k, y * k) for x, y in pts], max(1, round(w * k)))
    def arco(self, box, a0, a1, w=1):
        k = self.k; return super().arco([v * k for v in box], a0, a1, max(1, round(w * k)))

def sapo(c=None, k=1.0):
    c = c or (Esc(k) if k != 1.0 else Cena(100, 100))
    c.parte('chao', 0, c.elipse(50, 94, 40, 3), 3, sombra=False, contorno=False)
    # patas traseiras com dedos
    for x in (26, 74):
        c.parte('patas', 1, c.elipse(x, 82, 11, 8), 3)
        for dx in (-6, 0, 6):
            c.parte('patas', 2, c.elipse(x + dx, 88, 2.2, 2), 3, sombra=False)
    # corpo grande, sombra em trama no lado direito
    corpo = c.elipse(50, 58, 38, 32)
    c.parte('corpo', 3, corpo, 3, tex=lambda x, y: np.where((x > 60) & ((x + y) % 2 == 0), -1, 0))
    # papo claro com manchas
    c.parte('papo', 4, c.elipse(50, 68, 24, 18), 5, sombra=False, dentro=corpo)
    # brilho no dorso
    c.parte('brilho', 6, c.arco([22, 28, 60, 60], 200, 260, 2), 6, sombra=False, dentro=corpo)
    # bracinhos
    for x in (14, 86):
        c.parte('bracos', 2, c.elipse(x, 68, 6, 5), 3)
        c.parte('bracos', 3, c.elipse(x + (-2 if x < 50 else 2), 72, 1.4, 1.4), 3, sombra=False)
    # olhos saltados com brilho
    for x in (33, 67):
        c.parte('olhos', 7, c.elipse(x, 30, 13, 13), 5)
        c.parte('olhos', 8, c.elipse(x + 1, 32, 8, 8), 0)
        c.parte('olhos', 9, c.elipse(x - 2, 28, 3, 3), 6, sombra=False)
    # óculos de leitura: aro grosso e ponte
    # armação de aro fino, separada do olho por uma folga, com ponte e hastes
    c.parte('oculos', 10, c.arco([15, 12, 51, 48], 0, 360, 1), 1, sombra=False)
    c.parte('oculos', 10, c.arco([49, 12, 85, 48], 0, 360, 1), 1, sombra=False)
    c.parte('oculos', 10, c.linha([(47, 27), (53, 27)], 1), 1, sombra=False)
    # boca com cantos
    c.parte('boca', 11, c.arco([38, 56, 62, 74], 15, 165, 3), 0, sombra=False)
    # bochechas
    for x in (26, 74):
        c.parte('bochecha', 11, c.elipse(x, 60, 4, 2.5), 4, sombra=False)
    return c

if __name__ == '__main__':
    from cena2 import compor
    compor(sapo(k=1.4), sys.argv[1], 'LENDO: NOITES BRANCAS', ['SÓ MAIS UMA', 'PÁGINA, PROMETO.'], 'SAPO LEITOR',
           'Última sincronização: 11/12/2026', P=3.0, oy=440, cauda_x=330)
