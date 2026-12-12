# Motor v2: pixel art "à mão": tons chapados (sem ruído de pontilhado), luz no canto superior esquerdo,
# faixa de sombra embaixo/à direita com meio-tom só na transição, realce branco, sombra projetada e contorno preto.
import math
import numpy as np
from PIL import Image, ImageDraw, ImageFont

W, H = 1264, 1680
TONS = np.array([0, 62, 118, 168, 212, 244, 255], np.uint8)   # 0 preto ... 6 branco
FONTES = '/tmp/'

def sh(a, dy, dx):
    h, w = a.shape; r = np.zeros_like(a)
    r[max(dy,0):h+min(dy,0), max(dx,0):w+min(dx,0)] = a[max(-dy,0):h+min(-dy,0), max(-dx,0):w+min(-dx,0)]
    return r

class Cena:
    def __init__(self, lw, lh): self.lw, self.lh, self.p = lw, lh, []
    def _m(self, fn):
        im = Image.new('L', (self.lw, self.lh), 0); fn(ImageDraw.Draw(im)); return np.array(im) > 127
    def elipse(self, cx, cy, rx, ry, ang=0.0):
        a = math.radians(ang); pts = []
        for k in range(160):
            t = 2*math.pi*k/160; x, y = rx*math.cos(t), ry*math.sin(t)
            pts.append((cx + x*math.cos(a) - y*math.sin(a), cy + x*math.sin(a) + y*math.cos(a)))
        return self._m(lambda d: d.polygon(pts, fill=255))
    def poli(self, pts): return self._m(lambda d: d.polygon(pts, fill=255))
    def ret(self, x0, y0, x1, y1, r=0): return self._m(lambda d: d.rounded_rectangle([x0, y0, x1, y1], radius=r, fill=255))
    def linha(self, pts, w=1): return self._m(lambda d: d.line(pts, fill=255, width=w))
    def arco(self, box, a0, a1, w=1): return self._m(lambda d: d.arc(box, a0, a1, fill=255, width=w))
    def parte(self, g, z, m, tom, sombra=True, dentro=None, tex=None, contorno=True, fora=None):
        if dentro is not None: m = m & dentro
        if fora is not None: m = m & ~fora
        self.p.append(dict(g=g, z=z, m=m, t=tom, s=sombra, tex=tex, c=contorno))

    def render(self):
        lh, lw = self.lh, self.lw
        ys, xs = np.mgrid[0:lh, 0:lw]
        tom = np.zeros((lh, lw), int); gid = np.zeros((lh, lw), int); gz = np.full((lh, lw), -1); gm = {}
        semc = np.zeros((lh, lw), bool); pre = np.zeros((lh, lw), bool)
        for p in sorted(self.p, key=lambda p: p['z']):
            m = p['m']; g = gm.setdefault(p['g'], len(gm) + 1)
            # sombra projetada sobre o que já estava pintado
            cast = (sh(m, 1, 2) | sh(m, 2, 3) | sh(m, 2, 1)) & ~m & pre & (gid != g) & p['s']
            tom[cast] = np.maximum(tom[cast] - 1, 1)
            t = np.full((lh, lw), p['t'], int)
            if p['tex'] is not None: t = t + p['tex'](xs, ys)
            if p['s'] and p['t'] > 0:
                r1 = m & ~sh(m, -2, -2)                      # faixa de sombra (baixo/direita)
                r2 = m & ~sh(m, -4, -4) & ((xs + ys) % 2 == 0)  # meio-tom na transição
                alto = m & ~sh(m, 1, 1)                      # realce (cima/esquerda)
                t = t - (r1 | r2).astype(int) + alto.astype(int)
            t = np.clip(t, 1 if p['t'] > 0 else 0, 6)
            tom[m] = t[m]; gid[m] = g; gz[m] = p['z']; pre |= m; semc[m] = not p['c']
        obj = gid > 0
        cont = np.zeros((lh, lw), bool); ext = np.zeros((lh, lw), bool)
        for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
            vg, vz = sh(gid, dy, dx), sh(gz, dy, dx)
            cont |= obj & (vg > 0) & (vg != gid) & (vz > gz)
            ext |= ~obj & (vg > 0) & ~sh(semc, dy, dx)
        pix = TONS[tom]; pix[~obj] = 255
        pix[cont & ~semc] = 0; pix[ext] = 0
        return pix, obj | ext

LOGO = '/home/claude/flipkin/docs/press-kit/imagens/logos/principal-preta.png'

def compor(cena, saida, livro, fala, nome, data, P, oy, cauda_x, extras=None, sombra_chao=None):
    pix, mascara = cena.render()
    img = Image.new('L', (W, H), 255); d = ImageDraw.Draw(img)
    F = lambda n, s: ImageFont.truetype(FONTES + n + '.ttf', s)
    s7 = lambda s: F('silkscreen-latin-700-normal', s)
    s4 = F('silkscreen-latin-400-normal', 30)
    def caixa(x0, y0, x1, y1, u=10, so=12):
        def f(a, b, c, e, col):
            d.rectangle([a+u, b, c-u, e], fill=col); d.rectangle([a, b+u, c, e-u], fill=col)
        if so: f(x0+so, y0+so, x1+so, y1+so, 0)
        f(x0, y0, x1, y1, 0); f(x0+u//2+2, y0+u//2+2, x1-u//2-2, y1-u//2-2, 255)
        f(x0+4, y0+4, x1-4, y1-4, 255) if False else None
    def centro(cx, y, txt, f, esp=0):
        larg = sum(d.textlength(c, font=f)+esp for c in txt) - esp; x = cx - larg/2
        for c in txt: d.text((x, y), c, font=f, fill=0); x += d.textlength(c, font=f)+esp
    caixa(150, 70, W-150, 150, so=0); centro(W/2, 94, livro, s4, 4)
    caixa(60, 190, W-80, 400, so=14)
    for i, l in enumerate(fala): centro(W/2-10, 238+i*78, l, s7(46), 5)
    cx = cauda_x
    d.polygon([(cx-26, 396), (cx+22, 396), (cx-2, 436)], fill=0); d.polygon([(cx-14, 396), (cx+10, 396), (cx-2, 420)], fill=255)
    pw, ph = int(cena.lw*P), int(cena.lh*P); ox = (W-pw)//2
    img.paste(Image.fromarray(pix).resize((pw, ph), Image.NEAREST), (ox, oy), Image.fromarray((mascara*255).astype(np.uint8)).resize((pw, ph), Image.NEAREST))
    if extras: extras(d, ox, oy, P)
    centro(W/2, oy+ph+28, nome, s7(44), 8)
    centro(W/2, oy+ph+86, data, F('inter-latin-600-normal', 32))
    caixa(30, 1440, W-40, 1650, so=0)
    lg = Image.open(LOGO).convert('RGBA')
    bb = lg.getbbox(); lg = lg.crop(bb)
    alvo_w = W - 300; alvo_h = int(lg.height * alvo_w / lg.width)
    if alvo_h > 150: alvo_h = 150; alvo_w = int(lg.width * alvo_h / lg.height)
    lg = lg.resize((alvo_w, alvo_h), Image.LANCZOS)
    fundo = Image.new('L', lg.size, 255); mask = lg.split()[3]
    gris = lg.convert('L')
    img.paste(gris, ((W - alvo_w) // 2, 1440 + (210 - alvo_h) // 2), mask)
    img.save(saida); return img.size
