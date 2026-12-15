# Protocolo de comunicação: o que o aparelho faz com a API do FlipKin

Status: comportamento do aparelho, alinhado ao contrato aprovado em 14/12/2026. Nenhum código de produção do servidor. Deriva de `docs/arquitetura.md` (seções 5 e 6), `docs/regras-de-sincronizacao.md` e `docs/pedidos-ao-flipkin.md`. Termos: glossário em `docs/projeto.md`.

## 0. Fonte única

O contrato da API do aparelho é o [`docs/especificacoes/api_aparelho.md`](https://github.com/rodrigo-fontes/flipkin/blob/main/docs/especificacoes/api_aparelho.md) do repositório `flipkin` (versão a partir do commit `554d27d4`). Ele define caminhos, métodos, cabeçalhos, campos, tipos, formato de resposta e de erro, códigos, limites, cota e exemplos. **Este arquivo não copia nada disso.** Quem precisar de um endpoint, campo, erro, limite ou exemplo lê o contrato; se o contrato mudar, só o código e os testes do aparelho mudam, não este texto.

Este arquivo guarda só o comportamento do aparelho: telas, tentativas, fila e cache. Em divergência, vale o contrato.

Marcas: `[decidido]` já está em documento aprovado pelo Rodrigo; `[proposta]` é desta especificação; `[aberto]` depende de decisão ou de prova no aparelho (seção 11). Referências ao contrato aparecem como `contrato 4.5` (seção 4.5 do contrato).

Princípios do lado do aparelho:

- O servidor é a autoridade para cota, hora, validade do código, bloqueio e revogação. O aparelho nunca decide sozinho nada disso.
- A pessoa vem do token, nunca do que o aparelho envia (contrato 3).
- O aparelho decide pelo campo `erro` da resposta, nunca pela `mensagem`; a mensagem não vai à tela (a interface tem os próprios textos).
- Resposta que não seja JSON de objeto, ou sem `erro` e sem `hora_servidor`, é falha de rede, nunca `token_invalido` (contrato 2.2).
- Campo desconhecido em resposta é ignorado; campo obrigatório ausente é falha de contrato e não apaga nada da fila.

## 1. Convenções do aparelho

### 1.1 Transporte

O adaptador `a_rede` e o transporte injetado cuidam de HTTPS (validação de certificado, nunca desligada), JSON, base e caminho, `Authorization` e `X-FK-Plugin` conforme o contrato 1. O núcleo só conhece rota relativa, corpo, token e aparelho. A versão do plugin fica num só lugar do código. O aparelho não envia o `aparelho_id` em cabeçalho: ele vai no corpo só onde o contrato manda (pareamento) e, no resto, vem do token.

### 1.2 Chave do livro

O aparelho calcula a `chave_livro` como o contrato 1.1 define: `k1:` mais o HMAC-SHA256 da impressão parcial do KOReader (`partial_md5_checksum`) com o `segredo_chave` da conta. Comportamento no aparelho:

- O `segredo_chave` chega uma vez na resposta `pareado` e é guardado em `credencial.json`, ao lado do token. A revogação do token **não** apaga o segredo (ele é da conta, contrato 3); só desfazer o vínculo com a conta o apaga. Sem segredo, o aparelho não captura progresso nem anotação (não há chave para gravar).
- Um livro aberto antes de a conta mudar mantém a chave com o segredo antigo; a fila de outra conta segue a regra da seção 3.1.
- Nunca vai nome nem caminho de arquivo. A chave só serve de chave de tabela local, nunca de nome de arquivo.
- O aparelho calcula o HMAC com a primitiva do KOReader (`ffi/sha2`); a disponibilidade é conferida na prova S1 (seção 11).

### 1.3 Identificadores

`aparelho_id` é gerado no aparelho no primeiro uso, no formato do contrato 1.1, guardado em `estado.json`; não muda ao desparear.

### 1.4 Idempotência e ids

- Todo registro da fila tem `id = <aparelho_id>-<seq>`, com `seq` crescente e nunca reutilizado. O `seq` é reservado em blocos de 50 (`seq_reservado` em `estado.json`, gravado antes de usar o bloco), e não a cada registro (`estrutura-dados-local.md` 6.4); depois de uma queda o aparelho retoma do maior valor conhecido mais 50, então os ids são crescentes, não contíguos. O cabeçalho da fila guarda o `seq_max` (`estrutura-dados-local.md` 5.2). `[proposta]`
- O `lote_id` é determinístico, derivado do primeiro registro: reenviar o mesmo lote repete o `lote_id` e os ids.
- Reenviar um `id` já aplicado volta `ja_aplicado` e não altera nada. É o caso que o aparelho precisa cobrir: a conexão cai depois de o servidor gravar e antes de o aparelho receber a confirmação.

### 1.5 Relógio

O relógio do Kindle pode estar errado (`arquitetura.md`, seção 10).

1. Em toda resposta o aparelho lê `hora_servidor` e calcula `desvio_s = hora_servidor - hora_local_no_meio_da_chamada`. Guarda o último desvio em `estado.json`.
2. Todo horário enviado já vai corrigido (`hora_local + desvio_s`). Antes do primeiro contato o aparelho grava a hora local e marca o registro com `relogio_incerto`, como o contrato 4.5 permite.
3. O servidor usa a própria hora para validade de código, intervalos e cota; o aparelho não decide nada disso pelo relógio local, exceto o limite local do código (seção 2.2).
4. Se o desvio passar de 300 s, o aparelho registra no log (só o número) e continua.

## 2. O que o aparelho chama, e quando

| Chamada (contrato) | Quando o aparelho a faz | Cota |
|---|---|---|
| Iniciar pareamento (4.1) | Ao abrir "Parear aparelho", com Wi-Fi ligado | não |
| Trocar o pedido por token (4.3) | Só quando a pessoa toca em "Já digitei" | não |
| Verificar e desparear (4.4) | Verificar: no início do botão "Sincronizar", se o último contato passou de 24 horas. Desparear: ao tocar em "Desparear", em melhor esforço | não |
| Lote (4.5) | No envio, depois das fichas | sim |
| Resumo e lista de vínculos (4.6) | Depois do lote, em toda sincronização; a lista só se o servidor pedir | não |
| Consulta de progresso (4.7) | Só no botão "Sincronizar" | não |
| Ficha de livro novo (4.8) | Antes do lote, na mesma sessão de Wi-Fi | não |
| Pet e PNG do pet (4.10) | Só quando a versão do pet mudou | não |

As ações do app (conferir, confirmar, listar e revogar aparelhos) não são do aparelho (contrato 4.3 e 4.9).

Agrupamentos do lado do aparelho `[proposta]`:

- A cota e a versão do pet vêm nas respostas do lote e da verificação; o aparelho não abre chamada extra para isso.
- O PNG do pet não vem embutido: o aparelho baixa o PNG só quando a versão mudou, para economizar dados e bateria.

### 2.2 Pareamento

Fluxo no aparelho (contrato 4.1 a 4.3; D5):

1. A pessoa abre "Parear aparelho". O aparelho liga o Wi-Fi (se precisar) e chama o início do pareamento. **Sem Wi-Fi não há código:** mostra "Sem conexão" e não chama nada. O código e o `segredo_espera` vêm do servidor; o aparelho só mostra o código ("Digite no app do FlipKin: Ajustes, Conectar aparelho") e nunca o gera.
2. O aparelho guarda código e `segredo_espera` em `estado.json` (estado AGUARDANDO_CODIGO), para sobreviver a um reinício do KOReader dentro do prazo. O `segredo_espera` nunca vai ao log nem à tela.
3. A pessoa digita o código no app (conferência e confirmação em duas etapas, contrato 4.2).
4. Ao tocar em "Já digitei", o aparelho chama a troca com o `segredo_espera`. Nada é consultado sozinho: sem toque, sem chamada. Se o Wi-Fi estiver desligado, o aparelho avisa e não chama.

Respostas da troca e transições:

| `situacao` | Transição do aparelho |
|---|---|
| `aguardando` | AGUARDANDO_CODIGO, sem mudança; "Ainda não apareceu no app" |
| `pareado` | AGUARDANDO_CODIGO -> PAREADO |
| `expirado` | -> EXPIRADO; novo código só por toque em "Parear aparelho" |
| `usado` | tratado como `expirado` |
| `bloqueado` | -> BLOQUEADO até o fim do bloqueio informado pelo servidor (`retry_em_s`) |

Regras:

- **Token e segredo só uma vez.** O aparelho grava `token` e `segredo_chave` em `credencial.json` por escrita atômica **antes** de mostrar "Pareado", e só então limpa código e `segredo_espera` do `estado.json`. Se a resposta se perder no caminho, não há como recuperá-la: o aparelho mostra "Não deu certo, gere um novo código" (D6 do contrato), e o app lista o aparelho para revogar.
- **`conta_ref`.** Toda resposta `pareado` traz a `conta_ref`; se faltar, é falha de contrato e o pareamento não conclui. O aparelho a compara com a da fila (seção 3.1). O mesmo vale para `token` ou `segredo_chave` ausentes ou malformados.
- **Prazo do código.** O servidor decide a validade (contrato 4.1). O aparelho aplica o mesmo prazo localmente, medido pelo relógio monotônico **e** pela hora local (vale o que passar primeiro, porque o monotônico pode não contar o sono e zera se o KOReader reiniciar; `framework-codigo.md` 5.6), e trata o código como expirado sem chamar o servidor. `[proposta]`
- **Troca de aparelho.** O servidor trata o mesmo `aparelho_id` e o segundo aparelho conforme o contrato (D13). O app mostra os avisos; o aparelho só reage ao `token_invalido` do aparelho antigo (seção 3).
- A pessoa pode usar o aparelho sem parear ("Ler sem conectar"); nesse caso não há captura (seção 1.2).

### 2.5 Envio em lote

- O aparelho monta o lote com os primeiros registros da fila, na ordem de criação, respeitando os limites de registros e de tamanho do contrato 4.5, e confere a cota local (seção 6.1). Se o corpo passar do limite, parte o lote ao meio e reenvia uma vez; um único registro grande demais é falha de contrato.
- **Todo registro, de qualquer tipo, leva `chave_livro`** (contrato 4.5); é a chave da ordem por livro na fila (`framework-codigo.md` 6.2) e do `retido` por livro. A citação acima do limite do contrato fica só no aparelho e nunca entra na fila `[decidido]`. Se a nota tem comentário, o registro `nota` vai sem a citação longa.
- Nada de nome de arquivo, caminho, título ou autor em registro (título e autor vão só na ficha e nos vínculos).
- **Como o aparelho age em cada situação por registro:**

| `situacao` | Ação do aparelho |
|---|---|
| `aplicado`, `ja_aplicado` | Grava o id em `fila_ack.json` e remove da fila |
| `retido` | Mantém na fila e pula o livro nos lotes seguintes da sessão; não é erro. Motivos: `livro_sem_ficha` (volta a ser enviado depois da ficha) e `cota_cheia` (para os envios do dia) |
| `rejeitado` | Remove da fila e registra só o código do motivo no log |

- **Registro inválido não derruba o lote** `[decidido]`. O lote inteiro só falha por erro de nível de pedido (seção 5).
- **Falta de ficha nunca é rejeição:** volta `retido`, para a nota não se perder (`framework-codigo.md` 6.2).
- **Queda de rede no meio:** o aparelho não sabe o que foi aplicado. Mantém tudo na fila e reenvia o mesmo lote; a idempotência por `id` garante que nada duplica.
- **Resposta com id alheio ou repetido** invalida a resposta inteira antes de gravar qualquer confirmação (falha de contrato; a fila fica intacta).
- **Posição para trás.** O aparelho envia a posição local mesmo menor que a do servidor; o servidor decide e o aparelho só fica sabendo pela consulta (seção 2.7).

### 2.6 Vínculos

- Em toda sincronização (automática e botão), depois do lote, o aparelho envia o resumo. O cálculo do `hash_vinculos` é exclusivo do aparelho, na forma do contrato 4.6 (a disponibilidade de SHA-256 no KOReader é conferida na prova S1). Se o servidor pedir a lista, o aparelho envia a lista completa.
- Resumo igual não gera gravação no servidor.
- O aparelho informa sempre o estado verdadeiro dos livros. "Ignorar aviso" fica só no app.

### 2.7 Puxar do app

Só no botão "Sincronizar" `[decidido]`; o envio automático nunca puxa. O aparelho pede as chaves em lotes do tamanho que o contrato 4.7 permite, dentro do orçamento da sessão. Como o aparelho age `[decidido]`:

- `conhecido: false`: livro sem ficha no servidor, sem erro. Entra no estado NOVO (seção 2.8). A consulta roda depois das fichas, então é caso raro (livro apagado do app).
- Sem pendência e posição do servidor maior que a local: aplica a posição e abre ali.
- `confirmacao_pendente: true`: **não aplica**. O livro abre na última posição local, o aparelho guarda `confirmacao_pendente` em `livros.json` e a pergunta fica no app até o próximo sincronismo (estado CONFIRMACAO_PENDENTE).
- Posição do servidor menor ou igual à local, sem pendência: nada a fazer; o próximo lote leva a local (vale a mais avançada).
- `total_paginas` nulo: o app usa o total da ficha.
- `apagados_30d`: só a contagem, nos Ajustes, sem restaurar no aparelho.

### 2.8 Livro novo

Para livro cuja chave o servidor não conhece (estado NOVO -> FICHA_PEDIDA). Só com Wi-Fi, dentro de uma sessão de rede já aberta; nunca liga o Wi-Fi sozinha.

**Quando é chamada (decisão B2, 12/12/2026):** nas duas origens, **antes** do lote, na mesma sessão.

- **Automático (descanso):** até **5 livros NOVO por sessão**, só os que têm registro na fila (livro aberto e sem anotação nem leitura nova não gasta chamada). O sexto em diante fica NOVO e entra na próxima sessão. Cada chamada respeita o orçamento da sessão (seção 5.3): se o prazo restante for menor que 30 s, para de pedir fichas e segue para o lote.
- **Botão "Sincronizar":** todos os livros NOVO, até 20 por toque `[proposta]`; o resto fica para o próximo toque.
- Por que antes do lote: com a ficha criada, o lote já entra sem `retido` e o progresso do livro novo chega ao app na primeira sessão. Sem isso, um livro novo só com registros `retido` deixaria a fila "sem dado enviável" e o alarme nunca armaria (`framework-codigo.md` 5.3).
- Os dados da ficha saem do `livros.json`, gravados quando o livro foi aberto; o aparelho **não** reabre o arquivo do livro em sessão automática, e o caminho do arquivo nunca é guardado.
- Se o servidor devolver `criada: false` (a chave já era conhecida, por exemplo o `livros.json` foi perdido), é o caso normal de idempotência: o aparelho só grava o `ficha_id`.
- O aparelho grava `ficha_id` em `livros.json` (FICHA_PEDIDA -> COM_FICHA). Os registros `retido` por esse livro voltam no próximo lote.
- Sem Wi-Fi: estado AGUARDANDO_FICHA; progresso e destaques ficam na fila pela `chave_livro` e seguem quando a ficha existir `[decidido]`.
- Livros acima do limite da sessão, ou cuja chamada de ficha falhou, ficam com os registros `retido`, e o aparelho os pula no lote seguinte para não travar os demais (`framework-codigo.md` 6.2).
- ISBN inválido: o servidor o grava como nulo e avisa (contrato 4.8); o aparelho ignora o aviso e não repete a chamada.

### 2.9 Pet

- O aparelho baixa o PNG quando a versão do pet informada nas respostas do lote ou da verificação difere da guardada em `descanso/meta.json`, usando o cache condicional do contrato 4.10. Tela de descanso sem sincronização mantém o último PNG.
- Valida antes de usar: assinatura PNG, cabeçalho de imagem com as dimensões e a profundidade do contrato, e o tamanho máximo do contrato. Se falhar, **descarta e mantém o PNG anterior**; sem anterior, usa `interrogacao.png` local. Grava em `.tmp`, `fsync`, `rename` (S4 e S5).
- O PNG é fora da cota.

## 3. Token e credenciais no aparelho

- Um token por aparelho, ligado à pessoa, escopo só da API do aparelho (contrato 3). Fase 1: um aparelho por pessoa; multi-aparelho é R2 em diante.
- Guarda: `credencial.json` (arquivo próprio, só com o token e o `segredo_chave`), escrita atômica, com `.bak` (`estrutura-dados-local.md` 8.3; decisão E7). **O token e o segredo nunca vão ao log, nunca vão à tela, nunca vão a mensagem de erro** (busca de strings proibidas, `arquitetura.md` seção 8). O prefixo `fkd_` permite checar isso por teste.
- Revogação: pela pessoa no app (ou por substituição de aparelho). A próxima chamada com o token revogado recebe `token_invalido`. O aparelho então:
  1. Entra em CONEXAO_PERDIDA.
  2. Mostra "Conexão perdida" e a tela de pareamento.
  3. **Preserva a fila inteira**, `livros.json` e o `segredo_chave`; apaga só o token.
  4. Depois de novo pareamento **da mesma conta** (mesma `conta_ref`), envia o que ficou (`regras-de-sincronizacao.md`). Se a conta for outra, nada é enviado: vale a regra da seção 3.1.
- Diferenciar `token_invalido` de erro de rede é obrigatório: só a resposta com `erro = token_invalido` (e o HTTP do contrato) revoga. Timeout, `5xx`, HTML e `403` do proxy não apagam o token.
- Os vínculos que o servidor apaga na revogação (contrato 3) voltam na próxima lista de vínculos, depois do novo pareamento.

### 3.1 Fila de outra conta (decisão B6, 12/12/2026) `[proposta]`

Problema: a fila guarda anotações de uma pessoa. Se outra conta parear no mesmo aparelho, a fila não pode ir para a conta nova.

- Cada fila tem dono: a `conta_ref` fica no cabeçalho de `fila.jsonl` (e não só em `estado.json`, que pode se perder). Fila sem dono (registros criados antes do primeiro pareamento) é adotada pela primeira conta que parear.
- Ao concluir um pareamento, o aparelho compara a `conta_ref` de `pareado` com a da fila. Igual ou fila sem dono: segue normal. **Diferente: nada é enviado** (fila, vínculos, fichas, consulta) até a pessoa decidir.
- **Decisão: descartar com confirmação.** O aparelho mostra quantos registros ficaram da conta antiga e pergunta se apaga. Só apagando, com toque explícito, a fila é descartada (log `fila_descartada n=<n>`, só a contagem) e o envio começa. A saída segura é "Agora não": o pareamento é desfeito (o aparelho avisa o desparear, para o servidor revogar o token recém-criado, e apaga o `segredo_chave` da conta nova) e a fila antiga continua intacta, para a pessoa parear de novo na conta antiga e enviar. O aparelho **não** guarda a fila antiga em arquivo paralelo: uma cópia de dados de outra pessoa parada no aparelho não tem quem a envie e ficaria como vazamento por USB.
- O que se perde ao descartar é só o que a conta antiga ainda não recebeu; o que o servidor confirmou já está lá.
- Ao descartar, `livros.json` perde `ficha_id`, posição sincronizada e pendências (pertencem à conta antiga); título, autor, ISBN e formato ficam (vêm do arquivo do livro), e os livros voltam a NOVO. As chaves de livro mudam com o novo `segredo_chave`, então o aparelho recalcula a chave ao abrir cada livro.
- Desparear voluntário: pergunta "Apagar também o que ainda não foi enviado (N registros)?", com "Não" como padrão. Sem apagar, a fila fica parada e vale a regra acima no próximo pareamento.

## 4. Ciclo de vida de uma sincronização

### 4.1 Automática (tela de descanso)

Gatilhos e intervalos: `regras-de-sincronizacao.md`. Resumo: espera de 30 minutos na tela de descanso, no máximo um envio por descanso, intervalo mínimo de 15 minutos, só se houver dado novo.

Sequência de chamadas, com os estados da seção 5 de `arquitetura.md` entre parênteses:

```
Aparelho                                         Servidor
   |  (ARMADO) alarme RTC dispara                   |
   |  (AVALIANDO) dado novo? 15 min? já enviou?     |
   |  (CONECTANDO) liga Wi-Fi, espera conectar      |
   |  (PEDINDO_FICHAS) até 5 livros NOVO com fila   |
   |-- ficha (cada um) ---------------------------->|
   |<-- ficha_id ------------------------------------|
   |  (ENVIANDO)                                    |
   |-- lote ----------------------------------------->|
   |<-- resultados por id, cota, versão do pet -----|
   |   (repete o lote enquanto houver fila e cota)  |
   |  (RESUMO_VINCULOS)                             |
   |-- resumo de vínculos ------------------------->|
   |<-- igual | mande --------------------------------|
   |-- lista de vínculos (só se "mande") ----------->|
   |-- PNG do pet (só se a versão mudou) ----------->|
   |<-- PNG ou 304 ----------------------------------|
   |  desliga o Wi-Fi                               |
   |  (OCIOSO) grava ultimo_envio_ts                |
```

Regras:

1. Pede a ficha dos livros NOVO que têm registro na fila (até 5, seção 2.8) e grava cada `ficha_id` em `livros.json`.
2. Monta o lote (seção 2.5), confere a cota local (seção 6.1) e envia.
3. Aplica o resultado: grava os ids `aplicado`, `ja_aplicado` e `rejeitado` em `fila_ack.json` por escrita atômica **antes** de enviar o próximo lote (ack por lote); mantém `retido`. A **compactação** da fila (reescrever sem os ids confirmados) roda **uma vez**, no fim do envio da sessão, e `montar_lote` ignora os ids que já estão no ack (`framework-codigo.md` 7.3; `estrutura-dados-local.md` 5.2).
4. Atualiza `desvio_s` e `ultimo_envio_ts` (hora corrigida).
5. Se o servidor responder `cota_diaria` (ou devolver `retido` por `cota_cheia`), para os envios, mantém a fila e segue para o resumo de vínculos (que não conta na cota).
6. O envio automático **não** consulta nem aplica posição vinda do app.

### 4.2 Botão "Sincronizar" (Ajustes)

Mesmo caminho (inclusive a ficha dos livros NOVO antes do lote, sem a exigência de ter registro na fila e com o limite de 20 por toque), com diferenças `[decidido]`: ignora a exigência de dado novo, e o intervalo mínimo de 15 minutos não bloqueia um toque explícito da pessoa (a espera de 15 minutos vale entre envios automáticos). Depois do resumo de vínculos, consulta o progresso de todas as chaves:

```
   |-- consulta de progresso (todas as chaves) ----->|
   |<-- posições, pendências, apagados_30d ----------|
   |  (PUXANDO) aplica posições; marca confirmações pendentes
   |  (OCIOSO ou CONFIRMACAO_PENDENTE)
```

Observação para o dev: `regras-de-sincronizacao.md` diz "intervalo mínimo de 15 minutos entre dois envios, qualquer que seja a origem". Esta especificação trata o botão como exceção explícita porque ele "envia na hora" (mesmo documento). Confirmar com o Rodrigo (seção 11, item 4); até lá, **implementar o botão sem a trava de 15 minutos** e deixar a trava num único ponto do código para mudar fácil.

### 4.3 Estados da pessoa na tela

O aparelho mostra mensagens curtas (textos da interface em `docs/telas-e-features.md`); o contrato só fornece o código do erro. Mapeamento principal: seção 5.2.

## 5. Erros, offline e timeout

### 5.1 Classes de falha

| Classe | Exemplos | Efeito |
|---|---|---|
| **Rede** | sem Wi-Fi, DNS falhou, conexão recusada, timeout, TLS falhou, resposta que não é JSON de objeto, `5xx` sem `erro` | Fila intacta; tenta no próximo gatilho |
| **Servidor temporário** | `indisponivel`, `muitas_requisicoes` com `retry_em_s` | Para a sessão; respeita `retry_em_s` |
| **Autenticação** | `token_invalido` | CONEXAO_PERDIDA; fila preservada |
| **Contrato** | `requisicao_invalida`, `campo_desconhecido`, `nao_encontrado`, `corpo_grande_demais`, `registro_invalido`, `versao_nao_suportada` | Não repete; log; aviso curto de "atualize o plugin" se `versao_nao_suportada` |
| **Cota** | `cota_diaria` | Para os envios do dia; fila intacta |
| **Pareamento** | `situacao` expirado, bloqueado (seção 2.2) | Estados da seção 2.2 |

### 5.2 Ação do aparelho por `erro`

Os códigos e quando o servidor os devolve estão no contrato 2.4. A ação do aparelho:

| `erro` | Ação do aparelho |
|---|---|
| `requisicao_invalida`, `campo_desconhecido` | Não repete; log; bug do plugin |
| `token_invalido` | CONEXAO_PERDIDA |
| `nao_encontrado` | Log |
| `lote_grande_demais` | Reduz o lote à metade e reenvia uma vez |
| `corpo_grande_demais`, `registro_invalido` | Não repete; log |
| `versao_nao_suportada` | Aviso "Atualize o plugin"; para de sincronizar |
| `cota_diaria` | Para os envios; mantém a fila |
| `muitas_requisicoes` | Espera `retry_em_s`, no máximo uma vez nesta sessão |
| `indisponivel` | Para a sessão; tenta no próximo gatilho |

### 5.3 Timeouts e novas tentativas

Valores iniciais `[proposta]`, a medir no Oasis (a medição de bateria, `medicao-e-logs.md`, só propõe mudança futura):

| Passo | Limite |
|---|---|
| Ligar o Wi-Fi e obter conexão | 20 s |
| Conectar ao servidor (TCP + TLS) | 10 s |
| Resposta de lote, vínculos, consulta e ficha | 30 s no total cada |
| Download do PNG do pet | 60 s no total |
| Orçamento de toda a sessão de Wi-Fi (envio automático) | 120 s |

Novas tentativas na mesma sessão, só para falha de rede e `indisponivel`:

- Até **2 novas tentativas**, com espera de 2 s e depois 6 s (mais um pequeno sorteio de até 1 s).
- Nunca para os erros de contrato, exceto `lote_grande_demais` (reduz o lote) e `muitas_requisicoes` (espera `retry_em_s`).
- Passando o orçamento da sessão, encerra: desliga o Wi-Fi, fila intacta.
- **Sem laço de repetição fora dos gatilhos** `[decidido]`: não existe gatilho por conexão ao Wi-Fi. A próxima tentativa só vem no próximo gatilho (descanso de 30 minutos ou botão). Em falha consecutiva, o gatilho automático espera o dobro do intervalo, até 4 horas, e volta ao normal no primeiro sucesso. `[proposta]`

### 5.4 Offline

- O aparelho **sempre lê e anota** sem rede (desde que pareado ao menos uma vez, seção 1.2). Tudo vai para a fila (`fila.jsonl`), com `id` já definido.
- Sem Wi-Fi no momento do envio: CONECTANDO -> OCIOSO, aviso curto, fila mantida (`arquitetura.md` seção 5).
- A fila só é apagada depois da confirmação por `id` do servidor `[decidido]`.
- **Teto da fila:** com aviso e nada descartado em silêncio (`arquitetura.md` seção 10). Valor adotado na estrutura local: 5000 registros ou 4 MB, o que vier primeiro (`estrutura-dados-local.md` 6.1). `[aberto]`
- Pareamento offline: abrir o pareamento sem Wi-Fi mostra "Sem conexão" e não gera código; "Já digitei" sem Wi-Fi -> SEM_WIFI; novo toque com Wi-Fi ligado.
- Disco cheio: aviso curto, sem perder texto; a fila para de aceitar só o registro que não coube.

### 5.5 Recuperação de queda de energia ou conexão no meio

- Fila acrescenta com `fsync`; linha final truncada é descartada na leitura (checksum curto por linha).
- Se o aparelho desligar depois do envio e antes de gravar o ack, no próximo envio os mesmos `id` voltam como `ja_aplicado`. Sem duplicação.
- Resposta perdida na troca do pareamento: ver 2.2 (token não recuperável; novo código).

## 6. Cota e limite de taxa

### 6.1 Cota por aparelho, por dia

Os valores, o que conta e o horário de reinício são do contrato (6, D8). No aparelho:

- O servidor é a autoridade. O aparelho também conta localmente (`contador_dia` em `estado.json`) só para não gastar Wi-Fi à toa; se o local discordar do servidor, **vale o do servidor**. O aparelho usa o `reinicia_em` informado, não calcula.
- Cota cheia: aviso curto ("Limite do dia"), fila intacta, envia de novo depois do reinício. Os vínculos continuam sendo enviados.

### 6.2 Aviso antes de estourar

Toda resposta de lote traz a cota. Acima de 80% o aparelho mostra aviso discreto nos Ajustes (não interrompe a leitura; sem pop-up durante a leitura).

### 6.3 Limite de taxa

O aparelho não repete em laço: ao receber `muitas_requisicoes`, espera o `retry_em_s` e reabilita o botão apenas depois ("Espere um pouco"). Os limites são do contrato (7).

## 7. Cenários

Os exemplos de requisição e resposta estão no contrato (4.1 a 4.10). Aqui, só o que o aparelho faz.

1. **Pareamento.** A pessoa abre "Parear aparelho" com Wi-Fi; o aparelho mostra o código recebido e guarda o `segredo_espera`. A pessoa digita no app e confere o nome. Ao tocar em "Já digitei": `aguardando` mostra "Ainda não apareceu no app" e segue em AGUARDANDO_CODIGO; `pareado` grava token e `segredo_chave` (atômico), calcula `desvio_s` pela `hora_servidor`, passa a PAREADO e mostra "Pareado". Passado o prazo: EXPIRADO, novo código só por toque.
2. **Envio automático.** A pessoa leu até certo ponto e deixou o aparelho em descanso por 30 minutos. O aparelho pede ficha dos livros novos, envia o lote, remove os ids confirmados da fila, grava `fila_ack.json`, atualiza `ultimo_envio_ts` e o contador do dia, vê a versão do pet diferente da de `descanso/meta.json`, baixa o PNG, valida, renomeia (atômico) e desliga o Wi-Fi. **Reenvio após queda:** o aparelho reenvia o mesmo lote; volta `ja_aplicado` e a cota não muda. Nada duplica.
3. **Botão "Sincronizar".** Depois do lote e dos vínculos, consulta todas as chaves. Posição do app mais avançada e sem pendência: aplica e abre ali; os Ajustes mostram a contagem de apagados. **Conflito:** o app responde pendência com a posição do aparelho; o aparelho não aplica nada, abre o livro na última posição local e termina em CONFIRMACAO_PENDENTE; a pergunta com os dois valores fica no app.
4. **Token revogado no meio do envio.** O aparelho apaga só o token, mostra "Conexão perdida", volta ao pareamento e mantém a fila e o segredo. Depois do novo código e da troca, o próximo envio manda a fila inteira.

## 8. Privacidade e logs

- No log do aparelho: só identificadores e contagens. Nunca título, autor, ISBN, nome do aparelho, nota, citação, nome de arquivo, `chave_livro`, `conta_ref`, `segredo_chave`, código, `segredo_espera` ou token (contrato 3; `medicao-e-logs.md`).
- Eventos de log do protocolo (aparelho): `lote_enviado n=<registros> bytes=<bytes>`, `lote_aplicado a=<n> ja=<n> rej=<n> ret=<n>`, `erro codigo=<erro> http=<status>`, `conexao_perdida`, `pareado`, `cota_cheia`, `desvio_s=<n>`.
- O corpo de uma requisição nunca é registrado, nem em erro.
- Dados de vínculo: só o que o contrato 4.6 lista.
- Distribuição pública do plugin depende do parecer 7 do advogado (`docs/parecer-advogado.md`).

## 9. Notas de implementação (plugin)

Para o dev. As provas S1 a S5 ainda não foram executadas no aparelho; o que depende dele está na seção 11.

- Camadas: o núcleo (`sync`, `pareamento`) não conhece HTTP. Ele devolve ações (`iniciar_pareamento`, `trocar_codigo`, envio de lote) e o executor chama o adaptador `a_rede`, que implementa o transporte com o HTTP do KOReader (`socket.http` / `ssl.https` com `ltn12`, timeouts do `socketutil`) e liga/desliga o Wi-Fi. O resultado volta como evento.
- O servidor falso (seção 10) implementa o contrato, para testar o núcleo fora do aparelho (`leitor/teste/servidor_progresso.py` cobre o lote; `plugin/spec/` cobre o pareamento e a fila).
- `chave_livro`: `adaptadores/a_reader.lua` calcula `k1:` com o HMAC injetado (`hmac_hex`); no KOReader é `ffi/sha2`, nos testes é o `spec/sha256.lua` em Lua puro. O vetor de teste é o mesmo do Go (`leitor/leitor_test.go`), calculado fora das duas linguagens.
- O alfabeto do código tem 27 símbolos; o aparelho **não** gera código de pareamento (vem do servidor). A amostragem com rejeição continua valendo para o `aparelho_id` (descarta todo byte maior ou igual a 243 e usa `byte % 27` nos demais; se os bytes acabarem, pede mais; nunca completa com valor fixo).
- JSON: inteiros sem ponto flutuante para `pos_bp`.
- A versão do plugin (`X-FK-Plugin`) fica em um só lugar do código.

## 10. Servidor falso e testes do contrato

O servidor falso deve reproduzir, no mínimo, os casos do contrato:

1. Pareamento: `aguardando`, `pareado` (com `segredo_chave`), `expirado`, `bloqueado`, `usado`; token entregue uma única vez.
2. Lote: `aplicado`, `ja_aplicado` (reenvio do mesmo lote), `retido`, `rejeitado`, lote que volta `lote_grande_demais`, resposta cortada no meio.
3. Posição: avanço, recuo com `confirmacao_pendente`, livro `conhecido: false`.
4. Vínculos: resumo `igual` e `mande`.
5. Cota: 80%, estouro no meio do lote, `cota_diaria`.
6. Erros: `token_invalido`, `versao_nao_suportada`, `indisponivel`, `muitas_requisicoes`, resposta HTML com 200 (portal de Wi-Fi), timeout.
7. Relógio: servidor com `hora_servidor` adiantada e atrasada em relação ao aparelho.

Testes de contrato mínimos:

- Reenviar o mesmo lote não altera a fila nem a cota.
- Token revogado preserva a fila inteira e o `segredo_chave`.
- Resposta não-JSON nunca revoga token nem apaga fila.
- Nenhuma requisição contém nome ou caminho de arquivo; nenhum log contém título, nota, citação, nome de arquivo, `fkd_` ou segredo.
- O lote nunca passa dos limites do contrato.
- Citação acima do limite do contrato nunca entra na fila.

## 11. Pendências e decisões abertas

1. **Prova S1:** confirmar que o KOReader do Oasis oferece cliente HTTPS com validação de certificado (cadeia de CA instalada), `ffi/sha2` com `hmac` e SHA-256, e gerador aleatório do sistema. Sem validação de certificado esta especificação não vale; nunca desligar a verificação.
2. **Prova S3:** tempo real para o Wi-Fi conectar após o alarme RTC decide os limites de 20 s e 120 s da seção 5.3.
3. **Teto da fila local** (5000 registros ou 4 MB) e política de aviso.
4. **Botão "Sincronizar" e o intervalo de 15 minutos:** `regras-de-sincronizacao.md` diz "qualquer que seja a origem" e também que o botão "envia na hora". Esta especificação libera o botão. Decisão do Rodrigo.
5. **Parecer 7 do advogado** pendente: não distribuir o plugin antes.
6. **Multi-aparelho (R2 em diante):** o aparelho já tem `aparelho_id`; a mudança prevista é a lista de aparelhos e a regra de conflito entre aparelhos.
7. **Ficha automática (B2):** limites de 5 por sessão automática e 20 por toque, e a chamada antes do lote, são propostas; medir o custo de TLS por chamada em S3.
8. **Captura sem pareamento:** como a `chave_livro` depende do `segredo_chave` da conta, o aparelho nunca pareado não captura progresso nem anotação (seção 1.2). Confirmar com o Rodrigo se isso é aceitável ou se deve haver fila provisória.
9. **Cálculo do HMAC:** o contrato diz "sobre a impressão parcial". O aparelho usa o texto hexadecimal minúsculo de 32 caracteres como mensagem (e não os 16 bytes). Confirmar com o `flipkin` que o servidor e a #1682 usam o mesmo.

## 12. Histórico

- 12/12/2026: versão inicial, derivada de `arquitetura.md`, `decisoes-api.md`, `regras-de-sincronizacao.md` e `pedidos-ao-flipkin.md`.
- 12/12/2026: revisão. Ficha automática antes do lote (B2); fila de outra conta descartada com confirmação e `conta_ref` (B6); `livro_sem_ficha` sempre `retido`; `chave_livro` em todo registro; alfabeto do código tem 27 símbolos; token em `credencial.json`; `seq` por bloco; ack por lote e compactação no fim; `lote_id` determinístico; teto de fila de 4 MB.
- 15/12/2026: alinhado ao contrato da API do aparelho (`flipkin`, `docs/especificacoes/api_aparelho.md`, commit `554d27d4`). Endpoint, campo, erro, limite e exemplo saem deste arquivo e passam a ser só referência ao contrato. Ficam: comportamento do aparelho, `chave_livro` k1 com `segredo_chave`, pareamento com código do servidor (D5).
