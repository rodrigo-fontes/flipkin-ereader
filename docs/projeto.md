# FlipKin eReader · projeto

Status: especificação. Nenhum código de produção.

## Integração

- Fase 1 (protótipo pessoal): plugin Lua no KOReader, rodando no Kindle Oasis com jailbreak. Lê progresso e destaques, mostra o pet e envia ao FlipKin pela API de integração (ver `docs/decisoes-api.md`).
- Fase 2 (futuro): UI própria do FlipKin, fora do KOReader, com os dados vindos do app (biblioteca, progresso, pet, registros). Só depois da fase 1.

## Pareamento e sincronização

- Pareamento por código curto, como TV e apps de streaming: o aparelho mostra o código e o usuário o digita no FlipKin. O código vira token do aparelho. Detalhes em `docs/telas-e-features.md`.
- Sincronização (decisão do Rodrigo, 11/12/2026, substitui a sincronização só manual): ao ficar mais de 30 minutos na tela de descanso, o aparelho faz uma atualização (envio em lote). Sem envio ao carregar. Envio em lotes, identificador único por registro, regras de `docs/regras-de-sincronizacao.md`.
- Progresso: vale a página mais avançada.
- Notas e citações: apagar vence; citação acima de 280 caracteres fica no aparelho.

## Features da fase 1

- Progresso do livro em porcentagem.
- Sessões de leitura cronometradas, que alimentam pet e polvo. Sem cronômetro na tela: o aparelho só mede o tempo da sessão, sem mostrá-lo nem atualizar a tela por tempo.
- Destaques e notas enviados ao app.
- Pet na tela de descanso, com 20 espécies e 5 fases (ver `app/pets` no `flipkin`).
- Fila local para modo offline.

Fora da fase 1: capas, imagens, livros e qualquer venda ou distribuição do aparelho.

## Interface

- O KOReader é a interface de leitura. O KUAL fica para instalação e desenvolvimento.
- Ícones em 1 bit ou cinza, sem gradiente, na grade de 24 por 24, na linguagem da pixel art do console.
- Tipografia: Silkscreen nos rótulos, Inter no texto, Russo One só no logotipo (licença OFL).
- Resolução do Oasis 9: 1264 × 1680 px em pé, medida em 11/12/2026 (ver `assets/README.md`).
- Sem animação contínua.

## Pendências

- `advogado`: licença do plugin (GPL do silverfish e AGPL do KOReader), termos do bookorbit, destaques de terceiros, dados de leitura.
- `comercial`: concorrência com BookBrood e silverfish; revisão do limite de 2 MB e 1000 registros.
- Confirmar no aparelho a possibilidade de substituir a tela inicial.

## Instalação em aparelho próprio

- Não usa Actions. O plugin e os arquivos vão direto para o Kindle, pela máquina do Rodrigo, por USB.
- Só a pasta de plugins do KOReader recebe arquivos. A partição do sistema não é tocada.
- Passo obrigatório antes de qualquer cópia: backup completo da pasta do KOReader.
- Depois da cópia: reiniciar o KOReader e testar o plugin.
- Quem copia é o Rodrigo, ou o Claude com o desktop conectado, sempre com aprovação do Rodrigo em cada cópia.

## Sincronização na tela de descanso (decisão do Rodrigo, 11/12/2026)

- Gatilho: mais de 30 minutos na tela de descanso faz uma atualização. Valor a revisar com medição no Oasis.
- Proteções:
  1. Só envia se houver dado novo (sessão, nota ou progresso não enviado). Sem dado, o Wi-Fi não liga.
  2. Um envio por período de descanso. Não repete até o aparelho voltar a ser usado.
  3. Botão de envio manual sempre disponível nos ajustes.
- Pendência: medir por uma semana a queda de bateria com o envio automático ligado e desligado. Com esse número, decidir se os 30 minutos ficam, sobem ou se o envio volta a ser manual.

## Tela de descanso do pet (decisão do Rodrigo, 11/12/2026)

- A tela de descanso mostra o pet no estado atual do app: mesma espécie e fase, em pose de sono estática, preto e branco.
- Nome e data da última sincronização em letra pequena.
- A espécie vem sempre do app. O aparelho não troca de espécie.
- Sem sincronização por muito tempo: mantém o último estado e mostra a data dele. Sem pose de espera inventada.
- A imagem é PNG de 8 bits em escala de cinza, no tamanho exato do aparelho. Anúncios desligados. Resolução do Oasis a medir no aparelho.
