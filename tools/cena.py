# Motor de cenas do FlipKin eReader: monta uma cena em pixel art a partir de partes (máscaras com tom base),
# sombreia com pontilhado em 4 tons de cinza, contorna e compõe a tela do Kindle Oasis 9 (1264 x 1680, em pé).
import math
import numpy as np
from PIL import Image, ImageDraw, ImageFont

W, H = 1264, 1680
FONTES = '/tmp/'
BAYER = np.array([[0,8,2,10],[12,4,14,6],[3,11,1,9],[15,7,13,5]]) / 16.0

class Cena:
    def __init__(self, lw, lh):
        self.lw, self.lh, self.partes = lw, lh, []
    def _m(self, fn):
        im = Image.new('L', (self.lw, self.lh), 0); fn(ImageDraw.Draw(im)); return np.array(im) > 127
    def elipse(self, cx, cy, rx, ry, ang=0.0, n=120):
        a = math.radians(ang); pts = []
        for k in range(n):
            t = 2 * math.pi * k / n; x, y = rx * math.cos(t), ry * math.sin(t)
            pts.append((cx + x * math.cos(a) - y * math.sin(a), cy + x * math.sin(a) + y * math.cos(a)))
        return self._m(lambda d: d.polygon(pts, fill=255))
    def poligono(self, pts): return self._m(lambda d: d.polygon(pts, fill=255))
    def retangulo(self, x0, y0, x1, y1, r=0): return self._m(lambda d: d.rounded_rectangle([x0, y0, x1, y1], radius=r, fill=255))
    def linha(self, pts, larg): return self._m(lambda d: d.line(pts, fill=255, width=larg, joint='curve'))
    def arco(self, box, a0, a1, larg): return self._m(lambda d: d.arc(box, a0, a1, fill=255, width=larg))
    def parte(self, grupo, z, m, tom, sombra=True, dentro=None):
        if dentro is not None: m = m & dentro
        self.partes.append(dict(g=grupo, z=z, m=m, tom=tom, sombra=sombra))

    def render(self):
        lw, lh = self.lw, self.lh
        gid = np.zeros((lh, lw), int); gz = np.zeros((lh, lw), int); tom = np.zeros((lh, lw)); grupos = {}
        ys, xs = np.mgrid[0:lh, 0:lw]
        luz = 1.0 - (xs / lw * 0.55 + ys / lh * 0.45)
        def prof(m, mx=12):
            p = np.zeros(m.shape); a = m.copy()
            for _ in range(mx):
                if not a.any(): break
                p += a; v = np.zeros_like(a)
                v[1:, :] |= ~a[:-1, :]; v[:-1, :] |= ~a[1:, :]; v[:, 1:] |= ~a[:, :-1]; v[:, :-1] |= ~a[:, 1:]
                a = a & ~v
            return p
        for p in sorted(self.partes, key=lambda p: p['z']):
            g = grupos.setdefault(p['g'], len(grupos) + 1); m = p['m']
            gid[m] = g; gz[m] = p['z']
            pf = prof(m) if p['sombra'] else np.full(m.shape, 6.0)
            base = p['tom'] + 0.30 * (0.5 * np.clip(pf / 9.0, 0, 1) + 0.5 * luz - 0.5) * (1 if p['sombra'] else 0.3)
            tom[m] = base[m]
        t = tom + (BAYER[ys % 4, xs % 4] - 0.5) * 0.30
        pix = np.array([55, 115, 175, 230])[np.clip((t * 4).astype(int), 0, 3)].astype(np.uint8)
        pix[tom > 0.955] = 255; pix[tom < 0.12] = 0
        obj = gid > 0; pix[~obj] = 255
        def sh(a, dy, dx):                       # deslocamento sem dar a volta pela borda
            r = np.zeros_like(a)
            r[max(dy,0):lh+min(dy,0), max(dx,0):lw+min(dx,0)] = a[max(-dy,0):lh+min(-dy,0), max(-dx,0):lw+min(-dx,0)]
            return r
        cont = np.zeros((lh, lw), bool)
        for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
            vz = sh(gz, dy, dx); vg = sh(gid, dy, dx)
            cont |= (vg != gid) & (vz > gz) & (vg > 0)
        cont2 = cont.copy()
        for dy, dx in ((1,0),(-1,0),(0,1),(0,-1)):
            cont2 |= sh(cont, dy, dx) & ~obj
        pix[cont2] = 0
        return pix, obj | cont2

def compor(cena, saida, livro, fala, nome, data, P, oy, cauda_x=None, extras=None):
    pix, mascara = cena.render()
    img = Image.new('L', (W, H), 255); d = ImageDraw.Draw(img)
    F = lambda n, s: ImageFont.truetype(FONTES + n + '.ttf', s)
    silk, silk4, russo, inter = F('silkscreen-latin-700-normal', 38), F('silkscreen-latin-400-normal', 30), F('russo-one-latin-400-normal', 150), F('inter-latin-600-normal', 34)
    def caixa(x0, y0, x1, y1, u=8, sombra=10):
        def f(ax, ay, bx, by, c):
            d.rectangle([ax + u, ay, bx - u, by], fill=c); d.rectangle([ax, ay + u, bx, by - u], fill=c)
        if sombra: f(x0 + sombra, y0 + sombra, x1 + sombra, y1 + sombra, 0)
        f(x0, y0, x1, y1, 0); f(x0 + u, y0 + u, x1 - u, y1 - u, 255)
    def centro(cx, y, txt, f, esp=0):
        larg = sum(d.textlength(c, font=f) + esp for c in txt) - esp; x = cx - larg / 2
        for c in txt:
            d.text((x, y), c, font=f, fill=0); x += d.textlength(c, font=f) + esp
    caixa(120, 70, W - 120, 160, sombra=0); centro(W / 2, 94, livro, silk4, 3)
    caixa(70, 200, W - 90, 400, u=10, sombra=12)
    for i, linha in enumerate(fala): centro(W / 2 - 10, 250 + i * 68, linha, silk, 4)
    cx = cauda_x if cauda_x else W // 2
    d.polygon([(cx - 30, 400), (cx + 20, 400), (cx, 440)], fill=0); d.polygon([(cx - 18, 400), (cx + 8, 400), (cx - 2, 420)], fill=255)
    pw, ph = int(cena.lw * P), int(cena.lh * P); ox = (W - pw) // 2
    d.ellipse([ox + pw * 0.06, oy + ph - 10, ox + pw * 0.94, oy + ph + 38], fill=210)
    d.ellipse([ox + pw * 0.16, oy + ph, ox + pw * 0.84, oy + ph + 28], fill=170)
    img.paste(Image.fromarray(pix).resize((pw, ph), Image.NEAREST), (ox, oy), Image.fromarray((mascara * 255).astype(np.uint8)).resize((pw, ph), Image.NEAREST))
    if extras: extras(d, ox, oy, P)
    centro(W / 2, 1330, nome, silk, 6)
    centro(W / 2, 1382, data, inter)
    caixa(40, 1450, W - 40, 1650, u=10, sombra=0); centro(W / 2, 1472, 'FLIPKIN', russo, 10)
    for i, c in enumerate([235, 180, 120, 60]):
        d.polygon([(250 + i * 190, 1622), (250 + i * 190 + 150, 1622), (250 + i * 190 + 138, 1636), (250 + i * 190 - 12, 1636)], fill=c)
    img.save(saida); return img.size
