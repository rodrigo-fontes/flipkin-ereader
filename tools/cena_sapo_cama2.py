# Cena v2: sapo dormindo na caminha, de gorro, com o livro aberto no peito. Uso: python3 tools/cena_sapo_cama2.py <saida.png>
import sys
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, compor
import numpy as np

c = Cena(158, 112)
c.parte('chao', 0, c.elipse(79, 106, 72, 4), 3, sombra=False, contorno=False)
# cama
c.parte('perna', 2, c.ret(10, 88, 19, 106, 2), 2)
c.parte('perna', 2, c.ret(138, 88, 147, 106, 2), 2)
madeira = lambda x, y: ((y // 3) % 2) * 0 + (((x * 7 + y) // 9) % 3 == 0).astype(int)
c.parte('cab', 2, c.ret(3, 38, 22, 96, 7), 2, tex=madeira)
c.parte('cab', 2, c.ret(7, 46, 17, 86, 4), 3, tex=madeira)
c.parte('cab', 2, c.ret(5, 30, 20, 46, 7), 3)
c.parte('pes', 2, c.ret(140, 62, 155, 96, 5), 2, tex=madeira)
c.parte('trilho', 3, c.ret(6, 84, 152, 96, 3), 2, tex=madeira)
c.parte('colchao', 4, c.ret(14, 72, 146, 88, 5), 4)
c.parte('lencol', 5, c.ret(18, 78, 146, 90, 3), 5, sombra=False)
# travesseiro com costura
c.parte('trav', 6, c.ret(14, 52, 68, 80, 12), 5)
c.parte('trav', 6, c.linha([(20, 76), (62, 76)], 1), 4, sombra=False)
# cobertor listrado com barra dobrada
cob = c.poli([(54, 66), (70, 62), (110, 62), (140, 66), (146, 72), (146, 90), (54, 90)])
lis = lambda x, y: np.where(((x - 54) // 9) % 2 == 0, 0, 1) + np.where(((x + y) % 9 == 0), -1, 0)
c.parte('cobertor', 7, cob, 3, tex=lis)
c.parte('cobertor', 7, c.ret(50, 62, 146, 74, 4), 5, dentro=None)
c.parte('cobertor', 7, c.linha([(52, 70), (144, 70)], 1), 4, sombra=False)
# livro aberto no peito
c.parte('livro', 8, c.poli([(66, 60), (88, 56), (90, 74), (68, 78)]), 6)
c.parte('livro', 8, c.poli([(90, 56), (112, 60), (112, 78), (90, 74)]), 5)
c.parte('livro', 8, c.poli([(64, 76), (89, 73), (114, 77), (114, 82), (89, 78), (64, 81)]), 2)
c.parte('livro', 8, c.linha([(89, 56), (89, 76)], 1), 1, sombra=False)
for i in range(4):
    y = 62 + i * 4
    c.parte('livro', 8, c.linha([(70, y + 1), (85, y - 1)], 1), 3, sombra=False)
    c.parte('livro', 8, c.linha([(93, y - 1), (108, y + 1)], 1), 3, sombra=False)
c.parte('livro', 8, c.ret(100, 60, 102, 84, 0), 1, sombra=False)  # fita marcador
# sapo: cabeça no travesseiro
cab = c.elipse(38, 62, 27, 18, -4)
c.parte('cabeca', 9, cab, 3)
c.parte('cabeca', 9, c.elipse(38, 70, 18, 8), 5, dentro=cab)               # queixo/papo claro
c.parte('cabeca', 9, c.elipse(28, 52, 6, 5), 4, sombra=False)               # brilho da testa
for x in (22, 52, 36, 44):
    c.parte('cabeca', 9, c.elipse(x, 56 + (x % 3) * 3, 2, 1.5), 2, sombra=False, dentro=cab)  # manchas
for cx in (27, 51):                                                        # olhos fechados com cílios
    c.parte('cabeca', 10, c.arco([cx-7, cy_ := 58, cx+7, 66], 15, 165, 2), 0, sombra=False)
    for dx, dy in ((-6, 0), (0, 3), (6, 0)):
        c.parte('cabeca', 10, c.linha([(cx+dx, 64), (cx+dx+(-1 if dx<0 else 1 if dx>0 else 0), 67)], 1), 0, sombra=False)
    c.parte('cabeca', 10, c.elipse(cx, 70, 5, 2.5), 2, sombra=False, dentro=cab)   # bochecha
c.parte('cabeca', 10, c.arco([24, 62, 56, 80], 20, 160, 2), 0, sombra=False)       # sorriso
c.parte('cabeca', 10, c.ret(36, 62, 38, 63), 0, sombra=False); c.parte('cabeca', 10, c.ret(41, 62, 43, 63), 0, sombra=False)
# gorro de dormir com listras e pompom
gorro = c.poli([(14, 50), (20, 34), (34, 22), (52, 20), (68, 28), (80, 42), (88, 56), (76, 50), (64, 46), (30, 52)])
gl = lambda x, y: np.where(((x + y) // 6) % 2 == 0, 0, 1)
c.parte('gorro', 11, gorro, 3, tex=gl)
c.parte('gorro', 12, c.elipse(38, 50, 25, 5), 6)
c.parte('gorro', 13, c.elipse(88, 58, 7, 7), 6)
# mãos segurando o livro
c.parte('mao', 14, c.elipse(70, 76, 9, 5, -10), 3)
for k in range(3): c.parte('mao', 14, c.elipse(64 + k * 4, 72 - k, 2.4, 3), 3)
c.parte('mao', 14, c.elipse(112, 76, 9, 5, 10), 3)
for k in range(3): c.parte('mao', 14, c.elipse(118 - k * 4, 72 - k, 2.4, 3), 3)
# pés para fora no pé da cama
for x in (140, 148):
    c.parte('pe', 15, c.elipse(x, 58, 5, 7), 3)
    for j in (-3, 0, 3): c.parte('pe', 16, c.elipse(x + j, 52, 1.8, 2.2), 3)
# lua e estrelas
lua = c.elipse(138, 16, 11, 11) & ~c.elipse(144, 12, 10, 10)
c.parte('lua', 20, lua, 6, sombra=False)
for (x, y) in ((118, 8), (150, 34), (104, 22)):
    c.parte('estrela', 20, c.ret(x - 1, y - 3, x + 1, y + 3), 6, sombra=False); c.parte('estrela', 20, c.ret(x - 3, y - 1, x + 3, y + 1), 6, sombra=False)
# lua cheia (sem vazado) e Zzz com a fonte da marca, em pixel
lua = c.elipse(138, 16, 11, 11)
c.parte('lua', 20, lua, 6, sombra=False)
c.parte('lua', 21, c.elipse(144, 12, 9, 9), 0, sombra=False)
for (x, y) in ((118, 8), (150, 34), (104, 22)):
    c.parte('estrela', 20, c.ret(x - 1, y - 3, x + 1, y + 3), 6, sombra=False); c.parte('estrela', 20, c.ret(x - 3, y - 1, x + 3, y + 1), 6, sombra=False)
print(compor(c, sys.argv[1], 'LENDO: NOITES BRANCAS', ['ZZZ... SÓ MAIS UMA', 'PÁGINA E EU ACORDO.'], 'SAPO LEITOR',
             'Última sincronização: 11/12/2026', P=7.6, oy=420, cauda_x=330))
