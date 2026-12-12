# Arte de fallback do pet: um "?" e o nome "Mistério", em pixel puro, fundo branco, sem círculo.
# Grade 60 x 46, 10 px por ponto, como o sapo v2. Usada quando a espécie ou fase não tem desenho.
# Uso: python3 tools/interrogacao_fallback.py [arquivo_saida]   (padrão: assets/tela-descanso/pets/interrogacao.png)
import os, sys
import numpy as np
from PIL import Image

GW, GH, D = 60, 46, 10

# "?" em 5 x 7 pontos
INTERROGACAO = [
    ".###.",
    "#...#",
    "....#",
    "...#.",
    "..#..",
    ".....",
    "..#..",
]
ESCALA_INTERROG = 3

# Fonte pixel para "Mistério" (7 linhas; x-height nas linhas 2 a 6)
FONTE = {
    "M": ["#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"],
    "i": ["#", ".", "#", "#", "#", "#", "#"],
    "s": ["....", "....", ".##.", "#...", ".##.", "...#", "##.."],
    "t": [".#.", ".#.", "###", ".#.", ".#.", ".#.", "..#"],
    "é": ["....", "....", ".##.", "#..#", "####", "#...", ".##."],
    "r": ["...", "...", "##.", "#.#", "#..", "#..", "#.."],
    "o": ["....", "....", ".##.", "#..#", "#..#", "#..#", ".##."],
}
NOME = "Mistério"
ESPACO = 2  # pontos entre letras


def desenha_texto(g, texto, x0, y0):
    x = x0
    for letra in texto:
        glifo = FONTE[letra]
        largura = max(len(linha) for linha in glifo)
        for j, linha in enumerate(glifo):
            for i, ch in enumerate(linha):
                if ch == "#":
                    g[y0 + j, x + i] = 0
        x += largura + ESPACO


def quadro():
    g = np.full((GH, GW), 255, np.uint8)  # fundo branco

    # "?" centralizado no topo
    gw = len(INTERROGACAO[0]) * ESCALA_INTERROG
    gh = len(INTERROGACAO) * ESCALA_INTERROG
    x0 = (GW - gw) // 2
    y0 = 6
    for j, linha in enumerate(INTERROGACAO):
        for i, ch in enumerate(linha):
            if ch == "#":
                g[y0 + j * ESCALA_INTERROG:y0 + (j + 1) * ESCALA_INTERROG,
                  x0 + i * ESCALA_INTERROG:x0 + (i + 1) * ESCALA_INTERROG] = 0

    # nome centralizado embaixo
    largura_nome = sum(max(len(l) for l in FONTE[c]) for c in NOME) + ESPACO * (len(NOME) - 1)
    desenha_texto(g, NOME, (GW - largura_nome) // 2, 33)
    return g


def para_imagem(g):
    return Image.fromarray(g).resize((GW * D, GH * D), Image.NEAREST)


def main():
    raiz = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(raiz, "assets/tela-descanso/pets/interrogacao.png")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    para_imagem(quadro()).save(out)
    print(out, Image.open(out).size)


if __name__ == "__main__":
    main()
