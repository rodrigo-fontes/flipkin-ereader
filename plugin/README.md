# Plugin FlipKin para KOReader

O estado fica em `<dataDir>/flipkin/`, com a credencial em arquivo separado. Ao fechar um EPUB, o plugin guarda a impressão parcial do KOReader na fila local, inclusive antes de parear. No envio, deriva a chave `k1` calculando HMAC-SHA256 sobre o texto hexadecimal minúsculo da impressão parcial, com os 32 bytes decodificados do segredo da conta. O botão **Sincronizar** envia os registros pendentes com o transporte configurado, desde que haja uma conta ativa e a troca de conta esteja resolvida.

O servidor emite o código e o segredo de espera, que fica na memória até a troca. Para testar HTTPS, configure `flipkin_api_aparelho` nas preferências do KOReader com a URL da função de teste, até `/functions/v1/aparelho/v1`. O transporte requer a versão do LuaSec do KOReader com verificação de hostname e bundle de CAs, além de `ffi/sha2`. Os testes simulam respostas do contrato, incluindo confirmação pendente e `ja_aplicado` no reenvio. Antes do lote, o plugin pede a ficha para cada EPUB com progresso pendente. Guarda o título, autor e ISBN dos metadados originais do EPUB em `livros.json`, separado da fila. O ISBN é opcional e, quando identificado como ISBN-10 válido, é convertido para ISBN-13. Se a ficha falhar, os registros daquele livro ficam na fila e os outros livros podem seguir. Para uma leitura antiga capturada sem metadados, reabra e feche o EPUB. A consulta de progresso, o RTC e a restauração de Wi-Fi seguem pendentes.

Mesmo com a fila vazia, **Sincronizar** envia o resumo dos EPUBs conhecidos pelo plugin. O histórico e os arquivos de configuração locais do KOReader ajudam a distinguir livros presentes, ausentes e a revalidar. O plugin envia a lista completa somente após a resposta `mande`. A lista pode ser vazia. O hash não inclui a hora de sincronização, e os caminhos não saem do aparelho.

Se a cota diária esgotar, o KOReader preserva os registros retidos e continua sincronizando os vínculos. Com o plugin aberto, o progresso volta a ser enviado depois da espera indicada pelo servidor. O menu também mostra o aviso de cota próxima quando a API o envia.

A fila aceita `aplicado`, `confirmado` e `ja_aplicado` como confirmações. Uma resposta que repete um ID ou contém um ID alheio ao lote deixa os registros pendentes. Respostas parciais confirmam apenas os itens identificados com um resultado definitivo. Falta de ficha ou motivo de rejeição desconhecido mantém o registro na fila.

## Testes locais

Na pasta `plugin/`, com Lua instalado:

```sh
lua spec/nucleo.lua
lua spec/fila.lua
lua spec/pareamento.lua
lua spec/vinculos.lua
lua spec/cota.lua
```

## Provas no Kindle Oasis 9

S1 e S5 usam um Oasis 9 com jailbreak, KOReader e um EPUB de teste. Registre a versão do KOReader, o commit do plugin e o resultado de cada prova.

- **S1 — instalação e persistência.** Faça backup e confirme a cópia com Rodrigo. Copie `flipkin.koplugin/` para a pasta `plugins/` do KOReader. Confira a presença do menu FlipKin no gerenciador de arquivos e durante a leitura. Desligue o Wi-Fi, feche o EPUB e localize `<dataDir>/flipkin/fila.jsonl`. Após reiniciar o KOReader, confira que o diretório, o ID do aparelho e o registro continuam acessíveis. Registre o tipo de volume e a disponibilidade de `fsync`.
- **S5 — recuperação.** Use dados de teste e anote os IDs persistidos antes de cada interrupção. Exercite uma gravação de estado e um acréscimo de progresso. Após cada reinício, confirme que os registros previamente persistidos continuam acessíveis, que uma linha final incompleta é ignorada e que o próximo ID é novo. Quando o servidor de teste estiver disponível no aparelho, repita a prova durante a gravação de ACK e a compactação. Confira que o progresso é aplicado uma vez e que registros retidos continuam na fila. Registre separadamente reinício normal e interrupção real de energia.

A simulação local de quedas complementa a prova física. S1–S5 permanecem em aberto até a execução no Oasis.
