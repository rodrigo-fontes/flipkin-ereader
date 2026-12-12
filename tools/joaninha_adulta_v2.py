# Joaninha adulta v2, no nível do sapo: cabeça com olhos de cúpula e brilho, élitros com sombra em trama,
# pintas com brilho, pernas com pés e antenas com bolinha. Só a fase adulta, parado.
import sys
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import numpy as np
from pet_sapo import Esc
from cena2 import compor

K = 1.4
c = Esc(K)
c.parte('chao', 0, c.elipse(50, 94, 40, 3), 3, sombra=False, contorno=False)
# pernas com pés
for x, y in ((22, 70), (78, 70), (24, 82), (76, 82), (30, 90), (70, 90)):
    c.parte('perna', 1, c.elipse(x, y, 5, 3), 3)
# élitros: dois lados com tons diferentes (luz à esquerda, sombra à direita)
casco = c.elipse(50, 62, 36, 28)
c.parte('elitro', 2, casco, 3, tex=lambda x, y: np.where((x > 52) & ((x + y) % 2 == 0), -1, 0))
c.parte('brilho', 3, c.arco([22, 40, 60, 80], 200, 260, 2), 6, sombra=False, dentro=casco)
# linha central dos élitros
c.parte('linha', 4, c.linha([(50, 36), (50, 90)], 2), 0, sombra=False)
# pintas com brilho
for (x, y, r) in ((32, 56, 5), (66, 56, 5), (36, 76, 4), (64, 76, 4), (50, 86, 3)):
    c.parte('pinta', 5, c.elipse(x, y, r, r), 0, sombra=False)
    c.parte('pinta', 6, c.elipse(x - 1, y - 2, 1.3, 1.3), 6, sombra=False)
# antenas com bolinha
for x0, x1 in ((42, 36), (58, 64)):
    c.parte('antena', 1, c.linha([(x0, 22), (x1, 10)], 2), 0, sombra=False)
    c.parte('antena', 2, c.elipse(x1, 9, 3, 3), 0, sombra=False)
# cabeça com olhos de cúpula e brilho (como o sapo)
c.parte('cabeca', 6, c.elipse(50, 30, 18, 13), 4)
for x in (42, 58):
    c.parte('olhos', 7, c.elipse(x, 28, 8, 8), 5)
    c.parte('olhos', 8, c.elipse(x + 1, 29, 4, 4), 0)
    c.parte('olhos', 9, c.elipse(x - 1, 26, 1.5, 1.5), 6, sombra=False)
c.parte('boca', 10, c.arco([44, 36, 56, 42], 15, 165, 2), 0, sombra=False)
if __name__ == '__main__':
    compor(c, sys.argv[1], 'LENDO HÁ 9 DIAS.', ['SÓ MAIS UMA PÁGINA.'], 'JOANINHA', 'Última sincronização: 11/12/2026',
           P=3.0, oy=500, cauda_x=330)
