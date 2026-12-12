# Tela de descanso FlipKin com estatísticas: mesma estrutura da referência (cabeçalho, balão, pet no centro,
# dois painéis embaixo), elementos próprios. Dados de exemplo. Uso: python3 tools/tela_estatisticas.py <saida.png>
import sys, math
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, W, H, LOGO, TONS
import numpy as np
from PIL import Image, ImageDraw, ImageFont

def F(n, s): return ImageFont.truetype(f'/tmp/{n}.ttf', s)
SILK7 = lambda s: F('silkscreen-latin-700-normal', s)
SILK4 = lambda s: F('silkscreen-latin-400-normal', s)
RUSSO = lambda s: F('russo-one-latin-400-normal', s)
INTER = lambda s: F('inter-latin-600-normal', s)

# pet: sapo em pé (mesmas partes da proposta)
c = Cena(80, 80)
c.parte('chao', 0, c.elipse(40, 75, 30, 2.5), 3, sombra=False, contorno=False)
c.parte('pernas', 1, c.elipse(20, 66, 8, 6), 3); c.parte('pernas', 1, c.elipse(60, 66, 8, 6), 3)
c.parte('corpo', 2, c.elipse(40, 46, 28, 22), 3)
c.parte('papo', 3, c.elipse(40, 52, 18, 13), 5, sombra=False)
for x in (26, 54):
    c.parte('olhos', 5, c.elipse(x, 22, 9, 9), 6)
    c.parte('olhos', 6, c.elipse(x + 1, 23, 4, 4), 0)
    c.parte('olhos', 7, c.elipse(x + 2, 21, 1.5, 1.5), 6, sombra=False)
c.parte('boca', 8, c.arco([30, 40, 50, 54], 20, 160, 2), 0, sombra=False)
pix, mask = c.render()
PET_P = 7.5
pw = int(80 * PET_P)
pet_img = Image.fromarray(pix).resize((pw, pw), Image.NEAREST)
pet_mask = Image.fromarray((mask * 255).astype(np.uint8)).resize((pw, pw), Image.NEAREST)

img = Image.new('L', (W, H), 255); d = ImageDraw.Draw(img)

def caixa(x0, y0, x1, y1, u=10, so=12, fundo=255):
    def f(a, b, cc, e, col):
        d.rectangle([a + u, b, cc - u, e], fill=col); d.rectangle([a, b + u, cc, e - u], fill=col)
    if so: f(x0 + so, y0 + so, x1 + so, y1 + so, 0)
    f(x0, y0, x1, y1, 0); f(x0 + 6, y0 + 6, x1 - 6, y1 - 6, fundo)

def texto(x, y, t, f, anchor='la'): d.text((x, y), t, font=f, fill=0, anchor=anchor)
def centro(cx, y, t, f, esp=0):
    larg = sum(d.textlength(ch, font=f) + esp for ch in t) - esp; x = cx - larg / 2
    for ch in t: d.text((x, y), ch, font=f, fill=0); x += d.textlength(ch, font=f) + esp

# cabeçalho: logo oficial à esquerda, seletor e fechar à direita
lg = Image.open(LOGO).convert('RGBA'); lg = lg.crop(lg.getbbox())
lw_ = 420; lh_ = int(lg.height * lw_ / lg.width); lg = lg.resize((lw_, lh_), Image.LANCZOS)
img.paste(lg.convert('L'), (70, 80), lg.split()[3])
caixa(860, 92, 1110, 160, u=6, so=0)
texto(900, 110, 'LENDO', SILK7(30)); d.polygon([(1034, 112), (1058, 112), (1046, 128)], fill=0)
caixa(1130, 92, 1200, 160, u=6, so=0); centro(1165, 108, 'X', SILK7(30))

# balão de fala
caixa(70, 230, W - 90, 380, u=8, so=10)
centro(W / 2 - 10, 262, 'LENDO HÁ 9 DIAS.', SILK7(40), 4)
centro(W / 2 - 10, 318, 'SÓ MAIS UMA PÁGINA.', SILK7(40), 4)
cx = 330
d.polygon([(cx - 24, 376), (cx + 22, 376), (cx - 2, 410)], fill=0)
d.polygon([(cx - 12, 376), (cx + 10, 376), (cx - 2, 396)], fill=255)

# pet centralizado
px, py = (W - pw) // 2, 470
img.paste(pet_img, (px, py), pet_mask)

# painel esquerdo: progresso
caixa(60, 1130, 700, 1400, u=10, so=12)
texto(100, 1162, 'PROGRESSO', SILK7(30))
texto(100, 1208, '62%', RUSSO(96))
bx0, bx1, by0, by1 = 100, 660, 1330, 1358
d.rectangle([bx0, by0, bx1, by1], outline=0, width=4, fill=255)
d.rectangle([bx0 + 4, by0 + 4, bx0 + int((bx1 - bx0 - 8) * 0.62), by1 - 4], fill=0)
texto(100, 1368, 'Noites Brancas', INTER(26))

# painel direito: horas, dias e saúde (linhas espaçadas)
caixa(740, 1130, 1200, 1420, u=10, so=12)
texto(780, 1162, 'LEITURA', SILK7(30))
texto(780, 1206, '14,5 h', RUSSO(58))
texto(780, 1282, '9 dias', RUSSO(58))
texto(780, 1358, 'SAÚDE', SILK7(26))
for i in range(4):
    x0 = 900 + i * 70
    d.rectangle([x0, 1348, x0 + 46, 1386], outline=0, width=3, fill=(0 if i < 3 else 255))

# rodapé: sincronização
centro(W / 2, 1470, 'Última sincronização: 11/12/2026', INTER(34))
caixa(60, 1530, W - 80, 1640, u=10, so=0)
centro(W / 2 - 4, 1574, 'TELA DE DESCANSO · EXEMPLO', SILK4(30), 6)

img.save(sys.argv[1])
print(img.size)
