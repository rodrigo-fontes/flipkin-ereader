# Decisões sobre a API (11/12/2026, atualizado em 12/12/2026)

Separação decidida pelo Rodrigo em 11/12/2026. Atualizada em 12/12/2026 com o pareamento e os vínculos, decididos pelo Rodrigo. Termos: ver o glossário em `docs/projeto.md`.

"R0" e "R1" também nomeiam faixas de arte dos pets do eReader. Essas faixas são separadas das releases do produto FlipKin (R0 Beta, R1 Lançamento aberto, em `docs/PRODUTO.md` do repositório `flipkin`). Neste documento, "R1 do produto" é a release; os pets são a "faixa R1 do eReader".

## 1. API de integração do aparelho (R1 do produto)

- Uso: só o FlipKin Wing e o plugin do KOReader (#1511) se conectam por ela.
- Sem cobrança.
- Autenticação (decidido pelo Rodrigo em 12/12/2026): pareamento por código de 8 caracteres (maiúsculas e números; alfabeto: A C D E F G H J K M N P Q R T U W X Y e 2 3 4 5 6 7 8 9 (sem 0, O, 1, I, L, S, Z, B, V)), validade de 10 minutos. Atualizado em 14/12/2026 (contrato da API do aparelho, D5): o servidor gera o código e o devolve ao aparelho com um segredo de espera; o aparelho o mostra e a pessoa o digita no app do FlipKin, na tela "Conectar aparelho". O aparelho troca o pedido (pelo segredo de espera) por um token próprio, revogável no app.
- Código expirado, tentativas e token revogado: ver `docs/regras-de-sincronizacao.md` (seção Pareamento e token).
- Escopo: somente a própria pessoa. Nenhum dado de outra pessoa.
- Limite técnico de envio: o mesmo de sincronização, 2 MB e 1000 registros por aparelho por dia. O envio dos vínculos (resumo com hash em cada sincronização, lista completa só quando o resumo muda) fica fora desse limite.
- Dados dos vínculos: só título, autor, ISBN e formato do EPUB, nome do aparelho, estado e data da última sincronização. O nome do arquivo não vai ao app.
- Multi-aparelho (mais de um aparelho por pessoa): futuro, R2 em diante. Não é requisito da R1 do produto.

## 2. API paga de automação pessoal (R4)

- Continua como está na Issue #1505: webhook de eventos primeiro, API de leitura depois.
- Preço, limites e cobrança: `comercial`, com decisão do Rodrigo. Hoje não há valor.
- Menores de 18 anos: fora, com revisão na R4.

## Pendências de outras Issues (no `flipkin`, só para o Rodrigo ou o gerente)

- #1505: o título ainda diz "R1" (release do produto) e a Issue tem um comentário de movimentação para R1 do produto, que ficou desatualizado. Precisa voltar para R4.
- #1514: continua aberta com o registro da decisão antiga na R1 do produto. Deve ser fechada ou reescrita conforme esta separação.
- #1511: diz que o plugin envia pela API da R2. A API de integração é da R1 do produto, então a Issue deve passar a dizer "API de integração (R1 do produto)". Só o multi-aparelho fica para a R2 em diante.
