# Estrutura de dados locais do plugin (aparelho)

Registro técnico do armazenamento do plugin de referência em Lua (12/12/2026).

Marcas (as mesmas do protocolo): `[herdado]` já está em documento aprovado e este texto só detalha; `[proposta]` é desta especificação e precisa de aceite; `[aberto]` depende de prova no aparelho (S1 a S5) ou de decisão de outra pessoa (seção 11).

## 1. Resumo da decisão

| Tema | Decisão |
|---|---|
| Pasta raiz | `<dataDir>/flipkin/`, onde `<dataDir>` vem da API do KOReader (`DataStorage:getDataDir()`), nunca de caminho fixo no código. No Oasis tende a ser `/mnt/us/koreader/flipkin/`. Dentro da pasta do plugin (`flipkin.koplugin/`) só vai código. |
| Formato | Sem SQLite na fase 1. JSON para estado, credencial e livros; JSON Lines (um registro por linha, com checksum) para a fila; texto simples para o log; PNG para o pet. |
| Escrita | Sempre atômica: `.tmp`, `fsync`, rename, com `.bak` para recuperação. A fila só acrescenta, com `fsync` por registro. |
| Versão de schema | Um número único (`versao`) para a pasta inteira, em `estado.json`. Migrações em sequência, com cópia antes e `estado.json` gravado por último. Versão maior que a conhecida: modo só leitura, nada é apagado. |
| Desempenho | Orçamento fixo por arquivo (seção 6). Sem compressão local. Índice em memória, carregado sob demanda. Gravar em eventos, nunca a cada virada de página. |
| Segurança | O token fica em arquivo próprio (`credencial.json`), fora de qualquer coisa exportável. Sem criptografia local do token (seção 8 explica por quê). Proteção real vem de escopo mínimo, revogação e o log sem dado pessoal. A fila é ligada à conta que a gerou (`conta_ref` no cabeçalho da fila); fila de outra conta nunca é enviada e só é descartada com confirmação (8.4). |

## 2. Premissas que ancoram a decisão

- Volume pequeno e conhecido: cota de 1000 registros e 2 MB por dia (`protocolo-comunicacao.md` 6.1) e teto de fila de 5000 registros (5.4). Isso cabe em memória e em arquivos simples. `[herdado]`
- O aparelho lê e anota sem rede; a perda de energia é normal (a pessoa pode deixar a bateria zerar). Corrupção é o risco central, não a velocidade de consulta. `[herdado]`
- O núcleo em Lua não importa nada do KOReader e roda em `busted` fora do aparelho (`arquitetura.md` seção 2). Toda dependência de plataforma entra por injeção. Uma decisão de armazenamento que obrigue o núcleo a conhecer o KOReader fere essa regra.
- O sistema de arquivos de dados do Kindle (`/mnt/us`) é de tipo FAT ou emulação dele, exposto à pessoa por USB. Não se pode contar com permissão de arquivo (dono, modo 0600), com `fsync` honesto nem com rename atômico garantido. `[aberto]`: a prova S1 confirma o tipo de sistema de arquivos e S5 confirma a atomicidade. A decisão abaixo é desenhada para funcionar mesmo no pior caso e melhorar se a prova for favorável.
- Bateria: poucas gravações, em eventos, nunca em laço.

## 3. Pasta raiz

### 3.1 Onde

`<dataDir>/flipkin/`, com `<dataDir>` obtido por `DataStorage:getDataDir()` no adaptador `a_fs`, que entrega o caminho ao núcleo por injeção. `[proposta]`

Por quê:

- **Sobrevive à atualização do KOReader.** Atualização troca o código (inclusive `plugins/flipkin.koplugin/`), não as pastas de dados dele. Por isso o plugin nunca grava dado dentro da própria pasta de código. `[herdado: arquitetura.md seção 4, "área de dados do plugin"]`. A prova S1 confirma que uma atualização simulada preserva a pasta.
- **Caminho vindo da API, não escrito no código.** Se o KOReader mudar de lugar a pasta de dados, o plugin acompanha. Evita caminho fixo `/mnt/us/...` espalhado.
- **Pasta própria e única.** Nenhum arquivo do plugin fora dela. Não escreve nas configurações do KOReader (`G_reader_settings`, `settings/`), só lê o que for necessário (idioma, por exemplo).
- **Nunca ao lado do livro.** Não se grava nada nas pastas `*.sdr` (dados por livro do KOReader), porque elas viajam com o arquivo do livro quando a pessoa o copia. Anotações são lidas pela API do KOReader (prova S2), não copiadas para lá.

Caminhos descartados:

| Caminho | Motivo |
|---|---|
| `/mnt/us/flipkin/` (irmão da pasta do KOReader) | Sobreviveria até a reinstalação limpa do KOReader, mas é um caminho fixo e fica solto na raiz que a pessoa vê por USB. Ganho pequeno: o que se perde numa reinstalação é só a fila não enviada, e o servidor já tem tudo o que foi confirmado. Reavaliar se S1 mostrar que atualização apaga pasta desconhecida. |
| `/tmp`, `/var/tmp` | Memória volátil; some ao reiniciar. |
| `/var/local`, `/mnt/base-us` | Área do firmware do fabricante; fora do que o KOReader entrega ao plugin e sujeita a atualização do firmware. |
| Dentro de `flipkin.koplugin/` | Atualização do plugin sobrescreve. |

### 3.2 Layout

```
<dataDir>/flipkin/
  estado.json            estado do aparelho, versão do schema      (+ estado.json.bak)
  credencial.json        token do aparelho e conta_ref             (+ credencial.json.bak)
  livros.json            estado por livro                           (+ livros.json.bak)
  fila.jsonl             fila de envio, só acrescenta; 1ª linha é o cabeçalho (conta_ref, seq_max)
  fila_ack.json          ids confirmados, ainda não compactados
  log.txt  log.1.txt     log atual e anterior
  descanso/
    atual.png            PNG do pet em uso
    anterior.png         o PNG anterior (volta se o novo falhar)
    meta.json            versão, tamanho, hash, data
  quarentena/            cópia de arquivo corrompido, para diagnóstico (no máximo 3 arquivos)
    pre-v<n>/            cópia feita antes de uma migração (só uma; não conta nos 3 acima)
```

Regras de nome: minúsculas, sem espaço, sem acento, extensões fixas. O sistema de arquivos pode ignorar maiúscula e minúscula, então nenhum par de nomes difere só por caixa. Arquivos temporários terminam em `.tmp`; sobras de `.tmp` são apagadas na carga.

### 3.3 Criação, espaço e limpeza

- Criada no primeiro uso (`mkdir`), sem `-p` fora de `<dataDir>`. Falha ao criar: o plugin entra em modo "sem armazenamento" (lê, não grava, mostra aviso curto) e não derruba o KOReader. `[proposta]`
- **Guarda de espaço livre** antes de gravar: com menos de 2 MB livres, o plugin não grava log nem PNG novo; com menos de 256 KB livres, recusa também registros novos na fila e avisa (regra de "disco cheio" de `arquitetura.md` seção 10: aviso curto, sem perder texto já gravado). O registro recusado fica só em memória até a próxima gravação possível.
- **Modo USB.** Com o aparelho montado como disco no computador, o KOReader perde acesso à área de dados. Toda função de `a_fs` trata erro de escrita como "não gravou" (devolve falso e o motivo) e nunca lança. O núcleo mantém o dado em memória e tenta de novo no próximo evento. `[aberto]` conferir em S5.
- **Desinstalação:** apagar a pasta `flipkin/` zera tudo (a pessoa se despareia no app). Não há cópia de segurança do aparelho para fora; a fonte da verdade do que já foi enviado é o servidor.

## 4. Formato de armazenamento

### 4.1 Comparação

Critérios: custo (dependência, memória, CPU, bateria), velocidade, escala, segurança contra corrupção, testabilidade e conferência à mão.

| Critério | SQLite | JSON + JSON Lines | Arquivos soltos por livro |
|---|---|---|---|
| Dependência | O KOReader embarca SQLite (usado pelo plugin de estatísticas), mas só acessível por módulo dele: o núcleo precisaria de um adaptador e de um SQLite nos testes fora do aparelho. | Nenhuma. Codificador próprio no núcleo (`arquitetura.md` seção 3, módulo `json`). | Nenhuma. |
| Corrupção na queda de energia | Bom (diário ou WAL), mas depende de `fsync` e de bloqueio de arquivo corretos no sistema FAT do Kindle, que são justamente o ponto incerto (S5). Arquivo `.db` corrompido é difícil de recuperar à mão. | Escrita atômica com `.bak`; a fila é só-acrescentar e perde, no máximo, a última linha, que o checksum acusa. Recuperação por parser trivial. | Muitos arquivos pequenos: custo de metadados no FAT e mais renames a proteger. |
| Consulta | Índices e junções. Não há consulta relacional a fazer na fase 1. | Índice em memória por `chave_livro` (seção 6). Dados cabem em RAM. | Busca por nome de arquivo (chave). |
| Escala | Excelente | Suficiente até o orçamento da seção 6. | Ruim acima de centenas de livros. |
| Inspeção e suporte | Precisa de ferramenta. | Legível a olho, mas não se exporta (seção 8). | Legível. |
| Teste | Precisa SQLite no CI. | Só `busted`. | Só `busted`. |

### 4.2 Decisão

**Sem SQLite na fase 1.** `[proposta]` Os dados são pequenos (centenas de KB no uso típico), o acesso é por chave e por varredura, e a queda de energia é tratada por construção. SQLite resolveria um problema que não existe (consulta relacional) e trocaria a recuperação trivial por uma dependente de comportamento do sistema de arquivos ainda não provado. Adota-se:

| Arquivo | Formato | Por quê |
|---|---|---|
| `estado.json` | JSON, objeto pequeno, reescrito inteiro | Poucos campos; leitura única na carga. |
| `credencial.json` | JSON, objeto pequeno | Isolado do resto (seção 8). |
| `livros.json` | JSON, objeto indexado por `chave_livro`, reescrito inteiro em evento | Cabe em memória; ver orçamento. |
| `fila.jsonl` | JSON Lines com checksum, só acrescenta | Acrescentar uma linha é a escrita mais segura que existe; perda máxima é a última linha. |
| `fila_ack.json` | JSON, lista de ids | Janela curta entre o ack do servidor e a compactação da fila. |
| `log.txt` | Texto, uma linha por evento | `docs/medicao-e-logs.md`. |
| `descanso/*.png`, `meta.json` | PNG e JSON | O PNG já vem pronto do servidor (D2). |

**Gatilhos para reavaliar SQLite** (mudança só por nova decisão e nova versão de schema): `livros.json` passar de 1 MB com uso real; teto da fila subir de 5000 registros; chegar a consulta cruzada (fase 2 com UI própria, multi-aparelho em R2); ou a medição de uma semana (`medicao-e-logs.md`) mostrar tempo de carga acima de 500 ms. A migração fica barata porque cada registro da fila já tem `id` único e cada livro tem `chave_livro`.

### 4.3 O que guarda cada arquivo

`estado.json` (campos de `arquitetura.md` seção 4, ajustados):

- `versao` (inteiro, schema da pasta inteira), `aparelho_id`, `nome_aparelho` (até 20 caracteres).
- `pareamento` (estado e, enquanto aguarda, o código e `gerado_em`).
- `conta_ref` (texto opaco, ver seção 8.4).
- `seq_reservado` (seção 6.4), `desvio_s` e `ultimo_contato_ts` (protocolo 1.5), `ultimo_envio_ts`, `contador_dia` (com a data do servidor), `ultimo_hash_vinculos`.
- `falhas_seguidas` (backoff), `aviso_pendente` (uma chave de texto, sem acúmulo), `bloqueado_ate` (pareamento), `conta_pendente` (verdadeiro enquanto a decisão da seção 8.4 não foi tomada: bloqueia todo envio).
- `auto_sync`, `avisos_ignorados`.
- Não contém o token.

`credencial.json`: `token` (`fkd_...`) e nada mais. Mudança em relação a `arquitetura.md` seção 4 e a `protocolo-comunicacao.md` seção 3 (que põem o token em `estado.json`); ver seção 11, item 1.

`livros.json`: por `chave_livro`: título, autor, ISBN, formato, `total_paginas_estimado` e `total_estimado`, estado do livro, `ultima_sincronizacao`, `ficha_id`, `pos_bp_local`, `pos_bp_sincronizada`, `confirmacao_pendente`. Título, autor, ISBN, formato e total estimado são **gravados quando o livro é aberto** (leitura do EPUB), para que a ficha de um livro NOVO possa ser pedida numa sessão de envio automático sem reabrir o arquivo (protocolo 2.8, decisão B2). O caminho do arquivo do livro nunca entra (decidido; o plugin o conhece só em memória durante a leitura). `[herdado]`

`fila.jsonl`: ver 5.2. Cada registro segue os tipos do protocolo (2.5); nada de título, autor, nome ou caminho de arquivo.

## 5. Escrita sem corrupção

### 5.1 Arquivos reescritos (`estado`, `credencial`, `livros`, `fila_ack`, `meta`)

Sequência (função única em `a_fs`, usada por todos): `[proposta]`

1. Gravar o conteúdo novo em `X.tmp`, `flush`, `fsync` do arquivo.
2. Se `X` existe, renomear `X` para `X.bak` (substitui o `.bak` anterior).
3. Renomear `X.tmp` para `X`.
4. `fsync` da pasta, quando o sistema aceitar (falha aqui é ignorada e vai ao log).

Leitura (carga), nesta ordem: `X` válido; senão `X.bak` válido; senão `X.tmp` válido. "Válido" = o JSON decodifica, o campo `versao` ou o campo equivalente existe (`livros.json` e `credencial.json` carregam `"v"`) e passa a checagem de tipos. Queda entre os passos 2 e 3 deixa `X` ausente, `X.bak` íntegro e `X.tmp` completo: a leitura cai no `.bak` (o estado anterior, o último confirmado) e o `.tmp` é descartado se o `.bak` for válido; o `.tmp` só é usado quando não existe `X` nem `.bak` válido (primeira gravação, como o `credencial.json` do primeiro pareamento). Perde-se, no máximo, a gravação que não chegou a ser confirmada.

Se nada é válido: o arquivo ruim vai para `quarentena/` (no máximo 3 arquivos, o mais antigo é apagado; a pasta `pre-v<n>/` das migrações não conta), o plugin parte do estado vazio daquele arquivo, avisa em uma linha curta e registra `arquivo_corrompido nome=<arquivo>` no log. Nunca apaga o ruim sem guardá-lo. Casos:

- `estado.json` perdido: o plugin entra em NAO_PAREADO e preserva a fila e `livros.json`. O `aparelho_id` e o `conta_ref` são recuperados do **cabeçalho da fila** (5.2); sem fila, gera um `aparelho_id` novo (o aparelho antigo aparece órfão no app, para revogar). O `seq` retoma de `max(seq_max do cabeçalho, maior seq nas linhas) + 50`: usar só o maior id das linhas restantes poderia repetir um id já confirmado e compactado, e o servidor responderia `ja_aplicado` a um registro novo, que seria perdido em silêncio. Se `estado.json` se perde, `conta_pendente` não se perde de vista: o `conta_ref` do cabeçalho da fila continua sendo comparado no próximo pareamento (8.4).
- `credencial.json` perdido: CONEXAO_PERDIDA (a pessoa se repareia; a fila é preservada).
- `livros.json` perdido: reconstruído aos poucos ao abrir cada livro e, se houver conexão, com o resumo e a lista de vínculos.

### 5.2 Fila (`fila.jsonl`)

- Uma linha por registro: `<crc32 em 8 hex><espaço><json de uma linha>\n`. O JSON não contém quebra de linha (o codificador escapa). `[herdado: checksum curto por linha]`
- **Cabeçalho** `[proposta]`: a primeira linha, no mesmo formato, é `{"h":1,"aparelho_id":"...","conta_ref":"..."|null,"seq_max":N}`. É reescrito a cada compactação (que já regrava o arquivo inteiro) e atualizado em memória a cada reserva de `seq`. `conta_ref` é a conta dona da fila (`null` se ainda não houve pareamento); `seq_max` é o maior `seq` já usado, mesmo de registros já confirmados e removidos. O leitor reconhece a linha com `"h":1`; fila sem cabeçalho (arquivo novo) ganha um na primeira escrita.
- Acrescentar: abrir em modo `ab`, escrever a linha inteira numa só chamada, `flush`, `fsync`. É a única gravação com `fsync` por registro; é aceitável porque notas são raras e o progresso é um registro por fechamento de livro (seção 6.4).
- Registro com mais de 4 KB de linha é recusado antes de entrar (citação até 280 e comentário até 1000 caracteres, mais margem para campos e escapes). O que passa disso fica só no aparelho (regra da citação longa, `protocolo-comunicacao.md` 2.5).
- Leitura (carga): varre o arquivo linha a linha, sem carregar tudo em uma string. Linha final sem `\n` ou com checksum ruim é descartada e o arquivo é truncado ali no próximo acréscimo. Linha ruim no meio do arquivo (raro; indica falha do meio de armazenamento) é pulada, contada e registrada no log (`fila_linha_invalida n=<n>`), com aviso nos Ajustes; nunca é descartada em silêncio.
- **Ack e compactação.** Ao receber `aplicado`, `ja_aplicado` ou `rejeitado` do servidor, o plugin: (a) acrescenta os ids a `fila_ack.json` (escrita atômica, 5.1), **a cada lote**, antes de enviar o próximo; `montar_lote` ignora os ids que já estão no ack; (b) no **fim do envio da sessão** (uma vez, não a cada lote), reescreve a fila sem os ids do ack (`fila.jsonl.tmp`, `fsync`, rename), com o cabeçalho atualizado; (c) zera `fila_ack.json`. Se a energia cair entre (a) e (c), na próxima carga o plugin refaz (b) e (c) a partir de `fila_ack.json` (a ordem de leitura de 5.1 vale também para ele). Se cair antes de (a), o servidor responde `ja_aplicado` ao reenvio. Nada duplica e nada se perde (`protocolo-comunicacao.md` 5.5). A compactação roda só no fim do envio de uma sessão, nunca no meio da leitura. (Concilia `protocolo-comunicacao.md` 4.1, que pede o ack gravado antes do próximo lote, com esta seção, que não quer reescrever até 4 MB a cada lote: ack por lote, compactação por sessão.)
- Registro `retido` pelo servidor continua na fila.

### 5.3 Log

- Acrescenta uma linha por evento e dá `flush`; `fsync` só na rotação e em erro (o log é diagnóstico, perder a última linha é aceitável).
- Linha: `<ts UTC corrigido> <evento> chave=valor ...`. Eventos e proibições: `protocolo-comunicacao.md` seção 8 e `medicao-e-logs.md`. Nunca título, nota, citação, nome de arquivo, caminho nem token.
- Rotação: passou de 100 KB, `log.txt` vira `log.1.txt` (substitui) e recomeça. Total máximo de 200 KB, coerente com o limite de `medicao-e-logs.md`.

## 6. Desempenho

### 6.1 Orçamento por arquivo `[proposta]`

| Arquivo | Limite | Tamanho típico | Ao chegar a 80% | Ao chegar a 100% |
|---|---|---|---|---|
| `estado.json` | 8 KB | menos de 2 KB | n/a | Falha de contrato interna: log e recusa de campo novo. |
| `credencial.json` | 1 KB | 100 bytes | n/a | n/a |
| `livros.json` | 1 MB (cerca de 2000 livros) | 100 a 300 KB | Aviso nos Ajustes; gatilho para reavaliar SQLite | Livro novo continua lido, mas sem estado local salvo; aviso. |
| `fila.jsonl` | 5000 registros ou 4 MB, o que vier primeiro | menos de 100 KB | Aviso discreto nos Ajustes (`protocolo-comunicacao.md` 6.2) | Recusa o registro novo, com aviso; nada antigo é descartado. `[aberto: item 6 da seção 11 do protocolo]` |
| `log.txt` + `log.1.txt` | 200 KB no total | 50 a 200 KB | n/a | Rotação. |
| `descanso/` | 1 MB (dois PNG de até 400 KB mais `meta.json`) | 300 a 800 KB | n/a | PNG acima de 400 KB é recusado e fica o anterior. |
| Total da pasta | menos de 8 MB no pior caso | menos de 1,5 MB | n/a | n/a |

O teto de 4 MB da fila é cerca de duas cotas diárias (2 MB cada): a pessoa pode ficar dois dias sem Wi-Fi e ainda mandar tudo.

### 6.2 Índices e memória

- Sem índice em disco. Em memória, o núcleo mantém: (a) `livros` como tabela por `chave_livro`; (b) o conjunto de ids pendentes da fila e contadores (registros, bytes, por livro); (c) o offset do início da fila ainda não enviada.
- **Carga sob demanda.** O plugin não varre nada no arranque do KOReader. `estado.json` e `credencial.json` são lidos na primeira necessidade (abertura de livro, descanso, toque nos Ajustes). `livros.json` e a fila são lidos quando se abre o primeiro livro ou se inicia o envio, não antes. Meta: custo de arranque do plugin inferior a 50 ms, medido em S1. `[aberto]`
- Na pior carga (5000 linhas, 4 MB) a varredura sequencial fica na casa de dezenas de milissegundos num aparelho deste porte; o teto de 500 ms da seção 4.2 é o alarme.
- Montar um lote (`fila.montar_lote`) lê da frente da fila até 100 registros ou 256 KB (`protocolo-comunicacao.md` 2.5) sem carregar o resto.

### 6.3 Compressão

**Nenhuma, local.** `[proposta]` O dado é pequeno, a compressão gasta CPU e bateria, atrapalha a recuperação (um byte ruim estraga o bloco) e o protocolo não comprime corpo na v1 (`protocolo-comunicacao.md` 1.1). O PNG já é comprimido. Reavaliar junto com a compressão do corpo na v2 do protocolo.

### 6.4 Reduzir gravações (bateria e desgaste da memória)

- **Progresso não grava a cada página.** A posição fica em memória durante a leitura e vira registro `progresso` na fila ao fechar o livro, ao suspender o aparelho e no início de um sincronismo. No máximo um registro de progresso por livro por evento desses. Notas e citações entram na hora (são raras e valiosas).
- `livros.json` é regravado só nos mesmos eventos e só se houve mudança (bit de sujo em memória), nunca por página.
- **`seq` dos ids por reserva.** `protocolo-comunicacao.md` 1.4 pede o `seq` gravado em `estado.json` antes do registro entrar na fila, o que reescreveria o arquivo a cada registro. Em vez disso, o plugin reserva blocos: grava `seq_reservado = seq + 50`, usa a faixa em memória e só regrava ao esgotá-la. Depois de uma queda, retoma de `seq_reservado`. O servidor só exige ids únicos e crescentes, não contíguos. Mantém a garantia do protocolo com uma gravação por 50 registros. `[proposta]`
- `contador_dia` e `ultimo_envio_ts` são gravados no fim da sincronização, não a cada registro. Se divergirem, vale o servidor (protocolo 6.1).
- Nenhum laço de gravação, nenhum temporizador de "salvar a cada N segundos".

## 7. Versionamento de schema

### 7.1 Regras

1. **Um número para a pasta toda:** `versao` (inteiro, começa em 1) em `estado.json`. Os demais arquivos de objeto repetem `"v"` com o schema em que foram escritos, só para diagnóstico. `[proposta]`
2. **Mudança compatível não sobe a versão.** Campo novo e opcional, com valor padrão definido no código. Leitores ignoram campos que não conhecem e os preservam ao regravar (copiam o objeto lido e alteram só o que é seu). Isso cobre a maior parte da evolução.
3. **Mudança incompatível sobe a versão** (renomear, mudar tipo, mudar sentido, dividir arquivo) e exige uma função de migração `migrar[n]` que leva de `n` para `n+1`.
4. **Migrações só para a frente, em sequência** (1 para 2 para 3), cada uma pura e idempotente: rodar duas vezes dá o mesmo resultado. Cada uma tem teste com um arquivo de amostra da versão anterior no repositório (`busted`).
5. **Procedimento de migração**, na carga: (a) copia os arquivos para `quarentena/pre-v<n>/` (substitui a cópia anterior; só uma cópia é mantida); (b) roda as migrações em memória e grava cada arquivo derivado por escrita atômica; (c) **grava `estado.json` por último, com a nova `versao`** (ponto de confirmação). Queda no meio: `estado.json` ainda tem a versão antiga, e a migração (idempotente) roda de novo.
6. **Versão maior que a conhecida** (plugin antigo com dados de plugin novo, por exemplo depois de reverter a atualização): o plugin entra em **modo só leitura**: não grava, não apaga, não envia; mostra aviso curto pedindo atualizar o plugin; registra `schema_futuro versao=<n>` no log. Mesma regra para um arquivo cujo `"v"` seja maior que o de `estado.json`. Nunca reduz versão (sem migração para trás); o retrocesso é restaurar a cópia de `quarentena/pre-v<n>/` à mão.
7. **Registros da fila** não têm versão própria: o formato da linha é o do contrato com o servidor (protocolo seção 2.5, que já tem a sua versão no caminho `/v1`). Um registro com `tipo` desconhecido para o plugin é preservado na fila e não enviado até o plugin conhecer o tipo (nunca descartado). Mudar o formato da linha em si (checksum, separador) exige subir a `versao` e migrar a fila na compactação.
8. **Versão do plugin e versão do schema são independentes.** O cabeçalho `X-FK-Plugin` (protocolo 1.1) segue a versão do plugin; o schema é interno e não vai ao servidor.

### 7.2 Exemplo previsto

Se a fase 2 pedir o estado do pet no aparelho: campo novo opcional em `estado.json`, sem subir a versão. Se o multi-aparelho (R2) mudar `aparelho_id` para lista: sobe para `versao` 2, com `migrar[1]` que embrulha o valor único numa lista.

## 8. Segurança

### 8.1 Modelo de ameaça

Quem pode ter acesso ao conteúdo da pasta:

| Quem | Como | Exposição |
|---|---|---|
| Pessoa que pega o aparelho emprestado, perdido ou roubado | Liga o aparelho; a tela do KOReader não tem senha | Pode abrir o plugin, ler anotações e ver a lista de livros. Isso já vale hoje para qualquer leitura no aparelho e está fora do escopo do plugin. |
| Qualquer computador ligado por USB | Disco montado, pasta visível | Lê todos os arquivos, inclusive `credencial.json`. |
| Outro plugin do KOReader ou programa do jailbreak | Mesmo processo ou mesmo usuário do sistema | Lê o que o arquivo permitir; no FAT não há isolamento. |
| Rede | Wi-Fi hostil | Tratado por HTTPS com validação de certificado (nunca desligar), `protocolo-comunicacao.md` 1.1 e prova S1. |
| Servidor | Vazamento do banco | O servidor guarda só o hash do token (protocolo 2.2). |

O único segredo novo que o plugin cria é o **token**. As anotações e a lista de livros são o mesmo conteúdo que o KOReader já guarda em texto puro nas pastas `.sdr` e no histórico; o plugin não aumenta essa exposição, desde que não copie conteúdo além do que o contrato manda (título, autor, ISBN, formato, estado e data, `protocolo-comunicacao.md` seção 8).

### 8.2 Permissões

- O plugin pede, em melhor esforço, modo `0700` para a pasta e `0600` para os arquivos de dados, por chamada direta de sistema via FFI no adaptador `a_fs` (sem abrir shell). Falha é ignorada e registrada no log. `[proposta]`
- **Não se depende disso.** Em FAT a chamada é aceita e não faz nada. A prova S1 diz se o `/mnt/us` do Oasis respeita modo; o desenho de segurança abaixo vale nos dois casos.

### 8.3 Criptografia do token: decisão

**Sem criptografia local do token na fase 1.** `[proposta]` Decisão de "avaliar" de `docs/riscos.md` (linha "Dados"), com a justificativa:

- Cifrar exige uma chave. Num aparelho sem senha, sem cofre de chaves e sem hardware seguro, a chave teria de morar no mesmo disco (no código do plugin ou em outro arquivo) ou ser derivada de algo que o atacante também lê (número de série, `aparelho_id`). Quem lê o `credencial.json` por USB lê o plugin e a chave também. É ofuscação, não proteção, e dá falsa sensação de segurança.
- A alternativa honesta é uma senha digitada pela pessoa a cada abertura. Num leitor e-Ink, isso destrói o uso (sem senha não sincroniza em segundo plano, com o aparelho dormindo). Fora de questão.
- Código de cifra caseiro em Lua é risco por si só (pior que não ter).

O que protege de fato, na ordem de força:

1. **Escopo mínimo e revogável.** O token vale só para a API de integração e só para a pessoa dona (`PED-01`, `protocolo-comunicacao.md` seção 3). Não abre o app, a conta, o pagamento nem a API paga (R4). A pessoa revoga em "Conectar aparelho" e o servidor passa a responder `token_invalido`.
2. **Servidor guarda só o hash.** Vazamento do banco não entrega tokens.
3. **Token isolado em arquivo próprio** (`credencial.json`), sem nenhum outro dado, para que nada que seja exportado, copiado, mostrado ou anexado a suporte o contenha (8.5).
4. **Nunca em log, tela, mensagem de erro, corpo registrado nem checksum de fila.** Teste automático procura `fkd_` em tudo que o plugin escreve (`arquitetura.md` seção 8; `protocolo-comunicacao.md` seção 10).
5. **Prefixo `fkd_`**, que permite a varredura de segredos em log e repositório.

Reavaliar se: S1 mostrar um cofre de credenciais do sistema acessível ao plugin; se o produto passar a ter outro segredo mais valioso que o token; ou se o `advogado` (parecer 7) ou o `qa` de segurança exigir cifra. A estrutura já isola a credencial, então trocar o `credencial.json` por versão cifrada é uma migração de schema pequena.

Opção barata a considerar com o servidor, `[aberto]`: rotação do token a cada `/aparelho/verificar` (token novo na resposta, o antigo vale por mais algumas horas). Reduz a vida útil de uma cópia roubada. Exige mudança de protocolo; não entra na fase 1.

### 8.4 Isolamento de dados entre contas (decisão B6, 12/12/2026)

Problema: a fila e `livros.json` têm conteúdo de uma pessoa. Se a pessoa A desparear (ou perder a conexão) e a pessoa B parear no mesmo aparelho, a fila de A seria enviada para a conta de B, vazando notas de A. `arquitetura.md` seção 5 manda preservar a fila em CONEXAO_PERDIDA e na troca de pareamento, o que está certo para a mesma pessoa e errado para outra. `[proposta]`

**Decisão: descartar com confirmação** (e não guardar a fila antiga em arquivo paralelo `fila_antiga.jsonl`). Por quê:

- Fase 1 é uso pessoal, um aparelho por pessoa; trocar de conta no mesmo aparelho é raro, e o que se perde é só o que a conta antiga ainda não recebeu (o que o servidor confirmou já está lá).
- Um arquivo parado com as notas de outra pessoa não tem quem o envie (não pode ser enviado automaticamente, e enviar à mão exigiria um segundo fluxo de fila, ids, cota e teto, só para um caso raro). Ele ficaria no aparelho, legível por USB, depois de a pessoa ter decidido trocar de conta: é o vazamento que esta seção quer evitar, só que guardado de propósito.
- É a opção mais simples de testar: um estado a menos e nenhum arquivo novo no orçamento da seção 6.1.
- A perda acidental é coberta pela saída segura abaixo: quem quer preservar volta à conta antiga e envia.

Regras:

- O dono da fila é o `conta_ref` do **cabeçalho de `fila.jsonl`** (5.2), não só o de `estado.json`: se `estado.json` se perder, o dono continua conhecido. Fila sem dono (registros criados antes do primeiro pareamento) é adotada pela primeira conta que parear.
- O servidor devolve `conta_ref` na resposta `pareado` de `/pareamento/trocar` (protocolo 2.2): texto opaco e estável, sem dado pessoal (hash com sal do identificador da conta).
- Ao concluir o pareamento (token e estado já gravados, na ordem de `framework-codigo.md` 6.1): se `conta_ref` for igual ao da fila, ou a fila não tiver dono, o envio segue. Se for **diferente**, o aparelho grava `conta_pendente = true` em `estado.json` e **não envia nada**: nem lote, nem vínculos, nem fichas, nem consulta, nem alarme (`Agenda` e `Politica` conferem o campo). Leitura e anotação seguem normais.
- Pergunta (textos em pt, en e es a cargo do `ux`; proposta em pt): "Este aparelho tem N registros ainda não enviados de outra conta. Apagar esses registros e usar esta conta?" Botões: "Apagar e continuar" e "Agora não".
  - **Apagar e continuar**: confirmação explícita (um toque, sem padrão marcado). Descarta a fila, grava `conta_ref` novo no cabeçalho, limpa `ficha_id`, posição sincronizada e `confirmacao_pendente` de `livros.json` (pertencem à conta antiga; título, autor, ISBN e formato ficam), zera `conta_pendente` e registra `fila_descartada n=<n>` (só a contagem). Nada é descartado em silêncio (`arquitetura.md` seção 10).
  - **Agora não**: desfaz o pareamento (apaga o token local e avisa `/aparelho/desparear`, melhor esforço, para o servidor revogar o token recém-criado), volta a NAO_PAREADO e **não toca na fila**. A pessoa pode parear de novo na conta antiga e enviar tudo.
  - Se a pessoa nem responde (desliga o aparelho): `conta_pendente` continua verdadeiro na carga; nenhuma decisão é presumida.
- "Desparear" voluntário pergunta "Apagar também o que ainda não foi enviado (N registros)?", com "Não" como padrão. Sem apagar, a fila fica parada com o dono atual, e a regra acima vale no próximo pareamento. Com apagar, vale a confirmação explícita e o mesmo log.

**Reader Go no Oasis.** Sessões locais e conclusões pendentes ficam na partição privada, em filas por `conta_ref`. Ao atualizar, o Reader move os arquivos da credencial em uso enquanto ainda pode identificar a conta. Ao desparear, a credencial é removida e as filas ficam no aparelho. Só a mesma conta pode consultar sua fila. Uma conclusão pendente usa o mesmo ID e o vínculo original no próximo envio. O Reader prepara para envio apenas sessões de pelo menos um minuto com avanço ou virada de página e o vínculo original confirmado. Depois de iniciar sem rede, conserva as leituras com data incerta e recupera o horário na próxima resposta do servidor se ainda estiver na mesma inicialização. Sessões sem vínculo confirmado ficam locais e não disparam envio automático. Se o horário não puder ser recuperado, a sessão válida é enviada com `relogio_incerto`, sem inventar hora; quando houver medida da inicialização, a duração enviada respeita essa medida. A fila conserva as 100 entradas mais recentes entre as que não atendem aos critérios e não podem ser recuperadas.
- Limite aceito: registros criados com o aparelho despareado, depois de uma conta antiga, ficam com o dono antigo; se outra conta parear, entram na pergunta acima e a contagem os inclui.
- Depende de uma mudança no protocolo (campo `conta_ref`, pedido 13 da seção 11 do protocolo). Ver seção 11, item 2.

### 8.5 Exportar, apoio e backup

- "Exportar log" (`medicao-e-logs.md`) exporta **só** `log.txt` e `log.1.txt`, nunca a pasta. Não existe "exportar dados" na fase 1.
- Pedido de suporte nunca pede `estado.json`, `credencial.json`, `livros.json` nem `fila.jsonl`.
- Não há backup do aparelho para a nuvem. Dado local sensível não sai senão pelo protocolo.

### 8.6 Entrada não confiável

- Tudo que vem do servidor (envelope, `hora`, `resultados`, `cota`) é validado por tipo e tamanho antes de entrar em arquivo. Campo ausente obrigatório é falha de contrato e não apaga nada da fila (protocolo seção 9).
- O PNG do pet é validado antes de virar `atual.png`: assinatura PNG, dimensões esperadas (1264 x 1680), tamanho até 400 KB e hash conferido com o `meta.json` do servidor. Escrito em `.tmp` e renomeado. Falhou: fica o atual (`arquitetura.md` seção 7).
- O plugin nunca monta caminho de arquivo a partir de texto do servidor ou do livro (título, `chave_livro`, `ficha_id`). Nomes de arquivo na pasta são fixos (3.2); chaves de livro são usadas como chave de tabela, não como nome. Isso elimina a travessia de diretório (`../`).
- O JSON próprio rejeita profundidade acima de 16 e corpo acima de 1 MB antes de decodificar.

## 9. Plano de testes desta estrutura

Fora do aparelho (`busted`, sistema de arquivos falso com falha injetável):

- Escrita atômica: queda injetada entre cada passo de 5.1; a carga sempre devolve o arquivo antigo ou o novo, nunca meio arquivo.
- Fila: linha final truncada; linha com checksum errado no meio; queda entre os passos (a), (b) e (c) do ack; reenvio com `ja_aplicado`; teto de 5000 registros e de 4 MB; registro acima de 4 KB recusado.
- `seq`: queda depois da reserva não repete id; com `estado.json` perdido e a fila já compactada (ids confirmados removidos), o `seq` recuperado pelo cabeçalho nunca repete um id já aplicado.
- Migração: amostra da versão `n-1` vira `n`; migração rodada duas vezes dá o mesmo resultado; queda antes de gravar `estado.json`; versão futura entra em modo só leitura e não altera nenhum byte.
- Corrupção: `estado.json` ruim cai no `.bak`; sem `.bak`, vai para `quarentena/` e o plugin sobe vazio, com fila preservada.
- Conta: `conta_ref` diferente deixa `conta_pendente` verdadeiro e bloqueia todo envio e todo alarme até a decisão; "Apagar e continuar" descarta a fila e limpa as fichas de `livros.json`; "Agora não" mantém a fila intacta byte a byte; `estado.json` perdido não apaga o dono da fila (cabeçalho); queda entre pareamento e decisão mantém `conta_pendente`.
- Segredos: nenhuma gravação fora de `credencial.json` contém `fkd_`; nenhum log contém título, nota, citação, nome de arquivo ou token.
- Travessia: chave de livro com `../` não cria caminho fora da pasta.
- Orçamento: cada arquivo respeita seu limite; compactação da fila preserva a ordem.

Só no Oasis: S1 (caminho, atualização do KOReader preserva a pasta, tipo de sistema de arquivos, aceitação de `chmod`, espaço livre), S5 (queda de energia real durante acréscimo à fila e durante o rename; modo USB), tempo de carga com 5000 linhas.

## 10. Registro das decisões

| # | Decisão | Marca |
|---|---|---|
| E1 | Pasta `<dataDir>/flipkin/` pela API do KOReader; código e dados separados. | proposta (confirma o "área de dados do plugin" herdado) |
| E2 | Sem SQLite na fase 1; JSON e JSON Lines; gatilhos de reavaliação na seção 4.2. | proposta |
| E3 | Escrita atômica com `.tmp`, `fsync`, rename e `.bak`; fila só acrescenta com `fsync` e checksum por linha. | herdado, detalhado |
| E4 | `versao` única por pasta, migração sequencial idempotente, `estado.json` por último; versão futura vira só leitura. | proposta |
| E5 | Orçamento por arquivo (seção 6.1); sem compressão local. | proposta (o teto da fila era sugestão aberta) |
| E6 | `seq` por blocos reservados de 50. | proposta |
| E7 | Token em `credencial.json` isolado; sem criptografia local. | proposta (muda `arquitetura.md` seção 4) |
| E8 | `conta_ref` no cabeçalho da fila isola contas; conta diferente bloqueia o envio e a fila só é descartada com confirmação explícita (sem arquivo paralelo). Decidido pelo gerente por delegação do Rodrigo (B6, 12/12/2026). | proposta (muda o protocolo) |
| E9 | Progresso gravado por evento (fechar, suspender, sincronizar), nunca por página. | proposta |
| E10 | Cabeçalho da fila (`conta_ref`, `seq_max`); ack por lote e compactação por sessão; dados da ficha gravados na abertura do livro. | proposta |

## 11. Pendências e decisões abertas

1. **Separar a credencial.** `protocolo-comunicacao.md` seção 3 já aponta `credencial.json` (ajustado na revisão de 12/12/2026). Falta mudar `arquitetura.md` seção 4 (lista de campos de `estado.json`), documento que esta especificação não altera. Decisão de arquitetura, do CTO ou do Rodrigo.
2. **`conta_ref` e a pergunta ao trocar de conta.** Pedido novo ao FlipKin (acrescentar a `pareado` em `/pareamento/trocar`) e texto da pergunta em pt, en e es, com o `ux`. O padrão (descartar com confirmação, sem guardar) foi decidido pelo gerente por delegação do Rodrigo em 12/12/2026; o Rodrigo pode rever.
3. **Teto da fila** (5000 registros ou 4 MB) e o aviso a 80%: confirma o item 6 da seção 11 do protocolo, junto com a cota do `comercial`.
4. **Provas no aparelho:** S1 (caminho do `getDataDir`, atualização do KOReader preserva a pasta, tipo de sistema de arquivos, `chmod`, SHA-256 e CRC32 disponíveis ou escritos em Lua puro, existência de ajudante de `fsync` ou necessidade de FFI), S5 (rename atômico, `fsync` honesto, modo USB). Resultado pode mudar 3.1, 5.1 e 8.2.
5. **Parecer 7 do advogado** (`docs/parecer-advogado.md`): conferir se a decisão de não cifrar o token e de manter conteúdo de leitura local em texto puro atende a LGPD. Esta especificação não faz julgamento jurídico.
6. **Rotação de token** (8.3): decidir com o FlipKin se entra na v1 ou na v2 do protocolo.

## 12. Histórico

- 12/12/2026: versão inicial, derivada de `arquitetura.md` e `protocolo-comunicacao.md`.
- 12/12/2026: revisão. Cabeçalho da fila com `conta_ref` e `seq_max` (corrige a recuperação do `seq`); ack por lote e compactação por sessão; isolamento de contas por descarte com confirmação (B6); campos que faltavam em `estado.json` e `livros.json`; `quarentena/pre-v<n>/` fora do limite de 3; ordem de leitura `X`, `.bak`, `.tmp` esclarecida.
