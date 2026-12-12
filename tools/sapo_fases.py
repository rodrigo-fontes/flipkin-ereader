# Sapo, fases 2 a 4 (girino, girino com pernas, sapinho) nos sete estados do app, só com o rosto.
# Uso: python3 tools/sapo_fases.py assets/tela-descanso/pets/sapo
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
import poses_sapo as P
from cena2 import Cena
from pet_sapo import Esc
import numpy as np

K = 1.4
ESTADOS = ['parado', 'dormindo', 'comer', 'ler', 'feliz', 'triste', 'evoluir']

def rosto(c, est, eyes, ey, r, my):
    mx = sum(eyes) / len(eyes)
    for x in eyes:
        if est == 'dormindo':
            c.parte('olhos', 7, c.arco([x - r, ey - 2, x + r, ey + 4], 200, 340, 2), 0, sombra=False)
        elif est == 'feliz':
            c.parte('olhos', 7, c.arco([x - r, ey - 3, x + r, ey + 5], 180, 360, 2), 0, sombra=False)
        elif est == 'triste':
            c.parte('olhos', 7, c.linha([(x - r, ey - 3), (x + r, ey - 3)], 2), 0, sombra=False)
            c.parte('olhos', 7, c.linha([(x, ey - 3), (x, ey + 4)], 2), 0, sombra=False)
        elif est == 'evoluir':
            c.parte('olhos', 7, c.elipse(x, ey, r, r), 5)
            c.parte('olhos', 8, c.elipse(x, ey, r * 0.35, r * 0.35), 0)
        else:
            rr = r * (1.3 if est == 'comer' else 1.0)
            pdy = 2 if est == 'ler' else 0
            c.parte('olhos', 7, c.elipse(x, ey, rr, rr), 5)
            c.parte('olhos', 8, c.elipse(x + 1, ey + pdy + 1, rr * 0.55, rr * 0.55), 0)
            c.parte('olhos', 9, c.elipse(x - 1, ey - 1, 1.2, 1.2), 6, sombra=False)
    # boca
    if est == 'dormindo': c.parte('boca', 11, c.arco([mx - 3, my, mx + 3, my + 4], 20, 160, 2), 0, sombra=False)
    elif est == 'comer': c.parte('boca', 11, c.elipse(mx, my + 2, 4, 3), 0, sombra=False)
    elif est == 'feliz': c.parte('boca', 11, c.arco([mx - 8, my - 2, mx + 8, my + 8], 15, 165, 3), 0, sombra=False)
    elif est == 'triste': c.parte('boca', 11, c.arco([mx - 6, my + 4, mx + 6, my + 12], 200, 340, 2), 0, sombra=False)
    elif est == 'evoluir': c.parte('boca', 11, c.elipse(mx, my + 2, 2.5, 2), 0, sombra=False)
    elif est == 'ler': c.parte('boca', 11, c.arco([mx - 4, my, mx + 4, my + 4], 20, 160, 2), 0, sombra=False)
    else: c.parte('boca', 11, c.arco([mx - 7, my - 2, mx + 7, my + 6], 15, 165, 2), 0, sombra=False)

def girino(est):
    c = Esc(K)
    c.parte('cauda', 1, c.poli([(46, 46), (60, 40), (74, 34), (88, 28), (96, 34), (84, 44), (70, 52), (56, 58), (46, 60)]), 4)
    c.parte('cauda', 2, c.linha([(50, 48), (72, 42), (88, 34)], 1), 2, sombra=False)
    c.parte('corpo', 3, c.elipse(38, 52, 17, 15), 3)
    rosto(c, est, eyes=[30, 44], ey=44, r=5, my=58)
    return c

def pernas(est):
    c = Esc(K)
    c.parte('cauda', 1, c.poli([(50, 56), (66, 52), (80, 46), (90, 42), (92, 48), (80, 56), (64, 62), (52, 66)]), 4)
    c.parte('corpo', 3, c.elipse(40, 54, 15, 13), 3)
    for x in (30, 50):
        c.parte('perna', 2, c.ret(x - 3, 62, x + 3, 76, 3), 3)
        c.parte('perna', 2, c.elipse(x, 78, 6, 3), 3)
    rosto(c, est, eyes=[32, 46], ey=46, r=6, my=58)
    return c

def sapinho(est):
    c = Esc(K)
    c.parte('pes', 1, c.elipse(28, 80, 10, 6), 3); c.parte('pes', 1, c.elipse(72, 80, 10, 6), 3)
    corpo = c.elipse(50, 62, 24, 17)
    c.parte('corpo', 3, corpo, 3, tex=lambda x, y: np.where((x > 60) & ((x + y) % 2 == 0), -1, 0))
    c.parte('papo', 4, c.elipse(50, 68, 12, 9), 5, sombra=False, dentro=corpo)
    for x in (30, 70): c.parte('bracos', 2, c.elipse(x, 72, 4, 3), 3)
    rosto(c, est, eyes=[36, 64], ey=46, r=9, my=66)
    return c

FASES = {'girino': girino, 'pernas': pernas, 'sapinho': sapinho}
LEG = {'parado': ('SOU UM GIRINO!', 'LEIO DEVAGAR, NADANDO.')}

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    legendas = {'girino': ('SOU UM GIRINO!', 'LEIO DEVAGAR, NADANDO.'),
                'pernas': ('JÁ TENHO PERNAS!', 'QUASE SAINDO DA ÁGUA.'),
                'sapinho': ('SAPINHO NOVO.', 'PRÓXIMA PÁGINA?')}
    nomes = {'girino': 'GIRINO', 'pernas': 'GIRINO COM PERNAS', 'sapinho': 'SAPINHO'}
    for fase, fn in FASES.items():
        for est in ESTADOS:
            chave = f'{fase}-{est}'
            P.LEGENDAS[chave] = legendas[fase]
            P.NOME_FASE[chave] = nomes[fase]
            P.pose = (lambda f, e: (lambda nome: f(e)))(fn, est)
            P.tela(chave, os.path.join(pasta, f'{fase}-{est}.png'))
            print(fase, est)
