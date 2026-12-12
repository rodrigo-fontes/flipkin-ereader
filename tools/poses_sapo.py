# Sete poses do sapo (v4 em grade 140, 420 px), uma tela por pose. Uso: python3 tools/poses_sapo.py <pasta>
import sys, os
sys.path.insert(0, __file__.rsplit('/', 1)[0])
from cena2 import Cena, LOGO
from pet_sapo import Esc
import numpy as np
from PIL import Image, ImageDraw, ImageFont

K = 1.4
def F(n, s): return ImageFont.truetype(f'/tmp/{n}.ttf', s)
SILK7 = lambda s: F('silkscreen-latin-700-normal', s)
SILK4 = lambda s: F('silkscreen-latin-400-normal', s)
RUSSO = lambda s: F('russo-one-latin-400-normal', s)
INTER = lambda s: F('inter-latin-600-normal', s)

def corpo_base(c, bracos_y=68, pernas=True):
    c.parte('chao', 0, c.elipse(50, 94, 40, 3), 3, sombra=False, contorno=False)
    if pernas:
        for x in (26, 74):
            c.parte('patas', 1, c.elipse(x, 82, 11, 8), 3)
            for dx in (-6, 0, 6): c.parte('patas', 2, c.elipse(x + dx, 88, 2.2, 2), 3, sombra=False)
    corpo = c.elipse(50, 58, 38, 32)
    c.parte('corpo', 3, corpo, 3, tex=lambda x, y: np.where((x > 60) & ((x + y) % 2 == 0), -1, 0))
    c.parte('papo', 4, c.elipse(50, 68, 24, 18), 5, sombra=False, dentro=corpo)
    c.parte('brilho', 6, c.arco([22, 28, 60, 60], 200, 260, 2), 6, sombra=False, dentro=corpo)
    for x in (14, 86):
        c.parte('bracos', 2, c.elipse(x, bracos_y, 6, 5), 3)
    for x in (26, 74):
        c.parte('bochecha', 11, c.elipse(x, 60, 4, 2.5), 4, sombra=False)
    return corpo

def olhos_abertos(c, pupila=(0, 0)):
    for x in (33, 67):
        c.parte('olhos', 7, c.elipse(x, 30, 13, 13), 5)
        c.parte('olhos', 8, c.elipse(x + 1 + pupila[0], 32 + pupila[1], 8, 8), 0)
        c.parte('olhos', 9, c.elipse(x - 2 + pupila[0], 28 + pupila[1], 3, 3), 6, sombra=False)

def oculos(c):
    c.parte('oculos', 10, c.arco([15, 12, 51, 48], 0, 360, 1), 1, sombra=False)
    c.parte('oculos', 10, c.arco([49, 12, 85, 48], 0, 360, 1), 1, sombra=False)
    c.parte('oculos', 10, c.linha([(47, 27), (53, 27)], 1), 1, sombra=False)

def boca_sorriso(c): c.parte('boca', 11, c.arco([38, 56, 62, 74], 15, 165, 3), 0, sombra=False)

def estagio_ovos(c):
    c.parte('agua', 0, c.ret(8, 84, 92, 90, 3), 2, sombra=False, contorno=False)
    for (x, y) in ((30, 66), (54, 60), (72, 72)):
        c.parte('ovo', 3, c.elipse(x, y, 13, 16), 6)
        c.parte('ovo', 4, c.elipse(x - 4, y - 6, 3, 4), 6, sombra=False)
        c.parte('ovo', 5, c.arco([x - 11, y - 14, x + 11, y + 14], 200, 300, 2), 0, sombra=False)

def estagio_girino(c):
    cauda = c.poli([(46, 46), (60, 40), (74, 34), (88, 28), (96, 34), (84, 44), (70, 52), (56, 58), (46, 60)])
    c.parte('cauda', 1, cauda, 4)
    c.parte('cauda', 2, c.linha([(50, 48), (72, 42), (88, 34)], 1), 2, sombra=False)
    c.parte('corpo', 3, c.elipse(38, 52, 17, 15), 3)
    c.parte('papo', 4, c.elipse(32, 56, 8, 6), 5, sombra=False)
    for x in (30, 44):
        c.parte('olhos', 5, c.elipse(x, 44, 5, 5), 6)
        c.parte('olhos', 6, c.elipse(x + 1, 45, 2.5, 2.5), 0, sombra=False)
    c.parte('boca', 7, c.arco([28, 56, 36, 60], 20, 160, 2), 0, sombra=False)

def estagio_pernas(c):
    c.parte('cauda', 1, c.poli([(50, 56), (66, 52), (80, 46), (90, 42), (92, 48), (80, 56), (64, 62), (52, 66)]), 4)
    c.parte('corpo', 3, c.elipse(40, 54, 15, 13), 3)
    for x in (30, 50):
        c.parte('perna', 2, c.ret(x - 3, 62, x + 3, 76, 3), 3)
        c.parte('perna', 2, c.elipse(x, 78, 6, 3), 3)
    for x in (32, 46):
        c.parte('olhos', 5, c.elipse(x, 46, 6, 6), 6)
        c.parte('olhos', 6, c.elipse(x + 1, 47, 3, 3), 0, sombra=False)
    c.parte('boca', 7, c.arco([32, 56, 44, 61], 25, 155, 2), 0, sombra=False)

def estagio_sapinho(c):
    c.parte('pes', 1, c.elipse(28, 80, 10, 6), 3); c.parte('pes', 1, c.elipse(72, 80, 10, 6), 3)
    corpo = c.elipse(50, 62, 24, 17)
    c.parte('corpo', 3, corpo, 3, tex=lambda x, y: np.where((x > 60) & ((x + y) % 2 == 0), -1, 0))
    c.parte('papo', 4, c.elipse(50, 68, 12, 9), 5, sombra=False, dentro=corpo)
    for x in (30, 70): c.parte('bracos', 2, c.elipse(x, 72, 4, 3), 3)
    for x in (36, 64):
        c.parte('olhos', 5, c.elipse(x, 46, 9, 9), 5)
        c.parte('olhos', 6, c.elipse(x + 1, 47, 5, 5), 0)
        c.parte('olhos', 7, c.elipse(x - 1, 44, 1.6, 1.6), 6, sombra=False)
    c.parte('boca', 8, c.arco([42, 66, 58, 72], 20, 160, 2), 0, sombra=False)

def pose(nome):
    c = Esc(K)
    if nome == 'ovos': estagio_ovos(c); return c
    if nome == 'girino': estagio_girino(c); return c
    if nome == 'pernas': estagio_pernas(c); return c
    if nome == 'sapinho': estagio_sapinho(c); return c
    if nome == 'parado':
        corpo_base(c); olhos_abertos(c); oculos(c); boca_sorriso(c)
    elif nome == 'dormindo':
        corpo_base(c)
        for x in (33, 67): c.parte('olhos', 7, c.arco([x - 8, 26, x + 8, 36], 200, 340, 2), 0, sombra=False)
        c.parte('boca', 11, c.arco([44, 64, 56, 70], 20, 160, 2), 0, sombra=False)
        cob = c.elipse(50, 84, 40, 16)
        c.parte('cobertor', 12, cob, 5)
        c.parte('cobertor', 13, c.linha([(14, 78), (86, 78)], 1), 3, sombra=False)
        for x in (26, 40, 54, 68): c.parte('cobertor', 13, c.ret(x, 84, x + 2, 86), 3, sombra=False)
        c.parte('cobertor', 14, c.arco([28, 68, 72, 90], 200, 340, 2), 3, sombra=False)
    elif nome == 'comer':
        corpo_base(c)
        # olhos fechados de satisfação
        for x in (33, 67): c.parte('olhos', 7, c.arco([x - 7, 34, x + 7, 46], 200, 340, 3), 0, sombra=False)
        for x in (24, 76): c.parte('bochecha', 12, c.elipse(x, 56, 6, 4), 4, sombra=False)
        # boca mastigando logo acima do pão (escura, aberta)
        c.parte('boca', 11, c.elipse(50, 56, 8, 3), 0, sombra=False)
        c.parte('dentes', 11, c.ret(44, 54, 56, 55, 0), 6, sombra=False)
        # braços ligados ao corpo, segurando o pão
        for (x0, y0, x1, y1) in ((20, 66, 30, 74), (80, 66, 70, 74)):
            c.parte('braco', 15, c.linha([(x0, y0), (x1, y1)], 5), 3, sombra=False)
        # pão: casca escura, miolo claro, mordida em forma de dentada
        mordida = c.poli([(70, 56), (78, 58), (74, 62), (80, 66), (74, 70), (80, 74), (70, 80)])
        pao = c.poli([(28, 62), (34, 56), (46, 54), (58, 54), (68, 58), (76, 62), (76, 80), (68, 86), (36, 86), (28, 80)])
        c.parte('pao', 13, pao, 2, fora=mordida)
        c.parte('miolo', 14, c.poli([(38, 66), (46, 63), (58, 63), (64, 68), (64, 78), (58, 80), (42, 80), (38, 76)]), 4, sombra=False, dentro=pao)
        for (x, y) in ((70, 60), (74, 68), (70, 78)): c.parte('dentada', 15, c.ret(x, y, x + 2, y + 2), 6, sombra=False)
        c.parte('pao', 14, c.linha([(36, 68), (50, 68)], 1), 2, sombra=False)
        c.parte('pao', 14, c.linha([(50, 76), (66, 74)], 1), 2, sombra=False)
        # mãos sobre o pão
        for (x, y) in ((28, 74), (76, 74)):
            c.parte('mao', 16, c.elipse(x, y, 6, 5), 3)
        # migalhas caindo do pão e da boca
        for (x, y) in ((22, 90), (36, 94), (50, 96), (64, 94), (80, 90), (58, 50), (38, 48)):
            c.parte('farelo', 17, c.ret(x, y, x + 3, y + 3), 1, sombra=False)
    elif nome == 'ler':
        corpo_base(c)
        olhos_abertos(c, pupila=(0, 3)); oculos(c)
        c.parte('livro', 15, c.poli([(24, 58), (50, 52), (50, 84), (24, 88)]), 6)
        c.parte('livro', 15, c.poli([(50, 52), (76, 58), (76, 88), (50, 84)]), 5)
        for y in (62, 68, 74):
            c.parte('livro', 16, c.linha([(29, y), (45, y - 1)], 1), 2, sombra=False)
            c.parte('livro', 16, c.linha([(55, y - 1), (71, y)], 1), 2, sombra=False)
        c.parte('boca', 11, c.arco([44, 50, 56, 58], 20, 160, 2), 0, sombra=False)
    elif nome == 'feliz':
        corpo_base(c, bracos_y=48)
        for x in (33, 67): c.parte('olhos', 7, c.arco([x - 9, 24, x + 9, 36], 180, 360, 3), 0, sombra=False)
        oculos(c)
        c.parte('boca', 11, c.arco([34, 56, 66, 78], 10, 170, 4), 0, sombra=False)
        for (x, y) in ((8, 14), (92, 16), (50, 4)):
            c.parte('estrela', 20, c.ret(x - 1, y - 4, x + 1, y + 4), 6, sombra=False)
            c.parte('estrela', 20, c.ret(x - 4, y - 1, x + 4, y + 1), 6, sombra=False)
    elif nome == 'triste':
        corpo_base(c)
        for x in (33, 67):
            c.parte('olhos', 7, c.elipse(x, 30, 13, 13), 5)
            c.parte('olhos', 8, c.elipse(x, 34, 7, 7), 0)
            c.parte('olhos', 9, c.elipse(x - 2, 31, 2.5, 2.5), 6, sombra=False)
            olho = c.elipse(x, 30, 13, 13)
            c.parte('olhos', 10, c.poli([(x - 14, 14), (x + 14, 14), (x + 14, 31), (x - 14, 27)]), 3, sombra=False, dentro=olho)
            c.parte('olhos', 11, c.linha([(x - 13, 27), (x + 13, 31)], 1), 0, sombra=False)
        oculos(c)
        c.parte('boca', 11, c.arco([40, 70, 60, 84], 200, 340, 3), 0, sombra=False)
        c.parte('lagrima', 12, c.elipse(22, 42, 3, 4), 6)
    elif nome == 'evoluir':
        corpo_base(c)
        for x in (33, 67): c.parte('olhos', 7, c.elipse(x, 30, 16, 16), 5); c.parte('olhos', 8, c.elipse(x + 1, 31, 9, 9), 0); c.parte('olhos', 9, c.elipse(x - 2, 27, 3.5, 3.5), 6, sombra=False)
        oculos(c); boca_sorriso(c)
        for (x, y) in ((6, 40), (94, 40), (50, 2), (14, 8), (86, 8)):
            c.parte('estrela', 20, c.ret(x - 1, y - 4, x + 1, y + 4), 6, sombra=False)
            c.parte('estrela', 20, c.ret(x - 4, y - 1, x + 4, y + 1), 6, sombra=False)
    return c

NOME_FASE = {'ovos': 'OVOS', 'girino': 'GIRINO', 'pernas': 'GIRINO COM PERNAS', 'sapinho': 'SAPINHO'}
LEGENDAS = {
    'ovos': ('AINDA ESTOU NO OVO.', 'SOLTE O LIVRO AQUI.'),
    'girino': ('SOU UM GIRINO!', 'LEIO DEVAGAR, NADANDO.'),
    'pernas': ('JÁ TENHO PERNAS!', 'QUASE SAINDO DA ÁGUA.'),
    'sapinho': ('SAPINHO NOVO.', 'PRÓXIMA PÁGINA?'),
    'parado': ('LENDO HÁ 9 DIAS.', 'SÓ MAIS UMA PÁGINA.'),
    'dormindo': ('ZZZ... SÓ MAIS UMA', 'PÁGINA E EU ACORDO.'),
    'comer': ('HORA DO LANCHE!', 'DEPOIS EU LEIO.'),
    'ler': ('CAPÍTULO TRÊS.', 'VAMOS JUNTOS?'),
    'feliz': ('9 DIAS SEGUIDOS!', 'VOCÊ É DEMAIS.'),
    'triste': ('FAZ 3 DIAS QUE', 'NÃO ABRIMOS O LIVRO.'),
    'evoluir': ('ESTOU CRESCENDO!', 'NOVA FASE DESBLOQUEADA.'),
}

def tela(nome, saida):
    c = pose(nome)
    pix, mask = c.render()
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
    lg = Image.open(LOGO).convert('RGBA'); lg = lg.crop(lg.getbbox())
    alfa = np.array(lg.split()[3]) > 0; linhas = alfa.any(axis=1)
    i = 0
    while i < len(linhas) and not linhas[i]: i += 1
    fim = next(y for y in range(i, len(linhas)) if not linhas[y])
    lg = lg.crop((0, 0, lg.width, fim)); lw_ = 300; lh_ = int(lg.height * lw_ / lg.width)
    lg = lg.resize((lw_, lh_), Image.LANCZOS); img.paste(lg.convert('L'), (64, 92), lg.split()[3])
    txt = 'SINCRONIZADO EM 11/12/2026'; tw = d.textlength(txt, font=SILK7(26))
    d.text((W_ - 64, 100), txt, font=SILK7(26), fill=0, anchor='ra')
    x0 = W_ - 64 - tw - 56; box = [x0, 90, x0 + 40, 130]
    d.arc(box, 200, 330, fill=0, width=6); d.arc(box, 20, 150, fill=0, width=6)
    d.polygon([(x0 + 31, 90 + 0.8), (x0 + 39, 90 + 13), (x0 + 23, 90 + 14)], fill=0)
    d.polygon([(x0 + 9, 90 + 39), (x0 + 1, 90 + 27), (x0 + 17, 90 + 26)], fill=0)
    l1, l2 = LEGENDAS[nome]
    caixa(64, 232, W_ - 64, 384, u=8, so=10)
    centro(W_ / 2 - 6, 262, l1, SILK7(44), 3); centro(W_ / 2 - 6, 326, l2, SILK7(44), 3)
    d.polygon([(330 - 24, 378), (330 + 22, 378), (330 - 2, 410)], fill=0)
    d.polygon([(330 - 12, 378), (330 + 10, 378), (330 - 2, 398)], fill=255)
    pw = pix.shape[0] * 3; PET_Y = 500
    img.paste(Image.fromarray(pix).resize((pw, pw), Image.NEAREST), ((W_ - pw) // 2, PET_Y),
              Image.fromarray((mask * 255).astype(np.uint8)).resize((pw, pw), Image.NEAREST))
    centro(W_ / 2, PET_Y + pw + 14, NOME_FASE.get(nome, 'SAPO LEITOR'), SILK7(34), 6)
    caixa(64, 1110, W_ - 64, 1222, u=10, so=12)
    d.text((100, 1126), 'NOITES BRANCAS', font=RUSSO(44), fill=0)
    for i in range(16):
        d.rectangle([100 + i * 36, 1180, 100 + i * 36 + 30, 1204], fill=0 if i < 10 else 255, outline=0, width=3)
    d.text((W_ - 100, 1132), '62%', font=RUSSO(64), fill=0, anchor='ra')
    xs = [(64, 430), (447, 817), (834, W_ - 64)]
    for (a, b) in xs: caixa(a, 1250, b, 1500, u=10, so=12)
    d.text((xs[0][0] + 30, 1276), 'HORAS', font=SILK7(30), fill=0)
    d.text((xs[0][0] + 30, 1330), '14,5', font=RUSSO(96), fill=0)
    d.text((xs[0][0] + 30, 1436), 'lidas', font=INTER(30), fill=0)
    d.text((xs[1][0] + 30, 1276), 'DIAS', font=SILK7(30), fill=0)
    d.text((xs[1][0] + 30, 1330), '9', font=RUSSO(96), fill=0)
    d.text((xs[1][0] + 30, 1436), 'no livro', font=INTER(30), fill=0)
    d.text((xs[2][0] + 30, 1276), 'SAÚDE', font=SILK7(30), fill=0)
    d.text((xs[2][0] + 30, 1436), 'BEM', font=SILK7(30), fill=0)
    for i in range(5):
        x = xs[2][0] + 30 + i * 62; g = ["0110110", "1111111", "1111111", "0111110", "0011100", "0001000"]
        for j, linha in enumerate(g):
            for ii, v in enumerate(linha):
                if v == '1' and (i < 4 or True):
                    on = i < 4
                    if on or (j in (0, 5) or ii in (0, 6) or g[j][ii] == '1' and (j == 0 or g[j-1][ii] == '0' or ii == 0 or g[j][ii-1] == '0' or ii == 6 or g[j][ii+1] == '0')):
                        d.rectangle([x + ii * 7, 1340 + j * 7, x + ii * 7 + 6, 1340 + j * 7 + 6], fill=0)
    centro(W_ / 2, 1566, 'Logado como: @rodrigo', INTER(32))
    img.save(saida)

if __name__ == '__main__':
    pasta = sys.argv[1]; os.makedirs(pasta, exist_ok=True)
    for nome in LEGENDAS:
        tela(nome, os.path.join(pasta, f'sapo-{nome}.png')); print(nome)
