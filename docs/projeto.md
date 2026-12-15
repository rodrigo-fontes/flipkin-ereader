# FlipKin Wing · projeto

Status: especificação. Nenhum código de produção.
Itens de 12/12/2026 estão decididos.

## Glossário

Um termo por conceito, usado igual em todos os documentos.

- **Ficha:** o registro de um livro no FlipKin. Pode ser uma edição do catálogo ou uma ficha privada, criada pelo app a partir dos dados de um EPUB.
- **Obra:** o livro como criação, independente da edição.
- **Edição:** uma publicação específica de uma obra (editora, ano, formato).
- **Vínculo:** a ligação de um arquivo do aparelho a uma ficha.
- **Estante:** a lista de livros da pessoa.
- **Aparelho:** o dispositivo Kindle com KOReader.
- **Pareamento:** a conexão do aparelho à conta, por código de 8 caracteres mostrado no aparelho e digitado no app, na tela "Conectar aparelho". O resultado é um token do aparelho.
- **Token:** o segredo do aparelho, guardado nele e revogável no app. "Chave" fica só para a chave do livro (`chave_livro`: `k1:` e o HMAC-SHA256 da impressão parcial do KOReader com o `segredo_chave` da conta; identifica o livro na fila).
- **Sincronizar:** o botão dos Ajustes do aparelho que envia e puxa o progresso do app.
- **Tela de descanso:** a tela mostrada com o aparelho em repouso, com o pet.
- **Lista de Apagados recentemente:** notas e citações apagadas nos últimos 30 dias. Fica no app, com restaurar; o aparelho mostra só a contagem.
- **Referência:** usada só para o layout aprovado do sapo (referência do app).

## Integração

Nota: KOReader e Kindle são nome técnico interno; não usar em produto nem em comunicação externa.

- Fase 1 (protótipo pessoal): o KOReader é a interface de leitura. Plugin Lua no KOReader, rodando no Kindle Oasis com jailbreak. Lê progresso e destaques, mostra o pet e envia ao FlipKin pela API de integração (ver `docs/decisoes-api.md`).
- Fase 2 (futuro): UI própria do FlipKin, com os dados do app (estante, progresso, pet, registros), fora do KOReader. Só depois da fase 1.
- Multi-aparelho (mais de um aparelho por pessoa): futuro, R2 em diante.

## Fronteira com o KOReader (opção A, decidida em 12/12/2026)

Decisão do Rodrigo: o KOReader é a plataforma e o motor de exibição. O plugin do FlipKin é próprio, escrito do zero. O plugin não copia código do KOReader; usa a API dele como plataforma.

| Do KOReader, usado como base | Nosso, escrito do zero |
|---|---|
| A tela e o motor de renderização do texto | Pareamento |
| A paginação para exibição | Sessão de leitura |
| A leitura das anotações pela API dele | Fila e envio |
| O ciclo de vida do plugin | Sincronização |
| | Estante |
| | Tela de descanso com o pet |
| | Ajustes, avisos e medição |
| | Posição canônica por porcentagem do texto |

Regras:

1. O plugin não copia código do KOReader. Só chama a API pública dele.
2. Fixar a versão do KOReader junto com o firmware do aparelho. Atualizar um sem o outro só depois de testar o plugin.
3. A sincronização não depende da paginação do KOReader: a posição é calculada pelo texto do EPUB (porcentagem do texto), nunca pelo número de página dele.

Licenciamento do uso em runtime: pergunta 7 em `docs/parecer-advogado.md`, pendente de parecer.

## Pareamento e sincronização

- Pareamento por código de 8 caracteres, como TV e apps de streaming: ordem: (a) o servidor gera o código e o aparelho o mostra (contrato da API do aparelho, D5); (b) a pessoa o digita no app do FlipKin, na tela "Conectar aparelho", que confere o nome e pede confirmação; (c) o aparelho troca o pedido (pelo segredo de espera) por token e segredo da chave. O código vira token do aparelho. Na primeira abertura, a tela de pareamento abre com a opção "Ler sem conectar". Detalhes em `docs/telas-e-features.md`.
- Gatilho de envio (decidido em 12/12/2026; substitui a decisão de 11/12/2026): ao entrar na tela de descanso, espera 30 minutos e envia, com alarme RTC. No máximo um envio por período de descanso. Intervalo mínimo de 15 minutos entre envios. Não há outro gatilho automático: sem gatilho ao conectar. Mais o botão "Sincronizar".
- Sentidos: aparelho para app é automático. App para aparelho (puxar progresso) só pelo botão "Sincronizar".
- Progresso: sincronizado pela porcentagem. Vale a posição mais avançada (porcentagem). A página é só exibição, com o total de páginas de cada pessoa. Se uma sincronização levar para trás, o app pede confirmação e mostra os dois valores. O aparelho abre sempre na posição sincronizada, exceto com confirmação pendente: abre na última posição local.
- Notas e citações: apagar vence; citação acima de 280 caracteres fica no aparelho.
- Livros: sem ficha, o app cria uma ficha privada com os dados do EPUB e põe o livro na estante. O nome do arquivo não vai ao app. Detalhes e casos de borda em `docs/regras-de-sincronizacao.md`.
- Envios em lotes, identificador único por registro, regras de `docs/regras-de-sincronizacao.md`.

## Features da fase 1

- Progresso do livro em porcentagem.
- Sessões de leitura cronometradas, que alimentam o pet. Sem cronômetro na tela: o aparelho só mede o tempo da sessão, sem mostrá-lo nem atualizar a tela por tempo.
- Destaques e notas enviados ao app.
- Estante com rótulo de estado por livro.
- Pet na tela de descanso (ver a seção sobre o pet, abaixo).
- Fila local para modo offline.

Fora da fase 1: capas, imagens, venda ou distribuição do aparelho, multi-aparelho.

## Interface

- O KOReader é a interface de leitura da fase 1. O KUAL fica para instalação e desenvolvimento.
- Ícones em 1 bit ou cinza, sem gradiente, na grade de 24 por 24, na linguagem da pixel art do console. Todo rótulo leva texto, não só ícone.
- Tipografia: Silkscreen nos rótulos, Inter no texto, Russo One só no logotipo (licença OFL).
- Resolução do Oasis 9: 1264 × 1680 px em pé, medida em 11/12/2026 (ver `assets/README.md`).
- Sem animação contínua. Regras de E-Ink (alvos de toque, corte de nomes, refresco) em `docs/telas-e-features.md`.
- Ajuda [?] por tela: fora da regra (decisão do Rodrigo, 12/12/2026). Textos em pt, en e es continuam.

## Pendências

- `advogado` (ver `docs/parecer-advogado.md`): licença do plugin, bookorbit, destaques e nomes já respondidos pelas decisões do Rodrigo; dados de leitura com ok do advogado humano. O texto do parecer humano não está no repositório; falta novo parecer antes de qualquer distribuição.
- `comercial`: concorrência com BookBrood e silverfish; limite de 2 MB e 1000 registros: revisar com o comercial antes do lançamento aberto.
- Confirmar no aparelho a possibilidade de substituir a tela inicial.

## Instalação em aparelho próprio

- Não usa Actions. O plugin e os arquivos vão direto para o Kindle, pela máquina do Rodrigo, por USB.
- Só a pasta de plugins do KOReader recebe arquivos. A partição do sistema não é tocada.
- Passo obrigatório antes de qualquer cópia: backup completo da pasta do KOReader.
- Depois da cópia: reiniciar o KOReader e testar o plugin.
- Quem copia é o Rodrigo, ou o Claude com o desktop conectado, sempre com aprovação do Rodrigo em cada cópia.

## Sincronização na tela de descanso (decidido em 12/12/2026)

- Gatilho: ao entrar na tela de descanso, espera 30 minutos e envia, com alarme RTC; sem gatilho ao conectar. A medição no Oasis só pode propor mudança futura; o gatilho de 30 minutos está decidido (`docs/regras-de-sincronizacao.md`).
- Proteções:
  1. Envio automático só com dado novo (sessão, nota ou progresso não enviado); o botão Sincronizar envia mesmo sem dado novo. Sem dado novo, o envio automático não liga o Wi-Fi.
  2. Um envio por período de descanso. Não repete até o aparelho voltar a ser usado.
  3. Intervalo mínimo de 15 minutos entre envios.
  4. Botão "Sincronizar" sempre disponível nos Ajustes.
- Pendência: medir por uma semana a queda de bateria com o envio automático ligado e desligado. Com esse número, só se pode propor mudança futura; o gatilho de 30 minutos está decidido (`docs/regras-de-sincronizacao.md`).

## Tela de descanso do pet (decisão do Rodrigo, 11/12/2026)

- A tela de descanso mostra o pet no estado atual do app: mesma espécie e fase, em pose de sono estática, preto e branco.
- Nome do pet e data da última sincronização em letra de no mínimo 28 px.
- A espécie vem sempre do app. O aparelho não troca de espécie.
- Sem sincronização por muito tempo: mantém o último estado e mostra a data dele. Sem pose de espera inventada.
- A imagem é PNG de 8 bits em escala de cinza, no tamanho exato do aparelho (1264 × 1680 px em pé, medido em 11/12/2026). Anúncios desligados.

## Pets no aparelho

- O app do FlipKin tem 20 espécies e 5 fases (ver `app/pets` no `flipkin`). Isso é o catálogo do app, não o que o aparelho já desenha.
- No aparelho, a arte vem em faixas do eReader: a "faixa R0 do eReader" é o beta fechado (8 espécies com arte aprovada) e a "faixa R1 do eReader" é o beta aberto (12 espécies pendentes). Essas faixas são separadas das releases do produto FlipKin (R0 Beta, R1 do produto = Lançamento aberto, em `docs/PRODUTO.md` do repositório `flipkin`). Detalhes em `assets/README.md`.
- As 12 espécies pendentes aparecem como o fallback "Mistério" até a arte ficar pronta.
