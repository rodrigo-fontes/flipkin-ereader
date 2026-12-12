# Medição de bateria e logs (projeto, 11/12/2026)

Aprovado pelo Rodrigo: projetar a medição. Não há número ainda; a medição é feita no Kindle Oasis.

## Medição de bateria

- Teste: uma semana de uso normal, com a sincronização automática (30 minutos na tela de descanso) ligada e, na semana seguinte, desligada.
- Registrar por dia: bateria no início e no fim, número de envios, tempo com Wi-Fi ligado e tempo de luz de fundo (deve ser zero).
- Critério: decidir se os 30 minutos ficam, sobem ou se a sincronização volta a ser só manual.

## Logs no aparelho

- Um arquivo de log local no plugin, com data, hora, evento (sessão iniciada, sessão encerrada, envio, erro) e tamanho do lote.
- Sem dados pessoais no log: nada de título de livro, nota ou citação. Só identificadores e contagens.
- Rotação: o arquivo é limitado (ex.: 200 KB) e apagado quando passa do limite.
- O Rodrigo pode exportar o log à mão, para conferir a medição.

## Logs no servidor

- Só contagens por aparelho e por dia (envios, registros, falhas), sem conteúdo.
- Serve para checar o limite de 2 MB e 1000 registros por dia.
