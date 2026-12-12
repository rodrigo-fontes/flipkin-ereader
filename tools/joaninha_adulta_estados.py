# Joaninha adulta (arte v2 aprovada) nos sete estados do app, no layout de tela do sapo.
# Uso: python3 tools/joaninha_adulta_estados.py assets/tela-descanso/pets/joaninha
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import numpy as np
import poses_sapo as P
from pet_sapo import Esc
from sapo_fases import rosto, ESTADOS

K = 1.4

def corpo_adulta(c):
    c.parte('chao', 0, c.elipse(50, 94, 40, 3), 3, sombra=False, contorno=False)
    for x, y in ((22, 70), (78, 70), (24, 82), (76, 82), (30, 90), (70, 90)):
        c.parte('perna', 1, c.elipse(x, y, 5, 3), 3)
    casco = c.elipse(50, 62, 36, 28)
    c.parte('elitro', 2, casco, 3, tex=lambda x, y: np.where((x > 52) & ((x + y) % 2 == 0), -1, 0))
    c.parte('brilho', 3, c.arco([22, 40, 60, 80], 200, 260, 2), 6, sombra=False, dentro=casco)
    c.parte('linha', 4, c.linha([(50, 36), (50, 90)], 2), 0, sombra=False)
    for (x, y, r) in ((32, 56, 5), (66, 56, 5), (36, 76, 4), (64, 76, 4), (50, 86, 3)):
        c.parte('pinta', 5, c.elipse(x, y, r, r), 0, sombra=False)
        c.parte('pinta', 6, c.elipse(x - 1, y - 2, 1.3, 1.3), 6, sombra=False)
    for x0, x1 in ((42, 36), (58, 64)):
        c.parte('antena', 1, c.linha([(x0, 22), (x1, 10)], 2), 0, sombra=False)
        c.parte('antena', 2, c.elipse(x1, 9, 3, 3), 0, sombra=False)
    c.parte('cabeca', 6, c.elipse(50, 30, 18, 13), 4)

def adulta(est):
    c = Esc(K)
    corpo_adulta(c)
    rosto(c, est, eyes=[42, 58], ey=28, r=7, my=38)
    return c

LEG = {'parado': ('LENDO HÁ 9 DIAS.', 'SÓ MAIS UMA PÁGINA.'),
       'dormindo': ('ZZZ... SÓ MAIS UMA', 'PÁGINA E EU ACORDO.'),
       'comer': ('HORA DO LANCHE!', 'DEPOIS EU LEIO.'),
       'ler': ('CAPÍTULO TRÊS.', 'VAMOS JUNTOS?'),
       'feliz': ('9 DIAS SEGUIDOS!', 'VOCÊ É DEMAIS.'),
       'triste': ('FAZ 3 DIAS QUE', 'NÃO ABRIMOS O LIVRO.'),
       'evoluir': ('ESTOU CRESCENDO!', 'NOVA FASE DESBLOQUEADA.')}

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    for est in ESTADOS:
        chave = f'joaninha-adulta-{est}'
        P.LEGENDAS[chave] = LEG[est]
        P.NOME_FASE[chave] = 'JOANINHA'
        P.pose = (lambda f, e: (lambda nome_: f(e)))(adulta, est)
        P.tela(chave, os.path.join(pasta, f'adulta-{est}.png'))
        print(est)
