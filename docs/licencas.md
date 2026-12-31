# Inventário de licenças do FlipKin Reader

Todos os avisos abaixo acompanham o pacote gerado por `leitor/empacotar.sh` (verificado por `leitor/licencas_pacote_test.go`).

## Bibliotecas e runtime Go

| Componente | Versão | Licença | Aviso no repositório | Destino no pacote |
|---|---|---|---|---|
| Go (runtime e biblioteca padrão) | Go 1.24+ (`go.mod`) | BSD-3-Clause | `leitor/licencas/go-bsd-3-clause.txt` | `licencas/go-bsd-3-clause.txt` |
| `golang.org/x/image` | `v0.25.0` | BSD-3-Clause | `leitor/licencas/golang-x-image-bsd-3-clause.txt` | `licencas/golang-x-image-bsd-3-clause.txt` |
| `golang.org/x/text` | `v0.23.0` | BSD-3-Clause | `leitor/licencas/golang-x-text-bsd-3-clause.txt` | `licencas/golang-x-text-bsd-3-clause.txt` |
| `github.com/tucats/pdf-viewer` | `v0.3.2` | MIT | `leitor/licencas/pdf-viewer.txt` | `licencas/pdf-viewer.txt` |
| Mozilla `pdf.js` (`src/core/ccitt.js` v4.4.168, `src/core/jpx.js` v3.11.174, `src/core/arithmetic_decoder.js`, `src/core/jbig2.js`) / Glyph & Cog (Xpdf) — porte em `tucats/pdf-viewer` (`internal/filter/ccitt.go`, `internal/jpx`, `internal/filter/jbig2mq.go`) | `https://github.com/mozilla/pdf.js` (`v4.4.168` / `v3.11.174`) | Apache-2.0 | `leitor/licencas/pdfjs-apache-2.0.txt` | `licencas/pdfjs-apache-2.0.txt` |

## Fontes de interface

| Família | Arquivos | Licença | Aviso no repositório | Destino no pacote |
|---|---|---|---|---|
| Inter | `Inter-Regular.ttf`, `Inter-SemiBold.ttf`, `Inter-Bold.ttf` | SIL OFL 1.1 | `leitor/recursos/OFL-inter.txt` | `licencas-fontes/OFL-inter.txt` |
| Silkscreen | `Silkscreen-Regular.ttf` | SIL OFL 1.1 | `leitor/recursos/OFL-silkscreen.txt` | `licencas-fontes/OFL-silkscreen.txt` |

## Fontes de leitura (8 famílias)

| Família | Arquivos em `leitor/recursos/fontes/` | Licença | Aviso no repositório | Destino no pacote |
|---|---|---|---|---|
| Atkinson Hyperlegible Next | `atkinsonhyperlegiblenext*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/atkinsonhyperlegiblenext.txt` | `licencas-fontes/atkinsonhyperlegiblenext.txt` |
| Bitter | `bitter*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/bitter.txt` | `licencas-fontes/bitter.txt` |
| Charis SIL | `charis-*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/charis.txt` | `licencas-fontes/charis.txt` |
| EB Garamond | `ebgaramond*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/ebgaramond.txt` | `licencas-fontes/ebgaramond.txt` |
| Lexend | `lexend*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/lexend.txt` | `licencas-fontes/lexend.txt` |
| Literata | `literata*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/literata.txt` | `licencas-fontes/literata.txt` |
| OpenDyslexic | `opendyslexic-*.otf` | SIL OFL 1.1 | `leitor/recursos/fontes/opendyslexic.txt` | `licencas-fontes/opendyslexic.txt` |
| Source Serif 4 | `sourceserif4*.ttf` | SIL OFL 1.1 | `leitor/recursos/fontes/sourceserif4.txt` | `licencas-fontes/sourceserif4.txt` |

## Fontes de substituição de PDF (`leitor/recursos/fontes/pdf/`)

| Família interna | Derivada de | Licença | Aviso no repositório | Destino no pacote |
|---|---|---|---|---|
| FlipKin PDF Serif | Charis SIL | SIL OFL 1.1 | `leitor/recursos/fontes/charis.txt` | `licencas-fontes/charis.txt` |
| FlipKin PDF Mono | Go Mono (Bigelow & Holmes Inc.) | BSD-3-Clause (Go fonts) | `leitor/licencas/go-mono.txt` | `licencas/go-mono.txt` |

## Hifenização

- `leitor/recursos/hyph-pt.tex`, `leitor/recursos/hyph-en-us.tex`, `leitor/recursos/hyph-es.tex` — copiados integralmente (com seus cabeçalhos de licença) para `licencas-hifenizacao/` pelo `leitor/empacotar.sh`.
