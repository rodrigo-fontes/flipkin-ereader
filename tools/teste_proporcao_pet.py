# Tela de descanso FlipKin, versão 2 (revisão do ux): pet grande, faixa do livro com progresso em blocos,
# três painéis (horas, dias, saúde com corações pixel), emblema e logo, sem controles de app. Dados de exemplo.
# Uso: python3 tools/tela_v2.py <saida.png>
import sys
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, W, LOGO
import numpy as np
from PIL import Image, ImageDraw, ImageFont

def F(n, s): return ImageFont.truetype(f'/tmp/{n}.ttf', s)
SILK7 = lambda s: F('silkscreen-latin-700-normal', s)
SILK4 = lambda s: F('silkscreen-latin-400-normal', s)
RUSSO = lambda s: F('russo-one-latin-400-normal', s)
INTER = lambda s: F('inter-latin-600-normal', s)

# sapo v4 (tools/pet_sapo.py): 100 px de grade, escala 6.84 -> 684 px
from pet_sapo import sapo
c = sapo(k=1.4)
pix, mask = c.render()
# TESTE de proporção: recorta a caixa real do desenho e encaixa no quadro de 420 px sem distorcer
ys, xs_ = np.where(mask > 0)
recorte = pix[ys.min():ys.max() + 1, xs_.min():xs_.max() + 1]
mrec = (mask[ys.min():ys.max() + 1, xs_.min():xs_.max() + 1] * 255).astype(np.uint8)
fator = min(420 / (recorte.shape[1] * 3), 420 / (recorte.shape[0] * 3))
pw_, ph_ = int(recorte.shape[1] * 3 * fator), int(recorte.shape[0] * 3 * fator)
pet_img = Image.fromarray(recorte).resize((pw_, ph_), Image.NEAREST)
pet_mask = Image.fromarray(mrec).resize((pw_, ph_), Image.NEAREST)
pw = max(pw_, ph_); print('pet', pw_, 'x', ph_, 'grade', recorte.shape)

W_, H_ = 1264, 1680
img = Image.new('L', (W_, H_), 255); d = ImageDraw.Draw(img)

def caixa(x0, y0, x1, y1, u=10, so=12):
    def f(a, b, cc, e, col):
        d.rectangle([a + u, b, cc - u, e], fill=col); d.rectangle([a, b + u, cc, e - u], fill=col)
    if so: f(x0 + so, y0 + so, x1 + so, y1 + so, 0)
    f(x0, y0, x1, y1, 0); f(x0 + 6, y0 + 6, x1 - 6, y1 - 6, 255)

def centro(cx, y, t, f, esp=0):
    larg = sum(d.textlength(ch, font=f) + esp for ch in t) - esp; x = cx - larg / 2
    for ch in t: d.text((x, y), ch, font=f, fill=0); x += d.textlength(ch, font=f) + esp

# coração pixel 7x6 (1 = preenchido)
CORACAO = ["0110110", "1111111", "1111111", "0111110", "0011100", "0001000"]
def pixel_art(x, y, grade, esc, cheio):
    # cheio: todos os pixels; vazio: só a borda (pixel '1' com vizinho '0')
    h, w = len(grade), len(grade[0])
    def on(i, j): return 0 <= i < w and 0 <= j < h and grade[j][i] == '1'
    for j in range(h):
        for i in range(w):
            if not on(i, j): continue
            borda = not all(on(i + a_, j + b_) for a_, b_ in ((1,0),(-1,0),(0,1),(0,-1)))
            if cheio or borda:
                d.rectangle([x + i * esc, y + j * esc, x + i * esc + esc - 1, y + j * esc + esc - 1], fill=0)

# topo: emblema (livro com estrela) + logo oficial, data à direita
lg = Image.open(LOGO).convert('RGBA'); lg = lg.crop(lg.getbbox())
# sem o slogan: corta na primeira faixa vazia depois do nome
alfa = np.array(lg.split()[3]) > 0
linhas = alfa.any(axis=1)
i = 0
while i < len(linhas) and not linhas[i]: i += 1
fim_nome = None
for y in range(i, len(linhas)):
    if not linhas[y]:
        fim_nome = y; break
lg = lg.crop((0, 0, lg.width, fim_nome))
lw_ = 300; lh_ = int(lg.height * lw_ / lg.width); lg = lg.resize((lw_, lh_), Image.LANCZOS)
img.paste(lg.convert('L'), (64, 92), lg.split()[3])
def icone_sincronizar(x, y, t=40):
    # duas setas girando em círculo, em pixel grosso
    box = [x, y, x + t, y + t]
    d.arc(box, 200, 330, fill=0, width=6); d.arc(box, 20, 150, fill=0, width=6)
    # pontas de seta
    d.polygon([(x + t * 0.78, y + t * 0.02), (x + t * 0.98, y + t * 0.32), (x + t * 0.58, y + t * 0.36)], fill=0)
    d.polygon([(x + t * 0.22, y + t * 0.98), (x + t * 0.02, y + t * 0.68), (x + t * 0.42, y + t * 0.64)], fill=0)
txt = 'SINCRONIZADO EM 11/12/2026'
tw = d.textlength(txt, font=SILK7(26))
d.text((W_ - 64, 100), txt, font=SILK7(26), fill=0, anchor='ra')
icone_sincronizar(W_ - 64 - tw - 56, 90)
# balão
caixa(64, 232, W_ - 64, 384, u=8, so=10)
centro(W_ / 2 - 6, 262, 'LENDO HÁ 9 DIAS.', SILK7(44), 3)
centro(W_ / 2 - 6, 326, 'SÓ MAIS UMA PÁGINA.', SILK7(44), 3)
cx = 330
d.polygon([(cx - 24, 378), (cx + 22, 378), (cx - 2, 410)], fill=0)
d.polygon([(cx - 12, 378), (cx + 10, 378), (cx - 2, 398)], fill=255)

# pet grande
PET_Y = 500
img.paste(pet_img, ((W_ - pw_) // 2, PET_Y + (420 - ph_) // 2), pet_mask)
# nome do pet, centralizado abaixo da sombra
nome = 'SAPO LEITOR'; f_nome = SILK7(34)
larg = sum(d.textlength(ch, font=f_nome) + 6 for ch in nome) - 6; x = W_ / 2 - larg / 2
for ch in nome:
    d.text((x, PET_Y + 420 + 14), ch, font=f_nome, fill=0); x += d.textlength(ch, font=f_nome) + 6

# faixa do livro: título, progresso em blocos e %
caixa(64, 1110, W_ - 64, 1222, u=10, so=12)
d.text((100, 1126), 'NOITES BRANCAS', font=RUSSO(44), fill=0)
blocos, cheios = 16, 10
bx0, bw, by0, bh = 100, 30, 1180, 24
for i in range(blocos):
    d.rectangle([bx0 + i * (bw + 6), by0, bx0 + i * (bw + 6) + bw, by0 + bh], fill=0 if i < cheios else 255, outline=0, width=3)
d.text((W_ - 100, 1132), '62%', font=RUSSO(64), fill=0, anchor='ra')

# três painéis
xs = [(64, 430), (447, 817), (834, W_ - 64)]
for (a, b) in xs: caixa(a, 1250, b, 1500, u=10, so=12)
d.text((xs[0][0] + 30, 1276), 'HORAS', font=SILK7(30), fill=0)
d.text((xs[0][0] + 30, 1330), '14,5', font=RUSSO(96), fill=0)
d.text((xs[0][0] + 30, 1436), 'lidas', font=INTER(30), fill=0)
d.text((xs[1][0] + 30, 1276), 'DIAS', font=SILK7(30), fill=0)
d.text((xs[1][0] + 30, 1330), '9', font=RUSSO(96), fill=0)
d.text((xs[1][0] + 30, 1436), 'no livro', font=INTER(30), fill=0)
d.text((xs[2][0] + 30, 1276), 'SAÚDE', font=SILK7(30), fill=0)
for i in range(5):
    pixel_art(xs[2][0] + 30 + i * 62, 1340, CORACAO, 7, cheio=(i < 4))
d.text((xs[2][0] + 30, 1436), 'BEM', font=SILK7(30), fill=0)

# rodapé
centro(W_ / 2, 1566, 'Logado como: @rodrigo', INTER(32))
img.save(sys.argv[1]); print(img.size)
