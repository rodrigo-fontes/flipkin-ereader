# Pedidos ao FlipKin (canal entre os dois gerentes)

Este arquivo é o canal entre o gerente do FlipKin Reader (este repositório) e o gerente do FlipKin (repositório `flipkin`).

Este arquivo registra os pedidos originais do Reader ao FlipKin. O texto de cada pedido preserva os critérios originais no histórico. O item **Resposta contratual** descreve a situação atual.
Aqui ficam todos os pedidos de mudança no app para atender ao aparelho. Contexto técnico: `docs/arquitetura.md` (seção 6) e `docs/decisoes-api.md`.

## Como usar

- **Este lado (eReader)** escreve e atualiza os pedidos (PED-nn), com critério de pronto. Não mexe no `flipkin`.
- **Lado FlipKin** responde na seção "Resposta do FlipKin" de cada pedido: estado, Issue, release e dúvidas. Cada pedido vira uma Issue no `flipkin`, e o número da Issue entra no campo "Issue".
- **Estados:** `novo`, `em análise`, `aceito`, `em andamento`, `pronto`, `recusado`, `bloqueado`.
- Pedido mudado depois de aceito ganha uma linha no histórico (fim do arquivo), nunca é reescrito em silêncio.
- Nomes de endpoint e de função são do FlipKin. Aqui só se descreve o comportamento.
- Escopo de toda chamada: só a própria pessoa. Nenhuma chamada recebe a pessoa do aparelho; ela vem do token.
- Release do produto: API de integração é R1 do produto (`docs/decisoes-api.md`). Multi-aparelho fica para a R2 em diante.

## Resumo

| ID | Pedido | Prioridade | Estado | Issue |
|---|---|---|---|---|
| PED-01 | Token de aparelho e revogação | Alta | novo | [#1557](https://github.com/rodrigo-fontes/flipkin/issues/1557) |
| PED-02 | Pareamento por código curto | Alta | novo | [#1557](https://github.com/rodrigo-fontes/flipkin/issues/1557) |
| PED-03 | Envio em lote idempotente | Alta | novo | [#1672](https://github.com/rodrigo-fontes/flipkin/issues/1672) |
| PED-04 | Posição mais avançada com confirmação de recuo | Alta | novo | [#1675](https://github.com/rodrigo-fontes/flipkin/issues/1675) |
| PED-05 | Notas e citações: edição, apagado de 30 dias, restauração | Média | novo | [#1678](https://github.com/rodrigo-fontes/flipkin/issues/1678) |
| PED-06 | Ficha privada a partir de EPUB e entrada na estante | Alta | novo | [#1673](https://github.com/rodrigo-fontes/flipkin/issues/1673) |
| PED-07 | Total de páginas por pessoa | Alta | novo | [#1674](https://github.com/rodrigo-fontes/flipkin/issues/1674) |
| PED-08 | Resumo e lista de vínculos | Média | novo | [#1557](https://github.com/rodrigo-fontes/flipkin/issues/1557) |
| PED-09 | Leitura de progresso e da estante para o aparelho | Média | novo | [#1676](https://github.com/rodrigo-fontes/flipkin/issues/1676) |
| PED-10 | Estado do pet com PNG pronto | Média | novo | [#1681](https://github.com/rodrigo-fontes/flipkin/issues/1681) |
| PED-11 | Contagem de apagados | Baixa | novo | [#1678](https://github.com/rodrigo-fontes/flipkin/issues/1678) |
| PED-12 | Telas do app: Conectar aparelho e rótulo na estante | Média | novo | [#1557](https://github.com/rodrigo-fontes/flipkin/issues/1557), [#1680](https://github.com/rodrigo-fontes/flipkin/issues/1680) |
| PED-13 | Limite diário e cota | Média | novo | [#1679](https://github.com/rodrigo-fontes/flipkin/issues/1679) |
| PED-14 | Hora do servidor nas respostas | Baixa | novo | [#1671](https://github.com/rodrigo-fontes/flipkin/issues/1671) |
| PED-15 | Identificador estável da conta no pareamento | Alta | novo | [#1671](https://github.com/rodrigo-fontes/flipkin/issues/1671) |

Os estados da tabela são o registro da abertura em 14/12/2026. Consulte a resposta contratual para saber a cobertura atual. O fluxo do primeiro EPUB depende do pareamento, de `conta_ref` e `hora_servidor`, da ficha e do lote. Para consultar o progresso no aparelho, depende também do total de páginas, da confirmação de recuo e da consulta manual. O teste transversal está na [#1682](https://github.com/rodrigo-fontes/flipkin/issues/1682).

## Pedidos e resposta contratual

As seções citadas remetem à [API do aparelho v1](https://github.com/rodrigo-fontes/flipkin/blob/main/docs/especificacoes/api_aparelho.md). Uma resposta no contrato não comprova implementação no leitor em Go.

### PED-01 · Token de aparelho e revogação

- **Por quê:** hoje o `flipkin` não tem token de aparelho nem API de integração.
- **Pedido:** emitir um token por aparelho, ligado à pessoa, com escopo só da API de integração. Guardar só o hash. A pessoa pode revogar no app. Resposta "token inválido" distinguível de erro de rede.
- **Pronto quando:** token revogado no app faz a próxima chamada do aparelho voltar "token inválido"; o token nunca aparece em log nem em tela depois de emitido; nenhuma chamada aceita pessoa vinda do aparelho.
- **Resposta contratual (§3, 4.3, 4.4 e 4.9)**. Token, validação e revogação existem na API. A proteção do arquivo e a confirmação de revogação no Reader são acompanhadas em [#1905](https://github.com/rodrigo-fontes/flipkin/issues/1905).

### PED-02 · Pareamento por código curto

- **Fluxo decidido:** o aparelho gera e mostra um código de 8 caracteres; a pessoa o digita no app, na tela "Conectar aparelho"; o aparelho, quando a pessoa toca em "Já digitei", troca o código por token. Sem consulta automática.
- **Pedido:**
  1. Chamada para o aparelho registrar o código (com `aparelho_id` e nome do aparelho de até 20 caracteres).
  2. Chamada do app para confirmar o código digitado, na sessão da pessoa.
  3. Chamada do aparelho para trocar o código confirmado por token, entregue uma única vez; antes da confirmação, responde "aguardando".
- **Regras:** alfabeto `A C D E F G H J K M N P Q R T U W X Y 2 3 4 5 6 7 8 9`; validade de 10 minutos; guardar o código só como hash; 5 erros bloqueiam por 10 minutos (contados no servidor); o app aceita minúsculas, espaço e hífen, e colagem, em campo único; código usado ou expirado não pode ser reutilizado.
- **Pronto quando:** os estados aguardando, pareado, expirado, bloqueado e inválido são distinguíveis pelo aparelho; o token só sai uma vez.
- **Resposta contratual (§4.1 a 4.3)**. O servidor gera o código de oito caracteres. A validade de dez minutos começa na emissão. O app confere e confirma, e o Reader conclui a troca usando o segredo de espera.

### PED-03 · Envio em lote idempotente

- **Pedido:** receber lote de até 100 registros ou 256 KB, cada registro com id único (`aparelho_id` + contador), tipo (progresso, sessão, nota, citação, apagado), chave do livro (hash do arquivo) e campos. Devolver confirmação por id, itens rejeitados com motivo e a cota do dia.
- **Idempotência:** reenviar o mesmo id não duplica nada e devolve "já aplicado". Queda de conexão no meio do lote é o caso a cobrir.
- **Por dentro:** pode reaproveitar `app_registrar`/`bot_registrar`, `app_anotar`, `app_nota_editar`, `app_nota_apagar` e `app_citacao_apagar`. A lacuna é a idempotência por id, que hoje não existe.
- **Pronto quando:** teste de reenvio do mesmo lote não altera o estado; registro inválido é rejeitado sem derrubar o lote.
- **Resposta contratual (§4.5)**. O lote retorna um resultado por registro e aceita reenvio idempotente. O Go usa o lote para progresso.

### PED-04 · Posição mais avançada com confirmação de recuo

- **Decisão:** a sincronização é pela porcentagem. Vale a posição mais avançada. Se uma sincronização levaria a posição para trás, o app pede confirmação mostrando os dois valores, e a pessoa escolhe qual fica.
- **Pedido:** o servidor compara a posição recebida com a atual; se for maior, aplica; se for menor, guarda como "confirmação pendente" e não altera. O app mostra a pergunta. A resposta do aparelho informa que há confirmação pendente (PED-09).
- **Hoje:** `bot_registrar` e `app_registrar` aceitam porcentagem, mas não comparam nem pedem confirmação.
- **Pronto quando:** recuo nunca altera a posição sem confirmação; a confirmação pendente sobrevive até o aparelho sincronizar de novo.
- **Resposta contratual (§4.5, 4.7 e 5.1)**. A consulta retorna posição e confirmação pendente. A confirmação de recuo é feita no app.

### PED-05 · Notas e citações: edição, apagado de 30 dias, restauração

- **Regras** (`docs/regras-de-sincronizacao.md`): edição vence campo a campo; apagar vence e fica marcado por 30 dias; restaurar no app; citação acima de 280 caracteres fica só no aparelho; comentário da nota até 1000 caracteres.
- **Pedido:** aceitar notas e citações com código único criado no aparelho, edição por campo, marca de apagado de 30 dias com restauração no app. A lista "Apagados recentemente" fica no app.
- **Pronto quando:** apagar no aparelho e editar no app mantém o apagado; restaurar no app traz o registro de volta; depois de 30 dias a remoção é definitiva.
- **Resposta contratual (§4.5 e 5.2)**. O contrato de notas e citações existe. O leitor em Go ainda não cria nem sincroniza esses registros.

### PED-06 · Ficha privada a partir de EPUB e entrada na estante

- **Decisão:** livro sem ficha recebe ficha privada criada com os dados do EPUB e entra na estante da pessoa automaticamente.
- **Pedido:** receber hash do arquivo, título, autor, ISBN e formato. Procurar primeiro a edição no catálogo (ISBN-13, depois título e autor); se não existir, criar edição privada (`privada_de`). Incluir o livro na estante da pessoa. Idempotente pelo hash: repetir não cria segunda ficha. Devolver o id da ficha.
- **Atenção:** `app_criar_livro` exige páginas de 1 a 20000; o EPUB não traz páginas impressas (ver PED-07).
- **Pronto quando:** mesmo hash enviado duas vezes resulta em uma ficha e uma entrada na estante; ficha privada não aparece no catálogo comum.
- **Resposta contratual (§4.8)**. A atualização da [#2285](https://github.com/rodrigo-fontes/flipkin/issues/2285) separa ficha de presença na estante. A ficha é reconhecida ou criada uma vez por arquivo, e a pessoa decide no app se adiciona o livro. Uma ficha válida fora da estante permite prosseguir com o lote. Importar o EPUB para o Reader continua sendo uma operação por USB.

### PED-07 · Total de páginas por pessoa

- **Decisão:** a porcentagem é a referência. A página é só exibição, com total por pessoa. A ficha comum não muda.
- **Pedido:** campo por pessoa e livro (na estante, `livros_da_pessoa`) com o total de páginas de leitura, vazio por padrão. Quando vazio, o app usa o total da ficha. O aparelho envia o total ao vincular o EPUB (estimado pelo texto, marcado como estimado). O app converte a porcentagem em página com esse total.
- **Pronto quando:** mudar o total de uma pessoa não altera a ficha nem a de outra pessoa; o app exibe "página X de Y" derivada da porcentagem.
- **Observação:** pede migração. Migração com risco depende da aprovação do Rodrigo, conforme o protocolo do `flipkin`.
- **Resposta contratual (§4.5, 4.7 e 4.8)**. A posição sincronizada continua sendo percentual. A paginação da tela, a estimativa do EPUB e a contagem validada da edição cumprem papéis diferentes.

### PED-08 · Resumo e lista de vínculos

- **Decisão:** o aparelho informa o app de quais livros estão sincronizados nele. Em cada sincronização envia um resumo (hash e contagem); a lista completa só quando o resumo muda. Fora do limite diário.
- **Pedido:** receber o resumo e responder "igual" ou "mande a lista". Receber a lista com, por livro: título, autor, ISBN e formato lidos do EPUB, nome do aparelho, estado (`no aparelho`, `sem arquivo`, `revalidar`, `aguardando ficha`) e data da última sincronização. Nunca receber nome nem caminho do arquivo.
- **Pronto quando:** resumo igual não gera gravação; a lista completa substitui a anterior de forma atômica.
- **Resposta contratual (§4.6)**. A API confirma o resumo e recebe a lista quando o resumo muda. O app usa esse inventário no fluxo de vínculo.

### PED-09 · Leitura de progresso e da estante para o aparelho

- **Decisão:** o aparelho só puxa o progresso do app pelo botão "Sincronizar".
- **Pedido:** dado um conjunto de chaves de livro, devolver por livro a posição em porcentagem, o total de páginas da pessoa e se há confirmação pendente (PED-04). Leitura da estante com o estado de cada livro, para os rótulos.
- **Pronto quando:** livro sem vínculo volta como desconhecido, sem erro; nenhum dado de outra pessoa é devolvido.
- **Resposta contratual (§4.7 e 5.3)**. O Reader pede posições pela sincronização manual. A interface do app apresenta os vínculos do inventário.

### PED-10 · Estado do pet com PNG pronto

- **Decisão:** o servidor entrega o PNG pronto; o aparelho só guarda e mostra.
- **Pedido:** devolver espécie, fase, nome do pet, data do estado e o PNG da tela de descanso em 8 bits cinza, 1264 × 1680 em pé, com nome e data já desenhados (texto de pelo menos 28 px, fundo liso). Espécie ou fase sem arte devolve o fallback "Mistério". Pode vir embutido na resposta do envio.
- **Arte disponível:** pets em `assets/tela-descanso/pets/` deste repositório. Faixa R0 do eReader (8 espécies aprovadas): sapo, joaninha, água-viva, borboleta, mariposa, bicho-da-seda, besouro, vaga-lume. A faixa R1 acrescenta 12 espécies com arte de descanso aprovada em todas as fases. Estas faixas são do eReader, separadas das releases do produto.
- **Atenção:** os sprites são 600 × 460 em modo `LA` (com transparência); a composição para a tela cheia (ampliação inteira sobre fundo branco) precisa de um passo próprio.
- **Pronto quando:** o PNG tem o tamanho e o modo exatos; espécie sem arte nunca devolve erro.
- **Resposta contratual (§4.10)**. O estado do pet e o download do PNG têm rotas distintas. O Reader usa cache e compõe o descanso com os dados disponíveis.

### PED-11 · Contagem de apagados

- **Pedido:** devolver o número de notas e citações apagadas nos últimos 30 dias, para o aparelho mostrar só a contagem.
- **Resposta contratual (§4.7)**. A consulta prevê a contagem de apagados. O Go não oferece gerenciamento de apagados.

### PED-12 · Telas do app

- **"Conectar aparelho"** (Ajustes do app): campo único para o código; aceita minúsculas, espaço, hífen e colagem; mostra os estados inválido, expirado e bloqueado; lista de aparelhos pareados com revogação.
- **Rótulo na estante:** cada livro mostra se está no aparelho, sem arquivo, aguardando ficha ou em revalidação. Tocar abre uma caixa de detalhe: com arquivo (nome do aparelho, formato, título, autor, ISBN, estado, última sincronização); sem vínculo (instrução de como vincular); sem arquivo ("Ignorar aviso").
- **"Ignorar aviso"** só esconde o aviso no app. Fica escondido até o estado mudar (vincular de novo, ou o arquivo reaparecer e sair de novo). Não apaga vínculo, progresso nem fila. O aparelho segue informando o estado verdadeiro.
- **Confirmação de recuo** (PED-04): pergunta com os dois valores.
- **Apagados recentemente** com restaurar (PED-05).
- **Pronto quando:** cada tela tem os estados vazio, carregando, sem conexão e erro, e passa pelo `ux`. Regras do `flipkin` valem (textos em pt, en e es).
- **Resposta contratual (§4.9 e 5)**. O app tem pareamento, gerenciamento de aparelhos e vínculos de livros na Biblioteca. O nome da entrada em Ajustes é Parear FlipKin Reader.

### PED-13 · Limite diário e cota

- **Pedido:** limite de 2 MB e 1000 registros por dia por aparelho, devolvendo a cota usada e quando reinicia. O servidor é a autoridade. O envio de vínculos fica fora do limite.
- **Pendência:** o valor será revisado com o `comercial` antes do lançamento aberto.
- **Resposta contratual (§6)**. A API aplica a cota do lote e comunica os limites. O envio do inventário usa rotas próprias.

### PED-14 · Hora do servidor nas respostas

- **Por quê:** o relógio do Kindle pode estar errado, e a validade do código, os intervalos e "edição mais recente vence" dependem dele.
- **Pedido:** toda resposta da API de integração traz a hora do servidor, para o aparelho medir o desvio.
- **Resposta contratual (§2.3)**. O contrato define `hora_servidor`. A implementação de cada cliente deve tratar a incerteza de relógio separadamente.

### PED-15 · Identificador estável da conta no pareamento

- **Por quê:** o aparelho compara o identificador da conta pareada com o dono da fila antes de enviar dados ou pedir confirmação de descarte (B6).
- **Pedido:** incluir `conta_ref` (string opaca e estável por conta) na resposta de `/pareamento/confirmar` e disponibilizá-lo ao aparelho em `/pareamento/trocar`, que é a chamada que retorna `pareado` no protocolo aprovado.
- **Pronto quando:** toda resposta `pareado` retorna `conta_ref`.
- **Resposta contratual (§4.2 e 4.3)**. A API retorna `conta_ref` estável. O Reader guarda a fila por conta e impede seu envio por outra conta.

## Perguntas ao gerente do FlipKin

1. Já existe alguma API ou autenticação por token que possa ser reaproveitada? O que o `flipkin` tem hoje é `app_registrar` e `bot_registrar` (leitura) e o vínculo do Telegram.
2. O PED-07 e o PED-04 pedem migração. Alguma das duas é `-- RISCO:`? Nesse caso, quem leva ao Rodrigo?
3. O teto de tamanho de `docs/PRODUTO.md` (Issue #1514) ainda bloqueia a entrada desses itens? Como ficam #1505, #1511 e #1514 depois da separação R1 e R4 descrita em `docs/decisoes-api.md`?
4. Em qual release do produto entra cada pedido? A API de integração é R1 do produto; o restante depende da sua resposta.

## Histórico

- 12/12/2026: arquivo criado pelo gerente do eReader. Todos os pedidos em `novo`. Nenhuma Issue aberta.
