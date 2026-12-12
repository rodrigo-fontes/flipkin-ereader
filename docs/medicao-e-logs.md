# Medição de bateria e logs (projeto, 11/12/2026)

Aprovado pelo Rodrigo: projetar a medição. Não há número ainda; a medição é feita no Kindle Oasis. Gatilho de envio decidido em 12/12/2026 (proposta do Sonnet, a validar pelo Rodrigo): ver `docs/regras-de-sincronizacao.md`.

## Medição de bateria

- Teste: uma semana de uso normal, com a sincronização automática (envio 30 minutos depois de entrar na tela de descanso, um por período, intervalo mínimo de 15 minutos) ligada e, na semana seguinte, desligada.
- Registrar por dia: bateria no início e no fim, número de envios, tempo com Wi-Fi ligado, número de despertares do alarme RTC e tempo de luz de fundo (deve ser zero).
- Critério: decidir se os 30 minutos ficam, sobem ou se a sincronização volta a ser só manual (botão "Sincronizar").

## Logs no aparelho

- Um arquivo de log local no plugin, com data, hora, evento (sessão iniciada, sessão encerrada, envio, erro, "Conexão perdida") e tamanho do lote.
- Sem dados pessoais no log: nada de título de livro, nota, citação, nome de arquivo ou token. Só identificadores e contagens.
- Rotação: o arquivo é limitado (ex.: 200 KB) e apagado quando passa do limite.
- O Rodrigo pode exportar o log à mão (Ajustes, "Exportar log"), para conferir a medição.

## Logs no servidor

- Só contagens por aparelho e por dia (envios, registros, falhas), sem conteúdo.
- Serve para checar o limite de 2 MB e 1000 registros por dia. O envio dos vínculos fica fora desse limite e é contado à parte.
