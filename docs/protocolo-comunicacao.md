# Protocolo de comunicação: plugin (aparelho) e FlipKin

Status: especificação para implementação. Nenhum código de produção. Deriva de `docs/arquitetura.md` (seções 5 e 6), `docs/decisoes-api.md`, `docs/regras-de-sincronizacao.md` e `docs/pedidos-ao-flipkin.md` (PED-01 a PED-14). Termos: glossário em `docs/projeto.md`.

## 0. Como ler este documento

- **Nomes de endpoint e de campo aqui são proposta do lado eReader.** Os nomes finais são do FlipKin (`pedidos-ao-flipkin.md`: "Nomes de endpoint e de função são do FlipKin"). O que é contrato firme é o comportamento: estados, idempotência, códigos de erro e limites. Se o FlipKin renomear, só a seção 2 e os exemplos mudam.
- **Marcas:** `[decidido]` já está em documento aprovado pelo Rodrigo; `[proposta]` é desta especificação e precisa de aceite do FlipKin; `[aberto]` depende de decisão ou de prova no aparelho (lista na seção 11).
- O servidor é a autoridade para: cota, hora, validade do código, bloqueio e revogação. O aparelho nunca decide sozinho nada disso.
- Toda chamada vale só para a própria pessoa. A pessoa vem do token, nunca do corpo da requisição `[decidido]`.

## 1. Convenções gerais

### 1.1 Transporte

- HTTPS obrigatório (TLS 1.2 ou superior). Chamada em HTTP puro nunca é feita nem aceita. `[proposta]`
- Base: `https://<host-flipkin>/integracao/v1`. A versão do protocolo está no caminho; mudança incompatível vira `/v2`.
- Corpo em JSON, UTF-8, `Content-Type: application/json`. Resposta também JSON, exceto o PNG do pet (seção 2.9).
- Sem compressão de corpo na v1. `[proposta]`
- Cabeçalhos do aparelho em toda chamada:

| Cabeçalho | Valor | Obrigatório |
|---|---|---|
| `Authorization` | `Bearer <token>` (exceto pareamento, seção 2.2) | sim |
| `Content-Type` | `application/json` | sim, nos POST |
| `X-FK-Protocolo` | `1` | sim |
| `X-FK-Plugin` | versão do plugin, ex.: `0.1.0` | sim |
| `X-FK-Aparelho` | `aparelho_id` | sim |

- `X-FK-Plugin` serve para o servidor recusar versão velha demais (`426`, `versao_nao_suportada`) e para contagem. Não leva dado pessoal.

O firmware do FlipKin Reader envia `X-FK-Cliente: wing` por compatibilidade com a v1. O servidor usa esse valor como origem no envio de lotes, e o campo `origem` pode devolvê-lo em citações do aparelho. O campo `nome_aparelho` pode conter `Wing` ou `FlipKin Wing` em instalações antigas. As versões atuais usam `FlipKin Reader` para novos pareamentos.

### 1.2 Envelope de resposta

Toda resposta JSON tem `ok` e `hora` (PED-14).

Sucesso:

```json
{
  "ok": true,
  "hora": "2026-12-12T15:04:05Z",
  "dados": { }
}
```

Erro:

```json
{
  "ok": false,
  "hora": "2026-12-12T15:04:05Z",
  "erro": {
    "codigo": "cota_diaria",
    "mensagem": "Limite diário atingido.",
    "retry_em_s": 31200
  }
}
```

- `hora`: hora do servidor em UTC, ISO 8601, com `Z`. Presente também em erro.
- `erro.codigo`: texto estável em minúsculas com sublinhado. **O aparelho decide pelo `codigo`, nunca pela `mensagem`.** A mensagem é só para log e não vai a tela (a interface do aparelho tem os próprios textos).
- `erro.retry_em_s`: opcional, segundos até valer a pena tentar de novo.
- O aparelho só considera uma resposta válida se: o `Content-Type` for JSON, o corpo decodificar e existir o campo `ok`. Qualquer outra coisa (página de login de Wi-Fi público, HTML de proxy) é tratada como **falha de rede** (seção 5), nunca como "token inválido".

### 1.3 Tipos de dado

- **Posição de leitura:** inteiro `pos_bp`, de 0 a 10000 (centésimos de por cento; 4231 = 42,31%). Sem ponto flutuante no contrato. A página exibida no app é derivada (PED-07). `[proposta]`
- **Datas e horas:** texto ISO 8601 em UTC, `2026-12-12T15:04:05Z`. O aparelho converte a hora local usando o desvio (seção 1.5).
- **Chave do livro:** `chave_livro`, texto `"<algoritmo>:<hex>"`, ex.: `"md5p:3f2a..."`. É o hash do arquivo do EPUB (módulo `hash`). O algoritmo exato é `[aberto]` (S1). Nunca vai nome ou caminho de arquivo `[decidido]`.
- **Identificadores:** `aparelho_id` é texto gerado no aparelho no primeiro uso, 10 caracteres do alfabeto do código (27 símbolos, ver 2.2), guardado em `estado.json`. Não muda ao desparear.
- **Nome do aparelho:** até 20 caracteres.

### 1.4 Idempotência

- Todo registro enviado em lote tem `id` único: `<aparelho_id>-<seq>`, com `seq` inteiro crescente, nunca reutilizado. O `seq` é reservado em blocos de 50 (`seq_reservado` em `estado.json`, gravado antes de usar o bloco), e não a cada registro (`estrutura-dados-local.md` 6.4); depois de uma queda o aparelho retoma do maior valor conhecido mais 50, então os ids são crescentes, não contíguos. O cabeçalho da fila guarda o `seq_max` (`estrutura-dados-local.md` 5.2). `[proposta]`
- Reenviar um `id` já aplicado não altera nada e volta `"situacao":"ja_aplicado"`. É o caso que o servidor precisa cobrir: a conexão cai depois de o servidor gravar e antes de o aparelho receber o ack (PED-03).
- As demais chamadas (resumo, lista, consulta, ficha) são idempotentes por natureza (substituição ou leitura; a ficha é idempotente pelo hash).

### 1.5 Relógio

O relógio do Kindle pode estar errado (`arquitetura.md`, seção 10; PED-14).

1. Em toda resposta o aparelho lê `hora` e calcula `desvio_s = hora_servidor - hora_local_no_meio_da_chamada`. Guarda o último desvio em `estado.json` (campo `desvio_s`).
2. Todo `criado_em` e `editado_em` enviado já vai corrigido: `hora_local + desvio_s`. Antes do primeiro contato (desvio desconhecido) o aparelho grava a hora local e marca `"relogio_incerto": true` no registro; o servidor pode ajustar.
3. O servidor usa a própria hora para validade de código, intervalos e cota. Nunca confia em hora do aparelho para isso.
4. Se `abs(desvio_s) > 300`, o aparelho registra no log (só o número) e continua; a correção acima basta.

## 2. Endpoints

Resumo (todas as chamadas do aparelho são `POST`, exceto o PNG):

| # (`arquitetura.md` §6) | Método e caminho | Quem chama | Autenticação | Conta na cota |
|---|---|---|---|---|
| 1 e 3 | `POST /pareamento/trocar` | aparelho | nenhuma (usa o código) | não |
| 2 | `POST /pareamento/confirmar` | app (sessão da pessoa) | sessão do app | não |
| 4 | `POST /aparelho/verificar` | aparelho | token | não |
| 4 | `POST /aparelho/desparear` | aparelho | token | não |
| 4 | revogar no app (tela "Conectar aparelho") | app | sessão do app | não |
| 5 | `POST /lote` | aparelho | token | sim |
| 6 | `POST /vinculos/resumo` | aparelho | token | não |
| 6 | `PUT /vinculos/lista` | aparelho | token | não |
| 7 e 10 | `POST /progresso/consulta` | aparelho | token | não |
| 8 | `POST /livros/ficha` | aparelho | token | não |
| 9 | `GET /pet` e `GET /pet/png` | aparelho | token | não |

Decisões de agrupamento, `[proposta]`:

- A contagem de apagados (#10, PED-11) vem dentro de `/progresso/consulta`, para não abrir chamada extra e ligar o Wi-Fi só uma vez.
- A cota do dia (PED-13) vem em toda resposta de `/lote` e em `/aparelho/verificar`.
- O PNG do pet não é embutido em base64 no envio. Durante a sincronização, o aparelho consulta `GET /pet` e baixa o PNG por `GET /pet/png` quando precisa atualizar o cache.

### 2.1 Convenção dos exemplos

Os exemplos usam `https://flipkin.example/integracao/v1`, token `fkd_EXEMPLO`, `aparelho_id` `K7MQ3TW4XA`. Nada disso é valor real.

### 2.2 Pareamento: `POST /pareamento/trocar` (aparelho)

Chamada quando a pessoa toca em "Já digitei" `[decidido, D1]`. Não leva `Authorization`, porque o aparelho ainda não tem token. É a única chamada do aparelho sem token, por isso tem limite de taxa próprio (seção 6.3).

Requisição:

```json
{
  "codigo": "K7MQ3TW4",
  "aparelho_id": "K7MQ3TW4XA",
  "nome_aparelho": "Oasis da sala",
  "gerado_em": "2026-12-12T14:55:10Z"
}
```

- `codigo`: 8 caracteres do alfabeto `A C D E F G H J K M N P Q R T U W X Y 2 3 4 5 6 7 8 9` (**27 símbolos**, não 32) `[decidido]`. O aparelho gera com gerador aleatório do sistema (não `os.time`), 8 posições, ao abrir o pareamento, **por amostragem com rejeição** (seção 9). São cerca de 38 bits, suficientes porque o servidor bloqueia depois de 5 erros e o código vale 10 minutos. Guarda só em memória e em `estado.json` (`pareamento`) até pareado ou expirado.
- `gerado_em`: hora local corrigida, só informativa (o servidor não confia nela).

Respostas de sucesso (HTTP 200). O campo `dados.situacao` distingue os estados que o aparelho precisa separar (PED-02):

| `situacao` | Significa | Transição do aparelho |
|---|---|---|
| `aguardando` | O app ainda não recebeu esse código | AGUARDANDO_CODIGO, sem mudança; "Ainda não apareceu no app" |
| `pareado` | Código confirmado no app; traz o token (uma vez) | AGUARDANDO_CODIGO -> PAREADO |
| `expirado` | Passaram 10 minutos | AGUARDANDO_CODIGO -> EXPIRADO |
| `bloqueado` | Limite de tentativas errado | AGUARDANDO_CODIGO -> BLOQUEADO |
| `usado` | O código já foi trocado | tratado como `expirado` (nunca reutilizável) |

Exemplo `pareado`:

```json
{
  "ok": true,
  "hora": "2026-12-12T14:56:40Z",
  "dados": {
    "situacao": "pareado",
    "token": "fkd_EXEMPLO",
    "conta_ref": "c_7f3a91d0",
    "cota": { "bytes_limite": 2097152, "registros_limite": 1000 }
  }
}
```

Exemplo `aguardando`:

```json
{ "ok": true, "hora": "2026-12-12T14:55:30Z", "dados": { "situacao": "aguardando" } }
```

Regras:

- **`conta_ref`** `[proposta, decidido B6 de 12/12/2026 para o desenho]`: texto opaco e estável da conta, sem dado pessoal (hash com sal do identificador da pessoa, igual em toda emissão de token da mesma conta, diferente entre contas). O aparelho o compara com o `conta_ref` que guarda na fila (`estrutura-dados-local.md` 8.4). Se faltar na resposta, o aparelho trata como falha de contrato e não conclui o pareamento. Pedido novo ao FlipKin (seção 11, item 13).
- **O token só sai uma vez** `[decidido: PED-01 e PED-02]`. O servidor guarda só o hash. Se a resposta se perder no caminho, o aparelho não consegue recuperar o token: mostra "Não deu certo, gere um novo código", e o app lista o aparelho órfão para revogar. Aceito para a fase 1 (evita guardar token em claro no servidor). `[proposta]`
- O token tem 32 bytes aleatórios, em texto com prefixo `fkd_`. O prefixo facilita varredura de segredos em log. `[proposta]`
- O aparelho grava o token em `credencial.json` por escrita atômica **antes** de mostrar "Pareado", e só então apaga o código do `estado.json`.
- **Validade de 10 minutos:** o servidor só conhece o código quando o app o envia (seção 2.3), de acordo com `decisoes-api.md`. Por isso o relógio de 10 minutos do servidor conta a partir da confirmação do app, e o aparelho aplica o seu próprio limite de 10 minutos desde que gerou o código, medido pelo relógio monotônico **e** pela hora local (vale o que passar de 600 s primeiro, porque o monotônico pode não contar o sono e zera se o KOReader reiniciar; `framework-codigo.md` 5.6). Vale o que vencer primeiro. `[proposta]`
- **Divergência a resolver:** PED-02 pede uma chamada do aparelho para "registrar o código" antes da digitação. `decisoes-api.md` (12/12/2026) diz que o servidor passa a conhecer o código só quando o app o envia, e D1 evita Wi-Fi sem necessidade. Esta especificação segue `decisoes-api.md` e `D1`: não há chamada de registro. O `nome_aparelho` e o `aparelho_id` chegam no momento da troca. Pedir ao FlipKin que confirme (seção 11, item 1).

### 2.3 Pareamento: `POST /pareamento/confirmar` (app)

Chamada feita pelo app do FlipKin, na tela "Conectar aparelho", com a sessão da pessoa (autenticação normal do app, não do aparelho). Está aqui para o dev do plugin entender o outro lado e montar o servidor falso (seção 10).

```json
{ "codigo": "k7mq-3tw4" }
```

- O app normaliza: maiúsculas, remove espaço e hífen, aceita colagem. O servidor normaliza de novo.
- Resultado para o app: `confirmado`, `invalido`, `expirado` ou `bloqueado`.
- O servidor guarda o código só como hash, ligado à pessoa que o digitou, com validade de 10 minutos.
- **Bloqueio:** 5 códigos inválidos seguidos da mesma pessoa bloqueiam novas confirmações por 10 minutos, contados no servidor `[decidido]`.
- Depois de `confirmado`, a próxima chamada `/pareamento/trocar` com esse código devolve `pareado` e cria o aparelho (nome e `aparelho_id` vêm do aparelho).
- A lista de aparelhos pareados, com revogar, fica na mesma tela (PED-12).

### 2.4 Aparelho: `POST /aparelho/verificar` e `POST /aparelho/desparear`

`/aparelho/verificar`: confere se o token ainda vale e devolve hora e cota. Usado: (a) logo depois do pareamento, se se quiser testar; (b) no início do botão "Sincronizar", antes do lote, quando o último contato foi há mais de 24 horas. No envio automático não é chamado (o próprio lote já detecta o token revogado).

Requisição: `{}`.

```json
{
  "ok": true,
  "hora": "2026-12-12T15:00:00Z",
  "dados": {
    "aparelho_id": "K7MQ3TW4XA",
    "cota": {
      "bytes_usados": 18240,
      "bytes_limite": 2097152,
      "registros_usados": 37,
      "registros_limite": 1000,
      "reinicia_em": "2026-12-13T03:00:00Z"
    }
  }
}
```

`/aparelho/desparear`: o aparelho avisa que a pessoa tocou em "Desparear". Tentativa de melhor esforço: sem Wi-Fi ou com erro, o aparelho apaga o token local mesmo assim (`PAREADO -> NAO_PAREADO` não depende do servidor) e a pessoa revoga pelo app. O servidor responde `{ "ok": true, ... }` e revoga o token.

**Revogação pelo app:** a próxima chamada do aparelho com esse token recebe `401` com `erro.codigo = "token_invalido"` (PED-01).

### 2.5 Envio em lote: `POST /lote`

O envio de fato `[decidido: arquitetura, seção 6, chamada 5; PED-03]`.

Limites por chamada: **até 100 registros ou 256 KB de corpo**, o que vier primeiro. Acima disso o aparelho parte em mais de um lote, na ordem da fila, na mesma sessão de Wi-Fi.

Requisição:

```json
{
  "lote_id": "K7MQ3TW4XA-b-000120",
  "registros": [
    {
      "id": "K7MQ3TW4XA-000120",
      "tipo": "progresso",
      "chave_livro": "md5p:3f2a9c0b",
      "criado_em": "2026-12-12T14:20:00Z",
      "pos_bp": 4231
    },
    {
      "id": "K7MQ3TW4XA-000121",
      "tipo": "sessao",
      "chave_livro": "md5p:3f2a9c0b",
      "criado_em": "2026-12-12T14:21:00Z",
      "inicio": "2026-12-12T13:40:00Z",
      "fim": "2026-12-12T14:20:00Z",
      "pos_ini_bp": 3980,
      "pos_fim_bp": 4231
    },
    {
      "id": "K7MQ3TW4XA-000122",
      "tipo": "nota",
      "chave_livro": "md5p:3f2a9c0b",
      "criado_em": "2026-12-12T14:05:12Z",
      "pos_bp": 4102,
      "citacao": "Trecho destacado, até 280 caracteres.",
      "comentario": "Comentário da pessoa, até 1000 caracteres."
    }
  ]
}
```

- `lote_id`: `<aparelho_id>-b-<seq do primeiro registro>`, determinístico: o reenvio do mesmo lote tem o mesmo `lote_id`. Só para log e para o servidor correlacionar reenvio. A idempotência real é por `id` de registro.
- A ordem dos registros é a ordem de criação. O servidor aplica na ordem recebida.

Tipos de registro `[proposta]` (os cinco tipos de PED-03: progresso, sessão, nota, citação, apagado; a edição entra como `nota_editar` e `citacao_editar`, ver PED-05):

| `tipo` | Campos próprios | Observação |
|---|---|---|
| `progresso` | `pos_bp`, opcional `total_paginas_estimado` e `total_estimado: true` (PED-07) | Vale a posição mais avançada (PED-04), não a data |
| `sessao` | `inicio`, `fim`, `pos_ini_bp`, `pos_fim_bp` | Só estatística de leitura |
| `nota` | `pos_bp`, `citacao`, `comentario` | `citacao` até 280 e `comentario` até 1000 caracteres |
| `citacao` | `pos_bp`, `texto` | Só quando o texto tem até 280 caracteres |
| `nota_editar`, `citacao_editar` | `alvo_id`, `campos`, `campos_em` | Edição campo a campo, vale a mais recente |
| `apagado` | `alvo_id`, `alvo_tipo` (`nota` ou `citacao`) | Marca de apagado; apagar vence editar `[decidido]` |

- **Todo registro, de qualquer tipo, leva `chave_livro`** (inclusive `nota_editar`, `citacao_editar` e `apagado`, que além disso levam `alvo_id`). É a chave da ordem por livro na fila (`framework-codigo.md` 6.2) e do `retido` por livro. Registro sem `chave_livro` é `formato_invalido`.
- **Citação acima de 280 caracteres fica só no aparelho** `[decidido]`: o plugin nunca a coloca na fila. Se a nota tem comentário, o registro `nota` vai sem a citação longa.
- Edição por campo: `campos` traz os valores novos; `campos_em` traz, por campo, a hora corrigida da edição. Exemplo: `"campos": {"comentario": "novo"}, "campos_em": {"comentario": "2026-12-12T14:30:00Z"}`.
- Nada de nome de arquivo, caminho, título ou autor em registro (título e autor vão só na ficha e nos vínculos).

Resposta de sucesso (HTTP 200). Cada registro volta com a sua situação; o aparelho só apaga da fila o que está em `aplicado` ou `ja_aplicado` **ou** `rejeitado` (rejeitado definitivo, que repetir não resolve):

```json
{
  "ok": true,
  "hora": "2026-12-12T15:01:00Z",
  "dados": {
    "resultados": [
      { "id": "K7MQ3TW4XA-000120", "situacao": "aplicado" },
      { "id": "K7MQ3TW4XA-000121", "situacao": "ja_aplicado" },
      {
        "id": "K7MQ3TW4XA-000122",
        "situacao": "rejeitado",
        "motivo": "campo_grande_demais"
      }
    ],
    "cota": {
      "bytes_usados": 20112,
      "bytes_limite": 2097152,
      "registros_usados": 40,
      "registros_limite": 1000,
      "reinicia_em": "2026-12-13T03:00:00Z"
    }
  }
}
```

| `situacao` | Ação do aparelho |
|---|---|
| `aplicado` | Move o id para `fila_ack.json`, remove da fila |
| `ja_aplicado` | Igual a `aplicado` |
| `retido` | Aceito mas à espera de algo (ex.: ficha ainda não existe, ou cota cheia); **mantém na fila**, não é erro |
| `rejeitado` | Remove da fila e registra o `motivo` no log (só o código do motivo) |

Motivos de rejeição `[proposta]`: `formato_invalido`, `campo_grande_demais`, `tipo_desconhecido`, `alvo_inexistente`. **`livro_sem_ficha` não é motivo de rejeição:** falta de ficha volta sempre `retido`, com `"motivo": "livro_sem_ficha"`. Motivo: `rejeitado` apaga o registro da fila, e uma nota de um livro ainda sem ficha seria perdida (defeito da versão anterior, que listava `livro_sem_ficha` como rejeição e, ao mesmo tempo, como algo que "vira retido").

- **Registro inválido não derruba o lote** `[decidido: PED-03]`. O lote inteiro só falha por erro de nível de requisição (HTTP 4xx ou 5xx, seção 5).
- **Retorno parcial por queda de rede:** se a conexão cair, o aparelho não sabe o que foi aplicado. Mantém tudo na fila e reenvia: a idempotência por `id` garante que nada duplica.
- O servidor contabiliza na cota apenas registros **novos** (`aplicado`); `ja_aplicado` não consome.
- **Posição para trás (PED-04):** um `progresso` com `pos_bp` menor que o do servidor volta `aplicado`, mas o servidor guarda como confirmação pendente e não altera. O aparelho só fica sabendo na consulta (seção 2.7).

### 2.6 Vínculos: `POST /vinculos/resumo` e `PUT /vinculos/lista`

Fora do limite diário de 2 MB e 1000 registros `[decidido]`. Contados à parte, só como contagem no servidor.

Em toda sincronização (automática e botão), depois do lote, o aparelho envia o resumo:

```json
{
  "hash_vinculos": "sha256:9c1f...",
  "quantidade": 42
}
```

Resposta:

```json
{ "ok": true, "hora": "2026-12-12T15:01:05Z", "dados": { "lista": "igual" } }
```

`dados.lista` é `"igual"` ou `"mande"`. Se for `"mande"`, o aparelho envia a lista completa, que substitui a anterior de forma atômica no servidor (PED-08):

```json
{
  "hash_vinculos": "sha256:9c1f...",
  "nome_aparelho": "Oasis da sala",
  "livros": [
    {
      "chave_livro": "md5p:3f2a9c0b",
      "titulo": "Dom Casmurro",
      "autor": "Machado de Assis",
      "isbn": "9788535910663",
      "formato": "epub",
      "estado": "no_aparelho",
      "ultima_sync": "2026-12-12T14:20:00Z"
    }
  ]
}
```

- `estado`: `no_aparelho`, `sem_arquivo`, `revalidar` ou `aguardando_ficha` `[decidido]`.
- `isbn` e `autor` podem ser nulos. Nunca nome nem caminho de arquivo.
- **Cálculo do hash** `[proposta]`: SHA-256 do texto formado pelos livros ordenados por `chave_livro`, cada um como `chave_livro|estado|titulo|autor|isbn|formato`, uma linha por livro, separador `\n`, UTF-8, sem a `ultima_sync` (para que sincronizar sem mudança não mude o hash). Disponibilidade de SHA-256 no KOReader é verificada na prova S1 (seção 11, item 4).
- Resumo igual não gera gravação no servidor `[decidido: PED-08]`.
- Estado e aviso ignorado ("Ignorar aviso") ficam só no app; o aparelho segue informando o estado verdadeiro.

### 2.7 Puxar do app: `POST /progresso/consulta`

Só no botão "Sincronizar" `[decidido]`. O automático nunca puxa.

Requisição:

```json
{ "chaves": ["md5p:3f2a9c0b", "md5p:aa01c4d2"] }
```

Até 200 chaves por chamada. Resposta:

```json
{
  "ok": true,
  "hora": "2026-12-12T15:01:20Z",
  "dados": {
    "livros": [
      {
        "chave_livro": "md5p:3f2a9c0b",
        "conhecido": true,
        "ficha_id": "f_8821",
        "pos_bp": 4800,
        "total_paginas": 256,
        "confirmacao_pendente": false
      },
      {
        "chave_livro": "md5p:aa01c4d2",
        "conhecido": true,
        "ficha_id": "f_8830",
        "pos_bp": 1500,
        "total_paginas": null,
        "confirmacao_pendente": true,
        "pos_bp_aparelho": 3000
      },
      { "chave_livro": "md5p:ffff0000", "conhecido": false }
    ],
    "apagados_30d": 3
  }
}
```

Como o aparelho age `[decidido]`:

- `conhecido: false`: livro sem ficha no servidor, sem erro. Entra no estado NOVO (seção 2.8); a ficha é pedida na próxima sessão (a consulta só roda no botão, depois das fichas, então é caso raro: livro apagado do app).
- `confirmacao_pendente: false` e `pos_bp` maior que a posição local: aplica a posição e abre ali.
- `confirmacao_pendente: true`: **não aplica**. O livro abre na última posição local, o aparelho guarda `confirmacao_pendente` em `livros.json`, e a pergunta fica no app até o próximo sincronismo (estado CONFIRMACAO_PENDENTE).
- `pos_bp` menor ou igual à local, sem pendência: nada a fazer; o próximo lote leva a local (vale a mais avançada).
- `total_paginas`: total de páginas da pessoa (PED-07); `null` usa o total da ficha, no app.
- `apagados_30d`: contagem para os Ajustes (PED-11). Só contagem, sem restaurar no aparelho.
- Livro de outra pessoa nunca aparece (token escopa).

### 2.8 Livro novo: `POST /livros/ficha`

Para livro cuja chave o servidor não conhece (estado NOVO -> FICHA_PEDIDA). Só com Wi-Fi, dentro de uma sessão de rede já aberta; nunca liga o Wi-Fi sozinha.

**Quando é chamada (decisão B2, 12/12/2026):** nas **duas** origens, **antes** do `/lote`, na mesma sessão.

- **Automático (descanso):** até **5 livros NOVO por sessão**, só os que têm registro na fila (livro aberto e sem anotação nem leitura nova não gasta chamada). O sexto em diante fica NOVO e entra na próxima sessão. Cada chamada respeita o orçamento de 120 s: se o prazo restante for menor que 30 s, para de pedir fichas e segue para o `/lote`.
- **Botão "Sincronizar":** todos os livros NOVO, até 20 por toque `[proposta]`; o resto fica para o próximo toque.
- Por que antes do `/lote`: com a ficha criada, o lote já entra sem `retido` e o progresso do livro novo chega ao app na primeira sessão, sem a pessoa precisar tocar em "Sincronizar". Sem isso, um livro novo só com registros `retido` deixaria a fila "sem dado enviável" e o alarme nunca armaria (`framework-codigo.md` 5.3).
- Dados da ficha (título, autor, ISBN, formato, total estimado) saem do `livros.json`, gravados quando o livro foi aberto; o aparelho **não** reabre o arquivo do livro em sessão automática e o caminho do arquivo nunca é guardado.
- A resposta pode ser `criada: false` (a chave já era conhecida, por exemplo o `livros.json` foi perdido): é o caso normal de idempotência, e o aparelho só grava o `ficha_id`.

```json
{
  "chave_livro": "md5p:ffff0000",
  "titulo": "Título lido do EPUB",
  "autor": "Autor lido do EPUB",
  "isbn": "9788535910663",
  "formato": "epub",
  "total_paginas_estimado": 312,
  "total_estimado": true
}
```

Resposta:

```json
{
  "ok": true,
  "hora": "2026-12-12T15:01:30Z",
  "dados": { "ficha_id": "f_9001", "criada": true, "na_estante": true }
}
```

- O servidor procura a edição no catálogo (ISBN-13, depois título e autor); se não achar, cria ficha privada e põe o livro na estante (PED-06). **Idempotente pelo hash:** repetir devolve a mesma `ficha_id` com `criada: false`.
- O aparelho grava `ficha_id` em `livros.json` (FICHA_PEDIDA -> COM_FICHA). Registros `retido` por esse livro na fila voltam no próximo `/lote`, que na ordem desta especificação já vem depois da ficha.
- Sem Wi-Fi: estado AGUARDANDO_FICHA; progresso e destaques ficam na fila pela `chave_livro` e seguem quando a ficha existir `[decidido]`.
- Livros acima do limite da sessão, ou cuja chamada de ficha falhou, ficam com os registros `retido` (o `/lote` os devolve `retido` com `livro_sem_ficha`, nunca `rejeitado`) e o aparelho os pula no lote seguinte, para um livro sem ficha não travar os demais (`framework-codigo.md` 6.2).

### 2.9 Pet: `GET /pet` e `GET /pet/png`

O aparelho consulta `GET /pet` durante a sincronização. A resposta traz os metadados na raiz:

```json
{
  "hora_servidor": "2026-12-12T15:01:40Z",
  "versao": "a1b2c3d4e5f6",
  "especie": "sapo",
  "fase": 3,
  "nome": "Pipo",
  "data_estado": "2026-12-12",
  "png_bytes": 41230
}
```

Sem pet, `GET /pet` devolve `versao: "sem_pet"`, `sem_pet: true` e `png_bytes: 0`, além de `hora_servidor`. Isso confirma a remoção da arte do cache do pareamento. O aparelho usa a tela de descanso padrão. `/lote` e `/aparelho/verificar` retornam seus próprios dados. A versão da arte vem de `GET /pet`.

O aparelho chama `GET /pet/png` quando a versão mudou ou o cache válido está ausente. Quando tem uma versão anterior, envia seu ETag em `If-None-Match`. A rota pode devolver 304 caso a versão do servidor corresponda ao ETag enviado, ou 204 se o servidor já estiver sem pet. Na próxima sincronização o aparelho confirma o estado por `GET /pet`.

- A resposta com arte traz `Content-Type: image/png` e o ETag da versão entre aspas. O servidor desenha o nome e a data e usa a arte “Mistério” para espécie ou fase sem arte.
- O aparelho confere a versão do ETag, o tamanho informado, o limite de 400 KiB e decodifica o PNG em cinza de 8 bits, com 1264 × 1680 pixels em retrato.
- Uma gravação atômica guarda a versão e o PNG no mesmo arquivo, isolado por pareamento. Em falha de rede, de servidor ou de validação, o descanso mantém a última arte válida. Sem cache válido, usa a tela de descanso padrão.

#### Extensão planejada para os três layouts do Reader

O Reader solicita os dados com `X-FK-Descanso: 1` no `GET /pet` e pode enviar `X-FK-Livro` com a chave de integração do livro selecionado. O servidor resolve essa chave dentro da conta autenticada. Um livro sem ficha na conta não tem estatísticas por livro.

A resposta existente pode incluir `descanso`. Os campos são opcionais e números ausentes ou nulos aparecem como traço. O zero informado pelo servidor é um valor válido.

| Campo de `descanso` | Origem ou significado |
|---|---|
| `nome`, `data` | Nome e data do estado do pet, no formato de data já usado em `data_estado`. |
| `saude` | Estado do pet no app: `bem`, `ovo`, `fome`, `doente` ou `hiberna`. |
| `progresso_bp` | Progresso do roteiro vinculado ao pet, de 0 a 10.000. |
| `total.minutos`, `total.dias` | Duração registrada e dias distintos de leitura da conta. |
| `chave_livro`, `livro.minutos`, `livro.dias` | Duração registrada e dias distintos do livro solicitado. O Reader confere a chave antes de usar os dados. |

O progresso do livro aberto vem da posição local e funciona mesmo sem conexão. O Reader atualiza os dados do descanso junto ao cache do pet, inclusive quando o ETag do PNG se mantém. Os layouts com cartões usam a região do sprite no PNG atual, nas linhas 250 a 1169. Essa região precisa ser mantida enquanto esse formato estiver em uso.
- A revogação confirmada apaga a arte do pareamento. A tela de descanso consulta apenas o cache local.
- As duas rotas ficam fora da cota diária.

## 3. Autenticação (token de aparelho)

- Um token por aparelho, ligado à pessoa, escopo só da API de integração `[decidido: PED-01]`. Fase 1: um aparelho por pessoa; multi-aparelho é R2 em diante.
- Emissão: só na troca do código (seção 2.2), uma única vez. Servidor guarda só o hash.
- Uso: `Authorization: Bearer <token>` em toda chamada, menos `/pareamento/trocar` e `/pareamento/confirmar`.
- Guarda no aparelho: `credencial.json` (arquivo próprio, só com o token), escrita atômica, com `.bak` (`estrutura-dados-local.md` 8.3; decisão E7, que muda `arquitetura.md` seção 4). **O token nunca vai ao log, nunca vai a tela, nunca vai a mensagem de erro** (busca de strings proibidas, `arquitetura.md` seção 8). O prefixo `fkd_` permite checar isso por teste.
- Revogação: pela pessoa, no app. A próxima chamada devolve `401` `token_invalido`. O aparelho então:
  1. Entra em CONEXAO_PERDIDA.
  2. Mostra "Conexão perdida" e a tela de pareamento.
  3. **Preserva a fila inteira** e `livros.json`; apaga só o token.
  4. Depois de novo pareamento **da mesma conta** (mesmo `conta_ref`), envia o que ficou (`regras-de-sincronizacao.md`). Se a conta for outra, nada é enviado: vale a regra da fila de outra conta (seção 3.1).
- Diferenciar `token_invalido` de erro de rede é obrigatório (PED-01): só `401` com envelope válido e `codigo = token_invalido` revoga. Timeout, `5xx`, HTML e `403` do proxy não apagam o token.
- O servidor nunca aceita `pessoa`, `usuario` ou similar no corpo `[decidido: PED-01]`.

### 3.1 Fila de outra conta (decisão B6, 12/12/2026) `[proposta]`

Problema: a fila guarda anotações de uma pessoa. Se outra conta parear no mesmo aparelho, a fila não pode ir para a conta nova.

- Cada fila tem dono: o `conta_ref` fica no cabeçalho de `fila.jsonl` (e não só em `estado.json`, que pode se perder). Fila sem dono (registros criados antes do primeiro pareamento) é adotada pela primeira conta que parear.
- Ao concluir um pareamento, o aparelho compara o `conta_ref` de `pareado` com o da fila. Igual ou fila sem dono: segue normal. **Diferente: nada é enviado** (fila, vínculos, fichas, consulta) até a pessoa decidir.
- **Decisão: descartar com confirmação.** O aparelho mostra quantos registros ficaram da conta antiga e pergunta se apaga. Só apagando, com toque explícito, a fila é descartada (log `fila_descartada n=<n>`, só a contagem) e o envio começa. A saída segura é "Agora não": o pareamento é desfeito (o aparelho avisa `/aparelho/desparear`, para o servidor revogar o token recém-criado) e a fila antiga continua intacta, para a pessoa parear de novo na conta antiga e enviar. O aparelho **não** guarda a fila antiga em arquivo paralelo: uma cópia de dados de outra pessoa parada no aparelho não tem quem a envie e ficaria como vazamento por USB.
- O que se perde ao descartar é só o que a conta antiga ainda não recebeu; o que o servidor confirmou já está lá.
- Ao descartar, `livros.json` perde `ficha_id`, posição sincronizada e pendências (pertencem à conta antiga); título, autor, ISBN e formato ficam (vêm do arquivo do livro), e os livros voltam a NOVO.
- Desparear voluntário: pergunta "Apagar também o que ainda não foi enviado (N registros)?", com "Não" como padrão. Sem apagar, a fila fica parada e vale a regra acima no próximo pareamento.

## 4. Ciclo de vida de uma sincronização

### 4.1 Automática (tela de descanso)

Gatilhos e intervalos: `regras-de-sincronizacao.md`. Resumo: espera de 30 minutos na tela de descanso, no máximo um envio por descanso, intervalo mínimo de 15 minutos, só se houver dado novo.

Sequência completa de chamadas, estados da seção 5 de `arquitetura.md` entre parênteses:

```
Aparelho                                         Servidor
   |  (ARMADO) alarme RTC dispara                   |
   |  (AVALIANDO) dado novo? 15 min? já enviou?     |
   |  (CONECTANDO) liga Wi-Fi, espera conectar      |
   |  (PEDINDO_FICHAS) até 5 livros NOVO com fila   |
   |-- POST /livros/ficha (cada um) --------------->|
   |<-- ficha_id ------------------------------------|
   |  (ENVIANDO)                                    |
   |-- POST /lote (até 100 reg / 256 KB) ---------->|
   |<-- resultados por id e cota -------------------|
   |   (repete /lote enquanto houver fila e cota)   |
   |  (RESUMO_VINCULOS)                             |
   |-- POST /vinculos/resumo ---------------------->|
   |<-- lista: igual | mande -----------------------|
   |-- PUT /vinculos/lista (só se "mande") -------->|
   |<-- ok ------------------------------------------|
   |-- GET /pet ----------------------------------->|
   |<-- metadados ou sem_pet ------------------------|
   |-- GET /pet/png (se o cache precisa atualizar) >|
   |<-- PNG, 304 ou 204 -----------------------------|
   |  desliga o Wi-Fi                               |
   |  (OCIOSO) grava ultimo_envio_ts                |
```

Regras:

1. Pede a ficha dos livros NOVO que têm registro na fila (até 5, seção 2.8) e grava cada `ficha_id` em `livros.json`.
2. O aparelho monta o lote com os primeiros registros da fila (até 100 ou 256 KB), confere a cota local (seção 6.1) e envia.
3. Aplica o resultado: grava os ids `aplicado`, `ja_aplicado` e `rejeitado` em `fila_ack.json` por escrita atômica **antes** de enviar o próximo lote (ack por lote); mantém `retido`. A **compactação** da fila (reescrever sem os ids confirmados) roda **uma vez**, no fim do envio da sessão, e `montar_lote` ignora os ids que já estão no ack (`framework-codigo.md` 7.3; `estrutura-dados-local.md` 5.2).
4. Atualiza `desvio_s` e `ultimo_envio_ts` (hora corrigida).
5. Se o lote voltar `cota_diaria`, para os envios, mantém a fila e segue para o resumo de vínculos (que não conta na cota).
6. O envio automático **não** consulta nem aplica posição vinda do app.

### 4.2 Botão "Sincronizar" (Ajustes)

Mesmo caminho (inclusive a ficha dos livros NOVO antes do `/lote`, sem a exigência de ter registro na fila e com o limite de 20 por toque), com diferenças `[decidido]`: ignora a exigência de dado novo e o intervalo mínimo de 15 minutos não bloqueia um toque explícito da pessoa (a espera de 15 minutos vale entre envios automáticos; o toque manual é sempre atendido). Depois do resumo de vínculos (a consulta leva até 200 chaves por chamada; acima disso, mais de uma chamada, dentro do orçamento da sessão):

```
   |-- POST /progresso/consulta (todas as chaves) ------->|
   |<-- posições, pendências, apagados_30d ---------------|
   |  (PUXANDO) aplica posições; marca confirmações pendentes
   |  (OCIOSO ou CONFIRMACAO_PENDENTE)
```

Observação para o dev: `regras-de-sincronizacao.md` diz "intervalo mínimo de 15 minutos entre dois envios, qualquer que seja a origem". Esta especificação trata o botão como exceção explícita porque ele "envia na hora" (mesmo documento). Confirmar com o Rodrigo (seção 11, item 7); até lá, **implementar o botão sem a trava de 15 minutos** e deixar a trava num único ponto do código para mudar fácil.

### 4.3 Estados da pessoa na tela

O aparelho mostra mensagens curtas (textos da interface em `docs/telas-e-features.md`); o protocolo só fornece o `codigo`. Mapeamento principal: seção 5.2.

## 5. Erros, offline e timeout

### 5.1 Classes de falha

| Classe | Exemplos | Efeito |
|---|---|---|
| **Rede** | sem Wi-Fi, DNS falhou, conexão recusada, timeout, TLS falhou, resposta não-JSON, `5xx` sem envelope | Fila intacta; tenta no próximo gatilho |
| **Servidor temporário** | `503`, `429` com `retry_em_s` | Para a sessão; respeita `retry_em_s` |
| **Autenticação** | `401` `token_invalido` | CONEXAO_PERDIDA; fila preservada |
| **Contrato** | `400`, `404`, `413`, `426`, `422` | Não repete; log; aviso curto de "atualize o plugin" se `426` |
| **Cota** | `429` `cota_diaria` | Para os envios do dia; fila intacta |
| **Pareamento** | `situacao` expirado, bloqueado | Estados da seção 2.2 |

### 5.2 Códigos de erro (campo `erro.codigo`)

| HTTP | `codigo` | Quando | Ação do aparelho |
|---|---|---|---|
| 400 | `requisicao_invalida` | JSON quebrado ou campo obrigatório ausente | Não repete; log; bug do plugin |
| 401 | `token_invalido` | Token revogado, desconhecido ou ausente | CONEXAO_PERDIDA |
| 404 | `nao_encontrado` | Caminho que não existe | Log |
| 413 | `lote_grande_demais` | Mais de 100 registros ou 256 KB | Reduz o lote à metade e reenvia uma vez |
| 422 | `registro_invalido` | Só em erro de nível de requisição (registro ruim individual volta no lote como `rejeitado`) | Não repete |
| 426 | `versao_nao_suportada` | `X-FK-Plugin` velho demais | Aviso "Atualize o plugin"; para de sincronizar |
| 429 | `cota_diaria` | 2 MB ou 1000 registros do dia | Para os envios; mantém a fila |
| 429 | `muitas_requisicoes` | Limite de taxa (seção 6.3) | Espera `retry_em_s`, no máximo uma vez nesta sessão |
| 503 | `indisponivel` | Manutenção | Para a sessão; tenta no próximo gatilho |

### 5.3 Timeouts e novas tentativas

Valores iniciais `[proposta]`, a medir no Oasis (a medição de bateria, `medicao-e-logs.md`, só propõe mudança futura):

| Passo | Limite |
|---|---|
| Ligar o Wi-Fi e obter conexão | 20 s |
| Conectar ao servidor (TCP + TLS) | 10 s |
| Resposta de `/lote`, `/vinculos/*`, `/progresso/consulta`, `/livros/ficha` | 30 s no total cada |
| `GET /pet/png` | 60 s no total |
| Orçamento de toda a sessão de Wi-Fi (envio automático) | 120 s |

Novas tentativas na mesma sessão, só para falha de rede e `503`:

- Até **2 novas tentativas**, com espera de 2 s e depois 6 s (mais um pequeno sorteio de até 1 s).
- Nunca para `4xx`, exceto `413` (reduz o lote) e `429` (espera `retry_em_s`).
- Passando o orçamento de 120 s, encerra a sessão: desliga o Wi-Fi, fila intacta.
- **Sem laço de repetição fora dos gatilhos** `[decidido]`: não existe gatilho por conexão ao Wi-Fi. A próxima tentativa só vem no próximo gatilho (descanso de 30 minutos ou botão). Em falha consecutiva, o gatilho automático espera o dobro do intervalo, até 4 horas, e volta ao normal no primeiro sucesso. `[proposta]`

### 5.4 Offline

- O aparelho **sempre lê e anota** sem rede. Tudo vai para a fila (`fila.jsonl`), com `id` já definido.
- Sem Wi-Fi no momento do envio: CONECTANDO -> OCIOSO, aviso curto, fila mantida (`arquitetura.md` seção 5).
- A fila só é apagada depois do ack por `id` do servidor `[decidido]`.
- **Teto da fila:** com aviso e nada descartado em silêncio (`arquitetura.md` seção 10). O valor do teto fica para a implementação da fila; valor adotado na estrutura local: 5000 registros ou 4 MB, o que vier primeiro (`estrutura-dados-local.md` 6.1). `[aberto]`
- Pareamento offline: "Já digitei" sem Wi-Fi -> SEM_WIFI; novo toque com Wi-Fi ligado.
- Disco cheio: aviso curto, sem perder texto; a fila para de aceitar só o registro que não coube.

### 5.5 Recuperação de queda de energia ou conexão no meio

- Fila acrescenta com `fsync`; linha final truncada é descartada na leitura (checksum curto por linha).
- Se o aparelho desligar depois do envio e antes de gravar o ack, no próximo envio os mesmos `id` voltam como `ja_aplicado`. Sem duplicação.
- Resposta perdida no `/pareamento/trocar` com `pareado`: ver 2.2 (token não recuperável; novo código).

## 6. Rate limiting e cota diária

### 6.1 Cota por aparelho, por dia `[decidido, valor a revisar]`

- **2 MB e 1000 registros**, por aparelho, por dia. Estimativa inicial, a revisar com o `comercial` antes do lançamento aberto; **o valor ainda não foi levado ao comercial** (`regras-de-sincronizacao.md`, "Pendente").
- O servidor é a autoridade (PED-13). O aparelho também conta localmente (`contador_dia` em `estado.json`) só para não gastar Wi-Fi à toa; se o local discordar do servidor, **vale o do servidor**.
- **O que conta** `[proposta]`:
  - Bytes: tamanho do corpo JSON recebido em `/lote`, em bytes UTF-8, antes de qualquer compressão.
  - Registros: os `aplicado`. `ja_aplicado` e `rejeitado` não contam; `retido` conta ao ser aplicado.
- **O que não conta** `[decidido]`: vínculos (resumo e lista). Também não contam, por proposta: pareamento, `/aparelho/*`, `/progresso/consulta`, `/livros/ficha` e o PNG do pet.
- **Quando reinicia:** `reinicia_em` na resposta. Proposta: 00:00 no horário de Brasília, em UTC `03:00Z`. `[aberto]` (item 8 da seção 11). O aparelho usa o `reinicia_em` do servidor, não calcula.
- **Estouro:** se um lote passar do limite, o servidor aplica o que cabe, devolve o restante como `retido` com a cota cheia, e o aparelho para os envios do dia. Se a cota já estava cheia, devolve `429` `cota_diaria` com `retry_em_s` até o reinício.
- Aparelho cheio: aviso curto ("Limite do dia"), fila intacta, envia de novo depois do reinício. Os vínculos continuam sendo enviados.

### 6.2 Aviso ao aparelho antes de estourar

Toda resposta de `/lote` traz `cota`. O aparelho compara: acima de 80% mostra aviso discreto nos Ajustes (não interrompe leitura). Só texto curto; sem pop-up durante a leitura.

### 6.3 Limite de taxa (proteção) `[proposta]`

- Por token: 60 requisições por minuto. Muito acima do uso real (uma sessão faz cerca de 3 a 8).
- Por endereço, em `/pareamento/trocar`: 10 por minuto. Quem toca "Já digitei" repetidamente recebe `muitas_requisicoes`; o aparelho mostra "Espere um pouco" e reabilita o botão em `retry_em_s`.
- Resposta: `429`, `muitas_requisicoes`, com `retry_em_s` e o cabeçalho `Retry-After`.

## 7. Exemplos práticos

Os valores são fictícios. `curl` só ilustra: o plugin usa o HTTP do KOReader (seção 9).

### 7.1 Pareamento (código -> token)

1. A pessoa abre Pareamento no aparelho. O aparelho gera `K7MQ3TW4`, grava `pareamento` em `estado.json` (estado AGUARDANDO_CODIGO) e mostra o código e "Digite no app do FlipKin: Ajustes, Conectar aparelho". **Nenhuma chamada de rede.**
2. A pessoa digita `K7MQ3TW4` (ou `k7mq-3tw4`) no app. O app chama:

```
POST /integracao/v1/pareamento/confirmar     (sessão do app)
{ "codigo": "k7mq-3tw4" }
-> { "ok": true, "dados": { "resultado": "confirmado" } }
```

3. A pessoa toca em "Já digitei" no aparelho (liga o Wi-Fi se preciso). Se o app ainda não confirmou:

```bash
curl -sS https://flipkin.example/integracao/v1/pareamento/trocar \
  -H 'Content-Type: application/json' \
  -H 'X-FK-Protocolo: 1' -H 'X-FK-Plugin: 0.1.0' -H 'X-FK-Aparelho: K7MQ3TW4XA' \
  -d '{"codigo":"K7MQ3TW4","aparelho_id":"K7MQ3TW4XA","nome_aparelho":"Oasis da sala","gerado_em":"2026-12-12T14:55:10Z"}'
```

```json
{ "ok": true, "hora": "2026-12-12T14:55:30Z", "dados": { "situacao": "aguardando" } }
```

O aparelho mostra "Ainda não apareceu no app" e continua em AGUARDANDO_CODIGO. Nada é consultado sozinho.

4. Depois da confirmação no app, novo toque em "Já digitei": mesma requisição, nova resposta:

```json
{
  "ok": true,
  "hora": "2026-12-12T14:56:40Z",
  "dados": {
    "situacao": "pareado",
    "token": "fkd_EXEMPLO",
    "cota": { "bytes_limite": 2097152, "registros_limite": 1000 }
  }
}
```

O aparelho grava o token (atômico), calcula `desvio_s` pela `hora`, passa a PAREADO e mostra "Pareado".

5. Se passarem 10 minutos: AGUARDANDO_CODIGO -> EXPIRADO; novo código só por toque.

### 7.2 Envio de progresso (automático, depois do descanso)

Situação: a pessoa leu até 42,31% do livro `md5p:3f2a9c0b` e deixou o aparelho em descanso por 30 minutos. Há 2 registros na fila.

```bash
curl -sS https://flipkin.example/integracao/v1/lote \
  -H 'Authorization: Bearer fkd_EXEMPLO' \
  -H 'Content-Type: application/json' \
  -H 'X-FK-Protocolo: 1' -H 'X-FK-Plugin: 0.1.0' -H 'X-FK-Aparelho: K7MQ3TW4XA' \
  -d '{
    "lote_id": "K7MQ3TW4XA-b-000120",
    "registros": [
      {"id":"K7MQ3TW4XA-000120","tipo":"progresso","chave_livro":"md5p:3f2a9c0b","criado_em":"2026-12-12T14:20:00Z","pos_bp":4231},
      {"id":"K7MQ3TW4XA-000121","tipo":"sessao","chave_livro":"md5p:3f2a9c0b","criado_em":"2026-12-12T14:21:00Z","inicio":"2026-12-12T13:40:00Z","fim":"2026-12-12T14:20:00Z","pos_ini_bp":3980,"pos_fim_bp":4231}
    ]
  }'
```

```json
{
  "ok": true,
  "hora": "2026-12-12T15:01:00Z",
  "dados": {
    "resultados": [
      {"id":"K7MQ3TW4XA-000120","situacao":"aplicado"},
      {"id":"K7MQ3TW4XA-000121","situacao":"aplicado"}
    ],
    "cota": {"bytes_usados":20112,"bytes_limite":2097152,"registros_usados":40,"registros_limite":1000,"reinicia_em":"2026-12-13T03:00:00Z"}
  }
}
```

O aparelho: remove os 2 ids da fila, grava `fila_ack.json`, atualiza `ultimo_envio_ts` e o `contador_dia`, consulta `GET /pet` e, se a versão da arte difere da versão em cache, baixa o PNG:

```bash
curl -sS -H 'Authorization: Bearer fkd_EXEMPLO' -H 'If-None-Match: "0123456789ab"' \
  https://flipkin.example/integracao/v1/pet/png -o pet.tmp
```

Valida o PNG, grava a versão e a arte juntas com troca atômica e desliga o Wi-Fi.

**Reenvio após queda** (a conexão caiu antes de o aparelho receber a resposta): o aparelho reenvia o mesmo lote; a resposta vem com `ja_aplicado` nos dois ids e `cota` sem mudança. Nada é duplicado.

### 7.3 Sincronização de livros (botão "Sincronizar")

Situação: 2 livros no aparelho; um deles (`md5p:ffff0000`) é novo, sem ficha.

1. (Antes de tudo, `POST /livros/ficha` para o livro novo, ver o passo 3.) `POST /lote` com o que estiver na fila (como em 7.2).
2. `POST /vinculos/resumo`:

```json
{ "hash_vinculos": "sha256:9c1f...", "quantidade": 2 }
```

Resposta `{ "dados": { "lista": "mande" } }` (o resumo mudou). Então `PUT /vinculos/lista` com os 2 livros (seção 2.6) e resposta `{ "ok": true }`.

3. Livro novo: já na abertura da sessão, **antes** do `/lote`, o aparelho chamou `POST /livros/ficha` (seção 2.8) e recebeu `ficha_id: "f_9001"`; assim o lote do passo 1 já levou os registros desse livro como `aplicado`. (Se a ficha falhasse, os registros do livro voltariam `retido` e ficariam para a próxima sessão.)
4. Puxar do app:

```json
POST /progresso/consulta
{ "chaves": ["md5p:3f2a9c0b", "md5p:ffff0000"] }
```

```json
{
  "ok": true,
  "hora": "2026-12-12T15:03:00Z",
  "dados": {
    "livros": [
      {"chave_livro":"md5p:3f2a9c0b","conhecido":true,"ficha_id":"f_8821","pos_bp":4800,"total_paginas":256,"confirmacao_pendente":false},
      {"chave_livro":"md5p:ffff0000","conhecido":true,"ficha_id":"f_9001","pos_bp":0,"total_paginas":null,"confirmacao_pendente":false}
    ],
    "apagados_30d": 3
  }
}
```

5. O primeiro livro estava em 42,31% no aparelho e o app tem 48,00% (mais avançado, sem pendência): o aparelho aplica 4800 e passa a abrir ali. Os Ajustes mostram "3 apagados recentemente" (só contagem). Estado final: OCIOSO.

**Variante com conflito:** se o app tivesse 15,00% e o aparelho 30,00%, a resposta traria `confirmacao_pendente: true` e `pos_bp_aparelho`. O aparelho não aplica nada, abre o livro na última posição local e termina em CONFIRMACAO_PENDENTE; a pergunta com os dois valores fica no app.

### 7.4 Token revogado no meio do envio

```
POST /lote  -> 401
{ "ok": false, "hora": "2026-12-12T15:10:00Z",
  "erro": { "codigo": "token_invalido", "mensagem": "Token revogado." } }
```

O aparelho: apaga só o token, mostra "Conexão perdida", volta ao pareamento, mantém a fila. Depois do novo código e da troca, o próximo envio manda a fila inteira.

## 8. Privacidade e logs

- No log do aparelho e do servidor: só identificadores e contagens. Nunca título, nota, citação, nome de arquivo ou token (`medicao-e-logs.md`).
- Eventos de log do protocolo (aparelho): `lote_enviado n=<registros> bytes=<bytes>`, `lote_aplicado a=<n> ja=<n> rej=<n> ret=<n>`, `erro codigo=<codigo> http=<status>`, `conexao_perdida`, `pareado`, `cota_cheia`, `desvio_s=<n>`.
- Servidor: contagens por aparelho e por dia (envios, registros, falhas, vínculos à parte).
- Dados de vínculo: só título, autor, ISBN, formato, nome do aparelho, estado e data da última sincronização `[decidido]`.
- O corpo de uma requisição nunca é registrado, nem em erro.
- Distribuição pública do plugin depende do parecer 7 do advogado (`docs/parecer-advogado.md`).

## 9. Notas de implementação (plugin)

Para o dev. As provas S1 a S5 ainda não foram executadas; o que depende do aparelho está na seção 11.

- Camadas: o módulo `sync` (núcleo) não conhece HTTP. Ele chama a interface `rede` injetada com `rede.requisitar{metodo, caminho, cabecalhos, corpo, timeout}` e recebe `{status, cabecalhos, corpo, erro_rede}`. O adaptador `a_rede` implementa isso com o HTTP do KOReader (`socket.http` / `ssl.https` com `ltn12`, timeouts do `socketutil`) e liga/desliga o Wi-Fi.
- O servidor falso (seção 10) implementa a mesma interface, para testar o núcleo fora do aparelho com `busted`.
- Funções do núcleo a escrever (nomes sugeridos): `pareamento.gerar_codigo()`, `pareamento.trocar()`, `fila.montar_lote(limite_reg, limite_bytes)`, `fila.aplicar_resultados(resultados)`, `sync.enviar_lote()`, `vinculos.hash()`, `sync.puxar()`.
- Gerador do código: fonte aleatória do sistema (`/dev/urandom` ou equivalente). O alfabeto tem **27** símbolos, e 256 não é múltiplo de 27 (256 = 9 x 27 + 13), então `byte % 27` teria viés. Regra: descarta todo byte maior ou igual a 243 (27 x 9) e usa `byte % 27` nos demais. Se os bytes acabarem antes de completar as 8 posições, pede mais bytes; nunca completa com valor fixo. O mesmo vale para o `aparelho_id`. Teste: com bytes fixos conhecidos, os bytes 243 a 255 são descartados e cada símbolo sai com a mesma frequência numa amostra grande.
- JSON: módulo próprio `json` do núcleo (sem dependência do KOReader), com inteiros sem ponto flutuante para `pos_bp`.
- Cabeçalho `X-FK-Plugin`: versão única em um só lugar do código.
- Respostas desconhecidas: campos extras são ignorados (compatível para a frente); campo obrigatório ausente em resposta é tratado como falha de contrato e não apaga nada da fila.

## 10. Servidor falso e testes do contrato

O servidor falso (item 4 da ordem de construção) deve reproduzir, no mínimo:

1. Pareamento: `aguardando`, `pareado`, `expirado`, `bloqueado`, `usado`; token entregue uma única vez.
2. Lote: aplicado, `ja_aplicado` (reenvio do mesmo lote), `retido`, `rejeitado`, lote que volta `413`, resposta cortada no meio.
3. Posição: avanço, recuo com `confirmacao_pendente`, livro `conhecido: false`.
4. Vínculos: resumo `igual` e `mande`.
5. Cota: 80%, estouro no meio do lote, `429 cota_diaria`.
6. Erros: `401 token_invalido`, `426`, `503`, `429 muitas_requisicoes`, resposta HTML com 200 (portal de Wi-Fi), timeout.
7. Relógio: servidor com `hora` adiantada e atrasada em relação ao aparelho.

Testes de contrato mínimos:

- Reenviar o mesmo lote não altera a fila nem a cota.
- Token revogado preserva a fila inteira.
- Resposta não-JSON nunca revoga token nem apaga fila.
- Nenhuma requisição contém nome ou caminho de arquivo; nenhum log contém título, nota, citação, nome de arquivo ou `fkd_`.
- Lote nunca passa de 100 registros nem de 256 KB.
- Citação acima de 280 caracteres nunca entra na fila.

## 11. Pendências e decisões abertas

1. **Registro do código antes da digitação (PED-02 contra `decisoes-api.md`):** esta especificação segue `decisoes-api.md` (o servidor só conhece o código quando o app o envia). Confirmar com o gerente do `flipkin`; se ele preferir registrar antes, o fluxo ganha uma chamada e liga o Wi-Fi ao abrir o pareamento, contra o objetivo de D1.
2. **Como o aparelho fica sabendo de BLOQUEADO:** as 5 tentativas erradas ocorrem na digitação, que é feita no app. O aparelho só vê `aguardando` (código não chegou) ou `expirado`. Proposta: o servidor responde `bloqueado` a `/pareamento/trocar` quando a pessoa dona de uma confirmação recente está bloqueada, e o app mostra o bloqueio na tela "Conectar aparelho". Se isso não for possível sem identificar a pessoa, o estado BLOQUEADO do aparelho (`arquitetura.md`, seção 5) só existe no app, e o aparelho cai em EXPIRADO. Decisão do `flipkin` com o `qa` de segurança.
3. **Token perdido na resposta de `/pareamento/trocar`:** aceito (novo código). Alternativa, se incomodar: guardar o token cifrado por 2 minutos e entregá-lo a um reenvio idêntico.
4. **Prova S1:** confirmar que o KOReader do Oasis oferece cliente HTTPS com validação de certificado (cadeia de CA instalada), SHA-256 e gerador aleatório do sistema, e o algoritmo de `chave_livro`. Sem validação de certificado a especificação não vale; nunca desligar a verificação.
5. **Prova S3:** tempo real para o Wi-Fi conectar após o alarme RTC decide os limites de 20 s e 120 s da seção 5.3.
6. **Teto da fila local** (5000 registros ou 4 MB) e política de aviso.
7. **Botão "Sincronizar" e o intervalo de 15 minutos:** `regras-de-sincronizacao.md` diz "qualquer que seja a origem" e também que o botão "envia na hora". Esta especificação libera o botão. Decisão do Rodrigo.
8. **Horário de reinício da cota** (proposta: 00:00 de Brasília) e **valor da cota** (2 MB e 1000 registros, ainda não consultado com o `comercial`).
9. **Nomes finais de endpoint e de campo:** do FlipKin. As issues dos PED-01 a PED-15 estão vinculadas no [mapa de pedidos](pedidos-ao-flipkin.md#resumo).
10. **Formato da arte do pet.** O contrato da seção 2.9 fixa o limite de 400 KiB. O servidor entrega os identificadores de espécie e fase usados para escolher a arte.
11. **Parecer 7 do advogado** pendente: não distribuir o plugin antes.
12. **Multi-aparelho (R2 em diante):** o protocolo já traz `aparelho_id` em tudo; mudança prevista é só a lista de aparelhos e a regra de conflito entre aparelhos (as regras de criar, editar, apagar já valem).
13. **`conta_ref` na resposta `pareado` (B6):** pedido novo ao FlipKin (campo opaco e estável por conta). Sem ele, o aparelho não consegue saber se a fila é da mesma conta, e a decisão de descartar com confirmação (seção 3.1) não tem como ser aplicada; nesse caso a regra provisória é tratar toda conta nova como "diferente" e perguntar.
14. **Ficha automática (B2):** limites de 5 por sessão automática e 20 por toque, e a chamada antes do `/lote`, são propostas; medir o custo de TLS por chamada em S3.

## 12. Histórico

- 12/12/2026: versão inicial, derivada de `arquitetura.md`, `decisoes-api.md`, `regras-de-sincronizacao.md` e `pedidos-ao-flipkin.md`.
- 12/12/2026: revisão. Ficha automática antes do lote (B2); fila de outra conta descartada com confirmação e `conta_ref` (B6); `livro_sem_ficha` sempre `retido`; `chave_livro` em todo registro; alfabeto do código tem 27 símbolos (amostragem com rejeição); token em `credencial.json`; `seq` por bloco; ack por lote e compactação no fim; `lote_id` determinístico; teto de fila de 4 MB.
