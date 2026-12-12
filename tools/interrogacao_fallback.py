# Arte de fallback do pet: um "?" em pixel puro, no mesmo padrão do sapo v2 (grade 60 x 46, 10 px por ponto).
# Usada quando a tela de descanso não tem desenho para a espécie/fase (estilo silhueta desconhecida).
# Uso: python3 tools/interrogacao_fallback.py [arquivo_saida]   (padrão: assets/tela-descanso/pets/interrogacao.png)
import os, sys
import numpy as np
from PIL import Image

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sapo_v2_fases import Cv, XADD, GW, GH, Y, X, elipse, para_imagem

# "?" em 5 x 7 pontos, escala 2
GLIFO = [
    ".###.",
    "#...#",
    "....#",
    "...#.",
    "..#..",
    ".....",
    "..#..",
]
ESCALA = 2


def quadro():
    c = Cv()
    # silhueta arredondada, com trama xadrez e contorno contínuo
    corpo = elipse(30, 23, 21, 18)
    c.parte(corpo, trama=XADD)
    # "?" centralizado na silhueta, em preto, com traço de 2 pontos
    gw, gh = len(GLIFO[0]) * ESCALA, len(GLIFO) * ESCALA
    x0, y0 = 30 - gw // 2, 23 - gh // 2
    for j, linha in enumerate(GLIFO):
        for i, ch in enumerate(linha):
            if ch == "#":
                for dy in range(ESCALA):
                    for dx in range(ESCALA):
                        c.px(x0 + i * ESCALA + dx, y0 + j * ESCALA + dy, 0)
    return c.g


def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, "assets/tela-descanso/pets/interrogacao.png")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    para_imagem(quadro()).save(out)
    print(out, Image.open(out).size)


if __name__ == "__main__":
    main()
