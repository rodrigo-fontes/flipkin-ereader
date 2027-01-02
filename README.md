# FlipKin Reader

O FlipKin Reader é um eReader com a identidade do FlipKin, feito sobre um Kindle com jailbreak, integrado ao app do FlipKin, com modo online e offline.

Este repositório reúne a arquitetura, os protótipos e o código do eReader. Não mistura com o `flipkin` (sistema multiusuário, banco, bot e app), que continua sendo a fonte da verdade para o que já existe. Quando este produto precisar de algo do `flipkin` (sincronização, API, contas), a mudança entra como Issue no `flipkin`, com referência aqui.

## Status

O leitor independente em Go é o cliente do protótipo. No Oasis com firmware 5.16.2.1.1, ele oferece Biblioteca local, leitura offline, pareamento por código e sincronização de progresso. O plugin Lua serve de referência e tem cobertura própria.

Para parear, abra **Ajustes** no app FlipKin e, no cartão **Dispositivos FlipKin**, toque em **Parear dispositivos** (ou em **Gerenciar dispositivos → Parear outro dispositivo**, se já houver aparelho pareado) e informe o código de oito caracteres exibido no Reader. Para vincular livros, associe o arquivo que já está no aparelho à edição da Biblioteca do app. A importação de EPUBs é feita exclusivamente por USB.

[Escopo do protótipo](docs/escopo.md) · [Telas e cobertura do leitor](docs/telas-e-features.md)

## Identidade visual

A assinatura horizontal Editorial do **FlipKin Reader** foi aprovada nas prévias. Ela usa o livro em pixel art, o desenho de FlipKin sem as quatro barras e Reader em Source Serif 4. A instalação e a conferência física no Oasis aguardam a atualização por USB.

[Assinatura em SVG](assets/marca/flipkin-reader-horizontal.svg) · [Prévia do Kindle](assets/previas/flipkin-reader/kindle.png) · [Prévia do app](assets/previas/flipkin-reader/app.png)

## Publicação das validações

A cada validação aprovada pelo Rodrigo, atualize a `main` deste repositório no GitHub. Registre o resultado na documentação existente e versione o código, as telas, as imagens e os demais arquivos do projeto incluídos na aprovação. Se houver trabalho local em andamento, publique por uma worktree separada.

## Compilar o protótipo

Com Go 1.24 ou superior e Python 3 instalados, execute a partir da raiz do repositório.

```sh
(cd leitor && go test ./...)
sh leitor/empacotar.sh /tmp/flipkin-reader-pacote
```

Sem `FLIPKIN_DEVICE_API`, o pacote sai em modo `local` (`leitor.modo`). Para distribuir com sincronização (`--modo integrado`), defina `FLIPKIN_DEVICE_API` com a URL HTTPS completa do ambiente e `FLIPKIN_READER_VERSION` com a versão numérica do Reader antes de empacotar (`--modo local|integrado` ou `FLIPKIN_PACKAGE_MODE` também podem ser informados explicitamente, e conflitos com `FLIPKIN_DEVICE_API` são recusados). Na ausência da versão explícita, o script procura a tag numérica mais recente alcançável, com prefixo `v`. O servidor pode pedir atualização por HTTP 426. Nessa situação, o Reader mantém a fila e permite continuar a leitura.

O pacote contém o executável ARM, o EPUB de prova e os arquivos da extensão KUAL `flipkin-reader`. A subpasta `flipkin-tela` do pacote contém as artes e os scripts de boot. Copie os dois conjuntos para as pastas correspondentes em `extensions/`, preservando livros, posições, backups e marcadores. Instalações novas usam `flipkin-tela/reader/`. Ao atualizar, mantenha também a pasta `flipkin-tela/wing/` se existir. O instalador usa os marcadores dessa pasta para localizar as cópias de segurança anteriores. Em aparelhos que ainda exibem o menu antigo, arquive no computador `extensions/flipkin-tela/config.xml` e `extensions/flipkin-tela/menu.json` antes de retirar esses dois arquivos do volume. A extensão `flipkin-reader` mantém seu próprio `config.xml` e concentra as ações em **FlipKin Reader**.

Após ejetar e retirar o cabo, escolha **Abrir FlipKin Reader** no menu principal do KUAL para iniciar a leitura. Para aplicar as artes de boot, abra **Manutenção do FlipKin Reader → Atualizar telas de reinício** no KUAL, com o Oasis em retrato. O instalador confere os arquivos de firmware reconhecidos e guarda cópias de recuperação antes de aplicar as artes no firmware 5.16.2.1.1.

Para atualizar só o executável da extensão já instalada, conecte o Kindle por USB e rode (para pacotes de bancada em modo `local`, acrescente `--aceitar-local`):

```sh
python3 leitor/instalar_usb.py /tmp/flipkin-reader-pacote /Volumes/Kindle
```

O instalador confere `leitor.modo` e o checksum SHA-256 do pacote (recusando pacotes em modo `local` sem `--aceitar-local`), guarda o executável anterior como `leitor.backup-<checksum>` e confere o novo arquivo. Livros, posições, pareamento e telas de boot permanecem no lugar. Ejete a unidade e reinicie o aparelho para carregar a nova versão. Para voltar, copie o backup informado sobre `extensions/flipkin-reader/leitor` com o Kindle montado. Se o computador desligar durante a cópia e a trava persistir, remova a pasta vazia `.atualizacao-leitor` da extensão antes de repetir, com o instalador anterior encerrado.

Para adicionar livros à Biblioteca do FlipKin Reader, copie os EPUBs sem DRM e os arquivos de texto puro para a pasta `FlipKin/livros/`, na raiz do aparelho, enquanto ele estiver conectado por USB. Crie a pasta se ela ainda não existir. Na primeira abertura, o FlipKin Reader copia para essa pasta os livros que estavam em `extensions/flipkin-reader/livros/` e confere cada cópia. Depois disso, a pasta antiga deixa de ser lida. Os arquivos antigos não são apagados. O Reader lê arquivos `.txt` em UTF-8 ou UTF-16 de até 8 MB, com parágrafos separados por linha em branco; linhas seguidas sem linha em branco viram um único parágrafo.

## Na leitura

Durante a leitura, um toque na faixa superior abre os controles. Em **Ir para** você salta para página ou porcentagem, abre o sumário, as dobras e as notas do capítulo. Os botões **Notas de rodapé e imagens** mostram as notas do trecho em EPUB e as figuras com legenda, sem sair do livro. **Lembrete** guarda um recado curto que aparece na próxima vez em que o livro abrir, inclusive ao voltar pela busca ou ao ligar o aparelho. **Caderno** reúne suas notas de leitura do livro; **Vocabulário** guarda as palavras consultadas no dicionário, tudo somente no aparelho.

Na Biblioteca, a lupa pesquisa também o conteúdo dos livros: o resultado abre direto no trecho encontrado. Em **O que ler agora?** o Reader sugere continuar o livro em andamento, uma leitura curta ou uma redescoberta da estante, e o cartão **Meu ano** mostra dias de leitura e livros concluídos — registro local que só começa quando você ativa. Os perfis de tipografia guardam combinações de fonte, tamanho e entrelinha para trocar de leitura sem refazer os ajustes.

A contagem no painel da Biblioteca usa a mesma fonte, tamanho, margem e entrelinha da tela de leitura. Se esses ajustes mudarem, o FlipKin Reader recalcula o total ao selecionar o livro. A posição salva continua ligada a um trecho do texto, e o total de uma edição impressa continua separado.

Para inspecionar os dados que o FlipKin Reader consegue ler de um EPUB, execute este comando a partir da raiz do repositório.

```sh
(cd leitor && go run . -epub-info -epub /caminho/livro.epub -data /caminho/posicoes)
```

A saída JSON inclui título, formato, total de páginas no FlipKin Reader e `sha256_arquivo`, o SHA-256 dos bytes do EPUB em hexadecimal. Autor e ISBN aparecem quando disponíveis. Com uma posição salva válida, `progresso_local_bp` mostra a porcentagem do texto em centésimos de ponto percentual, calculada no ponto exato da âncora. Esse progresso independe da paginação. O comando lê as posições locais sem gravá-las nem enviar dados. O SHA-256 do arquivo serve para a prova de identificação da [ficha privada](https://github.com/rodrigo-fontes/flipkin/issues/1673). A chave usada para retomar a leitura continua derivada do conteúdo legível. A integração HTTPS deriva a `chave_livro` com HMAC-SHA256 sobre os 32 caracteres hexadecimais minúsculos da impressão parcial. A chave do HMAC são os 32 bytes do segredo da conta, decodificados do hexadecimal.

O objeto `paginacao_epub` informa o total estimado pelo texto e os dados editoriais disponíveis no arquivo. O ISBN da fonte da paginação pode ser diferente do ISBN do e-book. As marcações editoriais contam os destinos únicos da lista de páginas e servem como indício para identificar a edição. [EPUB Accessibility Techniques 1.1](https://www.w3.org/TR/epub-a11y-tech-11/#pageSource)

Acrescente `-pos-bp 4231` para conferir uma posição do app de 42,31% do texto. O argumento aceita inteiros de 0 a 10000. O FlipKin Reader localiza um ponto válido no texto e informa `progresso_alvo_bp`, `pagina_alvo_wing` (contando a partir de 1) e `acao_progresso`. Quando a posição cai entre caracteres, a prévia pode indicar um progresso ligeiramente anterior ao solicitado. O valor 10000 aponta para o último caractere legível. Os campos de alvo descrevem a posição proposta, mesmo quando a ação mantém a leitura local.

- `avancar_para_remoto` indica que o ponto do texto que o FlipKin Reader consegue abrir está mais adiante. Um EPUB sem posição salva começa em 0.
- `manter_local` indica que o ponto calculado é igual ou anterior ao salvo. Uma segunda consulta com 10000 também mantém a posição quando a leitura já chegou ao último caractere.
- `aguardar_confirmacao` simula a pendência com `-confirmacao-pendente` e dá prioridade à confirmação no app.
- `verificar_posicao_local` indica que o FlipKin Reader encontrou uma posição que não conseguiu ler ou localizar no texto.

A prévia consulta os arquivos locais e preserva a posição salva.

Use `-epub-info -requisicao-progresso -epub /caminho/livro.epub` para obter o corpo de teste da requisição, com a chave do EPUB em `chaves`. Esse modo imprime apenas o JSON da requisição. Acrescente `-consulta-md5p` para simular a impressão parcial do KOReader.

Para testar uma resposta completa da consulta do app, use `-epub-info -consulta-progresso resposta.json` com o EPUB correspondente. No JSON de teste, use `sha256:` seguido do valor de `sha256_arquivo` do EPUB no campo `chave_livro`. Essa chave vincula a resposta de teste ao arquivo analisado.

```json
{
  "ok": true,
  "dados": {
    "livros": [
      {
        "chave_livro": "sha256:<valor de sha256_arquivo>",
        "conhecido": true,
        "pos_bp": 4231,
        "confirmacao_pendente": false
      }
    ]
  }
}
```

A prévia seleciona a entrada correspondente. Se ela vier com `conhecido: false`, a ação é `livro_desconhecido` e o JSON fica sem página alvo. Uma chave ausente, uma chave duplicada ou uma resposta inválida retorna erro. A prévia aceita `pos_bp`, usado no protocolo, e `posicao_bp`, usado na issue da consulta. Se os dois campos vierem juntos, os valores devem coincidir. [Protocolo da consulta](docs/protocolo-comunicacao.md#27-puxar-do-app-post-progressoconsulta) · [Issue #1676](https://github.com/rodrigo-fontes/flipkin/issues/1676)

O diagnóstico também informa `chave_koreader_md5p`, que corresponde ao MD5 parcial guardado na fila local do plugin. Para inspecionar um JSON construído com essa chave, use `-consulta-md5p` junto de `-consulta-progresso`. Como o MD5 parcial lê apenas amostras do arquivo, duas versões podem compartilhar a chave. A opção serve à prova local de compatibilidade. A consulta simulada usa SHA-256 por padrão. [Cálculo no KOReader](https://github.com/koreader/koreader/blob/master/frontend/util.lua#L1017-L1043) · [Semântica dos deslocamentos no Lua BitOp](https://bitop.luajit.org/api.html#bit_lshift)

Use `-epub-info -lote-progresso contexto.json -epub /caminho/livro.epub -data /caminho/posicoes` para montar um lote de teste com um registro de progresso. Use valores fictícios de aparelho, sequência e data no contexto.

```json
{"aparelho_id":"K7MQ3TW4XA","seq":120,"criado_em":"2026-12-12T14:20:00Z"}
```

O lote usa o progresso da âncora salva e a chave experimental SHA-256. A mesma posição com o mesmo contexto gera o mesmo JSON, inclusive os IDs. O comando só imprime o lote. A sequência e o horário vêm do contexto de teste. [Protocolo do lote](docs/protocolo-comunicacao.md#25-envio-em-lote-post-lote)

Use `-conferir-lote lote.json -resposta-lote resposta.json` para conferir uma resposta de teste contra o JSON gerado originalmente. O resultado mostra a ação prevista para cada registro, na ordem do lote. Os arquivos do lote, da resposta e da fila são preservados.

- `confirmar` para `aplicado`, `confirmado` ou `ja_aplicado`.
- `descartar_rejeitado` para os motivos definitivos previstos no protocolo.
- `manter_na_fila` para itens retidos, respostas ausentes, motivos desconhecidos em rejeições e erros do lote. `livro_sem_ficha` fica na fila.

Uma resposta de sucesso com ID repetido ou alheio ao lote retorna erro. A conferência aceita `aplicado` do protocolo e `confirmado` da issue. [Protocolo do lote](docs/protocolo-comunicacao.md#25-envio-em-lote-post-lote) · [Issue #1672](https://github.com/rodrigo-fontes/flipkin/issues/1672)

Acrescente `-prever-reenvio` à conferência para obter o JSON do lote que restaria para uma próxima sessão. Os registros mantêm seus campos, IDs e ordem. O `lote_id` é calculado pela sequência do primeiro pendente. Quando todos têm um resultado definitivo, a saída é `{"registros":[]}`. A prévia trabalha sobre o lote informado e preserva a fila local.

### Fila offline de teste

Escolha um arquivo separado das posições e um identificador de conta fictício constante. Para acrescentar, reabrir e confirmar registros, use o executável compilado no macOS ou Linux.

```sh
leitor -fila-offline /tmp/reader-teste/fila.json -conta-fila teste -adicionar-lote lote.json
leitor -fila-offline /tmp/reader-teste/fila.json -conta-fila teste
leitor -fila-offline /tmp/reader-teste/fila.json -conta-fila teste -conferir-lote lote.json -resposta-lote resposta.json
```

Cada comando devolve o próximo lote pendente. Guarde o JSON exato que será conferido com a resposta. Importar o mesmo registro pendente é idempotente. O FlipKin Reader verifica a conta, o aparelho e o conteúdo original de cada registro antes de aplicar uma confirmação. Um retorno parcial preserva itens sem confirmação e itens acrescentados após separar o lote. A fila de teste grava o estado de forma atômica e mantém o maior número de sequência mesmo após remover registros confirmados.

Para experimentar a captura durante a leitura, inicie o FlipKin Reader com `-capturar-progresso -fila-offline /tmp/reader-teste/fila.json -conta-fila teste -aparelho-fila K7MQ3TW4XA` e os argumentos habituais da leitura. Em uma prévia, use também `-preview /tmp/reader-teste/pagina.png`. Voltar à Biblioteca, entrar em descanso ou encerrar a leitura registra somente um progresso diferente da última captura do EPUB. A sequência é reservada na mesma gravação atômica do registro. A captura é opcional e opera offline com a fila selecionada.

Para repetir as provas de consulta e lote pela linha de comando, execute `python3 leitor/teste/validar_consulta.py /caminho/leitor` com um executável do FlipKin Reader compilado para a máquina local. A prova cria os EPUBs e as posições em um diretório temporário. Acrescente `--lua lua` para passar o lote que o FlipKin Reader gerou à prova de recuperação da fila do plugin.

### Botão Sincronizar em teste local

Inicie `python3 leitor/teste/servidor_progresso.py` no Mac e acrescente `-servidor-teste http://127.0.0.1:8765`, `-library /caminho/livros` e as opções de captura ao iniciar o FlipKin Reader. Em **Ajustes → Conta FlipKin → Sincronizar biblioteca**, o FlipKin Reader envia um lote de progresso, confere a resposta e atualiza a fila de teste. Se a resposta falhar, o registro fica disponível para outra tentativa com o mesmo ID.

No simulador, `settings` abre os Ajustes e `sync` aciona o botão. Para repetir a prova completa, passe `--http` ao script `leitor/teste/validar_consulta.py`. Esse teste derruba a primeira resposta depois de aceitar o lote e verifica se o FlipKin Reader usa o mesmo ID na tentativa seguinte.

### Integração HTTPS em ambiente de teste

Use a URL completa da função de teste, até `/functions/v1/aparelho/v1`. Guarde o estado de pareamento em uma pasta privada e persistente do aparelho. O arquivo contém as credenciais.

```sh
leitor -api-aparelho "$FLIPKIN_READER_API_TESTE" -estado-pareamento /caminho/privado/estado.json
```

Digite o código no app de teste e pressione Enter no terminal para solicitar a troca. Abra a Biblioteca com a mesma URL e o mesmo arquivo de estado.

```sh
leitor -api-aparelho "$FLIPKIN_READER_API_TESTE" -estado-pareamento /caminho/privado/estado.json -library /caminho/dos/epubs
```

O FlipKin Reader guarda a posição e a impressão parcial na fila do aparelho, inclusive antes de parear. Na Biblioteca, a fila padrão fica em `<data>/integracao/`. Use a mesma opção `-data` ao parear para aproveitar essa fila, ou configure `-estado-pareamento` nas duas chamadas para usar outra pasta. Em **Ajustes → Conta FlipKin → Sincronizar biblioteca**, o FlipKin Reader verifica a credencial, associa a fila à conta, deriva cada `chave_livro`, solicita as fichas dos EPUBs encontrados na Biblioteca e envia o lote. Falhas preservam os itens sem confirmação e a próxima tentativa usa os mesmos IDs. Se o aparelho for pareado a outra conta, os registros pendentes continuam associados à conta anterior.

Ao abrir pelo KUAL ou pela entrada automática, o FlipKin Reader usa o endereço HTTPS definido na compilação. O pareamento, a fila e o cache do vínculo ficam em `/var/local/flipkin-wing/integracao/`. Na primeira abertura após atualizar, o FlipKin Reader compara a cópia interna com os arquivos anteriores antes de remover os originais do USB. Se a migração falhar, a leitura continua disponível, com a integração pausada até a próxima tentativa. A remoção do arquivo antigo não revoga credenciais que já tenham sido copiadas.

Para desparear, abra **Ajustes → Conta FlipKin**, toque em **Desparear** e confirme. Seus livros, a posição de leitura e os envios pendentes ficam no Reader. Para retomar a sincronização, pareie com a mesma conta.

- **Com Wi-Fi**, o Reader apaga a credencial local quando o servidor confirma a revogação ou informa que a credencial já é inválida. Se o pedido falhar, o pareamento é mantido para você tentar de novo.
- **Sem Wi-Fi**, a confirmação remove o pareamento apenas do Reader. **Revogue também o acesso do aparelho no app FlipKin.**

Em **Ajustes → Sobre o aparelho → Exportar log**, o Reader grava os eventos técnicos da execução atual em `extensions/flipkin-reader/diagnostico-reader.txt`. O registro recomeça ao atingir 200 KB. O arquivo fica disponível por USB.

O KUAL permite sessões de leitura sem prazo fixo. Se o processo deixar de atualizar seu sinal de atividade por cerca de dez minutos de amostragem, o lançador encerra o leitor e tenta devolver a tela à interface nativa.

Cada sincronização envia também o resumo dos EPUBs presentes na Biblioteca. O FlipKin Reader ordena os vínculos pela chave do livro e calcula o SHA-256 sobre os metadados e o estado, sem a data da sincronização. A lista completa vai apenas quando o servidor pede e pode ser vazia. O FlipKin Reader usa o título do EPUB e mantém nomes e caminhos dos arquivos no aparelho. O envio de vínculos funciona mesmo com a fila de progresso vazia e fica fora da cota diária.

Quando o servidor devolve `429 cota_diaria` ou retém parte do lote por cota, o FlipKin Reader preserva os itens pendentes e continua enviando os vínculos. O aviso usa o tempo de espera ou a próxima virada informados pela API. Enquanto o FlipKin Reader está aberto, novas tentativas respeitam essa espera. O servidor também pode avisar quando a cota está perto do limite.

## Índice

- [Código do leitor independente](leitor/)
- [Prévia da Biblioteca](assets/previas/biblioteca-reader.png)
- [Assinatura Editorial do FlipKin Reader](assets/marca/flipkin-reader-horizontal.svg) e [prévias aprovadas](assets/previas/)

- [Escopo](docs/escopo.md): o que o produto faz e o que não faz
- [Parecer do advogado](docs/parecer-advogado.md): perguntas ao advogado, decisões do Rodrigo e o que o parecer humano cobre
- [Decisões e pendências](docs/perguntas-abertas.md): o que o Rodrigo decidiu e o que falta
- [Riscos](docs/riscos.md): jailbreak, distribuição, marca, dados e custo
- Arte: [assets/](assets/README.md) · Plugin: [plugin/](plugin/README.md)
- [Projeto](docs/projeto.md): integração, features, interface e pendências
- [Telas e features](docs/telas-e-features.md): telas da fase 1, pareamento, ajustes e features
- [Decisões sobre a API](docs/decisoes-api.md): API de integração (R1 do produto) separada da API paga (R4)
- [Regras de sincronização](docs/regras-de-sincronizacao.md)
- [Arquitetura](docs/arquitetura.md): leitor independente, experiência FlipKin, prova no Oasis 9 e referência do plugin
- [Protocolo de comunicação](docs/protocolo-comunicacao.md)
- [Estrutura de dados local](docs/estrutura-dados-local.md)
- [Framework de código](docs/framework-codigo.md)
- [Pedidos ao FlipKin](docs/pedidos-ao-flipkin.md): canal entre o gerente do eReader e o do FlipKin, com os pedidos de mudança no app
- [Roadmap da fase 1](docs/roadmap.md)
- [Referências](docs/referencias.md): projetos estudados, com licenças e pontos para o `advogado`

## Regras herdadas do FlipKin

Valem aqui também, salvo decisão em contrário do Rodrigo:

- Português com o Rodrigo; textos do produto em pt, en e es.
- E-mails usam o molde da marca FlipKin.
- Telegram é opcional; nenhum caminho pode exigir o bot.
- Nunca senha, token ou e-mail do Rodrigo em arquivo, commit ou comentário.
- Propostas são mostradas ao Rodrigo por inteiro no chat antes de virar Issue ou documento.
