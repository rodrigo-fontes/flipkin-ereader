# Joaninha, fases 1 a 4 (ovos, larva, pupa, jovem) no padrão novo: sombreado em trama, brilho e contorno,
# e o layout de tela do sapo. Ovos só parado (sem rosto no app). Uso: python3 tools/joaninha_fases_v3.py <pasta>
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import numpy as np
import poses_sapo as P
from pet_sapo import Esc
from sapo_fases import rosto, ESTADOS

K = 1.4
Z = 1.2   # ampliação em torno do centro (50, 50), para o porte do sapo

class Zoom(Esc):
    def _p(self, x, y): return 50 + (x - 50) * Z, 50 + (y - 50) * Z
    def elipse(self, cx, cy, rx, ry, ang=0.0):
        x, y = self._p(cx, cy); return super().elipse(x, y, rx * Z, ry * Z, ang)
    def poli(self, pts): return super().poli([self._p(x, y) for x, y in pts])
    def ret(self, x0, y0, x1, y1, r=0):
        a, b = self._p(x0, y0); c_, d_ = self._p(x1, y1); return super().ret(a, b, c_, d_, r * Z)
    def linha(self, pts, w=1): return super().linha([self._p(x, y) for x, y in pts], max(1, round(w * Z)))
    def arco(self, box, a0, a1, w=1):
        x0, y0 = self._p(box[0], box[1]); x1, y1 = self._p(box[2], box[3])
        return super().arco([x0, y0, x1, y1], a0, a1, max(1, round(w * Z)))
TRAMA = lambda x, y: np.where((x > 56) & ((x + y) % 2 == 0), -1, 0)

def ovos(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 40, 3), 3, sombra=False, contorno=False)
    for (x, y, r) in ((30, 70, 13), (54, 62, 14), (74, 74, 12)):
        ovo = c.elipse(x, y, r * 0.85, r)
        c.parte('ovo', 3, ovo, 3, tex=TRAMA)
        c.parte('ovo', 4, c.arco([x - r * 0.7, y - r * 0.8, x + r * 0.7, y + r * 0.8], 200, 260, 2), 6, sombra=False, dentro=ovo)
        for (px, py) in ((x - 4, y + 3), (x + 4, y - 3), (x + 1, y + 6)):
            c.parte('pinta', 5, c.elipse(px, py, 2, 2), 0, sombra=False)
    return c

def larva(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 40, 3), 3, sombra=False, contorno=False)
    for (x, y, r) in ((22, 72, 10), (38, 70, 11), (55, 68, 12)):
        seg = c.elipse(x, y, r, r - 1)
        c.parte('segmento', 2, seg, 3, tex=TRAMA)
        c.parte('segmento', 3, c.arco([x - r + 2, y - r + 2, x + r - 2, y + r - 2], 200, 280, 2), 6, sombra=False, dentro=seg)
    cabeca = c.elipse(74, 58, 14, 14)
    c.parte('cabeca', 4, cabeca, 4, tex=TRAMA)
    c.parte('cabeca', 5, c.arco([64, 46, 84, 66], 200, 280, 2), 6, sombra=False, dentro=cabeca)
    rosto(c, est, eyes=[70, 80], ey=54, r=5, my=64)
    return c

def pupa(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 30, 3), 3, sombra=False, contorno=False)
    casulo = c.elipse(50, 62, 22, 28)
    c.parte('casulo', 3, casulo, 4, tex=TRAMA)
    c.parte('casulo', 4, c.arco([32, 40, 68, 84], 200, 270, 2), 6, sombra=False, dentro=casulo)
    for y in (48, 60, 72):
        c.parte('faixa', 5, c.linha([(30, y), (70, y)], 2), 0, sombra=False, dentro=casulo)
    rosto(c, est, eyes=[42, 58], ey=42, r=5, my=54)
    return c

def jovem(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 88, 36, 3), 3, sombra=False, contorno=False)
    for x in (34, 66): c.parte('perninhas', 1, c.elipse(x, 80, 6, 4), 3)
    corpo = c.elipse(50, 62, 28, 22)
    c.parte('corpo', 2, corpo, 3, tex=TRAMA)
    c.parte('corpo', 3, c.arco([24, 42, 56, 76], 200, 260, 2), 6, sombra=False, dentro=corpo)
    for (x, y) in ((34, 68), (66, 68)):
        c.parte('pinta', 4, c.elipse(x, y, 4, 4), 0, sombra=False)
        c.parte('pinta', 5, c.elipse(x - 1, y - 2, 1.2, 1.2), 6, sombra=False)
    c.parte('linha', 4, c.linha([(50, 46), (50, 84)], 1), 0, sombra=False)
    rosto(c, est, eyes=[40, 60], ey=52, r=6, my=62)
    return c

FASES = [('ovos', ovos, 'OVOS', ('AINDA NO OVO.', 'LOGO TEM PINTAS.')),
         ('larva', larva, 'LARVA', ('SOU UMA LARVA.', 'COMO TUDO QUE VEJO.')),
         ('pupa', pupa, 'PUPA', ('QUIETA POR ENQUANTO.', 'MUDANDO POR DENTRO.')),
         ('jovem', jovem, 'JOVEM', ('JÁ TENHO PINTAS!', 'QUASE LÁ.'))]

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    for fase, fn, nome, leg in FASES:
        for est in (['parado'] if fase == 'ovos' else ESTADOS):
            chave = f'{fase}-{est}'
            P.LEGENDAS[chave] = leg; P.NOME_FASE[chave] = nome
            P.pose = (lambda f, e: (lambda n: f(e)))(fn, est)
            P.tela(chave, os.path.join(pasta, f'v3-{fase}-{est}.png'))
            print(chave)
