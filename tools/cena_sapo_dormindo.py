# Cena: sapo dormindo numa caminha (original). Uso: python3 tools/cena_sapo_dormindo.py <saida.png>
import sys
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena import Cena, compor

c = Cena(172, 128)
# cama
c.parte('base', 1, c.retangulo(4, 104, 168, 112, 2), 0.35)
c.parte('perna_e', 1, c.retangulo(8, 112, 16, 124, 2), 0.35)
c.parte('perna_d', 1, c.retangulo(156, 112, 164, 124, 2), 0.35)
c.parte('cabeceira', 2, c.retangulo(0, 30, 13, 112, 6), 0.4)
c.parte('peseira', 2, c.retangulo(160, 62, 172, 112, 5), 0.4)
colchao = c.retangulo(6, 86, 166, 104, 4)
c.parte('colchao', 3, colchao, 0.9)
c.parte('travesseiro', 4, c.retangulo(10, 56, 80, 92, 14), 0.97)
# cobertor com bordas ondeadas, listras e dobra
cobertor = c.poligono([(60, 74), (74, 64), (100, 62), (126, 64), (150, 68), (160, 74), (160, 102), (60, 102)])
c.parte('cobertor', 6, cobertor, 0.58)
for x in (82, 104, 126, 148):
    c.parte('cobertor', 6, c.retangulo(x, 62, x + 8, 102), 0.82, sombra=False, dentro=cobertor)
c.parte('cobertor', 6, c.retangulo(56, 62, 164, 74), 0.93, sombra=False, dentro=cobertor)
# sapo: cabeça apoiada no travesseiro, olhos saltados fechados
cabeca = c.elipse(44, 66, 28, 20, -8)
c.parte('cabeca', 5, cabeca, 0.6)
c.parte('cabeca', 5, c.elipse(30, 50, 9, 9), 0.6)
c.parte('cabeca', 5, c.elipse(56, 48, 9, 9), 0.6)
c.parte('cabeca', 5, c.elipse(47, 76, 19, 8), 0.9, dentro=cabeca)
for cx, cy in ((30, 50), (56, 48)):
    c.parte('cabeca', 5, c.arco([cx - 6, cy - 3, cx + 6, cy + 5], 20, 160, 3), 0.0, sombra=False)
c.parte('cabeca', 5, c.arco([28, 66, 64, 82], 25, 155, 2), 0.0, sombra=False, dentro=cabeca)
c.parte('cabeca', 5, c.elipse(30, 70, 5, 3), 0.36, sombra=False, dentro=cabeca)
c.parte('cabeca', 5, c.elipse(60, 68, 5, 3), 0.36, sombra=False, dentro=cabeca)
for (x, y) in ((40, 60), (48, 59)):
    c.parte('cabeca', 5, c.elipse(x, y, 1.5, 1.5), 0.0, sombra=False)
for (x, y, r) in ((44, 55, 3), (51, 56, 2)):
    c.parte('cabeca', 5, c.elipse(x, y, r, r - 0.5), 0.32, sombra=False)
# mão em cima do cobertor
c.parte('mao', 7, c.elipse(72, 80, 10, 6, -12), 0.58)
for x in (80, 83, 86):
    c.parte('mao', 7, c.elipse(x, 78 + (x - 80) // 3, 2.5, 2.5), 0.58)
# pés para fora, sobre a peseira
for x in (150, 158, 166):
    c.parte('pe', 8, c.elipse(x, 58, 4, 6), 0.58)
c.parte('pe', 8, c.elipse(158, 64, 11, 5), 0.58)

def zzz(d, ox, oy, P):
    for (x, y, t, e) in ((560, 735, 34, 8), (620, 650, 46, 10), (695, 550, 58, 12)):
        d.line([(x, y), (x + t, y), (x, y + t), (x + t, y + t)], fill=0, width=e)

print(compor(c, sys.argv[1], 'LENDO: NOITES BRANCAS', ['ZZZ... SÓ MAIS UMA', 'PÁGINA E EU ACORDO.'], 'SAPO LEITOR',
             'Última sincronização: 11/12/2026', P=6.2, oy=470, cauda_x=330, extras=zzz))
