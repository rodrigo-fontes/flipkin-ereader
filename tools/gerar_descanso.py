# Gera a tela de descanso do FlipKin eReader (Kindle Oasis 9, em pé: 1264 x 1680, cinza 8 bits).
# Uso: python3 tools/gerar_descanso.py <pet.json> <saida.png>
import json, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFont

W, H = 1264, 1680
FONTES = '/tmp/'
pet = json.load(open(sys.argv[1]))
S = 3                                   # cada ponto do desenho vira 3x3 pontos lógicos
sp = np.array(pet['a'], dtype=np.uint8).reshape(32, 44)
sp[0:5, 0:11] = 0                       # tira a carinha do canto (9x3), que não é parte do pet
G = np.kron(sp, np.ones((S, S), dtype=np.uint8))          # contorno em pontos lógicos
h, w = G.shape

# 1) corpo = tudo que o contorno fecha (preenchimento a partir da borda)
fora = np.zeros_like(G, dtype=bool)
pilha = [(0, 0)]
fora[0, 0] = True
while pilha:
    y, x = pilha.pop()
    for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
        ny, nx = y+dy, x+dx
        if 0 <= ny < h and 0 <= nx < w and not fora[ny, nx] and G[ny, nx] == 0:
            fora[ny, nx] = True; pilha.append((ny, nx))
corpo = (~fora) & (G == 0)

# 2) profundidade = distância até a borda do corpo
prof = np.zeros_like(G, dtype=np.int32)
atual = corpo.copy(); n = 0
while atual.any() and n < 40:
    n += 1; prof += atual
    viz = np.zeros_like(atual)
    viz[1:, :] |= ~atual[:-1, :]; viz[:-1, :] |= ~atual[1:, :]
    viz[:, 1:] |= ~atual[:, :-1]; viz[:, :-1] |= ~atual[:, 1:]
    atual = atual & ~viz

# 3) sombreado: luz vem de cima à esquerda; 4 tons com pontilhado 4x4
bayer = np.array([[0,8,2,10],[12,4,14,6],[3,11,1,9],[15,7,13,5]]) / 16.0
ys, xs = np.mgrid[0:h, 0:w]
luz = 1.0 - (xs / w * 0.55 + ys / h * 0.45)
t = 0.55 * np.clip(prof / 9.0, 0, 1) + 0.45 * luz
t = t + (bayer[ys % 4, xs % 4] - 0.5) * 0.28
tons = np.array([70, 125, 180, 225])
idx = np.clip((t * 4).astype(int), 0, 3)
tela = np.full((h, w), 255, dtype=np.uint8)
tela[corpo] = tons[idx][corpo]
borda_baixa = corpo & (prof <= 2) & ((xs / w + ys / h) > 1.05)     # sombra no lado de baixo e da direita
tela[borda_baixa] = 60
brilho = corpo & (prof >= 3) & (prof <= 4) & (luz > 0.78) & (bayer[ys % 4, xs % 4] < 0.5)
tela[brilho] = 255
tela[G > 0] = 0                                                      # contorno preto

# 4) composição
img = Image.new('L', (W, H), 255)
d = ImageDraw.Draw(img)
F = lambda nome, tam: ImageFont.truetype(FONTES + nome + '.ttf', tam)
silk, silk4, russo, inter = F('silkscreen-latin-700-normal', 38), F('silkscreen-latin-400-normal', 30), F('russo-one-latin-400-normal', 150), F('inter-latin-600-normal', 34)

def caixa(x0, y0, x1, y1, u=8, sombra=10, preench=255):
    """Caixa de canto escalonado, como as do console, com sombra dura."""
    def forma(ax, ay, bx, by, cor):
        d.rectangle([ax + u, ay, bx - u, by], fill=cor)
        d.rectangle([ax, ay + u, bx, by - u], fill=cor)
    forma(x0 + sombra, y0 + sombra, x1 + sombra, y1 + sombra, 0)
    forma(x0, y0, x1, y1, 0)
    forma(x0 + u, y0 + u, x1 - u, y1 - u, preench)

def texto_centro(cx, y, txt, f, fill=0, espaco=0):
    if espaco:
        larg = sum(d.textlength(c, font=f) + espaco for c in txt) - espaco
        x = cx - larg / 2
        for c in txt:
            d.text((x, y), c, font=f, fill=fill); x += d.textlength(c, font=f) + espaco
    else:
        d.text((cx - d.textlength(txt, font=f) / 2, y), txt, font=f, fill=fill)

# faixa do livro
caixa(120, 70, W - 120, 160, u=8, sombra=0)
texto_centro(W / 2, 94, 'LENDO: NOITES BRANCAS', silk4, espaco=3)
# balão
caixa(70, 210, W - 90, 440, u=10, sombra=12)
texto_centro(W / 2 - 10, 282, 'SÓ MAIS UMA PÁGINA...', silk, espaco=4)
texto_centro(W / 2 - 10, 350, 'DEPOIS EU DURMO.', silk, espaco=4)
d.polygon([(W / 2 - 40, 440), (W / 2 + 10, 440), (W / 2 - 10, 482)], fill=0)
d.polygon([(W / 2 - 28, 440), (W / 2 - 2, 440), (W / 2 - 12, 462)], fill=255)

# pet, ampliado com ponto lógico de 7 px, e sombra no chão
P = 7
pw, ph = w * P, h * P
ox, oy = (W - pw) // 2, 510
chao = oy + ph - 14
d.ellipse([ox + pw * 0.12, chao, ox + pw * 0.88, chao + 46], fill=205)
d.ellipse([ox + pw * 0.22, chao + 8, ox + pw * 0.78, chao + 38], fill=160)
pet_img = Image.fromarray(tela).resize((pw, ph), Image.NEAREST)
img.paste(pet_img, (ox, oy), Image.fromarray(np.where((tela == 255) & ~corpo & (G == 0), 0, 255).astype(np.uint8)).resize((pw, ph), Image.NEAREST))

# nome e sincronização
texto_centro(W / 2, 1290, 'SAPO LEITOR', silk, espaco=6)
texto_centro(W / 2, 1345, 'Última sincronização: 11/12/2026', inter)

# banner da marca com as quatro barras
caixa(40, 1440, W - 40, 1640, u=10, sombra=0)
texto_centro(W / 2, 1462, 'FLIPKIN', russo, espaco=10)
for i, cor in enumerate([235, 180, 120, 60]):
    d.polygon([(250 + i * 190, 1612), (250 + i * 190 + 150, 1612), (250 + i * 190 + 138, 1626), (250 + i * 190 - 12, 1626)], fill=cor)

img.save(sys.argv[2])
print(img.mode, img.size)
