# Telas e features · fase 1 (protótipo pessoal)

Status: especificação. Nenhum código de produção.
Decisões do Rodrigo em 11/12/2026 e 12/12/2026. O que não foi decidido está marcado como "a definir".

## Base

- Interface: KOReader, com plugin Lua, no Kindle Oasis 9 com jailbreak.
- Tela: e-Ink, só cinza, sem animação contínua.
- Resolução: 1264 × 1680 px em pé, medida em 11/12/2026 (ver `assets/README.md`).
- Layout da tela de descanso: o aprovado do sapo (referência do app). Só esse layout por enquanto.

## Telas

### 1. Tela de descanso (pet)

- Mostra o pet no estado atual do app: mesma espécie e fase, em pose de sono estática, preto e branco.
- Nome da fase no centro, com o pet.
- Nome do pet e data da última sincronização em letra pequena.
- Sem sincronização por muito tempo: mantém o último estado e mostra a data dele. Sem pose de espera inventada.
- Sem arte para a espécie ou a fase: mostra o fallback "?" com o nome "Mistério" (`assets/tela-descanso/pets/interrogacao.png`).
- A espécie vem sempre do app. O aparelho não troca de espécie.
- Formato da imagem: PNG de 8 bits em escala de cinza, no tamanho exato da tela.

### 2. Pareamento

Igual ao pareamento de TV e apps de streaming, sem digitar um código longo no aparelho:

1. O aparelho mostra um código curto e a instrução para digitá-lo no FlipKin.
2. O usuário digita o código no app do FlipKin, na tela de ajustes ("Conectar aparelho").
3. O servidor associa o código ao aparelho e entrega um token, guardado no aparelho.
4. O código expira depois de um tempo curto e não pode ser reutilizado.

Valores decididos:

- Código de 8 caracteres, em maiúsculas e números, sem os que se confundem (0, O, 1, I, L). Exibido em dois blocos de 4, para leitura.
- Validade de 10 minutos. Depois disso, o aparelho gera um código novo.
- Digitação no app do FlipKin, e não em página web, para não criar uma segunda superfície de produto.

Estados da tela: aguardando código, pareado, código expirado, código inválido.

Desparear apaga o token do aparelho. O token não aparece na tela nem em log.

Esta mudança mexe na API. Entra como Issue no `flipkin`, com referência aqui.

### 3. Ajustes

- Sincronizar agora (envio manual, sempre disponível).
- Sincronização automática: liga ou desliga o envio depois de 30 minutos na tela de descanso.
- Fila offline: quantidade de registros pendentes e data do último envio.
- Apagados recentemente: notas e citações apagadas nos últimos 30 dias, com opção de restaurar.
- Exportar log: envia o arquivo de log para conferência.
- Desparear.
- Ajuda [?] em cada tela, como manda a regra herdada do FlipKin.

### 4. Progresso do livro

- Porcentagem lida, mostrada dentro do KOReader.
- Vale a página mais avançada, conforme a decisão de 11/12/2026.

### 5. Destaques e notas

- Criar destaque ou nota no KOReader. Vai para a fila de envio.
- Citação acima de 280 caracteres fica só no aparelho.
- Apagar marca o registro como apagado, sem remover de imediato (regra em `docs/regras-de-sincronizacao.md`).

### 6. Avisos de estado

- Sem Wi-Fi, sincronização pendente, limite diário atingido, token inválido.
- Texto curto, sem bloquear a leitura.

## Features

- **Sessão de leitura:** começa ao abrir um livro e termina ao sair dele ou pausar. O aparelho mede o tempo, mas não mostra cronômetro nem atualiza a tela por tempo.
- **Pet:** alimentado pelas sessões de leitura, do mesmo jeito que o app.
- **Fila local:** tudo o que muda fica guardado no aparelho e é enviado em lotes, ao conectar e no máximo a cada 15 minutos.
- **Envio em lote:** só o que mudou. Sem capas nem imagens. Limite diário de 2 MB e 1000 registros, a revisar com o `comercial`.
- **Medição:** bateria com a sincronização ligada e desligada, e log local sem dados pessoais (título, nota ou citação). Ver `docs/medicao-e-logs.md`.

## Depois (fora da fase 1)

- Polvo companheiro: depois.
- Capas e imagens de livros.
- Interface própria fora do KOReader (fase 2).
- Venda ou distribuição do aparelho.

## Pendências

- Elementos do layout do app que entram na tela de descanso: somente os do layout aprovado do sapo, por enquanto.
- Parecer do `advogado` e do `comercial`, conforme `docs/projeto.md`.
