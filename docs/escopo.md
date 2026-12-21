# Escopo do FlipKin Reader

O FlipKin Reader é um eReader com interface própria e leitor em Go. O Oasis com firmware adaptado é o hardware do protótipo pessoal. O app FlipKin gerencia a conta e a Biblioteca online.

## O que o Reader faz

- Importa EPUBs sem DRM por USB. Copie os arquivos para `extensions/flipkin-reader/livros/` e ejete o volume antes de retirar o cabo.
- Abre livros da Biblioteca local, guarda a posição offline e retoma a leitura no trecho salvo. A paginação exibida segue os ajustes de texto do Reader.
- Pareia com o app FlipKin por código de oito caracteres. Com Wi-Fi, envia progresso e a lista de arquivos para o app e pode receber progresso de uma leitura vinculada.
- Consulta o estado do pet quando o aparelho está pareado. A arte de descanso depende das informações disponíveis.

## Limites do protótipo

- USB é o único caminho para importar arquivos. O vínculo no app associa um EPUB que já está no Reader a uma ficha da Biblioteca do FlipKin.
- O Reader guarda grifos por livro e registra sessões de leitura no aparelho. A sincronização de grifos e sessões e a criação de notas ficam fora da cobertura atual do leitor em Go.
- O protótipo é pessoal. Para distribuição do aparelho ou firmware modificado, consulte o registro em [Parecer e decisões](parecer-advogado.md).
