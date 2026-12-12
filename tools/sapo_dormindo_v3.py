# Sapo dormindo v3: cabeça no travesseiro, cobertor até o queixo, olhos fechados, olhos saltados por cima do cobertor.
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, compor
c = Cena(80, 80)
c.parte('chao', 0, c.elipse(40, 75, 36, 2.5), 3, sombra=False, contorno=False)
c.parte('cama', 1, c.ret(4, 60, 76, 72, 4), 3)                     # estrado da cama
c.parte('cama', 1, c.ret(2, 44, 6, 74, 2), 2)                      # cabeceira
c.parte('travesseiro', 2, c.elipse(22, 48, 13, 8), 6)             # travesseiro
# cabeça e corpo do sapo
c.parte('sapo', 3, c.elipse(24, 42, 12, 9), 3)                     # cabeça (sobre o travesseiro)
for x in (16, 32):                                                 # olhos saltados
    c.parte('sapo', 4, c.elipse(x, 33, 4, 4), 3)
    c.parte('sapo', 5, c.arco([x - 3, 32, x + 3, 36], 200, 340, 2), 0, sombra=False)
c.parte('sapo', 5, c.arco([16, 44, 30, 50], 20, 160, 1), 0, sombra=False)  # boca
# cobertor cobrindo o corpo, com dobra
cob = c.poli([(34, 38), (46, 34), (62, 33), (72, 36), (76, 44), (76, 70), (34, 70), (34, 60)])
c.parte('cobertor', 6, cob, 5)
c.parte('cobertor', 7, c.linha([(40, 46), (70, 46)], 1), 3, sombra=False)
c.parte('cobertor', 7, c.linha([(40, 56), (70, 56)], 1), 3, sombra=False)
# pata da frente aparecendo na borda do cobertor
c.parte('sapo', 8, c.elipse(38, 60, 4, 3), 3)
def Z(x, y, s):
    for (a, b, w, h) in ((x, y, s, 1), (x, y + s - 1, s, 1)): c.parte('z', 30, c.ret(a, b, a + w, b + h), 0, sombra=False)
    for i in range(s):
        c.parte('z', 30, c.ret(x + s - 2 - i, y + 1 + i, x + s - 1 - i, y + 1 + i), 0, sombra=False)
out = sys.argv[1]
from PIL import ImageFont
def zzz(d, ox, oy, P):
    f = ImageFont.truetype('/tmp/silkscreen-latin-700-normal.ttf', 70)
    d.text((ox + 56 * P, oy + 4 * P), 'Z', font=f, fill=0)
    f2 = ImageFont.truetype('/tmp/silkscreen-latin-700-normal.ttf', 100)
    d.text((ox + 64 * P + 40, oy - 18 * P), 'Z', font=f2, fill=0)
compor(c, out, 'LENDO: NOITES BRANCAS', ['SÓ MAIS UMA', 'PÁGINA, PROMETO.'], 'SAPO LEITOR',
       'Última sincronização: 11/12/2026', P=8.4, oy=500, cauda_x=330, extras=zzz)
