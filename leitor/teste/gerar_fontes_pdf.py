"""Regenera as fontes internas do PDF. Execute no diretório leitor com fonttools 4.69.1."""

from pathlib import Path
from subprocess import check_output

from fontTools import subset
from fontTools.ttLib import TTFont

source = Path("recursos/fontes")
output = source / "pdf"
output.mkdir(exist_ok=True)
image = check_output(["go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/image"], text=True).strip()
go_fonts = Path(image) / "font/gofont/ttfs"
Path("licencas/go-mono.txt").write_bytes((go_fonts / "README").read_bytes())


def generate(path, kind, style):
    font = TTFont(path, recalcTimestamp=False)
    # O renderizador usa contornos simples, sem layout OpenType.
    options = subset.Options()
    options.name_IDs = list(range(15))
    options.layout_features = []
    options.hinting = False
    subsets = subset.Subsetter(options)
    subsets.populate(unicodes=[c for c in font.getBestCmap()
                               if c <= 0x052F or 0x1E00 <= c <= 0x26FF or 0xFB00 <= c <= 0xFB06])
    subsets.subset(font)
    family = f"FlipKin PDF {kind}"
    if kind == "Serif":
        # pdf-viewer usa a classe IBM, ausente na original. Nome próprio
        # para a variante, sem utilizar os nomes reservados pela OFL.
        font["OS/2"].sFamilyClass = 0x0100
    # Em pdf-viewer v0.3.2 a classe monoespaçada de uma fonte local só é
    # reconhecida pelo nome de família PDF. Alias interno, sem instalação.
    names = {
        1: "Courier" if kind == "Mono" else family,
        2: style,
        3: f"{family} {style} 1.0",
        4: f"{family} {style}",
        6: f"FlipKinPDF{kind}-{style.replace(' ', '')}",
    }
    for record in font["name"].names:
        if record.nameID in names:
            record.string = names[record.nameID].encode(record.getEncoding())
    font.save(output / f"{kind.lower()}-{style.replace(' ', '').lower()}.ttf")


for style in ["Regular", "Bold", "Italic", "Bold Italic"]:
    key = style.replace(" ", "").lower()
    suffix = "" if style == "Regular" else "-" + style.replace(" ", "-")
    generate(source / f"charis-{key}.ttf", "Serif", style)
    generate(go_fonts / f"Go-Mono{suffix}.ttf", "Mono", style)
