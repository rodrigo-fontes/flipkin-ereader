# Três propostas minimalistas do sapo (em pé, dormindo, lendo). Uso: python3 tools/propostas_sapo.py <pasta>
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, compor

PASTA = sys.argv[1]
os.makedirs(PASTA, exist_ok=True)
LW, LH, P, OY = 80, 80, 8.4, 500
CX = 330   # posição da cauda do balão

def corpo(c, cx=50, cy=50, rx=28, ry=22):
    """Corpo do sapo: elipse achatada com papo claro e pernas."""
    c.parte('pernas', 1, c.elipse(cx - 20, cy + ry - 4, 8, 6), 3)
    c.parte('pernas', 1, c.elipse(cx + 20, cy + ry - 4, 8, 6), 3)
    c.parte('corpo', 2, c.elipse(cx, cy, rx, ry), 3)
    c.parte('papo', 3, c.elipse(cx, cy + 6, rx - 10, ry - 9), 5, sombra=False)

def em_pe():
    c = Cena(LW, LH)
    c.parte('chao', 0, c.elipse(50, 84, 34, 3), 3, sombra=False, contorno=False)
    corpo(c)
    # olhos saltados
    for x in (36, 64):
        c.parte('olhos', 5, c.elipse(x, 26, 9, 9), 6)
        c.parte('olhos', 6, c.elipse(x + 1, 27, 4, 4), 0)
        c.parte('olhos', 7, c.elipse(x + 2, 25, 1.5, 1.5), 6, sombra=False)
    c.parte('boca', 8, c.arco([36, 46, 64, 58], 20, 160, 2), 0, sombra=False)
    return c

def dormindo():
    c = Cena(LW, LH)
    c.parte('chao', 0, c.elipse(50, 86, 44, 3), 3, sombra=False, contorno=False)
    c.parte('cama', 1, c.ret(8, 66, 92, 80, 3), 4)
    c.parte('travesseiro', 2, c.ret(12, 52, 40, 70, 8), 5)
    corpo(c, cx=56, cy=60, rx=26, ry=16)
    # olhos fechados como traços
    for x in (46, 66):
        c.parte('olhos', 5, c.arco([x - 6, 54, x + 6, 66], 200, 340, 2), 0, sombra=False)
    c.parte('boca', 8, c.arco([50, 64, 62, 72], 20, 160, 2), 0, sombra=False)
    c.parte('cobertor', 9, c.ret(40, 58, 92, 78, 6), 3)
    return c

def lendo():
    c = Cena(LW, LH)
    c.parte('chao', 0, c.elipse(50, 86, 34, 3), 3, sombra=False, contorno=False)
    corpo(c, cx=50, cy=50, rx=28, ry=22)
    # livro aberto à frente
    c.parte('livro', 9, c.poli([(26, 58), (50, 52), (50, 80), (26, 84)]), 6)
    c.parte('livro', 9, c.poli([(50, 52), (74, 58), (74, 84), (50, 80)]), 5)
    for y in (62, 68, 74):
        c.parte('livro', 10, c.linha([(31, y), (45, y - 1)], 1), 2, sombra=False)
        c.parte('livro', 10, c.linha([(55, y - 1), (69, y)], 1), 2, sombra=False)
    # olhos olhando para baixo
    for x in (38, 62):
        c.parte('olhos', 5, c.elipse(x, 36, 8, 8), 6)
        c.parte('olhos', 6, c.elipse(x, 38, 4, 4), 0)
        c.parte('olhos', 7, c.elipse(x - 1, 36, 1.2, 1.2), 6, sombra=False)
    c.parte('boca', 8, c.arco([44, 46, 56, 54], 20, 160, 2), 0, sombra=False)
    return c

os.path.join
pares = [('pe', em_pe(), 'Sapo em pé'), ('dormindo', dormindo(), 'Sapo dormindo'), ('lendo', lendo(), 'Sapo lendo')]
for nome, c, legenda in pares:
    compor(c, os.path.join(PASTA, f'proposta-{nome}.png'),
           'LENDO: NOITES BRANCAS', ['SÓ MAIS UMA', 'PÁGINA, PROMETO.'], 'SAPO LEITOR',
           'Última sincronização: 11/12/2026', P=P, oy=OY, cauda_x=CX)
    print(nome, 'ok')
