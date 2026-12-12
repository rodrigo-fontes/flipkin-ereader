# Água-viva, fases 1 a 5 (planula, polipo, efira, jovem, medusa) no padrão do sapo e da joaninha.
# Fase 1 só parado (sem rosto no app). Uso: python3 tools/agua_viva_fases.py assets/tela-descanso/pets/agua_viva
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import numpy as np
import poses_sapo as P
from joaninha_fases_v3 import Zoom
from sapo_fases import rosto, ESTADOS

K = 1.4
TRAMA = lambda x, y: np.where(((x - 50) * 0.9 + (y - 50) * 0.4 + ((x + y) % 2) * 6) > 14, -1, 0)   # degradê em trama, sem linha reta

def planula(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 36, 3), 3, sombra=False, contorno=False)
    corpo = c.elipse(50, 70, 28, 18)
    c.parte('corpo', 2, corpo, 3, tex=TRAMA)
    c.parte('brilho', 3, c.arco([30, 58, 62, 82], 200, 260, 2), 6, sombra=False, dentro=corpo)
    for x in range(34, 68, 6):
        c.parte('cilios', 1, c.linha([(x, 82), (x + 2, 88)], 1), 2, sombra=False)
    return c

def polipo(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 30, 3), 3, sombra=False, contorno=False)
    c.parte('haste', 1, c.ret(46, 62, 54, 88, 3), 3, tex=TRAMA)
    copo = c.elipse(50, 54, 20, 12)
    c.parte('copo', 2, copo, 3, tex=TRAMA)
    c.parte('brilho', 3, c.arco([34, 46, 60, 62], 200, 260, 2), 6, sombra=False, dentro=copo)
    for x in (36, 44, 56, 64):
        c.parte('tentaculo', 1, c.linha([(x, 62), (x + (-2 if x < 50 else 2), 80)], 2), 3, sombra=False)
    rosto(c, est, eyes=[44, 56], ey=50, r=4, my=58)
    return c

def efira(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 34, 3), 3, sombra=False, contorno=False)
    for x in (36, 44, 56, 64):
        c.parte('tentaculo', 1, c.linha([(x, 62), (x + (-3 if x < 50 else 3), 84)], 2), 3, sombra=False)
    sino = c.elipse(50, 52, 26, 20)
    c.parte('sino', 2, sino, 3, tex=TRAMA)
    c.parte('brilho', 3, c.arco([28, 36, 56, 60], 200, 260, 2), 6, sombra=False, dentro=sino)
    rosto(c, est, eyes=[42, 58], ey=50, r=5, my=60)
    return c

def jovem(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 34, 3), 3, sombra=False, contorno=False)
    for x in (30, 38, 46, 54, 62, 70):
        c.parte('tentaculo', 1, c.linha([(x, 66), (x + (-2 if x < 50 else 2), 90)], 2), 3, sombra=False)
    sino = c.elipse(50, 50, 30, 24)
    c.parte('sino', 2, sino, 3, tex=TRAMA)
    c.parte('brilho', 3, c.arco([24, 32, 60, 62], 200, 260, 2), 6, sombra=False, dentro=sino)
    rosto(c, est, eyes=[40, 60], ey=48, r=6, my=60)
    return c

def medusa(est):
    c = Zoom(K)
    c.parte('chao', 0, c.elipse(50, 92, 36, 3), 3, sombra=False, contorno=False)
    for x in range(22, 80, 5):
        c.parte('tentaculo', 1, c.linha([(x, 62), (x + (-2 if x < 50 else 2), 92)], 2), 3, sombra=False)
    sino = c.elipse(50, 46, 36, 28)
    c.parte('sino', 2, sino, 3, tex=TRAMA)
    c.parte('brilho', 3, c.arco([18, 26, 62, 60], 200, 260, 2), 6, sombra=False, dentro=sino)
    rosto(c, est, eyes=[40, 60], ey=44, r=7, my=56)
    return c

FASES = [('planula', planula, 'PLÂNULA', ('AINDA SEM SINO.', 'FLUTUO DEVAGAR.')),
         ('polipo', polipo, 'PÓLIPO', ('FIXO NA PEDRA.', 'OBSERVANDO A MARÉ.')),
         ('efira', efira, 'ÉFIRA', ('ACABEI DE NASCER!', 'AINDA SEM PASSOS.')),
         ('jovem', jovem, 'JOVEM', ('JÁ NADO SOZINHA.', 'QUASE LÁ.')),
         ('medusa', medusa, 'MEDUSA', ('LENDO HÁ 9 DIAS.', 'SÓ MAIS UMA PÁGINA.'))]

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    for fase, fn, nome, leg in FASES:
        for est in (['parado'] if fase == 'planula' else ESTADOS):
            chave = f'{fase}-{est}'
            P.LEGENDAS[chave] = leg; P.NOME_FASE[chave] = nome
            P.pose = (lambda f, e: (lambda n: f(e)))(fn, est)
            P.tela(chave, os.path.join(pasta, f'{fase}-{est}.png'))
            print(chave)
