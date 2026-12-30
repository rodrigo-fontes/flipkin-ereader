package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEPUBEntidadesEBlocosDeTexto(t *testing.T) {
	for _, test := range []struct {
		name string
		html []string
		want []string
	}{
		{
			name: "entidades e capítulo do EPUB já legível",
			html: []string{
				"<div>Texto fora do fluxo anterior.</div>",
				"<p>Primeira&nbsp;frase &mdash; com pausa.</p><p>Segundo parágrafo.</p>",
			},
			want: []string{"Primeira frase — com pausa.", "Segundo parágrafo."},
		},
		{
			name: "divs aninhadas formam parágrafos independentes",
			html: []string{`<div>Antes<div>Uma <span>frase</span><br/>composta.</div><script>ignorar()</script><div>Outro&nbsp;parágrafo.</div>Depois</div>`},
			want: []string{"Antes", "Uma frase composta.", "Outro parágrafo.", "Depois"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var data bytes.Buffer
			var manifest, spine strings.Builder
			pack := zip.NewWriter(&data)
			add := func(name, payload string) {
				t.Helper()
				file, err := pack.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write([]byte(payload)); err != nil {
					t.Fatal(err)
				}
			}
			for i, body := range test.html {
				fmt.Fprintf(&manifest, `<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
				fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i)
				add(fmt.Sprintf("c%d.xhtml", i), "<html><body>"+body+"</body></html>")
			}
			add("META-INF/container.xml", `<container><rootfiles><rootfile full-path="livro.opf"/></rootfiles></container>`)
			add("livro.opf", "<package><metadata><title>Prova</title></metadata><manifest>"+manifest.String()+"</manifest><spine>"+spine.String()+"</spine></package>")
			if err := pack.Close(); err != nil {
				t.Fatal(err)
			}
			archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
			if err != nil {
				t.Fatal(err)
			}
			volume, err := readBook(archive)
			if err != nil {
				t.Fatal(err)
			}
			if len(volume.chapters) != 1 || !slices.Equal(volume.chapters[0].paragraphs, test.want) {
				t.Fatalf("capítulos=%+v; parágrafos esperados=%q", volume.chapters, test.want)
			}
		})
	}
}

func TestContagemDaEstanteSegueOTamanhoDoTexto(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prova.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", path).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(path)
	if err != nil {
		t.Fatal(err)
	}
	normal := paginate(volume, style)
	at := normal[1].start
	if err := storeAnchor(filepath.Join(dir, volume.key+".json"), at); err != nil {
		t.Fatal(err)
	}
	library := &shelf{dir: dir, data: dir}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	entry := &library.books[0]
	library.loadSelectedProgress(entry, style, style.book, defaultReadingOptions)
	if entry.pages != len(normal) || entry.savedPage != 1 {
		t.Fatalf("páginas ou posição padrão incorretas: %d/%d", entry.savedPage, entry.pages)
	}

	large := defaultReadingOptions
	large.Size, large.Margins = 84, 2
	face, _, cleanup, err := large.openFace(style)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	reading := paginateWithOptions(volume, style, face, large)
	pageMap := buildPageMap(volume, style, face, large, false)
	library.loadSelectedProgress(entry, style, face, large)
	if len(reading) == len(normal) || len(pageMap) != len(reading) ||
		entry.pages != len(reading) || entry.savedPage != findPage(reading, volume.chapters, at) {
		t.Fatalf("estante=%d, mapa=%d, leitura=%d, posição=%d", entry.pages, len(pageMap), len(reading), entry.savedPage)
	}
	for i, page := range pageMap {
		if len(page.lines) != 0 || page.start != reading[i].start || page.progress != reading[i].progress {
			t.Fatalf("mapa da página %d diverge do leitor", i+1)
		}
	}
}

func TestEPUBComXHTMLEHTML5NoMesmoSpineAbre(t *testing.T) {
	var data bytes.Buffer
	pack := zip.NewWriter(&data)
	add := func(name, payload string) {
		t.Helper()
		file, err := pack.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(payload)); err != nil {
			t.Fatal(err)
		}
	}
	add("c0.xhtml", "<html><body><p>Capítulo XHTML.</p></body></html>")
	add("h.html", `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body><p>um<br>dois</p></body></html>`)
	add("META-INF/container.xml", `<container><rootfiles><rootfile full-path="livro.opf"/></rootfiles></container>`)
	add("livro.opf", `<package><metadata><title>Prova</title></metadata><manifest>`+
		`<item id="c0" href="c0.xhtml" media-type="application/xhtml+xml"/>`+
		`<item id="h" href="h.html" media-type="text/html"/></manifest>`+
		`<spine><itemref idref="c0"/><itemref idref="h"/></spine></package>`)
	if err := pack.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	volume, err := readBook(archive)
	if err != nil {
		t.Fatalf("readBook: %v", err)
	}
	if len(volume.chapters) != 2 {
		t.Fatalf("capítulos=%d, esperado 2 (%+v)", len(volume.chapters), volume.chapters)
	}
	if !slices.Equal(volume.chapters[0].paragraphs, []string{"Capítulo XHTML."}) ||
		!slices.Equal(volume.chapters[1].paragraphs, []string{"um dois"}) {
		t.Fatalf("parágrafos=%q e %q", volume.chapters[0].paragraphs, volume.chapters[1].paragraphs)
	}
}

func TestEPUBSpineComTiposNaoTextuaisEParametrosNoMediaTypeAbre(t *testing.T) {
	build := func(t *testing.T, manifest, spine string, files map[string]string) *zip.Reader {
		t.Helper()
		var data bytes.Buffer
		pack := zip.NewWriter(&data)
		add := func(name, payload string) {
			t.Helper()
			file, err := pack.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte(payload)); err != nil {
				t.Fatal(err)
			}
		}
		for name, payload := range files {
			add(name, payload)
		}
		add("META-INF/container.xml", `<container><rootfiles><rootfile full-path="livro.opf"/></rootfiles></container>`)
		add("livro.opf", "<package><metadata><title>Prova</title></metadata><manifest>"+manifest+"</manifest><spine>"+spine+"</spine></package>")
		if err := pack.Close(); err != nil {
			t.Fatal(err)
		}
		archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
		if err != nil {
			t.Fatal(err)
		}
		return archive
	}

	for _, test := range []struct {
		name     string
		manifest string
		spine    string
		files    map[string]string
		want     []string
	}{
		{
			name:     "capa SVG no spine é pulada",
			manifest: `<item id="cover" href="cover.svg" media-type="image/svg+xml"/><item id="c0" href="c0.xhtml" media-type="application/xhtml+xml"/>`,
			spine:    `<itemref idref="cover"/><itemref idref="c0"/>`,
			files: map[string]string{
				"cover.svg": `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
				"c0.xhtml":  "<html><body><p>Capítulo.</p></body></html>",
			},
			want: []string{"Capítulo."},
		},
		{
			name:     "charset no media-type é ignorado",
			manifest: `<item id="c0" href="c0.xhtml" media-type="application/xhtml+xml; charset=utf-8"/>`,
			spine:    `<itemref idref="c0"/>`,
			files:    map[string]string{"c0.xhtml": "<html><body><p>Charset.</p></body></html>"},
			want:     []string{"Charset."},
		},
		{
			name:     "media-type em caixa alta e sem espaço no charset",
			manifest: `<item id="c0" href="c0.xhtml" media-type="APPLICATION/XHTML+XML;CHARSET=UTF-8"/>`,
			spine:    `<itemref idref="c0"/>`,
			files:    map[string]string{"c0.xhtml": "<html><body><p>Caixa alta.</p></body></html>"},
			want:     []string{"Caixa alta."},
		},
		{
			name:     "text/html vira capítulo",
			manifest: `<item id="c0" href="c0.html" media-type="text/html"/>`,
			spine:    `<itemref idref="c0"/>`,
			files:    map[string]string{"c0.html": "<html><body><p>HTML.</p></body></html>"},
			want:     []string{"HTML."},
		},
		{
			name:     "text/html com HTML5 comum não derruba o livro",
			manifest: `<item id="c0" href="c0.html" media-type="text/html"/>`,
			spine:    `<itemref idref="c0"/>`,
			files: map[string]string{
				"c0.html": `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body><p>um<br>dois</p></body></html>`,
			},
			want: []string{"um dois"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			volume, err := readBook(build(t, test.manifest, test.spine, test.files))
			if err != nil {
				t.Fatalf("readBook: %v", err)
			}
			if len(volume.chapters) != 1 {
				t.Fatalf("capítulos=%d, esperado 1 (%+v)", len(volume.chapters), volume.chapters)
			}
			if !slices.Equal(volume.chapters[0].paragraphs, test.want) {
				t.Fatalf("parágrafos=%q, esperado %q", volume.chapters[0].paragraphs, test.want)
			}
		})
	}
}
