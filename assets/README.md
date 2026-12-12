# Assets

- `tela-descanso/`: telas de descanso do aparelho.
  - `descanso-oasis-9.png`: arquivo histórico, 1680 × 1264 px (deitado), 8 bits em escala de cinza. A tela em pé do Kindle Oasis 9ª geração é 1264 × 1680 (medida em 11/12/2026); use esta medida em tudo que for novo. Pet de exemplo (espécie e fase vêm do app na versão final).
  - Orientação correta: o Oasis em pé é 1264 × 1680. As opções A a D foram geradas deitadas (1680 × 1264) por engano e ficam só como histórico.
  - `opcao-E-rica.png`, `opcao-F-traca-rica.png`, `opcao-G-sapo-na-cama.png`: estilo rico (contorno, sombreado em 4 tons com pontilhado, balão, faixa do livro, banner da marca). A G é a referência atual: cena do sapo dormindo numa caminha.
- `tela-descanso/pets/releases.json`: divisão das espécies por release. Releases em sequência: "R0" é o beta fechado (as 8 aprovadas: sapo, joaninha, água-viva, borboleta, mariposa, bicho-da-seda, besouro, vaga-lume); "R1" é o beta aberto (as 12 pendentes, que mostram o fallback "Mistério" até a arte ficar pronta); R2 e seguintes a definir. Atenção: essas faixas são do eReader e são separadas das releases do produto FlipKin (R0 Beta, R1 Lançamento aberto, em `docs/PRODUTO.md` do repositório `flipkin`). Os nomes não foram trocados. Campo `fallback`: arte de "?" usada quando a espécie ou fase não tem desenho (`pets/interrogacao.png`, gerada por `tools/interrogacao_fallback.py`).
- `tools/`: geradores em Python (`cena.py` é o motor; `cena_sapo_dormindo.py` é a cena do sapo). Fontes: Silkscreen, Russo One e Inter, convertidas de woff2 para ttf em /tmp.
