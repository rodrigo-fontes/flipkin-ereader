# Proposta em pixel no estilo do app (pontos em grade, olhos e boca como camadas), sapo leitor com livro.
# Uso: python3 tools/proposta_pixel_sapo.py <saida.png>  (gera o sapo e a tela inteira)
import sys, os, math
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from PIL import Image, ImageDraw

GW, GH = 40, 26          # grade de pontos do sapo
D = 12                   # tamanho de cada ponto na tela
cx, cy = 19.5, 14.5

def dentro_elipse(x, y, rx, ry, ox=cx, oy=cy):
    return ((x - ox) / rx) ** 2 + ((y - oy) / ry) ** 2 <= 1.0

corpo = {(x, y) for y in range(GH) for x in range(GW) if dentro_elipse(x, y, 12.5, 9.5)}
borda = {p for p in corpo if any((p[0]+a, p[1]+b) not in corpo for a, b in ((1,0),(-1,0),(0,1),(0,-1)))}

pts = {}   # (x,y) -> 'k' preto, 'b' branco, 'c' trama cinza
for p in corpo: pts[p] = 'b'
for p in borda: pts[p] = 'k'
# trama: lado direito de baixo, padrão de quadriculado (sombra do e-ink)
for (x, y) in corpo:
    if x > 22 and y > 16 and (x + y) % 2 == 0 and (x, y) not in borda:
        pts[(x, y)] = 'c'

# olhos: anéis de 7 pontos, com pupila 2x2 no centro (olhos abertos do estado parado)
def olho(ox, oy):
    anel = [(0,1),(0,2),(0,3),(0,4),(0,5),(1,0),(1,6),(2,0),(2,6),(3,0),(3,6),(4,0),(4,6),(5,0),(5,6),(6,1),(6,2),(6,3),(6,4),(6,5)]
    for a, b in anel: pts[(ox + a, oy + b)] = 'k'
    for a in range(1, 6):
        for b in range(1, 6):
            pts.setdefault((ox + a, oy + b), 'b')
    for a, b in ((2,2),(3,2),(2,3),(3,3)): pts[(ox + a, oy + b)] = 'k'
olho(10, 2); olho(23, 2)

# boca: sorriso de 9 pontos, em degraus
for (x, y) in [(15,17),(16,18),(17,18),(18,19),(19,19),(20,19),(21,18),(22,18),(23,17)]:
    pts[(x, y)] = 'k'

# patas dianteiras e traseiras: pequenas elipses na base
for ox in (9, 30):
    for (x, y) in [(x, y) for y in range(20, 26) for x in range(ox - 3, ox + 4) if dentro_elipse(x, y, 3.5, 2.5, ox, 23)]:
        pts[(x, y)] = pts.get((x, y), 'b') if (x, y) not in pts else pts[(x, y)]
        pts[(x, y)] = 'k' if (x, y) not in pts or pts[(x, y)] == 'k' else pts[(x, y)]

# livro aberto do motor, desenhado como no app (4 linhas de 5 pontos), à direita do sapo
livro = ['##.##', '#.#.#', '#.#.#', '#####']
for j, l in enumerate(livro):
    for k, ch in enumerate(l):
        if ch == '#': pts[(35 + k, 17 + j)] = 'k'

W, H = (GW + 6) * D, GH * D
im = Image.new('L', (W, H), 255); d = ImageDraw.Draw(im)
tom = {'k': 0, 'b': 255, 'c': 150}
for (x, y), t in pts.items():
    if t == 'b': continue
    d.rectangle([x * D, y * D, x * D + D - 1, y * D + D - 1], fill=tom[t])
im.save(sys.argv[1] if len(sys.argv) > 1 else '/tmp/sapo_pixel.png')
print('pontos', len(pts), 'tela sapo', W, 'x', H)
