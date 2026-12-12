# Joaninha, fases 1 a 5 (ovos, larva, pupa, jovem, joaninha) nos sete estados do app.
# Ovos não tem rosto no app: só a parado. Uso: python3 tools/joaninha_fases.py assets/tela-descanso/pets/joaninha
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import poses_sapo as P
from pet_sapo import Esc
from sapo_fases import rosto, ESTADOS
import numpy as np

K = 1.4

def ovos(est):
    c = Esc(K)
    c.parte('chao', 0, c.elipse(50, 92, 40, 3), 3, sombra=False, contorno=False)
    for (x, y) in ((30, 70), (54, 64), (72, 76)):
        c.parte('ovo', 3, c.elipse(x, y, 12, 15), 6)
        c.parte('ovo', 4, c.elipse(x - 4, y - 6, 3, 4), 6, sombra=False)
        c.parte('ovo', 5, c.arco([x - 10, y - 13, x + 10, y + 13], 200, 300, 2), 0, sombra=False)
        c.parte('ovo', 5, c.elipse(x + 2, y + 2, 2, 2), 1, sombra=False)
    return c

def larva(est):
    c = Esc(K)
    c.parte('chao', 0, c.elipse(50, 92, 40, 3), 3, sombra=False, contorno=False)
    for (x, y, r) in ((24, 70, 10), (40, 68, 11), (56, 66, 12)):
        c.parte('segmento', 2, c.elipse(x, y, r, r - 1), 3)
        c.parte('segmento', 3, c.arco([x - r + 2, y - r + 2, x + r - 2, y + r - 2], 200, 300, 2), 0, sombra=False)
    c.parte('cabeca', 4, c.elipse(74, 58, 13, 13), 4)
    rosto(c, est, eyes=[70, 80], ey=54, r=4, my=64)
    return c

def pupa(est):
    c = Esc(K)
    c.parte('chao', 0, c.elipse(50, 92, 30, 3), 3, sombra=False, contorno=False)
    casulo = c.elipse(50, 62, 22, 28)
    c.parte('casulo', 3, casulo, 4, tex=lambda x, y: np.where((x + y) % 3 == 0, -1, 0))
    for y in (44, 56, 68, 80):
        c.parte('faixa', 4, c.linha([(30, y), (70, y)], 1), 2, sombra=False)
    rosto(c, est, eyes=[44, 56], ey=44, r=4, my=56)
    return c

def jovem(est):
    c = Esc(K)
    c.parte('chao', 0, c.elipse(50, 88, 36, 3), 3, sombra=False, contorno=False)
    c.parte('perninhas', 1, c.elipse(34, 80, 6, 4), 3); c.parte('perninhas', 1, c.elipse(66, 80, 6, 4), 3)
    corpo = c.elipse(50, 62, 28, 22)
    c.parte('corpo', 3, corpo, 3, tex=lambda x, y: np.where((x > 58) & ((x + y) % 2 == 0), -1, 0))
    c.parte('pinta', 4, c.elipse(34, 68, 4, 4), 0, sombra=False)
    c.parte('pinta', 4, c.elipse(66, 68, 4, 4), 0, sombra=False)
    c.parte('linha', 4, c.linha([(50, 46), (50, 82)], 1), 2, sombra=False)
    rosto(c, est, eyes=[40, 60], ey=52, r=6, my=62)
    return c

def joaninha(est):
    c = Esc(K)
    c.parte('chao', 0, c.elipse(50, 92, 36, 3), 3, sombra=False, contorno=False)
    for x in (24, 76):
        for y in (64, 74): c.parte('perna', 1, c.elipse(x + (-4 if x < 50 else 4), y, 4, 3), 0, sombra=False)
    # antenas
    c.parte('antena', 1, c.linha([(44, 20), (40, 10)], 1), 0, sombra=False)
    c.parte('antena', 1, c.linha([(56, 20), (60, 10)], 1), 0, sombra=False)
    c.parte('antena', 1, c.elipse(40, 9, 2, 2), 0, sombra=False)
    c.parte('antena', 1, c.elipse(60, 9, 2, 2), 0, sombra=False)
    # élitros (asas): cúpula vermelha, com linha central e pintas
    corpo = c.elipse(50, 62, 34, 26)
    c.parte('elitro', 3, corpo, 3, tex=lambda x, y: np.where((x > 56) & ((x + y) % 2 == 0), -1, 0))
    c.parte('linha', 4, c.linha([(50, 36), (50, 88)], 1), 0, sombra=False)
    for (x, y) in ((32, 56), (64, 56), (36, 74), (62, 74), (50, 80)):
        c.parte('pinta', 4, c.elipse(x, y, 4, 4), 0, sombra=False)
    # cabeça com rosto
    c.parte('cabeca', 5, c.elipse(50, 30, 16, 12), 4)
    rosto(c, est, eyes=[43, 57], ey=30, r=5, my=38)
    return c

FASES = [('ovos', ovos, 'OVOS', ('AINDA NO OVO.', 'LOGO TEM PINTAS.')),
         ('larva', larva, 'LARVA', ('SOU UMA LARVA.', 'COMO TUDO QUE VEJO.')),
         ('pupa', pupa, 'PUPA', ('QUIETA POR ENQUANTO.', 'MUDANDO POR DENTRO.')),
         ('jovem', jovem, 'JOVEM', ('JÁ TENHO PINTAS!', 'QUASE LÁ.')),
         ('joaninha', joaninha, 'JOANINHA', ('LENDO HÁ 9 DIAS.', 'SÓ MAIS UMA PÁGINA.'))]

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    for chave_fase, fn, nome, leg in FASES:
        estados = ['parado'] if chave_fase == 'ovos' else ESTADOS
        for est in estados:
            chave = f'{chave_fase}-{est}'
            P.LEGENDAS[chave] = leg
            P.NOME_FASE[chave] = nome
            P.pose = (lambda f, e: (lambda nome_: f(e)))(fn, est)
            P.tela(chave, os.path.join(pasta, f'{chave_fase}-{est}.png'))
            print(chave)
