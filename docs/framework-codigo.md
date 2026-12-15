# Framework de código do plugin (aparelho)

Status: especificação de projeto de código, 12/12/2026. Nenhum código de produção. Deriva de `docs/arquitetura.md` (seções 2, 3, 5, 8 e 9), `docs/protocolo-comunicacao.md` (seções 1.4, 2.5, 4, 5 e 10), `docs/estrutura-dados-local.md` (seções 5, 6 e 9) e `docs/regras-de-sincronizacao.md`. Termos: glossário em `docs/projeto.md`. KOReader e Kindle são nome técnico interno.

Marcas (as mesmas dos outros documentos): `[herdado]` já está em documento aprovado e aqui só se detalha; `[proposta]` é desta especificação e precisa de aceite; `[aberto]` depende das provas S1 a S5 no aparelho ou de decisão de outra pessoa (seção 11).

Aviso sobre nomes da plataforma: este repositório não contém o código do KOReader. Os nomes de módulos e eventos do KOReader citados (por exemplo `UIManager`, `WakeupMgr`, `NetworkMgr`, `onSuspend`) vêm do conhecimento geral da API pública e **precisam ser conferidos contra a versão fixada** na prova S1 (`docs/projeto.md`, "Fronteira com o KOReader", regra 2). Eles aparecem só dentro dos adaptadores; o resto do desenho não depende deles. Onde um nome é suposição, a marca é `[aberto]`.

## 1. Princípios (invariantes do código)

Cada princípio vira teste ou verificação automática (seção 10).

| # | Princípio | Consequência no código |
|---|---|---|
| P1 | **Nada roda sem um evento.** Sem laço de espera, sem `sleep`, sem temporizador recorrente, sem leitura periódica. | O plugin só reage a eventos do KOReader e ao alarme RTC. O único agendamento é o alarme único do descanso (5.3). |
| P2 | **Gravar nunca depende de rede.** Todo dado da pessoa entra na fila local, esteja o Wi-Fi como estiver. | Não existe "modo offline" no código de gravação; offline é só a ausência de uma sessão de rede. |
| P3 | **Rede só dentro de uma sessão com prazo.** Wi-Fi ligado só entre `abrir` e `fechar`, e `fechar` roda em qualquer saída (sucesso, erro, exceção). | Sessão de rede em `try/finally` (5.4). Orçamento de 120 s `[herdado: protocolo 5.3]`. |
| P4 | **Ordem de gravação é parte do contrato.** Criar: reserva de `seq` antes, registro na fila depois. Consumir: ack antes de compactar, compactar antes do estado. | Lista de ações com barreira de gravação (4.3); teste de ordem no sistema de arquivos falso (10.2). |
| P5 | **Idempotência em toda fronteira.** Reenviar nunca duplica; recarregar nunca duplica. | Id único por registro; `ja_aplicado`; limpezas e migrações idempotentes (6.2 e 8). |
| P6 | **Um escritor, uma thread.** Não há concorrência real; há reentrada, e ela é tratada. | Núcleo singleton do processo, despacho de eventos até o fim (run-to-completion), fila de eventos em memória (6.4). |
| P7 | **Núcleo puro, efeitos nas pontas.** Regra de negócio são funções que recebem dados e devolvem dados e uma lista de ações. | Máquinas `passo(estado, ctx, ev) -> estado', ctx', acoes` (seção 7). |
| P8 | **Nada falha em silêncio e nada derruba o KOReader.** | Adaptadores nunca lançam erro; entradas de evento protegidas por `xpcall`; disjuntor após falhas repetidas (4.5). |
| P9 | **Silêncio de tela durante o descanso.** O envio automático não desenha nada. | `a_ui` em modo silencioso; avisos ficam guardados para o próximo despertar da pessoa (5.4). |
| P10 | **Nenhum dado pessoal em log, mensagem de erro ou nome de arquivo.** | Log só com identificadores e contagens; chaves de livro só como chave de tabela (`estrutura-dados-local.md` 8.6). |

## 2. Visão de alto nível

### 2.1 Camadas e fluxo de um evento

```
 KOReader (UIManager, eventos, WakeupMgr, NetworkMgr)         [não é nosso]
        |  evento (ex.: onSuspend)                    ^ chamada de API
        v                                              |
 +--------------------------------------------------------------+
 | Adaptadores (a_*): traduzem evento da plataforma em evento   |
 | do núcleo e ação do núcleo em chamada da plataforma.         |
 | Sem regra de negócio. Nunca lançam erro. Só aqui há require  |
 | de módulo do KOReader.                                       |
 +--------------------------------+-----------------------------+
                                  | despachar(ev)  /  executar(acoes)
 +--------------------------------v-----------------------------+
 | app (núcleo): fila de eventos + executor                     |
 |   maquinas: pareamento, sync, (livro derivado)               |
 |   decisão pura: politica, agenda, backoff, classificador     |
 |   dados: estado, fila, livros, vinculos, descanso_img        |
 +--------------------------------------------------------------+
        usa só as dependências injetadas (seção 3)
```

Um evento entra, o núcleo calcula a transição (pura), devolve ações (dados), o executor cumpre as ações em ordem usando as dependências injetadas. Se uma ação produz um resultado (resposta HTTP, Wi-Fi conectado), ele volta como novo evento. Termina quando não há mais eventos internos. Então o plugin não faz nada até o próximo evento externo.

### 2.2 Estrutura de pastas `[proposta]`

```
plugin/
  flipkin.koplugin/            só código; nenhum dado (estrutura-dados-local 3.1)
    _meta.lua                  nome e descrição para o KOReader
    main.lua                   WidgetContainer fino: liga eventos aos adaptadores
    raiz.lua                   raiz de composição: monta deps e o núcleo (único lugar)
    nucleo/
      app.lua                  despacho, fila de eventos, executor, disjuntor
      maquina.lua              motor das máquinas (passo puro)
      pareamento.lua           tabela de transições do pareamento
      sync.lua                 tabela de transições do sincronismo
      politica.lua             regras puras: dado novo, 15 min, 30 min, cota, bateria
      agenda.lua               quando armar o alarme; classificador de despertar
      backoff.lua              intervalo após falhas consecutivas
      resposta.lua             classifica resposta do servidor (classe de falha)
      estado.lua posicao.lua hash.lua fila.lua vinculos.lua
      descanso_img.lua log.lua json.lua migracao.lua
    adaptadores/
      a_reader.lua a_ui.lua a_rede.lua a_alarme.lua a_energia.lua a_fs.lua
  spec/                        busted, fora do aparelho
    fakes/                     relogio, fs (com queda), rede (servidor falso), alarme, energia, ui, reader
    nucleo/ ...                um arquivo de teste por módulo
    propriedades/              queda de energia exaustiva, invariantes
```

Mudanças em relação à tabela de módulos de `arquitetura.md` seção 3: acrescentam-se `app`, `maquina`, `politica`, `agenda`, `backoff`, `resposta` e `migracao`. Nenhum importa o KOReader. `[proposta]`

### 2.3 Instância única do núcleo `[proposta, aberto: S1]`

O KOReader cria uma instância do plugin para o gerenciador de arquivos e outra para cada leitor de livro, e destrói a instância ao fechar o livro. O alarme RTC, porém, vive mais que qualquer instância. Se o callback do alarme apontar para uma instância destruída, o envio não acontece, ou acontece com estado velho.

Regra: o núcleo é **um singleton do processo**, criado uma vez em `raiz.lua` e guardado em `package.loaded["flipkin.raiz"]`. `main.lua` (a instância do widget) só repassa eventos e se registra e se retira do núcleo no `init` e no `onCloseWidget`. Callbacks de alarme, de rede e de qualquer agendamento apontam para o singleton, nunca para o widget. S1 confirma o ciclo de vida real.

Na inicialização do singleton: `a_alarme.cancelar_todos_nossos()`. Um alarme RTC de uma execução anterior que caiu pode ter ficado armado no relógio de hardware, e acordaria o aparelho sem ninguém para tratá-lo.

## 3. Dependências injetadas (contratos)

Regra `[herdado: arquitetura.md seção 2]`: o núcleo recebe tudo por um único argumento `deps`. Nunca faz `require` de plataforma, nunca chama `os.time`, `io.open`, `math.random` nem HTTP diretamente. Teste de lint (10.4) falha se achar essas chamadas em `nucleo/`.

Convenção de retorno: funções de dependência **nunca lançam**. Sucesso: `valor` (ou `true`). Falha: `nil, motivo` (`motivo` é um código curto em minúsculas, sem dado pessoal).

```lua
deps = {
  relogio = {
    agora_utc = function() end,   -- segundos epoch do relógio do aparelho (pode estar errado)
    mono      = function() end,   -- relógio monotônico que conta o sono, se existir (aberto S3)
  },
  fs = {                          -- a_fs; caminhos relativos à pasta raiz, nunca absolutos
    ler        = function(nome) end,                 -- string | nil, motivo
    acrescentar= function(nome, linha) end,          -- append + flush + fsync
    gravar_atomico = function(nome, conteudo) end,   -- .tmp, fsync, .bak, rename (estrutura 5.1)
    renomear   = function(de, para) end,
    remover    = function(nome) end,
    existe     = function(nome) end,
    tamanho    = function(nome) end,
    espaco_livre = function() end,
    linhas     = function(nome) end,                 -- iterador sem carregar tudo
  },
  rede = {                        -- a_rede; o núcleo não conhece Wi-Fi nem socket
    ligar_wifi   = function(prazo_s) end,   -- true | nil, "sem_wifi"|"timeout"
    desligar_wifi= function() end,
    wifi_ligado  = function() end,
    requisitar   = function(req) end,       -- {metodo, caminho, cabecalhos, corpo, timeout_s}
                                            -- -> {status, cabecalhos, corpo} | nil, "rede"|"timeout"|"tls"
  },
  alarme = {
    armar    = function(em_s) end,          -- um alarme por vez; arma de novo = substitui
    cancelar = function() end,
    -- o disparo chega como evento {tipo="alarme"}; o adaptador não guarda função do núcleo
  },
  energia = {
    nivel_bateria = function() end,         -- 0..100
    carregando    = function() end,
    nao_dormir    = function() end,         -- retorna ficha; vale só dentro da sessão
    liberar       = function(ficha) end,
    dormir        = function() end,         -- devolve o aparelho ao repouso depois do alarme
  },
  ui = {
    modo_silencioso = function(sim) end,    -- true: nada é desenhado
    aviso   = function(chave, args) end,    -- chave de texto, nunca texto cru
    progresso = function(chave) end,
  },
  reader = {
    livro_aberto  = function() end,         -- {chave_livro=...} | nil  (caminho nunca sai do adaptador)
    posicao_atual = function() end,         -- pos_bp inteiro | nil, motivo (EPUB malformado)
    anotacoes     = function(chave) end,    -- lista com id estável, só no pedido
    ler_epub_meta = function() end,         -- do livro ABERTO: título, autor, ISBN, formato, total estimado.
                                            -- Só no evento livro_aberto; em sessão de rede o livro não está aberto,
                                            -- por isso o resultado é gravado em livros.json (estrutura 4.3)
  },
  aleatorio = { bytes = function(n) end },  -- fonte do sistema, não os.time (protocolo 2.2)
  cripto    = { sha256 = function(s) end, hmac_hex = function(chave_bin, msg) end, crc32 = function(s) end },   -- S1 decide se é Lua puro; hmac_hex vem de ffi/sha2 (chave_livro k1:)
  config    = { versao_plugin = "0.1.0", base_url = "https://..." },
}
```

Regras:

- `fs` recebe **nome lógico** (`"fila.jsonl"`), não caminho. Quem monta o caminho absoluto é o adaptador, a partir de `DataStorage:getDataDir()`. O núcleo não tem como sair da pasta (`estrutura-dados-local.md` 8.6).
- `reader.livro_aberto()` entrega a `chave_livro` já calculada (`k1:` por HMAC-SHA256 da impressão parcial com o `segredo_chave`; sem segredo, `nil`); o caminho do arquivo fica dentro do adaptador e não é guardado (decidido).
- `ui.aviso` recebe uma **chave** de texto (`"aviso.sem_wifi"`). Os textos em pt, en e es ficam no adaptador. Isso mantém o núcleo sem texto de interface e permite testar por chave.
- Um fake de cada dependência fica em `spec/fakes/` e implementa o mesmo contrato, com gravação das chamadas para o teste verificar ordem e contagem.

## 4. Funções puras, ações e executor

### 4.1 Onde fica cada coisa

| Tipo | Regra | Exemplos |
|---|---|---|
| Puro | Só lê argumentos, só devolve valor. Sem `deps`, sem estado global, sem relógio. | `politica.dado_novo`, `politica.pode_enviar`, `agenda.quando_armar`, `agenda.classificar_despertar`, `backoff.proximo`, `resposta.classificar`, `fila.montar_lote` (sobre uma visão em memória), `vinculos.hash`, `posicao.pos_bp` (recebe os números), `json.codificar`, `migracao.migrar[n]` |
| Máquina | Puro. `passo(def, estado, ctx, ev) -> estado', ctx', acoes`. | `pareamento`, `sync` |
| Efeito | Só o executor e os adaptadores falam com o mundo. | `fs.gravar_atomico`, `rede.requisitar`, `alarme.armar` |

Dado que entra num puro vem pronto: o relógio vira número (`agora`), o conteúdo da fila vira tabela. O puro não pergunta nada a ninguém.

### 4.2 Motor da máquina

```lua
-- nucleo/maquina.lua   (puro)
-- def = { inicial = "OCIOSO",
--         t = { [estado] = { [tipo_de_evento] = function(ctx, ev) -> novo_estado, ctx_patch, acoes end } },
--         global = { [tipo_de_evento] = function(estado, ctx, ev) ... end } }
function M.passo(def, estado, ctx, ev)
  local f = (def.t[estado] or {})[ev.tipo]
  if f then
    local novo, patch, acoes = f(ctx, ev)
    return novo or estado, merge(ctx, patch), acoes or {}
  end
  local g = def.global[ev.tipo]
  if g then
    local novo, patch, acoes = g(estado, ctx, ev)
    return novo or estado, merge(ctx, patch), acoes or {}
  end
  -- evento sem transição: não é erro; é registrado e ignorado
  return estado, ctx, { {k="log", ev="evento_ignorado", kv={e=estado, t=ev.tipo}} }
end
```

`merge` devolve cópia rasa; o `ctx` antigo não é alterado. Teste de tabela: para cada `(estado, evento)` documentado em `arquitetura.md` seção 5, existe uma linha na tabela do código e um teste. Para cada `(estado, evento)` não documentado, o resultado é "ignorado com log" (teste de completude).

### 4.3 Ações e executor

Vocabulário fechado de ações (cada `k` tem um tratador no executor):

| `k` | Faz | Observação |
|---|---|---|
| `gravar` | `fs.gravar_atomico` de `estado`, `credencial`, `livros`, `fila_ack` ou `meta` | **Barreira** |
| `fila_acrescentar` | `fs.acrescentar("fila.jsonl", linha)` | **Barreira** |
| `fila_compactar` | reescreve a fila sem os ids confirmados | **Barreira** |
| `reservar_seq` | grava `seq_reservado` em `estado.json` | **Barreira** |
| `fila_descartar` | apaga a fila de outra conta, grava o cabeçalho com o `conta_ref` novo e limpa as fichas de `livros.json`; só depois de `conta_apagar_confirmado` (7.2) | **Barreira** |
| `wifi_ligar`, `wifi_desligar` | `rede.*` | Devolve evento `wifi_ok` ou `wifi_falhou` |
| `http` | `rede.requisitar` com prazo restante | Devolve evento `http_resp` ou `http_erro` |
| `alarme_armar`, `alarme_cancelar` | `alarme.*` | |
| `nao_dormir`, `liberar`, `dormir` | `energia.*` | |
| `aviso` | `ui.aviso` ou, em modo silencioso, guarda em `estado.aviso_pendente` | |
| `log` | `log.escrever` | Sem fsync (estrutura 5.3) |

**Regra de barreira:** as ações de uma lista rodam na ordem. Uma ação de barreira que falha **descarta o resto da lista** e emite o evento `falha_gravacao{motivo}`. Assim, "gravar o ack e depois compactar" nunca compacta sem o ack, e "gravar na fila e depois mostrar 'Anotado'" nunca confirma o que não gravou. A ordem de gravação (P4) é a ordem das ações na lista devolvida pela máquina, e o teste confere isso (10.2).

### 4.4 Despacho e reentrada

```lua
-- nucleo/app.lua
local ocupado, pendentes = false, fila_de_eventos()

function App.despachar(ev)                 -- único ponto de entrada de eventos
  pendentes:empurrar(ev)
  if ocupado then return end               -- reentrada: o laço de baixo cuida
  ocupado = true
  local ok, err = xpcall(function()
    while not pendentes:vazia() do         -- esgota eventos internos; termina sempre
      local e = pendentes:tirar()
      for _, m in ipairs(maquinas_que_assinam(e.tipo)) do
        local est, ctx, acoes = Maquina.passo(m.def, m.estado, m.ctx, e)
        m.estado, m.ctx = est, ctx
        executar(acoes)                    -- pode empurrar eventos de retorno
      end
    end
  end, erro_sem_dado_pessoal)
  ocupado = false
  if not ok then disjuntor.registrar(err); encerrar_sessao_de_rede_se_aberta() end
end
```

O `while` acima não é espera: só consome eventos que o próprio processamento produziu, e cada passo consome um evento. Os eventos que chegam do KOReader enquanto `ocupado` é verdadeiro (por exemplo, um toque durante uma chamada HTTP bloqueante) esperam na fila de eventos e são tratados depois, na ordem de chegada.

### 4.5 Erros e disjuntor

- `erro_sem_dado_pessoal(err)`: do erro guarda só `arquivo:linha` e o nome do módulo. A mensagem pode conter trecho de conteúdo (por exemplo, erro ao decodificar JSON de uma nota) e por isso nunca vai ao log (P10).
- **Disjuntor:** 3 erros internos seguidos desativam o envio automático e o alarme até o KOReader reiniciar. Leitura e gravação na fila continuam. Registra `disjuntor_aberto`. Impede que um defeito de código drene a bateria em ciclos de falha. `[proposta]`
- Toda entrada vinda da plataforma (`main.lua`, callbacks) chama só `App.despachar` dentro do `xpcall` acima; nunca deixa erro subir ao KOReader.

## 5. Bateria no Oasis 9

### 5.1 Orçamento de energia (regras de código)

| Regra | Como se cumpre |
|---|---|
| Sem laço nem polling | Nenhum `while` fora de 4.4, nenhum `scheduleIn` recorrente, nenhum `socket.sleep`. Lint (10.4). |
| Nenhum temporizador do plugin além do alarme do descanso | Prazos (10 min do código de pareamento, 120 s da sessão, 30 min) são **comparações de hora feitas quando um evento chega**, não temporizadores (ver 5.6). |
| Wake-lock só na sessão | `energia.nao_dormir` só entre abrir e fechar a sessão (no máximo 120 s), sempre liberado em `finally`. Fora disso, o plugin nunca impede o aparelho de dormir. |
| Zero gravação por página | Não assina eventos de virada de página. A posição é lida **uma vez** ao fechar o livro, suspender ou sincronizar (`estrutura-dados-local.md` 6.4). |
| Poucas gravações, em evento | `livros.json` só se sujo; `estado.json` só no fim da sincronização, no pareamento e em mudança de configuração. |
| Tela quieta | O envio automático nunca desenha (P9): mostrar um aviso trocaria a imagem de descanso e gastaria um refresco da e-Ink. |
| Luz de fundo | O plugin nunca liga a luz. A medição de uma semana registra o tempo de luz, que deve ser zero. |
| Menos chamadas por sessão | Cada chamada HTTPS faz TLS novo (sem reuso de conexão no cliente do KOReader, `[aberto: S1]`). Uma sessão típica faz 2 a 3 chamadas. Ver 5.5, item 9. |

### 5.2 Eventos do KOReader e o que cada um faz

Os nomes da coluna da esquerda são os eventos do KOReader que o `main.lua` recebe (`[aberto: S1/S2/S3]`, conferir na versão fixada). Cada um vira **um** evento do núcleo e só isso; a decisão é do núcleo.

| Evento da plataforma | Evento do núcleo | O que o núcleo faz | Custo |
|---|---|---|---|
| Plugin inicia (`init`) | `iniciou` | Cancela alarmes velhos; **não** lê arquivo nenhum (carga sob demanda, estrutura 6.2). | Mínimo |
| Livro pronto (`onReaderReady`) | `livro_aberto{chave}` | Carrega `livros.json` se preciso; se `ficha_id` ausente: estado NOVO; aplica posição sincronizada se não houver confirmação pendente. Calcula a chave (hash parcial do arquivo, ler poucos KB). Grava em `livros.json` título, autor, ISBN, formato e total estimado (`reader.ler_epub_meta`), para pedir a ficha numa sessão sem o livro aberto (protocolo 2.8, B2). | 1 leitura e, em livro novo, 1 gravação |
| Livro fecha (`onCloseDocument`) | `livro_fechado` | **Esvazia** a posição: lê `reader.posicao_atual`, acrescenta `progresso` e `sessao` à fila (se mudou), grava `livros.json` se sujo. | 1 a 3 gravações |
| Anotação criada, editada ou apagada (evento de anotações, `[aberto: S2]`) | `anotacao{tipo,...}` | Acrescenta `nota`, `citacao`, `nota_editar`, `citacao_editar` ou `apagado` **na hora** (são raras). Citação acima de 280 caracteres não entra (decidido). | 1 gravação |
| Entra em repouso (`onSuspend` com a tela de descanso) | `descanso_entrou` | (1) esvazia a posição; (2) conta um novo `descanso_id`; (3) `politica.dado_novo`; (4) arma o alarme de 30 min se tudo permitir (5.3). | 1 a 3 gravações + 1 alarme |
| Sai do repouso (`onResume`, `onOutOfScreenSaver`) | `despertou` | Classifica: alarme ou pessoa (5.3). Se pessoa: cancela alarme, `usuario_voltou`; mostra aviso pendente, se houver. | Mínimo |
| Disparo do alarme (`WakeupMgr`, `[aberto: S3]`) | `alarme` | Máquina de sync: ARMADO -> AVALIANDO (5.3). | Sessão de rede |
| Wi-Fi conectou ou caiu (`onNetworkConnected`, `onNetworkDisconnected`) | `rede_mudou{conectado}` | **Não é gatilho** (decidido). Só é lido pela sessão aberta por nós, como confirmação de `wifi_ok`. Fora da sessão, é ignorado e registrado. | Zero |
| Carregador ligado ou desligado (`onCharging`, `onNotCharging`) | nenhum | Ignorado na fase 1. Não existe gatilho por carregar. | Zero |
| KOReader fecha ou reinicia (`onExit`, `onRestart`) | `encerrando` | Esvazia a posição; fecha sessão de rede aberta; cancela alarme. | 1 a 3 gravações |
| Toque em "Sincronizar" nos Ajustes | `toque_sincronizar` | Sync manual (7.3); não passa por alarme. | Sessão de rede |
| Toque em "Já digitei" | `toque_ja_digitei` | Pareamento (7.2). | 1 chamada |
| Virada de página, movimento de cursor | **não assinado** | Nada. | Zero |

### 5.3 Alarme RTC: ciclo e decisões

O ciclo `[herdado: regras-de-sincronizacao.md]` é **um disparo por período de descanso**, sem repetição:

```
[leitura] -- descanso_entrou --> avaliar --(dado novo e permitido)--> alarme.armar(30 min) --> aparelho dorme
   ^                                                                                      |
   |  pessoa volta (cancela o alarme)                                      RTC acorda <---+
   +----------------------------------------------------- sessão de rede <-----------------+
                                                         (envia, desliga Wi-Fi, volta a dormir)
```

Depois da sessão, **não se rearma o alarme** no mesmo descanso: "no máximo um envio por período de descanso" `[herdado]`. O próximo alarme só nasce no próximo `descanso_entrou`.

#### Quando armar (puro)

```lua
-- nucleo/agenda.lua
-- Entrada: dados prontos. Saída: nil (não arme) ou {em_s = N}.
function Agenda.quando_armar(v)
  -- v = { auto_sync, pareado, conta_pendente, so_leitura, disjuntor_aberto, fila_enviavel, agora,
  --       ultimo_envio_ts, falhas_seguidas, bateria, carregando }
  if not v.auto_sync or not v.pareado then return nil end
  if v.conta_pendente then return nil end                 -- fila de outra conta: nada é enviado (estrutura 8.4)
  if v.so_leitura or v.disjuntor_aberto then return nil end
  if v.fila_enviavel == 0 then return nil end             -- sem dado novo, Wi-Fi não liga
  if v.bateria < 10 and not v.carregando then return nil end   -- [proposta]
  local espera = Backoff.proximo(v.falhas_seguidas)       -- 1800 s; dobra por falha até 14400 s
  local minimo = math.max(0, 900 - (v.agora - (v.ultimo_envio_ts or 0)))   -- 15 min entre envios; nunca enviou = sem trava
  return { em_s = math.max(espera, minimo) }
end
```

- **Dado novo** `[proposta, a confirmar]`: o regulamento não define. Definição adotada: `fila_enviavel > 0`, isto é, registros na fila, fora do ack, de livros que **têm `ficha_id` ou são NOVO** (a ficha deles é pedida na própria sessão, antes do lote, até o limite de 5; protocolo 2.8). Sem essa regra, um livro novo só com registros pendentes de ficha deixaria `fila_enviavel` em zero e o alarme nunca armaria. Mudança só de vínculos (hash diferente) **não** conta como dado novo, porque é metadado e o botão "Sincronizar" cobre. O registro `progresso` só é criado se a posição mudou desde o último registro (senão abrir e fechar o livro geraria "dado novo" falso e ligaria o Wi-Fi à toa).
- **Bateria baixa** `[proposta]`: abaixo de 10% e sem carregar, não arma. Não consta nos documentos aprovados; custa uma comparação e poupa a última carga.
- **Falha seguida** `[herdado: protocolo 5.3, item "em falha consecutiva"]`: o `Backoff` aumenta o prazo do **próximo descanso**, não rearma no mesmo.

#### Classificar o despertar (puro)

O disparo do RTC e a volta do aparelho do repouso chegam como eventos diferentes e a ordem entre eles é imprevisível (`[aberto: S3]`). Ambos também acontecem quando a pessoa aperta o botão. O núcleo classifica por hora, não por ordem:

```lua
-- nucleo/agenda.lua
-- Devolve "alarme" ou "pessoa".
function Agenda.classificar_despertar(v)
  -- v = { alarme_armado, alarme_em, agora_mono, houve_entrada_da_pessoa }
  if not v.alarme_armado then return "pessoa" end
  if v.houve_entrada_da_pessoa then return "pessoa" end         -- toque, botão de energia tratado pela plataforma
  local atraso = v.agora_mono - v.alarme_em
  if atraso >= -5 and atraso <= 90 then return "alarme" end     -- janela de tolerância
  return "pessoa"
end
```

Se a classificação errar para o lado "pessoa", o alarme é cancelado e o envio some: perde-se um envio, não dado (a fila segue). Se errar para "alarme" com a pessoa presente, a sessão de rede começaria com a pessoa lendo: por isso a sessão de rede automática **sempre** confere `houve_entrada_da_pessoa` antes de ligar o Wi-Fi (estado AVALIANDO) e aborta se for verdadeiro. A janela de 90 s e o sinal de entrada da pessoa ficam `[aberto: S3]`. Se o relógio monotônico não contar o sono (`[aberto: S3]`), `agora_mono` e `alarme_em` passam a ser a hora local (`agora_utc`), com a mesma janela; um relógio errado só desloca a classificação, nunca apaga dado (o pior caso é um envio perdido, como acima).

#### Sequência no alarme (máquina `sync`, ARMADO a OCIOSO)

```
alarme (evento)
  ARMADO --> AVALIANDO:
      se classificar_despertar == "pessoa"      -> OCIOSO (cancela; log "alarme_descartado")
      se ja_enviou_neste_descanso               -> OCIOSO (voltar a dormir)
      se não dado_novo ou intervalo < 15 min     -> OCIOSO (voltar a dormir)
      senão: acoes = { nao_dormir, ui_silencioso(true), wifi_ligar(prazo restante) }  --> CONECTANDO
  ... a sessão de rede (5.4) ...
  fim (qualquer saída): acoes = { wifi_desligar, liberar, ui_silencioso(false)?, dormir }
```

`dormir` pede ao KOReader que suspenda o aparelho de novo (`[aberto: S3]`, o nome da chamada e se é preciso pedir ou o KOReader já suspende sozinho). Se a plataforma não oferecer isso, o aparelho fica acordado até o auto-suspender do próprio KOReader: aceitável porque a tela de descanso não foi redesenhada (P9) e a luz está apagada; mas a prova S3 deve **medir** esse tempo de espera extra, porque ele pode ser o maior gasto escondido.

### 5.4 Sessão de rede (try/finally)

Uma única função abre e fecha o Wi-Fi para qualquer fluxo (envio automático, botão, pareamento). Nenhum outro código liga o Wi-Fi.

```lua
-- nucleo/app.lua  (executor)  -- pseudocódigo
function sessao_rede(origem, corpo_da_sessao)
  local prazo = relogio.mono() + 120                      -- orçamento total [herdado]
  local wifi_antes = rede.wifi_ligado()
  local ficha = energia.nao_dormir()
  if origem == "automatico" then ui.modo_silencioso(true) end
  local ok, resultado = xpcall(function()
      if not wifi_antes then
        local lig, motivo = rede.ligar_wifi(min(20, prazo - relogio.mono()))
        if not lig then return nil, motivo end            -- "sem_wifi" | "timeout"
      end
      return corpo_da_sessao(prazo)                       -- cada http usa o prazo restante
  end, erro_sem_dado_pessoal)
  -- finally: roda em qualquer caso
  if not wifi_antes then rede.desligar_wifi() end         -- só desliga o que nós ligamos
  energia.liberar(ficha)
  ui.modo_silencioso(false)
  return ok and resultado
end
```

Pontos importantes:

- **Prazo propagado, não temporizador.** Cada chamada recebe `timeout_s = min(limite_do_passo, prazo - agora)`. Uma chamada HTTP do KOReader bloqueia a thread; o único jeito de limitar é o tempo máximo passado ao socket. Se `prazo - agora <= 0` antes de uma chamada, a sessão encerra.
- **Só desliga o que ligou.** Se a pessoa já estava com o Wi-Fi ligado (botão "Sincronizar" com o Wi-Fi ligado a mão), o plugin não o desliga: o Wi-Fi é dela. No envio automático, o Wi-Fi nunca está ligado antes; então sempre desliga.
- **Mensagens em silêncio.** O aviso de falha (por exemplo "Sem Wi-Fi") do envio automático é guardado em `estado.aviso_pendente` (uma chave, sem acúmulo) e mostrado no próximo `despertou` da pessoa, em uma linha.
- **Sessão do botão**: mesma função, `origem="manual"`, com a UI normal (mensagem "Sincronizando..." mostrada **antes** da chamada bloqueante, via adiamento de um passo da UI para que o desenho saia antes do bloqueio).
- **Thread bloqueada.** Durante uma chamada HTTP o KOReader não processa toque. O pior caso é o orçamento de 120 s. Aceitável no descanso. No botão, a pessoa vê a mensagem já desenhada. `[aberto]`: se S3 medir bloqueio ruim, usar I/O não bloqueante (coroutines do `socketutil`), com custo de complexidade; só se a medição pedir.

### 5.5 Como evitar a bateria drenada por Wi-Fi

O desenho completo, em ordem de importância:

1. **Wi-Fi só dentro de uma sessão com orçamento de 120 s**, fechada em `finally` (5.4). Não há caminho de código que ligue o Wi-Fi fora de `sessao_rede`.
2. **Não há gatilho por conexão** `[herdado]`. O evento `rede_mudou` fora de uma sessão nossa é ignorado. O plugin nunca "aproveita" um Wi-Fi que apareceu.
3. **Sem dado novo, o Wi-Fi não liga** (regra `Agenda.quando_armar` e conferência de novo em AVALIANDO). A ficha de livro novo (até 5 chamadas por sessão automática, B2) só acontece dentro de uma sessão que já seria aberta por dado novo; nunca liga o Wi-Fi sozinha.
4. **Um envio por descanso, no máximo; 15 min entre envios; backoff até 4 h** em falha seguida. Falha de rede não gera nova tentativa fora do próximo descanso.
5. **Nenhum "keep-alive", nenhuma conexão persistente, nenhum retorno a "verificar se ainda está conectado"**. Cada sessão liga, usa e desliga.
6. **Falha curta e barata.** Nova tentativa só dentro da sessão: 2 tentativas (2 s e 6 s) apenas para erro de rede e 503 `[herdado]`, nunca para 4xx. Ao estourar o orçamento, desliga.
7. **Sessão sem tela e sem luz** (P9). A tela de descanso não é redesenhada.
8. **Reconciliar Wi-Fi órfão.** Na inicialização e em cada `despertou` da pessoa, se `rede.wifi_ligado()` for verdadeiro **e** `sessao_aberta` for falsa **e** o `estado.wifi_nosso` (marca em memória, ligada em `sessao_rede` e desligada no `finally`) estiver verdadeiro, desliga: cobre um erro que escapou do `finally` (por exemplo, erro dentro do tratamento). Wi-Fi que a pessoa ligou à mão e que não é nosso nunca é tocado.
9. **Menos chamadas por sessão** `[proposta ao FlipKin]`: cada chamada abre TLS novo. Propor que `/lote` aceite `hash_vinculos` opcional e devolva `lista: igual|mande` na mesma resposta, e que o `pet.versao` já venha nela (já vem). Economiza uma chamada em toda sessão. Fica fora do caminho crítico: se o FlipKin não aceitar, o desenho da seção 7 segue como está (chamada separada).
10. **PNG do pet só quando a versão muda** `[herdado]`, com `If-None-Match`, nunca por padrão.
11. **Ligar o Wi-Fi tem custo fixo** (alguns segundos de rádio e CPU, medido em S3). A economia real vem de **não ligar**. Por isso as regras 3 e 4 valem mais que otimizar a sessão.

### 5.6 Prazos sem temporizador

Nenhum prazo do plugin é um temporizador. Todos são **comparação de hora quando chega um evento**:

| Prazo | Quando é avaliado | Efeito |
|---|---|---|
| 10 min do código de pareamento | No toque em "Já digitei", ao desenhar a tela de pareamento, ao `despertou` e na carga | `AGUARDANDO_CODIGO -> EXPIRADO` se `mono - gerado_mono > 600` **ou** `agora_utc - gerado_em > 600` (qualquer um dos dois: o monotônico pode não contar o sono e zera se o KOReader reiniciar; a hora local cobre esses casos) |
| 10 min de bloqueio | Ao abrir o pareamento | `BLOQUEADO -> NAO_PAREADO` |
| 30 min do descanso | Pelo alarme RTC (único agendamento) | Sync |
| 15 min entre envios | Em AVALIANDO e em `quando_armar` | Adia ou não arma |
| 120 s da sessão | Antes de cada chamada de rede (prazo restante) | Encerra |
| 30 dias da marca de apagado | Fica no servidor | Não há prazo local |

A tela de pareamento não tem contagem regressiva (exigiria redesenho periódico): mostra "Válido por 10 minutos, até as HH:MM". `[proposta]`

## 6. Dados: ordem de gravação, fila e concorrência

### 6.1 Ordem das gravações por fluxo (P4)

A ordem pedida "fila, depois ack, depois estado" é a de **consumo** (envio). Na **criação** existe uma gravação anterior, a reserva do `seq`. As duas ordens são:

| Fluxo | Ordem de gravação (cada passo com `fsync` antes do seguinte) | Se cair entre os passos |
|---|---|---|
| Criar registro (nota, progresso, etc.) | 1. `reservar_seq` (só quando o bloco de 50 acabou). 2. `fila.jsonl` acrescenta a linha com checksum. 3. (memória) atualiza contadores. 4. `livros.json` se sujo. | Entre 1 e 2: faixa de `seq` desperdiçada, sem efeito. Entre 2 e 4: o registro já está salvo; `livros.json` se refaz ao reabrir o livro. |
| Consumir (envio) | 1. (rede) recebe `resultados`. 2. `fila_ack.json` com os ids `aplicado`, `ja_aplicado`, `rejeitado`. 3. (fim da sessão) `fila.jsonl` compactada sem esses ids. 4. `fila_ack.json` zerado. 5. `estado.json` com `ultimo_envio_ts`, `contador_dia`, `desvio_s`, `ultimo_hash_vinculos`. | Antes de 2: o servidor responde `ja_aplicado` ao reenvio. Entre 2 e 4: a carga refaz 3 e 4. Antes de 5: contadores velhos; vale o servidor. Nada duplica, nada se perde. |
| Parear | 1. `credencial.json` com o token. 2. `estado.json` com `PAREADO`, `desvio_s`, `conta_pendente` (verdadeiro se o `conta_ref` da resposta difere do dono da fila), sem código; se a fila não tem dono, grava o `conta_ref` no cabeçalho dela. 3. aviso "Pareado" ou a pergunta de conta. | Entre 1 e 2: a carga vê `credencial.json` válido e `pareamento` ainda AGUARDANDO_CODIGO: promove a PAREADO (7.2, regra de carga). Se 1 falhar: não mostra "Pareado". |
| Trocar de conta (decisão do aparelho) | "Apagar e continuar": 1. `fila.jsonl` nova com o cabeçalho do `conta_ref` novo (`.tmp`, rename). 2. `livros.json` sem as fichas. 3. `estado.json` com `conta_pendente` falso, por último. | Antes de 3: `conta_pendente` ainda verdadeiro e a fila nova já sem dados antigos: a carga vê o dono igual ao da conta nova, zera `conta_pendente` (nada antigo sobrou para decidir). Nada é enviado antes da decisão. |
| Despareamento ou token revogado | 1. `credencial.json` removido ou esvaziado. 2. `estado.json` com NAO_PAREADO ou CONEXAO_PERDIDA. | Entre 1 e 2: sem token e estado diz PAREADO: a carga vê a contradição e vai a CONEXAO_PERDIDA. Fila preservada. |
| Trocar PNG do pet | 1. `descanso/atual.png.tmp` validado. 2. renomeia `atual.png` para `anterior.png`. 3. renomeia `.tmp` para `atual.png`. 4. `descanso/meta.json`. | Sem `atual.png` e com `anterior.png`: a carga restaura. Falha de validação: nada muda. |
| Migração de schema | 1. cópia em `quarentena/pre-v<n>/`. 2. arquivos derivados. 3. `estado.json` **por último**. | Antes de 3: roda de novo (idempotente). |

### 6.2 Fila FIFO e idempotência

**Identificador.** `id = <aparelho_id>-<seq>`, `seq` crescente, nunca reutilizado `[herdado]`. Gerado em `fila.novo_id()` a partir de um bloco reservado em memória; ao esgotar o bloco, `reservar_seq` grava `seq_reservado = seq + 50` antes de usar o primeiro id do bloco novo (`estrutura-dados-local.md` 6.4).

**Garantia de ordem.** O arquivo só acrescenta; a ordem do arquivo é a ordem de criação. Compactação preserva a ordem (teste). O servidor aplica na ordem recebida.

**Cabeçalho da fila (adotado em `estrutura-dados-local.md` 5.2).** Defeito encontrado ao desenhar a recuperação: recuperar o `seq` só do maior id restante na fila pode repetir um id já confirmado e compactado, e o servidor responderia `ja_aplicado` a um registro novo, que seria descartado em silêncio. A primeira linha de `fila.jsonl` é um cabeçalho `{"h":1,"aparelho_id":"...","conta_ref":"..."|null,"seq_max":N}`, reescrito a cada compactação. Na recuperação: `seq = max(seq_max do cabeçalho, maior seq nas linhas) + 50`. O mesmo cabeçalho guarda o dono da fila (`conta_ref`, B6), que sobrevive à perda de `estado.json`. O leitor da fila reconhece a linha com `"h":1`.

**FIFO por livro, não global, para o `retido`.** O servidor devolve `retido` quando falta ficha (`protocolo` 2.5), e o registro deve ficar na fila. Se `montar_lote` apenas pegar "os primeiros 100", um registro retido na frente bloquearia todos os outros livros para sempre. Regra `[proposta]`:

```lua
-- nucleo/fila.lua  (puro sobre a visão em memória)
function Fila.montar_lote(visao, limite_reg, limite_bytes, ack, livros_bloqueados)
  local lote, bytes = {}, 0
  local bloqueado = {}                              -- livros que já tiveram um registro pulado neste lote
  for _, r in ipairs(visao.pendentes) do            -- ordem de criação
    if not ack[r.id] and not livros_bloqueados[r.chave_livro] and not bloqueado[r.chave_livro] then
      if #lote >= limite_reg or bytes + r.bytes > limite_bytes then break end
      lote[#lote+1] = r; bytes = bytes + r.bytes
    else
      bloqueado[r.chave_livro] = true               -- mantém a ordem dentro do livro
    end
  end
  return lote
end
```

Todo registro tem `chave_livro` (protocolo 2.5), inclusive `apagado` e as edições. Dentro de um livro a ordem é total (uma edição nunca passa à frente da criação da nota, nem um `apagado` à frente da edição). Entre livros não há dependência. `livros_bloqueados` são os livros com `retido` na sessão atual; um registro `retido` volta ao próximo envio, depois da ficha (protocolo 2.8).

**Identificador do lote.** `lote_id = <aparelho_id>-b-<seq do primeiro registro>`, derivado e determinístico: um reenvio do mesmo lote tem o mesmo `lote_id` sem guardar contador. `[proposta]`, afeta só o exemplo do protocolo.

**Idempotência em quatro níveis:**

1. Registro: `id` único; o servidor responde `ja_aplicado`.
2. Lote: reenvio é seguro; ack e compactação refazem-se a partir de `fila_ack.json`.
3. Chamadas sem estado (resumo, lista, ficha, consulta): substituição ou leitura.
4. Carga: sobras de `.tmp` apagadas, compactação retomada, migração repetível.

**Tipo de registro desconhecido** fica na fila, nunca descartado nem enviado (`estrutura-dados-local.md` 7.1, item 7).

### 6.3 Escrita atômica: duas funções, nenhuma outra

Só `a_fs.gravar_atomico` e `a_fs.acrescentar` escrevem em disco. Isso reduz a prova S5 a duas funções.

```lua
-- adaptadores/a_fs.lua
function gravar_atomico(nome, conteudo)
  if not tem_espaco(#conteudo) then return nil, "sem_espaco" end
  local f = abrir(nome..".tmp", "wb");  f:write(conteudo);  f:flush();  fsync(f);  f:close()
  if existe(nome) then rename(nome, nome..".bak") end       -- substitui o .bak anterior
  rename(nome..".tmp", nome)
  fsync_pasta()                                             -- melhor esforço, falha vai ao log
  return true
end

function acrescentar(nome, linha)                           -- fila e log
  local f = abrir(nome, "ab");  f:write(linha, "\n");  f:flush();  fsync(f);  f:close()
  return true
end
```

Tudo é "melhor esforço" no FAT (S1, S5). Nenhuma gravação lança erro: `nil, motivo`, que o executor transforma em `falha_gravacao`.

### 6.4 Concorrência: não há, mas há reentrada

- **Thread única.** O KOReader roda a interface e todos os eventos em um laço único (`UIManager`). Lua não é preemptivo. O plugin não cria threads nem processos (`os.execute`, `io.popen` proibidos em `nucleo/`; nos adaptadores só se S1 exigir, com lista fechada de comandos). **Não há mutex.**
- **O que existe:** reentrada. Um evento pode chegar enquanto outro é processado (um toque durante uma chamada de rede não chega, porque o laço está bloqueado, mas fica na fila do KOReader e chega logo depois; um evento interno pode ser empurrado por uma ação). Tratada por `App.despachar` (4.4): um flag `ocupado` e uma fila de eventos em memória, processada até esvaziar.
- **Instâncias duplicadas.** Tratadas pelo singleton (2.3). A prova S1 confirma que há um só processo do KOReader tocando a pasta; se houver (por exemplo, um segundo KOReader aberto pelo menu de lançamento do jailbreak), `[aberto]` o plano é um arquivo de trava `flipkin.lock` com marca de tempo, tratado como aviso e não como exclusão (FAT não tem `flock`). Fora da fase 1, a menos que S1 mostre o problema.
- **Modo USB.** Com o disco montado no computador, toda gravação falha. As gravações devolvem `nil, "usb"`, o núcleo guarda o registro em memória (fila em memória com teto de 200) e regrava no próximo evento de gravação possível (`estrutura-dados-local.md` 3.3).
- **Máquinas assinam eventos disjuntos** onde possível; quando duas assinam o mesmo evento (por exemplo `despertou` para sync e para pareamento), a ordem é fixa: pareamento, depois sync.

## 7. Máquinas de estado

Os estados e transições vêm de `arquitetura.md` seção 5, sem mudança de nome, **com uma exceção**: o estado PEDINDO_FICHAS (B2) é novo no sincronismo e entra em `arquitetura.md` seção 5 (documento que esta especificação não altera; ver seção 11). O que muda é **como** são escritos: tabela de dados, motor puro (4.2) e ações (4.3).

### 7.1 Estados por camada

| Máquina | Estados | Onde mora | Observação |
|---|---|---|---|
| Pareamento | NAO_PAREADO, AGUARDANDO_CODIGO, SEM_WIFI, EXPIRADO, BLOQUEADO, PAREADO, CONEXAO_PERDIDA | `estado.json` (campo `pareamento`) | Persistido; `credencial.json` guarda o token |
| Sincronismo (aparelho) | OCIOSO, ARMADO, AVALIANDO, CONECTANDO, PEDINDO_FICHAS, ENVIANDO, RESUMO_VINCULOS, PUXANDO | Só memória | Nunca persistido: após qualquer reinício o estado é OCIOSO; a fila e o `estado.json` bastam |
| Pendência de confirmação | CONFIRMACAO_PENDENTE | **Derivado** | `PUXANDO -> CONFIRMACAO_PENDENTE -> OCIOSO` de `arquitetura.md` vira consulta: existe livro com `confirmacao_pendente`? Menos um estado que pode ficar fora de sincronia com `livros.json`. `[proposta]` |
| Livro (por livro) | NOVO, AGUARDANDO_FICHA, FICHA_PEDIDA, COM_FICHA | **Derivado** de `livros.json` | `Livro.estado(l)`: sem `ficha_id` e sem pedido em curso: NOVO; sem `ficha_id` e sem Wi-Fi: AGUARDANDO_FICHA; com `ficha_id`: COM_FICHA. FICHA_PEDIDA existe só durante a chamada |
| Sessão de rede / offline | DESLIGADA, LIGANDO, CONECTADA, ENCERRANDO | Memória, dentro do executor | Ver 7.4 |

Estado do sincronismo só em memória é de propósito: nenhum estado intermediário de rede precisa de recuperação, porque a fila e o ack são a verdade.

### 7.2 Pareamento (D1: sem consulta automática)

Tabela (resumo; cada linha é um teste):

| Estado | Evento | Guarda | Ações | Próximo |
|---|---|---|---|---|
| NAO_PAREADO | `abrir_pareamento` | sem Wi-Fi | `aviso sem_wifi` | NAO_PAREADO |
| NAO_PAREADO | `abrir_pareamento` | ok | `http /pareamento/iniciar` (código e `segredo_espera` vêm do servidor) | (resposta abaixo) |
| NAO_PAREADO | `http_resp{codigo, segredo_espera}` | | `gravar estado` (guarda código e `segredo_espera`), `aviso mostra_codigo` | AGUARDANDO_CODIGO |
| NAO_PAREADO | `ler_sem_conectar` | | | NAO_PAREADO |
| AGUARDANDO_CODIGO | `toque_ja_digitei` | `expirou(agora, mono)` (5.6: mono ou hora local) | `gravar estado` | EXPIRADO |
| AGUARDANDO_CODIGO | `toque_ja_digitei` | sem Wi-Fi | `aviso sem_wifi` | SEM_WIFI |
| AGUARDANDO_CODIGO | `toque_ja_digitei` | ok | `sessao_rede` + `http /pareamento/trocar` (corpo: `aparelho_id` e `segredo_espera`) | (resposta abaixo) |
| AGUARDANDO_CODIGO | `http_resp{situacao=aguardando}` | | `aviso ainda_nao_apareceu` | AGUARDANDO_CODIGO |
| AGUARDANDO_CODIGO | `http_resp{situacao=pareado}` | token, `segredo_chave` e `conta_ref` válidos, mesma conta ou fila sem dono | `gravar credencial` com token e `segredo_chave` (1), `gravar estado` (2), `aviso pareado` (3) | PAREADO |
| AGUARDANDO_CODIGO | `http_resp{situacao=pareado}` | `conta_ref` diferente do dono da fila | `gravar credencial` (1), `gravar estado` com `conta_pendente` (2), `pergunta conta_diferente{n}` (3) | PAREADO (envio bloqueado) |
| AGUARDANDO_CODIGO | `http_resp{situacao=expirado ou usado}` | | `gravar estado` | EXPIRADO |
| AGUARDANDO_CODIGO | `http_resp{situacao=bloqueado}` | | `gravar estado` (guarda `bloqueado_ate` = agora + `retry_em_s`) | BLOQUEADO |
| SEM_WIFI | `toque_ja_digitei` | | igual ao de AGUARDANDO_CODIGO | |
| EXPIRADO | `abrir_pareamento` | só por toque | `http /pareamento/iniciar` (código novo) | AGUARDANDO_CODIGO |
| BLOQUEADO | `abrir_pareamento` | `agora >= bloqueado_ate` | | NAO_PAREADO |
| PAREADO | `conta_apagar_confirmado` | `conta_pendente` | `fila_descartar` (barreira), `gravar estado` (`conta_pendente` falso, por último), `log fila_descartada n` | PAREADO |
| PAREADO | `conta_agora_nao` | `conta_pendente` | apaga token, melhor esforço `/aparelho/desparear`, `gravar estado` (fila intocada) | NAO_PAREADO |
| PAREADO | `desparear` | pergunta "apagar também o que não foi enviado (N)?", padrão "Não" | apaga token, melhor esforço `/aparelho/desparear`; só com "Sim" explícito, `fila_descartar` | NAO_PAREADO |
| PAREADO | `token_invalido` (emitido pelo sync, 7.3) | | apaga token, `gravar estado`, `aviso conexao_perdida` | CONEXAO_PERDIDA |
| CONEXAO_PERDIDA | `abrir_pareamento` | | `http /pareamento/iniciar` | AGUARDANDO_CODIGO |

Pseudocódigo do fluxo crítico (código e troca):

```lua
-- nucleo/pareamento.lua   (cada função devolve estado', patch, acoes)
T.NAO_PAREADO.abrir_pareamento = function(ctx, ev)
  if ev.sem_wifi then return nil, {}, { {k="aviso", chave="pareamento.sem_wifi"} } end
  return nil, {}, { {k="sessao_rede", origem="manual", corpo={
      {k="http", rota="/pareamento/iniciar",
       corpo={aparelho_id=ctx.aparelho_id, nome_aparelho=ctx.nome}} } } }   -- o código vem do servidor (contrato 4.1)
end

T.NAO_PAREADO.http_resp = function(ctx, ev)
  local d = ev.dados                                                      -- corpo da resposta, sem envelope
  return "AGUARDANDO_CODIGO",
         { codigo = d.codigo, segredo_espera = d.segredo_espera, gerado_em = ev.agora, gerado_mono = ev.mono },
         { {k="gravar", arq="estado"}, {k="aviso", chave="pareamento.mostra_codigo", args={d.codigo}} }
end

T.AGUARDANDO_CODIGO.toque_ja_digitei = function(ctx, ev)
  if (ev.mono - ctx.gerado_mono > 600) or (ev.agora - ctx.gerado_em > 600) then   -- 5.6: mono ou hora local
    return "EXPIRADO", {}, { {k="gravar", arq="estado"} }
  end
  return nil, {}, { {k="sessao_rede", origem="manual", corpo={
      {k="http", rota="/pareamento/trocar",
       corpo={aparelho_id=ctx.aparelho_id, segredo_espera=ctx.segredo_espera}} } } }
end

T.AGUARDANDO_CODIGO.http_resp = function(ctx, ev)
  local d = ev.dados
  if d.situacao == "pareado" then
    if type(d.token) ~= "string" or d.token:sub(1,4) ~= "fkd_" or type(d.conta_ref) ~= "string"
       or type(d.segredo_chave) ~= "string" or #d.segredo_chave ~= 64 then   -- valida entrada (8.6)
      return nil, {}, { {k="log", ev="contrato_invalido", kv={rota="trocar"}} }
    end
    local outra = ctx.fila_conta_ref ~= nil and ctx.fila_conta_ref ~= d.conta_ref   -- dono da fila, lido do cabeçalho
    return "PAREADO", { codigo = nil, segredo_espera = nil, conta_ref = d.conta_ref, conta_pendente = outra, desvio_s = ev.desvio_s },
      { {k="gravar", arq="credencial", valor={ token = d.token, segredo_chave = d.segredo_chave }},   -- (1) credencial primeiro
        {k="gravar", arq="estado"},                                       -- (2) depois o estado
        outra and {k="pergunta", chave="conta.diferente", args={ctx.fila_n}}   -- (3) bloqueia o envio até a decisão
              or  {k="aviso", chave="pareamento.pareado"} }                   --     ou só a mensagem
  elseif d.situacao == "aguardando" then
    return nil, {}, { {k="aviso", chave="pareamento.ainda_nao_apareceu"} }
  elseif d.situacao == "expirado" or d.situacao == "usado" then
    return "EXPIRADO", { codigo = nil, segredo_espera = nil }, { {k="gravar", arq="estado"} }
  elseif d.situacao == "bloqueado" then
    return "BLOQUEADO", { codigo = nil, segredo_espera = nil, bloqueado_ate = ev.agora + (d.retry_em_s or 600) }, { {k="gravar", arq="estado"} }
  end
end
```

Regras:

- **O código vem do servidor** (contrato 4.1, D5): o aparelho não gera código de pareamento e abrir o pareamento exige Wi-Fi. A amostragem com rejeição (descarta byte maior ou igual a 243 e usa `byte % 27`; protocolo 9) continua valendo para o `aparelho_id`, gerado com bytes colocados **no evento** pelo executor (`deps.aleatorio`), para a máquina continuar pura e testável com bytes fixos; se a rejeição deixar menos aceitos que o necessário (chance desprezível), `gerar_codigo` devolve `nil` e o executor repete com bytes novos, nunca completa com valor fixo.
- O `segredo_espera` fica em `estado.json` só até o pareamento terminar, expirar ou bloquear; nunca vai a log nem a tela.
- O `segredo_chave` vai a `credencial.json` junto com o token e sobrevive à revogação do token (é da conta); a `chave_livro` é calculada no adaptador `reader` com ele (`hmac_hex` injetado).
- O token **nunca** entra em ação de log nem de aviso (o `valor` da gravação é opaco para o log).
- Se `credencial.json` gravou e `estado.json` não (queda), a carga promove (8, passo 4).
- Se a resposta `pareado` se perder (rede cai antes de ler), o token não é recuperável: mensagem "gere um novo código" `[herdado: protocolo 2.2]`.
- Trocar de conta (B6, decidido): `conta_ref` diferente do dono da fila grava `conta_pendente`, bloqueia todo envio e alarme (`Agenda` e `Politica` conferem) e faz a pergunta de `estrutura-dados-local.md` 8.4: "Apagar e continuar" descarta a fila com confirmação explícita; "Agora não" desfaz o pareamento e não toca na fila. Não existe `fila_antiga.jsonl`. `[proposta, depende do protocolo: `conta_ref`]`.

### 7.3 Sincronismo

Tabela (as linhas de `arquitetura.md` seção 5, com guardas e ações):

| Estado | Evento | Guarda | Ações | Próximo |
|---|---|---|---|---|
| OCIOSO | `descanso_entrou` | `Agenda.quando_armar` não nulo | `alarme_armar(em_s)` | ARMADO |
| OCIOSO | `descanso_entrou` | nulo | | OCIOSO |
| OCIOSO | `toque_sincronizar` | pareado | `avaliar(origem=manual)` | AVALIANDO |
| ARMADO | `despertou` | classificado "pessoa" | `alarme_cancelar` | OCIOSO |
| ARMADO | `alarme` | | `avaliar(origem=automatico)` | AVALIANDO |
| AVALIANDO | (síncrono) | automático e (sem dado novo, ou <15 min, ou já enviou neste descanso, ou pessoa presente) | `dormir` | OCIOSO |
| AVALIANDO | (síncrono) | tudo ok | `abrir sessao_rede` (silenciosa se automático) | CONECTANDO |
| CONECTANDO | `wifi_falhou` | | `aviso sem_wifi`, falha+1 | OCIOSO |
| CONECTANDO | `wifi_ok` | há livro NOVO elegível (automático: só com registro na fila) | `http /livros/ficha` do primeiro (máx. 5 no automático, 20 no manual; para se restarem menos de 30 s de prazo) | PEDINDO_FICHAS |
| CONECTANDO | `wifi_ok` | nenhum NOVO elegível | `http /lote` com o primeiro lote | ENVIANDO |
| PEDINDO_FICHAS | `http_resp{ficha}` | ainda há NOVO elegível e limite e prazo | grava `ficha_id` (`livros`), `http /livros/ficha` do próximo | PEDINDO_FICHAS |
| PEDINDO_FICHAS | `http_resp{ficha}` ou `http_erro` de rede | acabaram, limite ou prazo | grava `livros`; `http /lote` (livro sem ficha fica de fora via `livros_bloqueados`) | ENVIANDO |
| ENVIANDO | `http_resp{lote}` | ainda há fila e cota | ack, `http /lote` seguinte | ENVIANDO |
| ENVIANDO | `http_resp{lote}` | fila vazia ou cota cheia ou parou | ack, compactar | RESUMO_VINCULOS |
| ENVIANDO | `http_erro{classe}` | | classifica (7.4); fila intacta; em `token_invalido`, emite o evento `token_invalido` para a máquina de pareamento (que vai a CONEXAO_PERDIDA) | OCIOSO |
| RESUMO_VINCULOS | `http_resp{resumo}` | `lista=mande` | `http PUT /vinculos/lista` | RESUMO_VINCULOS |
| RESUMO_VINCULOS | fim do resumo | automático | baixa PNG se `pet.versao` mudou; `gravar estado`; fecha sessão; `dormir` | OCIOSO |
| RESUMO_VINCULOS | fim do resumo | manual | `/progresso/consulta` (as fichas já foram pedidas antes do lote) | PUXANDO |
| PUXANDO | `http_resp{consulta}` | | aplica posições; marca pendências; `gravar livros`; `gravar estado`; fecha sessão | OCIOSO |

Pseudocódigo do envio (o trecho crítico, com a ordem de gravação):

```lua
-- nucleo/sync.lua
T.ENVIANDO.http_resp = function(ctx, ev)
  if ev.rota ~= "/lote" then return nil end
  local r = Resposta.classificar_lote(ev.dados, ctx.enviado)    -- puro: {ack_ids, mantem_ids, rejeitados, cota, pet}
  if not r.valido then                                          -- campo obrigatório ausente: contrato
    return "OCIOSO", { falhas = ctx.falhas + 1 }, { {k="log", ev="contrato_invalido"}, {k="fechar_sessao"} }
  end

  local acoes = {
    -- 1. ack primeiro, antes de qualquer outra coisa e antes do próximo lote
    {k="gravar", arq="fila_ack", valor=Fila.ack_com(ctx.ack, r.ack_ids)},
    {k="log", ev="lote_aplicado", kv={a=r.n_aplicado, ja=r.n_ja, rej=r.n_rej, ret=r.n_ret}},
  }
  local ctx2 = { ack = Fila.ack_com(ctx.ack, r.ack_ids), cota = r.cota, pet_versao = r.pet,
                 livros_bloqueados = uniao(ctx.livros_bloqueados, r.livros_retidos),
                 desvio_s = ev.desvio_s }

  local proximo = Fila.montar_lote(ctx.visao, 100, 262144, ctx2.ack, ctx2.livros_bloqueados)
  if #proximo > 0 and not r.cota.cheia and Politica.cabe_na_cota(proximo, r.cota) then
    acoes[#acoes+1] = {k="http", rota="/lote", corpo=Fila.corpo(proximo)}
    ctx2.enviado = proximo
    return "ENVIANDO", ctx2, acoes
  end

  -- 2. fim do envio: compactar uma vez, só depois do ack gravado (barreira)
  acoes[#acoes+1] = {k="fila_compactar", ids=ctx2.ack}
  acoes[#acoes+1] = {k="gravar", arq="fila_ack", valor={}}            -- zera depois da compactação
  acoes[#acoes+1] = {k="http", rota="/vinculos/resumo", corpo=Vinculos.resumo(ctx.livros)}
  return "RESUMO_VINCULOS", ctx2, acoes
  -- 3. o estado.json (ultimo_envio_ts, contador_dia, desvio_s) é gravado no FIM da sessão,
  --    em RESUMO_VINCULOS -> OCIOSO, por último de todos.
end
```

Se o envio falhar no meio (queda de rede entre lotes), `ENVIANDO -> OCIOSO`: o ack dos lotes já confirmados está gravado e a compactação roda na próxima carga ou no próximo fim de envio. **Ack por lote, compactação por sessão**: resolve a diferença entre `protocolo-comunicacao.md` 4.1 regra 2 ("grava `fila_ack.json` e a fila antes do próximo lote") e `estrutura-dados-local.md` 5.2 ("a compactação roda no fim de cada sincronização"). O ack por lote atende a primeira (arquivo pequeno, barato), a compactação única atende a segunda e poupa reescrever até 4 MB a cada lote. `montar_lote` exclui ids do ack. `[proposta]`

**Política de intervalo em um ponto só** `[herdado: protocolo 4.2, nota para o dev]`:

```lua
-- nucleo/politica.lua
function Politica.pode_enviar(origem, v)    -- v = { agora, ultimo_envio_ts, ja_enviou_neste_descanso, fila_enviavel, conta_pendente }
  if v.conta_pendente then return false, "conta_pendente" end     -- vale também para o botão
  if origem == "manual" then return true end                        -- botão: sem trava de 15 min (decisão pendente)
  if v.ja_enviou_neste_descanso then return false, "ja_enviou" end
  if v.fila_enviavel == 0 then return false, "sem_dado_novo" end
  if v.agora - (v.ultimo_envio_ts or 0) < 900 then return false, "intervalo" end
  return true
end
```

Se o Rodrigo decidir que o botão também respeita os 15 minutos, muda uma linha.

### 7.4 Offline, sessão de rede e falhas

Não existe uma máquina "offline" separada do resto. O que o desenho faz:

1. **Offline é o estado normal.** Gravação não depende de rede (P2). Toda ação de leitura e de anotação funciona igual com ou sem Wi-Fi.
2. **A sessão de rede** (5.4) tem quatro estados internos do executor: DESLIGADA, LIGANDO, CONECTADA, ENCERRANDO. Só o executor os conhece. Entrar em CONECTADA gera o evento `wifi_ok`; falha gera `wifi_falhou{motivo}`.
3. **Classe de falha** (puro, `resposta.classificar`, tabela de `protocolo-comunicacao.md` 5.1 e 5.2): rede, servidor temporário, autenticação, contrato, cota, pareamento. Cada classe devolve uma `ação_de_sessão`: `tentar_de_novo{espera}`, `parar_e_manter_fila`, `conexao_perdida`, `avisar_atualizar` ou `parar_ate{retry_em_s}`.
4. **Resposta não-JSON nunca revoga token** nem apaga fila (portal cativo de Wi-Fi): só `401` com resposta JSON válida e `erro = token_invalido` leva a CONEXAO_PERDIDA `[herdado: protocolo 3]`.
5. **Backoff** (puro):

```lua
function Backoff.proximo(falhas_seguidas)         -- segundos para o próximo descanso
  local s = 1800 * (2 ^ math.min(falhas_seguidas, 3))
  return math.min(s, 14400)                        -- 30 min, 1 h, 2 h, 4 h; teto de 4 h
end
```

`falhas_seguidas` volta a zero no primeiro envio com sucesso. É gravado em `estado.json` no fim da sessão (um campo; sem gravação extra). O botão "Sincronizar" ignora o backoff.

### 7.5 Estado de livro (derivado)

O `Livro.estado(l, rede_ok)` é uma função pura sobre `livros.json`; nenhuma transição é gravada. A ficha pedida sem resposta (`FICHA_PEDIDA`) existe só durante a chamada; se cair, o livro volta a ser NOVO, e o pedido repetido é idempotente pelo hash do arquivo `[herdado: protocolo 2.8]`.

## 8. Recuperação após queda de energia

### 8.1 Princípio

Nenhuma gravação precisa de "limpeza" para ser válida; a carga reconstrói o que for preciso lendo só o disco. Não há "estado de sessão" persistido: o sincronismo reinicia em OCIOSO. O que sobrevive à queda é o que está em disco: `estado`, `credencial`, `livros`, `fila`, `fila_ack`, PNG. A carga é um procedimento único e idempotente.

### 8.2 Procedimento de carga

```lua
-- nucleo/estado.lua  (usa deps.fs; roda na primeira necessidade, não no arranque)
function carregar(deps)
  local ctx = {}

  -- 1. Resolver cada arquivo de objeto: X, depois X.bak, depois X.tmp  (estrutura 5.1)
  --    Só depois de resolvidos é que sobras de .tmp são apagadas.
  ctx.estado     = ler_com_recuperacao("estado.json")
  ctx.credencial = ler_com_recuperacao("credencial.json")
  ctx.livros     = ler_com_recuperacao("livros.json")
  ctx.ack        = ler_com_recuperacao("fila_ack.json")
  --    Arquivo inválido em todas as formas -> quarentena/ (máx. 3), parte do vazio, aviso, log

  -- 2. Versão: maior que a conhecida -> modo SO_LEITURA (não grava, não apaga, não envia)
  if ctx.estado.versao > VERSAO_CONHECIDA then return so_leitura(ctx) end
  if ctx.estado.versao < VERSAO_CONHECIDA then migrar_em_sequencia(ctx) end   -- estado.json por último

  -- 3. Fila: varre linha a linha sem carregar tudo
  ctx.fila = varrer_fila("fila.jsonl")
  --    cauda truncada ou checksum ruim na última linha -> descarta e trunca no próximo acréscimo
  --    linha ruim no meio -> pula, conta, log "fila_linha_invalida", aviso nos Ajustes
  --    tipos desconhecidos -> preserva, não envia

  -- 4. Contradições entre arquivos (cada uma tem teste)
  if ctx.credencial.token and ctx.estado.pareamento ~= "PAREADO" then
       ctx.estado.pareamento = "PAREADO"                 -- queda entre as gravações (1) e (2) do pareamento
  end
  if not ctx.credencial.token and ctx.estado.pareamento == "PAREADO" then
       ctx.estado.pareamento = "CONEXAO_PERDIDA"          -- token perdido; fila preservada
  end
  if ctx.credencial.token and ctx.fila.cabecalho.conta_ref and ctx.estado.conta_ref
     and ctx.fila.cabecalho.conta_ref ~= ctx.estado.conta_ref then
       ctx.estado.conta_pendente = true                   -- dono da fila é outra conta: bloqueia o envio (B6)
  end
  if ctx.estado.pareamento == "AGUARDANDO_CODIGO" and expirou(ctx.estado, agora) then
       ctx.estado.pareamento = "EXPIRADO"                 -- sem temporizador: avalia na carga
  end

  -- 5. Retomar o ack interrompido
  if #ctx.ack > 0 then
       compactar_fila(ctx.fila, ctx.ack)                  -- refaz (b); idempotente
       gravar_ack_vazio()                                 -- refaz (c)
  end

  -- 6. Recuperar a faixa de ids
  local seq_max = max(ctx.estado.seq_reservado or 0, ctx.fila.cabecalho.seq_max or 0, ctx.fila.maior_seq)
  ctx.seq = seq_max + 50                                  -- ids não precisam ser contíguos
  -- estado.json perdido: aparelho_id e conta_ref vêm do cabeçalho da fila (ou do prefixo dos ids); sem fila, novo id

  -- 7. Reconstruir contadores em memória: pendentes, bytes, por livro, enviáveis

  -- 8. PNG do pet: atual.png ausente e anterior.png presente -> restaura; ambos ausentes -> interrogacao.png

  -- 9. Alarmes e Wi-Fi: cancelar alarme herdado (raiz.lua); Wi-Fi órfão só se for nosso (5.5, item 8)

  -- 10. Apagar sobras *.tmp já resolvidas
  return ctx
end
```

A função `carregar` é **idempotente**: chamá-la duas vezes seguidas dá o mesmo resultado, e uma queda no meio dela (ela grava pouco) deixa o disco num estado em que ela roda de novo.

### 8.3 Tabela de quedas

| Quando cai | O que há em disco | O que a carga faz | Perda |
|---|---|---|---|
| Durante `acrescentar` à fila | Última linha truncada | Descarta a linha, trunca | Só o registro que estava sendo criado, e a pessoa ainda não viu "Anotado" (ação de barreira) |
| Depois de `acrescentar`, antes de `livros.json` | Fila ok; `livros.json` antigo | Nada; `livros.json` refaz no próximo `livro_aberto` | Nenhuma |
| Entre `.tmp` e rename de um arquivo de objeto | `X` e `X.tmp` | Lê `X` (íntegro, o antigo) | O último estado, que não foi confirmado |
| Entre `X -> X.bak` e `.tmp -> X` | `X.bak` e `X.tmp`, sem `X` | Lê `X.bak` (regra única: `X`, depois `.bak`, depois `.tmp`; o `.tmp` só vale se não houver `X` nem `.bak` válido) | A gravação não confirmada daquele arquivo |
| Depois do envio, antes do ack | Fila inteira | Reenvia; servidor: `ja_aplicado` | Nenhuma, sem duplicar |
| Depois do ack, antes da compactação | `fila_ack.json` com ids | Passo 5: compacta | Nenhuma |
| No meio da compactação | `fila.jsonl.tmp` parcial; `fila.jsonl` antiga e `fila_ack.json` | Passo 5: refaz a compactação a partir da antiga | Nenhuma |
| Depois da compactação, antes de zerar o ack | Fila nova; ack com ids que não existem mais | Compacta de novo (sem ids a remover) e zera | Nenhuma |
| Antes de `estado.json` do fim da sessão | `ultimo_envio_ts` e `contador_dia` velhos | Vale o servidor (cota); pode enviar antes dos 15 min | Nenhuma |
| Depois de gravar `credencial.json` no pareamento | Token válido, `estado` ainda AGUARDANDO_CODIGO | Passo 4: promove a PAREADO | Nenhuma (a pessoa só não viu "Pareado") |
| Depois do pareamento, antes da decisão de conta | `conta_pendente` verdadeiro, fila intacta | Carga mantém `conta_pendente` e repete a pergunta; nenhum envio | Nenhuma |
| Resposta `pareado` perdida | Código local ainda válido por tempo | Pessoa abre o pareamento de novo e recebe outro código do servidor; aparelho órfão no app | O pareamento (repete) |
| Durante a troca do PNG | `atual.png.tmp` parcial | Descarta `.tmp`; mantém `atual.png` ou `anterior.png` | Atualização do pet |
| Migração no meio | `estado.json` com versão antiga | Migra de novo (idempotente) | Nenhuma |
| `estado.json` e `.bak` ruins | Quarentena | Parte vazio, NAO_PAREADO, fila preservada, `seq` do cabeçalho da fila | Pareamento (refaz) |
| Disco cheio ou modo USB | Gravação devolve erro | Mantém em memória, tenta no próximo evento; aviso | Nenhuma se o aparelho não desligar antes; se desligar, os registros em memória (até 200) |

O último caso é o único ponto de perda possível e vem de uma condição que o plugin não controla; o aviso curto aparece uma vez (estrutura 3.3).

## 9. Fluxos críticos: sequência completa

### 9.1 Registro de uma nota (criar)

```
evento anotacao{criar} -> Fila.novo_id()            (reserva de seq se o bloco acabou)
  -> {reservar_seq?}  -> {fila_acrescentar linha(crc32,json)}  -> {aviso "anotado"}
  -> contadores em memória -> {gravar livros se sujo}
```

### 9.2 Descanso, alarme, envio, volta a dormir (caminho automático)

```
onSuspend ........ descanso_entrou
   fila_acrescentar progresso/sessao (se a posição mudou)
   Agenda.quando_armar(v)  ->  nil: fim.   {em_s}: alarme_armar(em_s); estado ARMADO
[aparelho dorme; nada do plugin roda]
RTC acorda ....... alarme
   classificar_despertar == "alarme"; Politica.pode_enviar("automatico", v)
   sessao_rede(silenciosa): nao_dormir, wifi_ligar
     /livros/ficha dos NOVO com registro na fila (até 5)
     /lote (1..n) -> ack por lote
     fila_compactar; zerar ack
     /vinculos/resumo (+ lista se "mande")
     /pet/png (só se versão mudou; valida; troca atômica)
     gravar estado (por último)
   finally: wifi_desligar, liberar, dormir
estado OCIOSO; não rearma neste descanso
```

Variantes: sem Wi-Fi (`wifi_falhou`): falhas+1, aviso pendente, `dormir`. Pessoa acorda no meio: `despertou` classificado "pessoa" antes de CONECTANDO, aborta e volta a OCIOSO.

### 9.3 Botão "Sincronizar"

```
toque_sincronizar -> aviso "Sincronizando"   (desenhado ANTES da chamada bloqueante)
  sessao_rede(manual): wifi (se não estava ligado), nao_dormir
    [/aparelho/verificar se último contato > 24 h]
    /livros/ficha para cada NOVO (até 20)
    /lote (n) -> ack por lote -> compactar -> /vinculos/resumo (+ lista)
    /progresso/consulta (todas as chaves; até 200 por chamada)
    aplica posição (mais avançada, sem pendência) | marca confirmacao_pendente
    gravar livros, gravar estado
  finally: wifi_desligar (se ligamos), liberar
  aviso do resultado em uma linha
```

## 10. Testabilidade

### 10.1 Pirâmide

| Camada | Ferramenta | O que cobre | Fora do aparelho? |
|---|---|---|---|
| Puras | `busted` | `politica`, `agenda`, `backoff`, `resposta`, `fila.montar_lote`, `vinculos.hash`, `json`, `migracao`, `posicao` | Sim |
| Máquinas | `busted`, tabela de transições | Toda linha de `arquitetura.md` seção 5; completude (evento sem transição é ignorado com log) | Sim |
| Executor com fakes | `busted` | Ordem das ações, barreiras, fechamento da sessão em erro, reentrada | Sim |
| Propriedades de queda | `busted` + gerador | Invariantes de recuperação (10.3) | Sim |
| Contrato | servidor falso (protocolo seção 10) | Idempotência, token revogado, resposta HTML, cota, relógio | Sim |
| Aparelho | provas S1 a S5 | Alarme, Wi-Fi, bateria, e-Ink, queda real | Só no Oasis |

### 10.2 Fakes e verificações

- **Relógio falso** com `avancar(s)`: testa 30 min, 15 min, 10 min do código e 120 s sem esperar.
- **`fs` falso** com registro de operações (`gravar_atomico`, `acrescentar`, `rename`) e injeção de queda (`QuedaDeEnergia` lançada na operação N). Teste de ordem: afirma que, num fluxo, o log de operações segue a tabela 6.1.
- **`rede` falsa** = servidor falso do contrato: respostas roteirizadas, mais um modelo do servidor que aplica registros por id e responde `aplicado` ou `ja_aplicado` de verdade.
- **`alarme` falso** com contagem: `armar`, `cancelar`, quantos pendentes.
- **`energia` falsa** com contagem de `nao_dormir` e `liberar`: teste "toda sessão libera".

### 10.3 Teste de queda exaustiva (o mais valioso)

Para cada fluxo crítico (criar registro, envio completo, pareamento, compactação, troca de PNG, migração):

```lua
local total = contar_operacoes_de_escrita(fluxo)          -- 1ª execução, sem queda
for n = 1, total do
  local fs = fs_falso({ cair_na_operacao = n })
  pcall(executar_fluxo, fs, rede_falsa_modelo)            -- cai na operação n
  local ctx = carregar(deps_com(fs.sobreviventes()))      -- reinicia só com o que está em disco
  verificar_invariantes(ctx, modelo_do_servidor)
  -- continua: completa o envio e verifica que o servidor tem cada registro exatamente uma vez
end
```

Invariantes: **I1** todo registro com `fsync` concluído antes da queda está na fila ou no servidor. **I2** nenhum `id` duplicado na fila nem aplicado duas vezes no modelo do servidor. **I3** a ordem de criação preserva-se dentro de cada livro. **I4** nenhum `seq` repetido depois da recuperação. **I5** nenhum arquivo de objeto fica ilegível (`X`, `X.bak` ou `X.tmp` válido). **I6** a carga, rodada duas vezes, dá o mesmo resultado. **I7** token e fila nunca são apagados por uma queda. **I8** nenhum envio, ficha, consulta ou alarme com `conta_pendente` verdadeiro, em nenhum ponto da queda; a fila de outra conta só some depois de `conta_apagar_confirmado`.

### 10.4 Verificações de bateria e de pureza (CI)

- **Lint de pureza:** `nucleo/` não contém `require("ui/`, `require("device`, `io.`, `os.time`, `os.execute`, `io.popen`, `math.random`, `socket`, `ltn12`, `package.loaded` (menos `raiz.lua`).
- **Lint de bateria:** em todo o plugin, `while true`, `repeat ... until` sem saída por contagem, `socket.sleep`, `ffi.C.sleep`, `usleep` e `scheduleIn` fora de `a_alarme.lua` e do adiamento de um passo da UI do botão falham a verificação.
- **Auditoria de agendamentos (propriedade):** depois de qualquer sequência aleatória de eventos, `alarme_falso` tem no máximo **1** alarme pendente, nenhum repetido, e cada `descanso_entrou` sem dado novo deixa **0**.
- **Auditoria de Wi-Fi:** depois de qualquer sequência (incluindo erros injetados em cada ponto da sessão), `wifi_ligar` e `wifi_desligar` têm contagens iguais (para Wi-Fi que não estava ligado) e `nao_dormir` e `liberar` também.
- **Auditoria de tela:** com `ui.modo_silencioso(true)`, nenhuma chamada de desenho no `ui` falso.
- **Auditoria de segredos:** nenhum arquivo ou log com `fkd_` fora de `credencial.json` (`estrutura-dados-local.md` seção 9).
- **Auditoria de ordem:** o log de operações de `fs` segue a tabela 6.1.
- **Auditoria de conta:** com `conta_ref` da resposta diferente do cabeçalho da fila, `rede_falsa` não recebe nenhuma chamada além de `/aparelho/desparear` e das respostas de pareamento.
- **Auditoria de fichas:** numa sessão automática, `/livros/ficha` é chamado no máximo 5 vezes e só para livro com registro na fila; sempre antes do primeiro `/lote`.
- **Gerador do código:** com bytes fixos, os valores 243 a 255 são rejeitados e as 27 letras do alfabeto saem com frequência igual numa amostra grande.

## 11. Pendências, divergências encontradas e decisões novas

Divergências entre documentos já aprovados ou propostos, e a posição que este framework adota:

| # | Divergência | Adotado aqui |
|---|---|---|
| 1 | Compactação da fila: por lote (`protocolo` 4.1) ou no fim da sincronização (`estrutura` 5.2) | Ack por lote, compactação uma vez no fim (7.3) |
| 2 | Recuperação do `seq` com `max da fila + 50` pode repetir id (estrutura 5.1) | Cabeçalho `seq_max` na fila (6.2), já adotado em estrutura 5.1 e 5.2 |
| 3 | Token em `estado.json` (arquitetura) ou `credencial.json` (estrutura, protocolo, framework) | `credencial.json`; falta só `arquitetura.md` seção 4 |
| 4 | Botão e os 15 minutos (protocolo 11, item 7) | Botão livre; trava em `Politica.pode_enviar` (7.3) |
| 5 | "Dado novo" não definido | Fila enviável maior que zero (5.3) |
| 6 | `retido` na frente da fila bloqueia os outros livros | FIFO por livro (6.2) |
| 7 | Falha seguida e "um envio por descanso" | Backoff aumenta o prazo do próximo descanso; não rearma (5.3 e 7.4) |
| 8 | Dois eventos do KOReader no despertar do alarme | Classificação por hora (5.3), aberto em S3 |
| 9 | `CONFIRMACAO_PENDENTE` como estado do aparelho | Derivado de `livros.json` (7.1) |
| 10 | Prazo de 10 min do código sem temporizador | Comparação na carga e no toque, pelo monotônico **ou** pela hora local (5.6) |
| 11 | Alfabeto do código tem 27 símbolos, e os documentos diziam 32 (`byte % 32`) | Amostragem com rejeição, `byte % 27` com byte menor que 243 (protocolo 9) |
| 12 | `livro_sem_ficha` era rejeição e ao mesmo tempo "vira retido": rejeitar apaga o registro | Sempre `retido` (protocolo 2.5) |
| 13 | Ficha só no botão deixava livro novo sem sync automático (e o alarme nem armava) | B2: ficha antes do lote, até 5 por sessão automática (protocolo 2.8; 5.3 e 7.3) |
| 14 | Fila de outra conta (estrutura 8.4 deixava a escolha em aberto) | B6: descartar com confirmação; dono no cabeçalho da fila; sem arquivo paralelo (7.2) |
| 15 | `reader.ler_epub_meta` exigia o livro aberto, que não está numa sessão de rede | Dados da ficha gravados em `livros.json` na abertura do livro (5.2) |
| 16 | Registros `apagado` e `*_editar` não tinham `chave_livro`, que o FIFO por livro precisa | Todo registro leva `chave_livro` (protocolo 2.5) |
| 17 | Teto da fila: 5 MB no protocolo, 4 MB na estrutura | 4 MB (protocolo 5.4 ajustado) |

Decisões novas que dependem de aceite: estado PEDINDO_FICHAS (entra em `arquitetura.md` seção 5, a atualizar fora desta especificação); `conta_ref` na resposta `pareado` (pedido 13 do protocolo); cabeçalho da fila com `seq_max` e `conta_ref`; `lote_id` determinístico; disjuntor de 3 erros; bateria mínima de 10% para armar; `hash_vinculos` opcional no `/lote` (pedido ao FlipKin, opcional); instância única do núcleo.

Dependem das provas no aparelho:

- **S1:** nomes e ciclo de vida de plugin e eventos na versão fixada; instância única; SHA-256 e CRC32; `fsync` e `chmod`; um só processo.
- **S2:** evento de anotações (criar, editar, apagar) e id estável da anotação (necessário para `alvo_id`).
- **S3:** disparo do alarme e ordem frente ao despertar; como devolver o aparelho a dormir; custo de ficar acordado até o auto-suspender; relógio monotônico que conta o sono; bateria em 7 dias; frontlight no despertar.
- **S4:** entra em repouso com a imagem própria sem redesenhar durante a sessão.
- **S5:** `fsync` e rename atômicos; modo USB.

## 12. Checklist para o dev

Marque cada item antes do PR. Itens com `(CI)` têm verificação automática (10.4).

### Estrutura e injeção

- [ ] `nucleo/` não importa nada do KOReader nem usa `io`, `os.time`, `os.execute`, `math.random`, `socket` (CI)
- [ ] Todas as dependências entram por `deps` e têm fake em `spec/fakes/` com o mesmo contrato
- [ ] Nenhuma dependência lança erro: devolve `nil, motivo`
- [ ] `raiz.lua` é o único lugar que monta as dependências e guarda o singleton
- [ ] `main.lua` só repassa eventos a `App.despachar` dentro de `xpcall`
- [ ] O alarme e os callbacks apontam para o singleton, não para o widget
- [ ] Na inicialização, cancela alarme herdado e não lê arquivo nenhum
- [ ] Textos de interface são chaves (pt, en e es no adaptador), nunca texto cru no núcleo

### Bateria

- [ ] Nenhum laço de espera, `sleep`, temporizador recorrente ou leitura periódica (CI)
- [ ] O único agendamento é o alarme único do descanso; depois do envio não rearma
- [ ] Prazos são comparações de hora na chegada de evento, não temporizadores
- [ ] Wi-Fi só liga dentro de `sessao_rede`, desliga em `finally` o que ele ligou
- [ ] `nao_dormir` só dentro da sessão e sempre liberado (CI)
- [ ] `rede_mudou` fora da sessão é ignorado (sem gatilho por conexão)
- [ ] Sem dado novo não arma alarme e não liga o Wi-Fi; AVALIANDO confere de novo
- [ ] Envio automático em modo silencioso: nenhum desenho, avisos guardados (CI)
- [ ] Não assina evento de virada de página; posição lida só ao fechar, suspender, sincronizar
- [ ] Prazo restante é repassado a cada chamada de rede (`min(passo, prazo - agora)`)
- [ ] Backoff aplicado ao próximo descanso (30 min, 1 h, 2 h, 4 h); botão ignora o backoff
- [ ] `progresso` só vira registro se a posição mudou
- [ ] PNG do pet só baixa com `pet.versao` diferente, com `If-None-Match`

### Sincronicidade e dados

- [ ] Cada registro com `id` único `<aparelho_id>-<seq>`; `seq` por blocos reservados de 50
- [ ] Ordem: `reservar_seq`, depois a linha na fila (com `fsync`), depois `livros.json`
- [ ] Ordem de consumo: ack gravado, depois compactação, depois zera o ack, depois `estado.json`
- [ ] Ação de barreira que falha descarta o resto da lista e emite `falha_gravacao`
- [ ] Só `gravar_atomico` e `acrescentar` escrevem em disco
- [ ] Cabeçalho da fila (`conta_ref`, `seq_max`) na primeira linha, reescrito na compactação
- [ ] Ficha de livro novo antes do `/lote`: até 5 por sessão automática (só livro com registro na fila) e 20 por toque; dados lidos de `livros.json`, nunca do arquivo
- [ ] `conta_ref` diferente: `conta_pendente`, nenhum envio, pergunta; só "Apagar e continuar" descarta; "Agora não" não toca na fila; sem `fila_antiga.jsonl`
- [ ] Código de pareamento por rejeição (byte menor que 243, `byte % 27`)
- [ ] Todo registro leva `chave_livro`; `livro_sem_ficha` volta `retido`, nunca `rejeitado`
- [ ] `montar_lote` respeita FIFO por livro e pula livros com `retido` na sessão
- [ ] Lote de até 100 registros e 256 KB; citação acima de 280 caracteres nunca entra na fila
- [ ] Registro com `tipo` desconhecido fica na fila e não é enviado
- [ ] Uma resposta que não é JSON válido nunca revoga token nem apaga fila
- [ ] Só `401` com resposta JSON válida e `erro = token_invalido` leva a CONEXAO_PERDIDA
- [ ] Token gravado em `credencial.json` antes de mostrar "Pareado"; nunca em log, tela ou erro (CI)

### Máquinas e padrões

- [ ] Pareamento e sync são tabelas de transição sobre `Maquina.passo`, puras
- [ ] Toda linha de `arquitetura.md` seção 5 tem uma linha de tabela e um teste
- [ ] Evento sem transição é ignorado com log (teste de completude)
- [ ] Bytes aleatórios e hora entram nos eventos; as máquinas não chamam `deps`
- [ ] Sync não persiste estado de máquina; `CONFIRMACAO_PENDENTE` e os estados de livro são derivados
- [ ] `Politica.pode_enviar` é o único ponto da regra dos 15 minutos
- [ ] Disjuntor: 3 erros internos seguidos desativam o envio automático até reiniciar

### Recuperação e testes

- [ ] `carregar` é idempotente e segue a ordem da seção 8.2 (resolve `X`, `.bak`, `.tmp` antes de apagar sobras)
- [ ] Versão futura de schema entra em modo só leitura sem alterar nenhum byte
- [ ] Teste de queda exaustiva (10.3) para criar registro, envio, compactação, pareamento, PNG e migração
- [ ] Invariantes I1 a I7 verificados
- [ ] Testes de contrato do servidor falso (protocolo seção 10)
- [ ] Auditorias de agendamento, Wi-Fi, tela, segredos e ordem (10.4)
- [ ] Nenhum dado pessoal em log; erros internos registram só arquivo e linha
- [ ] Antes do PR: `busted` verde e lint de pureza e de bateria verdes
- [ ] Provas S1 a S5 anotadas em `docs/` com o resultado real antes de trocar `[aberto]` por decidido

## 13. Histórico

- 12/12/2026: versão inicial, derivada de `arquitetura.md`, `protocolo-comunicacao.md`, `estrutura-dados-local.md` e `regras-de-sincronizacao.md`.
- 12/12/2026: revisão. Ficha antes do lote e PEDINDO_FICHAS (B2); troca de conta por descarte com confirmação (B6); alfabeto de 27 símbolos com rejeição; expiração do código por monotônico ou hora local; `ler_epub_meta` só na abertura; `conta_pendente` em `Agenda` e `Politica`; `token_invalido` do sync para o pareamento; `ultimo_envio_ts` nulo; ordem `X`, `.bak`, `.tmp` coerente com a estrutura; invariante I8 e auditorias novas.
