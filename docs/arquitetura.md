# Arquitetura do plugin (fase 1)

Status: especificação. Nenhum código de produção. Termos: glossário em `docs/projeto.md`. KOReader e Kindle são nome técnico interno.

## 1. Situação e escopo da fase 1

- É: um plugin Lua próprio, escrito do zero, que roda dentro do KOReader no Oasis, lê progresso e anotações, mostra o pet e sincroniza com o flipkin pela API de integração.
- Não é: UI própria, multi-aparelho, capas, polvo, ajuda [?], restauração de apagados no aparelho nem geração de imagem no aparelho.

Decisões de 12/12/2026 que este documento registra (marcadas "decidido em 12/12/2026"):

- **D1, pareamento sem consulta automática:** o aparelho mostra o código e a pessoa toca em "Já digitei" para o aparelho verificar. Economiza Wi-Fi e bateria.
- **D2, imagem do pet:** o servidor entrega o PNG pronto (espécie, fase, nome e data já desenhados). O aparelho só guarda e mostra. Sem fonte nem desenho no aparelho.
- **D3, provas S1 a S5**, pré-requisitos dos módulos do aparelho:
  - S1: o plugin carrega no Oasis e acha a pasta de dados.
  - S2: eventos de abrir e fechar livro, e leitura de anotações pela API.
  - S3: o alarme RTC acorda o aparelho e permite ligar o Wi-Fi.
  - S4: imagem de descanso própria aceita pelo KOReader, em 1264 x 1680 em tons de cinza.
  - S5: escrita atômica sobrevive a queda de energia.

## 2. Camadas

```
+--------------------------------------------------+
| flipkin (servidor)                               |
|  API de integração, token do aparelho            |
+------------------------^-------------------------+
                         | contrato (seção 6)
+------------------------+-------------------------+
| Núcleo puro em Lua (sem KOReader, testável fora) |
|  estado posicao hash fila sync pareamento        |
|  vinculos descanso_img log json                  |
+------------------------^-------------------------+
                         | injeção: relógio, rede,
                         | sistema de arquivos, leitor de EPUB
+------------------------+-------------------------+
| Adaptadores (só no aparelho)                     |
|  a_reader a_ui a_rede a_alarme a_energia a_fs    |
+------------------------^-------------------------+
                         | API pública
+------------------------+-------------------------+
| KOReader (plataforma, não é nosso)               |
+--------------------------------------------------+
```

- **KOReader:** tela, renderização, anotações, ciclo de vida do plugin. Só se chama a API pública (fronteira em `docs/projeto.md`).
- **Adaptadores:** única camada que importa módulos do KOReader. Finos, sem regra de negócio.
- **Núcleo:** toda a regra. Não importa nada do KOReader.
- **Contrato:** chamadas HTTP autenticadas pelo token do aparelho.
- **Regra:** o núcleo recebe relógio, rede, sistema de arquivos e leitor de EPUB por injeção. Nunca os busca sozinho.

## 3. Módulos

Núcleo:

| Módulo | Responsabilidade | Depende de |
|---|---|---|
| estado | Ler e gravar `estado.json`, versão e migração | json, fs injetado |
| posicao | Porcentagem do texto do EPUB; recuo para a última posição local se o EPUB for malformado | leitor de EPUB injetado, log |
| hash | Chave do livro (hash do arquivo) | fs injetado |
| fila | Acrescentar registros, cota diária, ack, teto | estado, json, fs, relógio |
| sync | Máquina de sincronismo, gatilhos, plano B, conflito | fila, vinculos, pareamento, rede, relógio |
| pareamento | Máquina de pareamento, código de 8 caracteres | estado, rede, relógio |
| vinculos | Resumo com hash, lista completa, avisos, estados de livro | estado, hash, json |
| descanso_img | Guardar e validar o PNG, escolher o arquivo, fallback | fs, log |
| log | Log sem dados pessoais, rotação | fs, relógio |
| json | Codificar e decodificar | nenhuma |

Adaptadores: `a_reader` (eventos de livro, anotações, EPUB aberto), `a_ui` (telas e avisos), `a_rede` (Wi-Fi e HTTP), `a_alarme` (alarme RTC), `a_energia` (suspensão, bateria), `a_fs` (arquivos, fsync, rename).

Cortados da fase 1: capas, polvo, multi-aparelho, UI própria, ajuda [?], restauração de apagados no aparelho, geração de imagem no aparelho.

## 4. Modelo de dados local

Pasta na área de dados do plugin, que sobrevive a atualização do KOReader.

- `estado.json`: versao, aparelho_id, nome_aparelho (até 20 caracteres), pareamento, ultimo_envio_ts, contador_dia, ultimo_hash_vinculos, auto_sync, avisos_ignorados.
- `credencial.json`: token do aparelho, gravado separadamente com escrita atômica.
- `fila.jsonl`: cabeçalho com `aparelho_id`, `seq_max` e `conta_ref`, seguido de um registro por linha. Campos: id único, tipo, chave_livro, criado_em e os do tipo. Citação acima de 280 caracteres fica só no aparelho; comentário até 1000.
- `fila_ack.json`: ids já confirmados pelo servidor.
- `livros.json`: por chave do livro: título, autor, ISBN, formato, estado, última sincronização, ficha_id, posição local e sincronizada, confirmacao_pendente. O caminho do arquivo é marcado como não enviar.
- `log.txt` e `log.1.txt`: ver `docs/medicao-e-logs.md`.
- `descanso/`: PNG e `meta.json`.

Escrita sem corrupção:

- Gravar `arquivo.tmp`, `fsync`, `rename`. Manter `.bak` para leitura de recuperação.
- Fila: linha final truncada é descartada; checksum curto por linha.
- A fila libera registros confirmados pelo servidor. O descarte de pendências exige confirmação explícita.
- Envio idempotente pelo id do registro.

## 5. Máquinas de estado

Regras de origem: `docs/regras-de-sincronizacao.md`. Cada linha é uma transição.

### Pareamento

- NAO_PAREADO -> AGUARDANDO_CODIGO: a pessoa abre o pareamento; o aparelho gera e mostra o código.
- NAO_PAREADO -> NAO_PAREADO: "Ler sem conectar"; a fila guarda tudo.
- AGUARDANDO_CODIGO -> PAREADO: toque em "Já digitei" (D1), o servidor confirma e entrega o token.
- AGUARDANDO_CODIGO -> AGUARDANDO_CODIGO: toque em "Já digitei" e o app ainda não confirmou; nada é consultado sozinho (D1).
- AGUARDANDO_CODIGO -> SEM_WIFI: o toque ocorre sem Wi-Fi.
- SEM_WIFI -> AGUARDANDO_CODIGO: Wi-Fi ligado e novo toque.
- AGUARDANDO_CODIGO -> EXPIRADO: passaram 10 minutos.
- EXPIRADO -> AGUARDANDO_CODIGO: novo código só por toque, nunca automático.
- AGUARDANDO_CODIGO -> BLOQUEADO: 5 tentativas erradas.
- BLOQUEADO -> NAO_PAREADO: passaram 10 minutos.
- PAREADO -> CONEXAO_PERDIDA: o servidor recusa o token (revogado).
- CONEXAO_PERDIDA -> AGUARDANDO_CODIGO: a fila é preservada. A fila sem dono é adotada pela primeira conta. Com a mesma conta, o envio é retomado.
- PAREADO com outra conta: o envio fica bloqueado enquanto a pessoa decide. Confirmar descarta a fila anterior e limpa os dados de sincronização da conta antiga. “Agora não” desfaz o novo pareamento e preserva a fila (B6).
- PAREADO -> NAO_PAREADO: “Desparear” apaga o token. A fila só é descartada com confirmação explícita.

### Sincronismo

- OCIOSO -> ARMADO: entra na tela de descanso com dado novo e auto_sync ligado; alarme RTC para 30 minutos.
- OCIOSO -> AVALIANDO: toque em "Sincronizar" (ignora a exigência de dado novo).
- ARMADO -> OCIOSO: o aparelho volta a ser usado; o alarme é cancelado.
- ARMADO -> AVALIANDO: o alarme dispara.
- AVALIANDO -> OCIOSO: sem dado novo (automático), intervalo de 15 minutos não cumprido, ou já houve envio neste descanso.
- AVALIANDO -> CONECTANDO: tudo ok; liga o Wi-Fi.
- CONECTANDO -> OCIOSO: sem Wi-Fi; avisa e mantém a fila.
- CONECTANDO -> PEDINDO_FICHAS: conectado e com livros NOVO elegíveis. No automático, até cinco livros com registros na fila. No manual, até vinte.
- CONECTANDO -> ENVIANDO: conectado, sem livros elegíveis para ficha.
- PEDINDO_FICHAS -> PEDINDO_FICHAS: grava o `ficha_id` recebido e pede a ficha seguinte enquanto houver livro elegível, dentro do limite e com pelo menos 30 segundos de prazo.
- PEDINDO_FICHAS -> ENVIANDO: fim dos pedidos por limite, prazo, falta de livros elegíveis ou erro de rede. O lote exclui registros dos livros sem ficha (B2).
- ENVIANDO -> RESUMO_VINCULOS: lote enviado e confirmado por id.
- ENVIANDO -> OCIOSO: falha ou cota diária atingida; aviso curto, fila intacta.
- RESUMO_VINCULOS -> PUXANDO: só no botão "Sincronizar", depois de enviar o resumo (e a lista, se o hash mudou).
- RESUMO_VINCULOS -> OCIOSO: envio automático; desliga o Wi-Fi.
- PUXANDO -> OCIOSO: posição puxada e aplicada.
- PUXANDO -> CONFIRMACAO_PENDENTE: o app tem posição mais avançada que levaria para trás; aberto na última posição local.
- CONFIRMACAO_PENDENTE -> OCIOSO: o app resolve no próximo sincronismo.
- OCIOSO -> NOVO: livro sem chave conhecida no servidor.
- NOVO -> FICHA_PEDIDA: com Wi-Fi, pede a ficha privada a partir do EPUB.
- NOVO -> AGUARDANDO_FICHA: sem Wi-Fi; progresso e destaques ficam na fila pela chave do livro.
- FICHA_PEDIDA -> COM_FICHA: o servidor devolve ficha_id.
- AGUARDANDO_FICHA -> FICHA_PEDIDA: próximo sincronismo com Wi-Fi.

Os estados NOVO a COM_FICHA são por livro; os demais, do aparelho.

## 6. Contrato com o flipkin

Os nomes de endpoint não estão definidos; saem da Issue no `flipkin`. Não existe pareamento de aparelho nem token de aparelho.

| # | Chamada | Situação |
|---|---|---|
| 1 | Iniciar pareamento | Nova |
| 2 | Confirmar o código no app | Nova |
| 3 | Trocar código por token ("Já digitei") | Nova |
| 4 | Revogar e verificar token | Nova |
| 5 | Envio em lote, ack por id e cota | Nova por fora; por dentro reaproveita `app_registrar` e `bot_registrar` (página ou porcentagem), `app_anotar`, `app_nota_editar`, `app_nota_apagar`, `app_citacao_apagar` |
| 6 | Resumo de vínculos e lista completa | Nova; usa `livros_da_pessoa` |
| 7 | Leitura de progresso por chave de livro | Nova; apoia-se em `app_registrar` e `livros_da_pessoa` |
| 8 | Ficha e estante a partir de EPUB | Nova; reaproveita `ficha_livro_dados` e `app_livro_remover` só em parte |
| 9 | Estado do pet com PNG pronto (D2) | Nova por fora; reaproveita `pet_estado` |
| 10 | Contagem de apagados | Nova |

Lacunas que o servidor não cobre hoje:

- Idempotência por id de registro.
- Posição mais avançada com confirmação de recuo (`app_registrar` e `bot_registrar` não comparam nem pedem confirmação).
- Marca de apagado de 30 dias com restauração.
- Ficha privada a partir de EPUB.

## 7. Tela de descanso

- O servidor entrega o PNG pronto (D2, decidido em 12/12/2026), escolhido por espécie e fase.
- Arquivo ausente ou inválido: usa `interrogacao.png` ("Mistério").
- Sem sincronização: mantém o último PNG e a data.
- Ovo: pose parada. Sem animação.
- Troca atômica (tmp e rename).
- Dependência: S4.

## 8. Plano de testes

Fora do aparelho (LuaJIT com busted, relógio e rede falsos):

- Posição, com EPUBs de amostra.
- Fila e cota.
- Sincronismo com relógio falso: 30 e 15 minutos, plano B, conflito.
- Pareamento; vínculos.
- Log, com busca de strings proibidas (título, nota, citação, nome de arquivo, token).
- Escrita atômica com falha injetada.
- Servidor falso do contrato.

Só no Oasis: alarme RTC, Wi-Fi no despertar, bateria, refresco da e-Ink, queda de energia real, imagem de descanso real, leitura de anotações num livro real.

## 9. Ordem de construção

Sem prova no aparelho:

1. Esqueleto e testes.
2. Posição e hash.
3. Fila e cota.
4. Servidor falso e contrato.
5. Pareamento e sincronismo com relógio falso.
6. Vínculos e conflito.

Bloqueios no Oasis:

7. S1, carregar o plugin, com backup e aprovação do Rodrigo em cada cópia.
8. S2.
9. Interface: Pareamento, Estante, avisos.
10. S3.
11. S4, descanso.
12. S5, queda de energia.
13. Medição de uma semana (`docs/medicao-e-logs.md`); só propõe mudança futura.

## 10. Riscos e mitigação

Riscos gerais: `docs/riscos.md`. Específicos desta arquitetura:

- API do KOReader muda: fixar a versão, teste de fumaça.
- Alarme não acorda: plano B decidido; medir a taxa de falha.
- Porcentagem falha em EPUB malformado: cai para a última posição local e registra no log.
- Fila cresce offline: teto com aviso; nada descartado em silêncio.
- Idempotência e posição mais avançada não existem no servidor: maior risco de contrato; levar à Issue cedo.
- Disco cheio: aviso curto, sem perder texto.
- Parecer 7 pendente: não distribuir.
- Relógio do aparelho errado: usar a hora que o servidor devolve no pareamento e nos envios.

## 11. Pendências

- Parecer 7 do advogado (`docs/parecer-advogado.md`).
- Limite diário de 2 MB e 1000 registros, com o comercial.
- Issues no `flipkin` ainda não abertas (contrato, seção 6).
- Decisão sobre o nome KOReader visível no aparelho.
- Provas S1 a S5 ainda não executadas.
