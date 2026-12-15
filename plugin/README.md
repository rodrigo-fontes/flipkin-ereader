# Plugin FlipKin para KOReader

O estado fica em `<dataDir>/flipkin/`, com a credencial em arquivo separado. Ao fechar um EPUB, o plugin calcula a `chave_livro` do [contrato da API do aparelho](https://github.com/rodrigo-fontes/flipkin/blob/main/docs/especificacoes/api_aparelho.md): `k1:` e 32 dígitos hexadecimais do HMAC-SHA256, com o `segredo_chave` da conta, da impressão parcial (`partial_md5_checksum`) do KOReader. O `segredo_chave` chega na resposta "pareado" e fica em `credencial.json`; sem ele (aparelho nunca pareado) o plugin não captura progresso. O pareamento pede o código ao servidor (`iniciar`) e troca o pedido pelo `segredo_espera`. O botão **Sincronizar** envia os registros pendentes com o transporte configurado, desde que haja uma conta ativa e a troca de conta esteja resolvida.

O transporte real ainda não está configurado. O teste injeta um servidor falso, que aplica o progresso uma vez e devolve `ja_aplicado` ao reenvio. Fichas, consulta de progresso, RTC e restauração de Wi-Fi ainda dependem das etapas seguintes do roadmap.

A fila aceita `aplicado`, `confirmado` e `ja_aplicado` como confirmações; `retido` (`livro_sem_ficha`, `cota_cheia`) mantém o registro. Uma resposta que repete um ID ou contém um ID alheio ao lote deixa os registros pendentes. Respostas parciais confirmam apenas os itens identificados com um resultado definitivo. Falta de ficha ou motivo de rejeição desconhecido mantém o registro na fila.

## Testes locais

Na pasta `plugin/`, com Lua instalado:

```sh
lua spec/nucleo.lua
lua spec/fila.lua
lua spec/pareamento.lua
```

## Provas no Kindle Oasis 9

S1 e S5 usam um Oasis 9 com jailbreak, KOReader e um EPUB de teste. Registre a versão do KOReader, o commit do plugin e o resultado de cada prova.

- **S1 — instalação e persistência.** Faça backup e confirme a cópia com Rodrigo. Copie `flipkin.koplugin/` para a pasta `plugins/` do KOReader. Confira a presença do menu FlipKin no gerenciador de arquivos e durante a leitura. Desligue o Wi-Fi, feche o EPUB e localize `<dataDir>/flipkin/fila.jsonl`. Após reiniciar o KOReader, confira que o diretório, o ID do aparelho e o registro continuam acessíveis. Registre o tipo de volume e a disponibilidade de `fsync`.
- **S5 — recuperação.** Use dados de teste e anote os IDs persistidos antes de cada interrupção. Exercite uma gravação de estado e um acréscimo de progresso. Após cada reinício, confirme que os registros previamente persistidos continuam acessíveis, que uma linha final incompleta é ignorada e que o próximo ID é novo. Quando o servidor de teste estiver disponível no aparelho, repita a prova durante a gravação de ACK e a compactação. Confira que o progresso é aplicado uma vez e que registros retidos continuam na fila. Registre separadamente reinício normal e interrupção real de energia.

A simulação local de quedas complementa a prova física. S1–S5 permanecem em aberto até a execução no Oasis.
