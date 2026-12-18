# Telas do FlipKin Reader

A interface é renderizada pelo leitor em Go para a tela e-ink do Oasis. Os estados abaixo descrevem o código do protótipo. O desenho aprovado e as provas em e-ink são acompanhados por etapa na revisão de UX.

| Tela | O que faz |
| --- | --- |
| Início e Biblioteca | Oferecem retomada da última leitura e navegação pelos EPUBs locais. A busca aceita título ou autor. |
| Biblioteca vazia | Orienta a copiar EPUBs por USB para `extensions/flipkin-reader/livros/`. |
| Leitura | Mostra o texto, a posição no livro e a paginação local. Aceita toque e botões físicos de página e permite ir a uma página ou porcentagem. |
| Controles rápidos e Ajustes | Reúnem controles de tela, texto, rede e sincronização disponíveis no dispositivo. |
| Pareamento | Exibe um código de oito caracteres para usar em **Parear FlipKin Reader (eReader)**, nos Ajustes do FlipKin. |
| Conta FlipKin | Mostra os dados de conta e sincronização disponíveis e oferece a opção de desparear. |
| Descanso | Mostra a arte de descanso. As informações disponíveis do pet e da leitura determinam a variante. |
| USB e abertura | Fazem parte do fluxo de inicialização e transferência do aparelho. A aparência depende da etapa instalada e da orientação. |

## Biblioteca e progresso

O app permite vincular individualmente ou em lote os arquivos que já estão no Reader. O arquivo entra no aparelho exclusivamente por USB. O Reader conserva sua posição offline e sincroniza o progresso pela rede quando está pareado.

## Cobertura

O leitor em Go tem progresso local e sincronização de posição. Notas, grifos e sessões de leitura presentes no protocolo ou no plugin de referência ainda não são recursos do Reader. Os estados de teste do hardware constam da revisão de UX.

## Dados locais e hardware

A indicação **No roteiro** vem do arquivo local `livros.json` guardado com as posições. O Reader procura a chave do livro e usa os nomes em `roteiros` ou, para registros antigos, em `roteiro_nome`. Sem esses dados, a indicação fica ausente. A tela não consulta o roteiro online.

O protótipo usa a tela e-ink de 1264 × 1680 px do Oasis. Ajustes que dependem de capacidades do hardware só podem ser oferecidos quando o dispositivo os reporta e a operação é validada. O brilho frontal e o brilho automático seguem o que o dispositivo expõe. O Reader não oferece controle de temperatura de cor ou reprodução de áudio nos menus ativos.
