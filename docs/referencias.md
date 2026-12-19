# Referências

Projetos de referência para o FlipKin Reader. Servem para estudar ideias e arquitetura. Não são para copiar código, salvo parecer do `advogado` sobre a licença.

| Projeto | Para quê | Licença | Observação |
|---|---|---|---|
| `theusmaoliveiras/silverfish.koplugin` | Plugin de pet para o KOReader | GPL-3.0 | Referência para o plugin do KOReader (#1511) |
| `bookorbit/bookorbit` | Plataforma de biblioteca | AGPL-3.0 | Referência de biblioteca e de arquitetura |
| `cporcellijr.github.io/bookbridge` | Serviço de sincronização de progresso | MIT | Referência para a sincronização do modo offline |
| `getbookbrood.com` | App de celular anunciado pelo projeto silverfish | Não verificada | Só referência de produto; licença a conferir |
| [KOReader CREngine](https://github.com/koreader/koreader/blob/master/frontend/document/credocument.lua) | Composição de EPUB | GPL | Referência para quebras por idioma, espaços no justificado e linhas isoladas |
| [TeX hyph-utf8, português](https://github.com/hyphenation/tex-hyphen/blob/master/hyph-utf8/tex/generic/hyph-utf8/patterns/tex/hyph-pt.tex) | Dados de hifenização utilizados no Reader | BSD de 3 cláusulas | O [arquivo original incluído no leitor](../leitor/recursos/hyph-pt.tex) traz o copyright, os termos de redistribuição e o aviso de isenção |
| [TeX hyph-utf8, inglês e espanhol](https://github.com/hyphenation/tex-hyphen/tree/5684c0f51c0b81133db2efbe60a408b4155a3ff5/hyph-utf8/tex/generic/hyph-utf8/patterns/tex) | Padrões de hifenização por idioma do EPUB | Permissão de redistribuição de Gerard D. C. Kuiken para [inglês](../leitor/recursos/hyph-en-us.tex) e MIT/X11 para [espanhol](../leitor/recursos/hyph-es.tex) | O pacote ARM acompanha os arquivos com os avisos originais |

## Pontos para o `advogado`

- **GPL-3.0 e AGPL-3.0:** código desses projetos não entra num produto fechado sem cumprir a licença. Se o FlipKin for distribuído, o código derivado pode exigir publicação.
- **MIT:** permite reuso com aviso de copyright e da licença.
- **Ideia contra código:** estudar a ideia de um projeto não é copiar o código. Mesmo assim, a linha entre os dois precisa de revisão.

## Pontos para o Rodrigo

- A #1511 (plugin do KOReader, no `flipkin`) ainda não tem essa anotação de referência. Quem atualiza a Issue é o `flipkin`, por PR ou comentário, fora deste repositório.
- A #959 (destaques do Kindle, R1 do produto) segue aberta, e a #997 que a levou para a R1 do produto está fechada.
