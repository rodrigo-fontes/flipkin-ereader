# FlipKin Reader

O FlipKin Reader é o eReader do FlipKin. O protótipo roda um leitor em Go no Oasis com interface, Biblioteca local e posições de leitura próprias. O FlipKin é o app e a conta.

## Glossário

| Termo | Uso |
| --- | --- |
| FlipKin Reader | Nome do eReader em todos os idiomas. |
| FlipKin | Nome do app e da conta. |
| Parear / Pair / Emparejar | Associar o Reader à conta. |
| Conectar | Estabelecer conexão Wi-Fi ou USB. |
| Ajustes | Tela de preferências e acesso à conta. |
| Biblioteca | Livros do Reader ou do app, conforme a tela. |
| Vínculo de livro | Associação de um arquivo local a uma edição da Biblioteca do app. Em espanhol, Vincular libro. |

Os identificadores internos existentes, incluindo o cabeçalho `X-FK-Cliente: wing`, fazem parte do contrato de integração.

## Leitura e integração

O Reader importa EPUBs por USB e funciona offline. A paginação exibida é local e a posição acompanha o texto mesmo após mudar fonte, tamanho ou entrelinha. O pareamento e o vínculo de livros são etapas diferentes. O pareamento liga o aparelho à conta, enquanto o vínculo associa um arquivo que já está no aparelho a uma edição do app.

O repositório também contém o plugin Lua para KOReader como referência de implementação e de testes de compatibilidade. Os recursos dessa referência não devem ser atribuídos ao leitor em Go. Consulte [Escopo](escopo.md), [Telas do leitor](telas-e-features.md) e [Protocolo de comunicação](protocolo-comunicacao.md).

## Instalação e uso

O KUAL é usado para iniciar e manter o protótipo no Oasis. Para instalar o leitor, siga a seção de compilação no [README](../README.md). Preserve os livros, as posições e os backups existentes a cada atualização. Os nomes técnicos do hardware e do KOReader ficam na documentação de engenharia.
