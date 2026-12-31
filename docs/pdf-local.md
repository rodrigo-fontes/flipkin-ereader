# PDF local no Reader

Abra um PDF pela Biblioteca e use os botões físicos ou **Anterior** e **Próximo** para virar a página. O Reader salva a página no aparelho. A posição corresponde ao conteúdo do arquivo, portanto renomeá-lo preserva a retomada. O PDF fica fora da sincronização e da busca por texto. Em aparelhos que já concluíram a migração da pasta antiga, coloque os novos PDFs diretamente em `FlipKin/livros/`.

Toque em **Ampliar** para preencher a área de leitura. As setas no cabeçalho indicam o eixo dos recortes. Para avançar, toque na metade inferior ou direita da página. Para voltar, toque na metade superior ou esquerda. **Ajustar** exibe a página inteira. Ao voltar para a Biblioteca ou conectar o USB, o Reader fecha o PDF. O repouso não usa a capa do EPUB anterior.

## Limites de leitura

O Reader abre arquivos locais sem senha de até 32 MiB. Cada página é renderizada sob demanda com até 2.048 pixels no lado maior. Uma imagem digitalizada pode exigir que o renderizador decodifique o original inteiro antes de reduzi-lo. O Reader recusa antecipadamente arquivos com imagens acima de 12 milhões de pixels quando identifica largura e altura diretas em dicionários simples de imagem.

A verificação não cobre todas as estruturas de PDF. Dimensões indiretas, objetos compactados ou aninhados e várias imagens na mesma página podem exigir mais memória. Ainda falta medir tempo, memória e contraste no Oasis com esses casos. Para uma digitalização A4, prefira 300 dpi a 600 dpi.

## Fontes de substituição

O Reader usa fontes incorporadas ao PDF quando disponíveis. Nos casos compatíveis, a pasta local `fontes-pdf-v2` fornece Atkinson Hyperlegible Next, FlipKin PDF Serif e FlipKin PDF Mono. O Reader não procura fontes nos diretórios do sistema. Símbolos e alfabetos sem cobertura podem aparecer como quadrados.

As variantes internas de FlipKin PDF Serif derivam de Charis SIL sob a SIL Open Font License 1.1, incluída em `licencas-fontes/charis.txt`. As de FlipKin PDF Mono derivam de Go Mono e mantêm a licença de Bigelow & Holmes em `licencas/go-mono.txt`. O nome de família PDF Courier funciona como apelido interno para a substituição monoespaçada. Os arquivos originais permanecem intactos.

Para regenerar os subconjuntos a partir de `leitor/`, use `python3 teste/gerar_fontes_pdf.py` com FontTools 4.69.1 e o módulo Go `golang.org/x/image` da versão indicada em `go.mod`. O pacote já inclui as variantes geradas.
