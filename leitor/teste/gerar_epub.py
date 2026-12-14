"""Gera o EPUB sem DRM da prova offline."""
from argparse import ArgumentParser
from html import escape
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

TITLE = "O mapa das marés"
CHAPTERS = (
    ("O degrau que faltava", (
        "A maré escondeu o degrau vermelho antes das seis. Inês anotou a hora no verso de uma conta de luz. O avô dizia que o melhor relógio da vila era uma pedra que passava metade do dia debaixo d’água.",
        "Quando voltou da escola, encontrou a janela da oficina aberta. Na bancada havia um pote com três parafusos, uma caneca sem asa e um mapa dobrado no tamanho de uma carta.",
        "O papel tinha as bordas gastas. Inês reconheceu a curva da praia, a figueira e a casa do faroleiro. Mais abaixo, onde sempre desenhava água, alguém traçara uma escada.",
        "Levou o mapa até a cozinha. Sua mãe preparava café e demorou a responder. Depois de limpar as mãos no avental, disse que ali, muito antes da estrada, as pessoas desembarcavam os sacos de sal.",
        "A escada não aparecia todos os dias. Era preciso esperar uma maré baixa de verdade. A mãe prendeu o papel com a caneca e mostrou a hora da lua no almanaque.",
        "Inês passou a tarde na ponta da praia. Do alto do muro, só conseguiu ver uma mancha vermelha entre duas ondas. A cada vez que julgava ver o segundo degrau, a água voltava para cobri-lo.",
        "Antes de voltar para casa, pôs uma concha branca na junção de duas pedras. Queria encontrar o mesmo ponto de manhã, quando a praia estivesse vazia e ninguém viesse perguntar o que ela estava contando.",
        "A primeira maré terminou com uma chave de cobre no bolso de Inês. Ela a encontrara dentro da caneca, embrulhada num pedaço de jornal com o sobrenome do avô.",
    )),
    ("A passagem", (
        "Quando chegou à praia, Inês encontrou a escada inteira fora d’água. Na véspera, só o degrau mais alto aparecia entre as ondas.",
        "O avô lhe ensinara a contar os degraus antes de descer. Havia sete no desenho dele. Inês contou oito, tornou a contar, depois limpou com a manga a areia que cobria o último.",
        "Ali estava a marca do mapa, riscada na pedra: um círculo cortado por uma linha. Ela sempre pensara que fosse o sol. Agora, de perto, viu que a linha se prolongava até a parede, onde começava uma fenda.",
        "Do outro lado vinha um ruído de água, regular como o de alguém enchendo um balde.",
        "Inês dobrou o mapa e passou de lado pela abertura.",
        "Havia espaço para ficar de pé. Quando seus olhos se acostumaram com a sombra, viu um banco de madeira e, bem acima dele, um risco branco que marcava a altura da água no inverno.",
        "Junto ao banco, uma caixa de lata descansava sobre dois tijolos. A chave de cobre entrou sem resistência. Dentro havia um caderno, uma vela e uma fotografia da praia tirada do mar.",
        "Na primeira página do caderno, o avô escrevera os horários em que era seguro descer. Na última, deixara uma folha solta para quem quisesse acrescentar o que encontrasse.",
        "Inês desenhou o oitavo degrau antes de fechar o caderno. Lá fora, o sol já alcançava a concha branca. Ela subiu a escada ouvindo a água tomar de volta o primeiro degrau.",
    )),
)


def xhtml(title, body):
    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<html xmlns="http://www.w3.org/1999/xhtml" '
        'xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="pt-BR">'
        f"<head><title>{escape(title)}</title></head><body>{body}</body></html>"
    )


def create_epub(filename):
    container = '''<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="livro/pacote.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>'''
    manifest = []
    spine = []
    toc = []
    entries = {}
    for index, (title, paragraphs) in enumerate(CHAPTERS, 1):
        key = f"capitulo-{index}"
        path = f"{key}.xhtml"
        manifest.append(f'<item id="{key}" href="{path}" media-type="application/xhtml+xml"/>')
        spine.append(f'<itemref idref="{key}"/>')
        toc.append(f'<li><a href="{path}">{escape(title)}</a></li>')
        body = f"<h1>{escape(title)}</h1>" + "".join(f"<p>{escape(p)}</p>" for p in paragraphs)
        entries[f"livro/{path}"] = xhtml(title, body)
    nav = '<nav epub:type="toc"><h1>Sumário</h1><ol>' + "".join(toc) + "</ol></nav>"
    package = f'''<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id" xml:lang="pt-BR">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
  <dc:identifier id="id">urn:uuid:a5e545d4-4ab9-44ae-861a-cf0b1166e2fd</dc:identifier>
  <dc:title>{escape(TITLE)}</dc:title><dc:language>pt-BR</dc:language>
  <meta property="dcterms:modified">2026-12-13T00:00:00Z</meta>
</metadata>
<manifest><item id="nav" href="sumario.xhtml" properties="nav" media-type="application/xhtml+xml"/>{"".join(manifest)}</manifest>
<spine>{"".join(spine)}</spine>
</package>'''
    with ZipFile(filename, "w") as archive:
        archive.writestr(ZipInfo("mimetype"), "application/epub+zip")
        for path, content in {
            "META-INF/container.xml": container,
            "livro/pacote.opf": package,
            "livro/sumario.xhtml": xhtml("Sumário", nav),
            **entries,
        }.items():
            archive.writestr(ZipInfo(path), content, ZIP_DEFLATED)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    create_epub(parser.parse_args().output)
