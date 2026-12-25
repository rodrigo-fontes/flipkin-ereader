# Medição de bateria e logs (projeto, 11/12/2026)

Aprovado pelo Rodrigo: projetar a medição. Não há número ainda; a medição é feita no Kindle Oasis. Gatilho de envio decidido em 12/12/2026: ver `docs/regras-de-sincronizacao.md`.

## Medição de bateria

- Teste: uma semana de uso normal, com a sincronização automática (envio 30 minutos depois de entrar na tela de descanso, um por período, intervalo mínimo de 15 minutos) ligada e, na semana seguinte, desligada.
- Registrar por dia: bateria no início e no fim, número de envios, tempo com Wi-Fi ligado, número de despertares do alarme RTC e tempo de luz de fundo (deve ser zero).
- Critério: A medição só pode propor mudança futura; o gatilho de 30 minutos está decidido (`docs/regras-de-sincronizacao.md`).

## Diagnóstico no Reader

O diagnóstico para o protótipo usa marcos técnicos da execução, como duração de abertura e estado de transições. Ao ultrapassar 200 KB, o registro recomeça com o evento novo. O log preserva as durações em milissegundos e omite data e hora. O estado da luz se limita a acesa, apagada ou indisponível. Não registra posições de leitura, toques, conteúdo de EPUB, nomes de rede ou credenciais. A exportação em **Ajustes → Sobre o aparelho → Exportar log** usa os eventos da execução atual. O arquivo pode ser consultado por USB em `extensions/flipkin-reader/diagnostico-reader.txt`.

## Logs no servidor

- Só contagens por aparelho e por dia (envios, registros, falhas), sem conteúdo.
- Serve para checar o limite de 2 MB e 1000 registros por dia. O envio dos vínculos fica fora desse limite e é contado à parte.
