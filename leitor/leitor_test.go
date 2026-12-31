package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type testDisplay struct {
	renders []bool
	err     error
	inspect func(*image.Gray)
}

func TestQuadroParcialDoBotaoBiblioteca(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	labels := translations["pt"]
	labels.home = labels.library
	for _, pressed := range []bool{false, true} {
		full := blank()
		paintReadingFooter(full, style, labels, "1 / 7 · 0%", pressed, false, false)
		frame := defaultReadingOptions.geometry().footerButtonFrame(style, labels.home, pressed)
		area := frame.Bounds()
		if !readingHomeArea.Inset(8).In(area) || !area.In(readingHomeArea) {
			t.Fatalf("área parcial inesperada: %v", area)
		}
		for y := area.Min.Y; y < area.Max.Y; y++ {
			start, want := frame.PixOffset(area.Min.X, y), full.PixOffset(area.Min.X, y)
			if !bytes.Equal(frame.Pix[start:start+area.Dx()], full.Pix[want:want+area.Dx()]) {
				t.Fatalf("linha %d do botão diverge do quadro completo (pressionado=%t)", y, pressed)
			}
		}
	}
}

func TestRotulosDoRodapeCabemNoBotao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for lang, labels := range translations {
		for _, label := range []string{labels.lighting.back, labels.library, labels.home, labels.sleepReading, labels.exit} {
			area := footerArea
			if label == labels.exit {
				area = exitFooterArea
			}
			if measure(style.ui, label) > area.Inset(8).Dx()-50-8 {
				t.Errorf("%s: rótulo não cabe no rodapé: %q", lang, label)
			}
		}
	}
	long := "Voltar às configurações anteriores da Biblioteca do FlipKin Reader"
	for _, pressed := range []bool{false, true} {
		canvas := blank()
		paintFooterButton(canvas, style, footerArea, long, pressed)
		for x := footerArea.Inset(8).Max.X; x < right; x++ {
			if canvas.GrayAt(x, 1590) != white {
				t.Fatalf("texto ou fundo fora do botão no pixel %d", x)
			}
		}
	}
}

func (d *testDisplay) show(_ context.Context, canvas *image.Gray, full bool) error {
	d.renders = append(d.renders, full)
	if d.inspect != nil {
		d.inspect(canvas)
	}
	return d.err
}

func TestAutomaticMarkerStatus(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "automatico")
	check := func(wantAvailable, wantEnabled bool) {
		t.Helper()
		if available, enabled := automaticMarkerStatus(marker); available != wantAvailable || enabled != wantEnabled {
			t.Fatalf("estado do volume e do marcador = %t, %t. Esperado %t, %t", available, enabled, wantAvailable, wantEnabled)
		}
	}
	check(false, false)
	if err := os.WriteFile(filepath.Join(dir, "iniciar.sh"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true, false)
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true, true)
}

func TestSessaoManualObservaVolumeSemEntradaAutomatica(t *testing.T) {
	dir := t.TempDir()
	volume := filepath.Join(dir, "iniciar.sh")
	boot := filepath.Join(dir, "automatico")
	check := func(bootMarker, volumeMarker string, wantAvailable, wantEnabled bool) {
		t.Helper()
		if available, enabled := readingVolumeStatus(bootMarker, volumeMarker); available != wantAvailable || enabled != wantEnabled {
			t.Fatalf("volume=%t, sessão=%t. Esperado %t, %t", available, enabled, wantAvailable, wantEnabled)
		}
	}
	check("", "", true, true)
	check("", volume, false, false)
	if err := os.WriteFile(volume, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("", volume, true, true)
	check(boot, volume, true, false)
	if err := os.WriteFile(boot, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(boot, volume, true, true)
	if err := os.Rename(volume, volume+".ejetado"); err != nil {
		t.Fatal(err)
	}
	check("", volume, false, false)
	if err := os.Rename(volume+".ejetado", volume); err != nil {
		t.Fatal(err)
	}
	check("", volume, true, true)
}

func TestEPUBIdentificaISBN(t *testing.T) {
	for _, test := range []struct {
		name, metadata, want string
	}{
		{"urn", `<dc:identifier id="main">URN:ISBN:978-0-306-40615-7</dc:identifier>`, "9780306406157"},
		{"epub2", `<dc:identifier opf:scheme="ISBN">0-8044-2957-x</dc:identifier>`, "9780804429573"},
		{"onix", `<dc:identifier id="main">9791090636071</dc:identifier><meta refines="#main" property="identifier-type" scheme="onix:codelist5">15</meta>`, "9791090636071"},
		{"onix_legado", `<dc:identifier id="main">0306406152</dc:identifier><meta refines="#main" property="identifier-type" scheme="onix:codelist5">02</meta>`, "9780306406157"},
		{"prefere_principal", `<dc:identifier>urn:isbn:9780306406157</dc:identifier><dc:identifier id="main">urn:isbn:9791090636071</dc:identifier>`, "9791090636071"},
		{"erro_no_digito", `<dc:identifier>urn:isbn:9780306406158</dc:identifier><dc:identifier opf:scheme="ISBN">0306406153</dc:identifier>`, ""},
		{"id_sem_tipo", `<dc:identifier>9780306406157</dc:identifier>`, ""},
		{"ismn", `<dc:identifier>urn:isbn:9790321765431</dc:identifier>`, ""},
		{"isbn_da_edicao_impressa", `<dc:source>urn:isbn:9780306406157</dc:source>`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			const start = `<package xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf" unique-identifier="main"><metadata>`
			var opf packageXML
			if err := xml.Unmarshal([]byte(start+test.metadata+`</metadata></package>`), &opf); err != nil {
				t.Fatal(err)
			}
			if got := epubISBN(opf); got != test.want {
				t.Fatalf("ISBN=%q, esperado %q", got, test.want)
			}
		})
	}
}

func TestChaveParcialDoPlugin(t *testing.T) {
	data := make([]byte, 17_000)
	for i := range data {
		data[i] = byte(i*19 + i/317)
	}
	for _, test := range []struct {
		size int
		want string
	}{
		{40, "02dcc651d0ffb2e1aa7974d8295cea39"},
		{1024, "175689b5486e57dfad022c79edd8fa83"},
		{1500, "095d1bd30dea21ed9a9d22903973d682"},
		{4200, "910f99a3d5585a40ab84f79d6421e240"},
		{17000, "cf0a68a5a82b488113092d96865791bd"},
	} {
		got, err := legacyBookKey(bytes.NewReader(data[:test.size]), int64(test.size))
		if err != nil || got != "md5p:"+test.want {
			t.Errorf("arquivo com %d bytes: chave %q, erro %v", test.size, got, err)
		}
	}
	if _, err := legacyBookKey(bytes.NewReader(data[:40]), 41); err == nil {
		t.Fatal("o arquivo truncado deve falhar")
	}
}

func TestEPUBInfoSeparaHashDoArquivoDaPosicaoSalva(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", original).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	renamed := filepath.Join(dir, "renomeado.epub")
	if err := os.Rename(original, renamed); err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "posicoes")
	r := reader{style: style, data: data, labels: translations["pt"]}
	checkInfo := func(filename string, wantProgress *readingProgress) string {
		t.Helper()
		contents, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		var output bytes.Buffer
		if err := r.writeEPUBInfo(&output, filename, epubInfoOptions{}); err != nil {
			t.Fatal(err)
		}
		var info struct {
			Hash     string           `json:"sha256_arquivo"`
			Progress *readingProgress `json:"progresso_local_bp"`
			Action   string           `json:"acao_progresso"`
		}
		if err := json.Unmarshal(output.Bytes(), &info); err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("%x", sha256.Sum256(contents)); info.Hash != want {
			t.Fatalf("hash = %s, esperado %s", info.Hash, want)
		}
		if wantProgress == nil && info.Progress != nil ||
			wantProgress != nil && (info.Progress == nil || *info.Progress != *wantProgress) {
			t.Fatalf("progresso inesperado: %s", output.String())
		}
		if info.Action != "" {
			t.Fatalf("uma consulta sem posição do app devolveu uma ação: %s", output.String())
		}
		return info.Hash
	}
	before := checkInfo(renamed, nil)
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatalf("diretório de posições criado pela consulta: %v", err)
	}
	volume, err := openBook(renamed)
	if err != nil {
		t.Fatal(err)
	}
	section := volume.chapters[0]
	paragraph := section.paragraphs[0]
	savedByte := strings.Index(paragraph, "’")
	if savedByte < 0 {
		t.Fatal("o EPUB de teste precisa de um caractere de múltiplos bytes")
	}
	exact := anchor{Chapter: section.href, Paragraph: 0, Byte: savedByte}
	progress := progressAt(section.offset+savedByte, volume.length)
	pages := paginate(volume, style)
	pageIndex := findPage(pages, volume.chapters, exact)
	if pageIndex < 0 || pages[pageIndex].progress == progress {
		t.Fatal("o teste precisa de uma âncora com progresso distinto do início da página")
	}
	position := filepath.Join(data, volume.key+".json")
	if err := storeAnchor(position, exact); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(position)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(renamed, original); err != nil {
		t.Fatal(err)
	}
	if got := checkInfo(original, &progress); got != before {
		t.Fatal("renomear mudou o hash do arquivo")
	}
	const comment = "import sys, zipfile\nwith zipfile.ZipFile(sys.argv[1], 'a') as archive: archive.comment = b'outro empacotamento'"
	if output, err := exec.Command("python3", "-c", comment, original).CombinedOutput(); err != nil {
		t.Fatalf("alterar comentário do ZIP: %v: %s", err, output)
	}
	if got := checkInfo(original, &progress); got == before {
		t.Fatal("o empacotamento deve mudar o hash do arquivo")
	}
	checkPreview := func(target readingProgress, pending bool, wantPage int, wantAction string, wantProgress *readingProgress) {
		t.Helper()
		var preview bytes.Buffer
		proposed := progressPreview{target: &target, confirmationPending: pending}
		if err := r.writeEPUBInfo(&preview, original, epubInfoOptions{preview: proposed}); err != nil {
			t.Fatal(err)
		}
		var projection struct {
			TargetPage     int              `json:"pagina_alvo_wing"`
			Progress       *readingProgress `json:"progresso_local_bp"`
			TargetProgress *readingProgress `json:"progresso_alvo_bp"`
			Action         string           `json:"acao_progresso"`
		}
		if err := json.Unmarshal(preview.Bytes(), &projection); err != nil {
			t.Fatal(err)
		}
		if projection.TargetPage != wantPage || projection.Action != wantAction ||
			projection.TargetProgress == nil || *projection.TargetProgress > target ||
			target == 0 && *projection.TargetProgress != 0 ||
			target == fullReadingProgress && *projection.TargetProgress >= fullReadingProgress ||
			wantProgress == nil && projection.Progress != nil ||
			wantProgress != nil && (projection.Progress == nil || *projection.Progress != *wantProgress) {
			t.Fatalf("prévia inesperada para %d, confirmação pendente=%t: %s", target, pending, preview.String())
		}
	}
	checkPreview(fullReadingProgress, false, len(pages), "avancar_para_remoto", &progress)
	checkPreview(fullReadingProgress, true, len(pages), "aguardar_confirmacao", &progress)
	checkPreview(0, false, 1, "manter_local", &progress)
	checkPreview(0, true, 1, "aguardar_confirmacao", &progress)
	checkPreview(progress, false, pageIndex+1, "manter_local", &progress)
	if after, err := os.ReadFile(position); err != nil || !bytes.Equal(saved, after) {
		t.Fatalf("a consulta alterou a posição: %v", err)
	}
	invalid := exact
	invalid.Byte++
	if err := storeAnchor(position, invalid); err != nil {
		t.Fatal(err)
	}
	checkInfo(original, nil)
	checkPreview(fullReadingProgress, false, len(pages), "verificar_posicao_local", nil)
	if after, err := loadAnchor(position); err != nil || after != invalid {
		t.Fatalf("a consulta alterou a âncora inválida: %v, %v", after, err)
	}
	start := pages[0].start
	if err := storeAnchor(position, start); err != nil {
		t.Fatal(err)
	}
	zero := readingProgress(0)
	checkInfo(original, &zero)
	if err := os.Remove(position); err != nil {
		t.Fatal(err)
	}
	checkPreview(fullReadingProgress, false, len(pages), "avancar_para_remoto", nil)
	if _, err := os.Stat(position); !os.IsNotExist(err) {
		t.Fatalf("a prévia criou uma posição: %v", err)
	}
	_, targetAnchor, effective := volume.anchorForProgress(fullReadingProgress)
	if err := storeAnchor(position, targetAnchor); err != nil {
		t.Fatal(err)
	}
	reopened := reader{style: style, data: data, labels: translations["pt"]}
	if err := reopened.chooseBook(original); err != nil {
		t.Fatal(err)
	}
	if reopened.saved != len(pages)-1 {
		t.Fatalf("página retomada = %d, esperado %d", reopened.saved+1, len(pages))
	}
	for range 2 {
		checkPreview(fullReadingProgress, false, len(pages), "manter_local", &effective)
	}
	checkPreview(fullReadingProgress, true, len(pages), "aguardar_confirmacao", &effective)
	if after, err := loadAnchor(position); err != nil || after != targetAnchor {
		t.Fatalf("a nova consulta alterou a âncora retomada: %v, %v", after, err)
	}
}

func TestAncoraParaProgresso(t *testing.T) {
	volume := book{
		chapters: []chapter{
			{href: "primeiro", paragraphs: []string{"abéz", "m"}},
			{href: "segundo", paragraphs: []string{"✦q"}, offset: 8},
		},
		length: 13,
	}
	for _, test := range []struct {
		progress  readingProgress
		chapter   int
		paragraph int
		atByte    int
		effective readingProgress
	}{
		{0, 0, 0, 0, 0},
		{769, 0, 0, 1, 769},
		{2307, 0, 0, 2, 1538}, // Byte de continuação de é.
		{3846, 0, 0, 4, 3076}, // Separador depois de abéz.
		{4615, 0, 1, 0, 4615},
		{6153, 1, 0, 0, 6153},
		{7692, 1, 0, 0, 6153}, // Byte de continuação de ✦.
		{10_000, 1, 0, 3, 8461},
	} {
		chapterIndex, at, effective := volume.anchorForProgress(test.progress)
		want := anchor{Chapter: volume.chapters[test.chapter].href, Paragraph: test.paragraph, Byte: test.atByte}
		roundTrip, valid := volume.progressForAnchor(at)
		if chapterIndex != test.chapter || at != want || effective != test.effective || !valid || roundTrip != effective {
			t.Errorf("progresso %d: capítulo %d, âncora %+v, progresso %d, retorno %d (%t)", test.progress, chapterIndex, at, effective, roundTrip, valid)
		}
	}
}

func TestConsultaDeProgressoSelecionaSomenteOEPUB(t *testing.T) {
	const key = "sha256:alvo"
	const other = `{"chave_livro":"sha256:outro","conhecido":true,"pos_bp":9999,"confirmacao_pendente":false}`
	const match = `{"chave_livro":"sha256:alvo","conhecido":true,"pos_bp":0,"confirmacao_pendente":true}`
	for _, test := range []struct {
		name, response       string
		wantPending, unknown bool
		wantError            string
	}{
		{name: "seleciona_pela_chave", response: `{"ok":true,"dados":{"livros":[` + other + `,` + match + `]}}`, wantPending: true},
		{name: "nome_da_issue", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true,"posicao_bp":0,"confirmacao_pendente":false}]}}`},
		{name: "nomes_equivalentes", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true,"pos_bp":0,"posicao_bp":0,"confirmacao_pendente":false}]}}`},
		{name: "nomes_divergentes", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true,"pos_bp":0,"posicao_bp":1,"confirmacao_pendente":false}]}}`, wantError: "valores diferentes"},
		{name: "livro_desconhecido", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":false}]}}`, unknown: true},
		{name: "livro_ausente", response: `{"ok":true,"dados":{"livros":[` + other + `]}}`, wantError: "não contém a chave"},
		{name: "livro_duplicado", response: `{"ok":true,"dados":{"livros":[` + match + `,` + match + `]}}`, wantError: "mais de uma entrada"},
		{name: "sem_estado", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo"}]}}`, wantError: "informar conhecido"},
		{name: "sem_progresso", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true}]}}`, wantError: "informar pos_bp"},
		{name: "progresso_fora_da_faixa", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true,"pos_bp":10001}]}}`, wantError: "informar pos_bp"},
		{name: "sem_confirmacao", response: `{"ok":true,"dados":{"livros":[{"chave_livro":"sha256:alvo","conhecido":true,"pos_bp":0}]}}`, wantError: "informar confirmacao_pendente"},
		{name: "erro_do_servidor", response: `{"ok":false,"erro":{"codigo":"token_invalido"}}`, wantError: "não retornou sucesso"},
		{name: "json_invalido", response: `{"ok":`, wantError: "JSON inválido"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := progressPreviewFromJSON([]byte(test.response), key)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("erro = %v, esperado %q", err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.unknownBook != test.unknown || got.confirmationPending != test.wantPending ||
				test.unknown && got.target != nil || !test.unknown && (got.target == nil || *got.target != 0) {
				t.Fatalf("prévia da consulta inesperada: %+v", got)
			}
		})
	}
}

func TestProgressoMantemCentesimosEmTextosLongos(t *testing.T) {
	const length = 1_000_000
	for _, test := range []struct {
		offset  int
		want    readingProgress
		percent int
	}{
		{offset: 0, want: 0, percent: 0},
		{offset: 8_100, want: 81, percent: 0},
		{offset: 423_100, want: 4231, percent: 42},
		{offset: length, want: 10_000, percent: 100},
	} {
		if got := progressAt(test.offset, length); got != test.want || got.percent() != test.percent {
			t.Errorf("posição %d/%d: progresso=%d (%d%%), esperado=%d (%d%%)", test.offset, length, got, got.percent(), test.want, test.percent)
		}
	}
}

func TestProvaOffline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", epub).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	book, err := openBook(epub)
	if err != nil {
		t.Fatal(err)
	}
	if len(book.chapters) != 2 || book.chapters[1].title != "A passagem" {
		t.Fatalf("ordem de capítulos inválida: %+v", book.chapters)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pages := paginate(book, style)
	second := -1
	for i, page := range pages {
		for _, line := range page.lines {
			if line.y > bodyArea.Max.Y || measure(style.book, line.text) > bodyArea.Dx() {
				t.Fatalf("linha fora da área de leitura: %+v", line)
			}
		}
		if second < 0 && page.chapter == 1 {
			second = i
		}
	}
	if second < 2 || len(pages)-second < 2 {
		t.Fatalf("prova precisa de pelo menos duas páginas por capítulo: %+v", pages)
	}
	if got, want := pages[second].progress, progressAt(book.chapters[1].offset, book.length); got != want {
		t.Fatalf("progresso na primeira página do capítulo 2: %d, esperado %d", got, want)
	}
	if got, valid := book.progressForAnchor(pages[second].start); !valid || got != pages[second].progress {
		t.Fatalf("progresso da âncora do capítulo 2: %d, válido=%t", got, valid)
	}
	if !strings.HasPrefix(pages[second].lines[0].text, "Quando chegou à praia") {
		t.Fatalf("primeiro trecho do segundo capítulo: %q", pages[second].lines[0].text)
	}
	ctx := context.Background()
	display := &testDisplay{}
	path := filepath.Join(dir, "posicoes", book.key+".json")
	r := reader{book: book, pages: pages, style: style, labels: translations["pt"], position: path, saved: -1, panel: display}
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("o início criou uma posição: %v", err)
	}
	if err := r.activate(ctx, true); err != nil {
		t.Fatal(err)
	}
	for r.current < second {
		if err := r.turn(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if r.current != second-1 || r.pages[r.current].chapter != 0 {
		t.Fatalf("retorno do capítulo 2 ficou na página %d", r.current)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	display.err = os.ErrPermission
	if err := r.turn(ctx, 1); err != os.ErrPermission {
		t.Fatalf("falha de desenho: %v", err)
	}
	saved, err := loadAnchor(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := findPage(pages, book.chapters, saved); got != second {
		t.Fatalf("retomada = %d, esperado %d após falha de desenho", got, second)
	}
}

func TestRoteirosDoLivro(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "livros.json")
	data := []byte(`{"v":1,"livro":{"roteiros":["Clássicos Brasileiros"," ","outro1","outro2"]},"antigo":{"roteiro_nome":"Literatura brasileira"}}`)
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	s := &shelf{dir: dir, data: dir}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"livro":  "Clássicos Brasileiros, outro1, outro2",
		"antigo": "Literatura brasileira",
		"outro":  "",
	} {
		if got := s.routeNames(shelfBook{key: key}); got != want {
			t.Errorf("roteiros de %q = %q, esperado %q", key, got, want)
		}
	}
}

func TestPrimeiraAberturaDaBibliotecaAposRetomada(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "amostra.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", sample).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	epub, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "vizinho.epub")
	if err := os.WriteFile(other, epub, 0600); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(sample)
	if err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pages := paginate(volume, style)
	position := filepath.Join(dir, volume.key+".json")
	saved := pages[1].start
	saved.Byte++
	if findPage(pages, volume.chapters, saved) != 1 {
		t.Fatal("a prova precisa de uma âncora dentro da segunda página")
	}
	if err := storeAnchor(position, saved); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(position)
	if err != nil {
		t.Fatal(err)
	}
	library := &shelf{dir: dir, sample: sample, data: dir}
	r := reader{style: style, labels: translations["pt"], data: dir, shelf: library, panel: &testDisplay{}, automatic: true}
	r.restoreLibrary()
	selected := library.selected
	neighbor := 1 - selected
	if book := library.books[selected]; !r.reading || !book.counted || book.pages != len(pages) || book.savedPage != 1 {
		t.Fatalf("progresso disponível ao retomar: leitura=%t, livro=%+v", r.reading, book)
	}
	ctx := context.Background()
	if err := r.home(ctx); err != nil {
		t.Fatal(err)
	}
	if !library.continueView || library.activeBook() != selected {
		t.Fatal("o último livro deve aparecer na tela inicial")
	}
	if _, err := r.touch(ctx, shelfPanelCover.Min); err != nil {
		t.Fatal(err)
	}
	if !r.reading || r.current != 1 || r.bookPath != sample || r.readingPending {
		t.Fatalf("retomada pela capa: leitura=%t, página=%d, livro=%q", r.reading, r.current, r.bookPath)
	}
	readingRest := r.sleepCanvas()
	if err := r.home(ctx); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readingRest.Pix, r.sleepCanvas().Pix) {
		t.Fatal("a tela de descanso deve preservar a última posição ao voltar à biblioteca")
	}
	if _, err := r.touch(ctx, shelfBrowse.Min); err != nil {
		t.Fatal(err)
	}
	if book := library.books[neighbor]; book.counted || book.coverLoaded {
		t.Fatal("navegar pela coleção não deve decodificar a capa nem paginar o EPUB")
	}
	if _, err := r.touch(ctx, shelfSlot(neighbor).Min); err != nil {
		t.Fatal(err)
	}
	if !r.reading || r.current != 1 || r.bookPath != other {
		t.Fatalf("retomada pela grade: leitura=%t, página=%d, livro=%q", r.reading, r.current, r.bookPath)
	}
	afterRestart := reader{style: style, labels: translations["pt"], data: dir, automatic: true,
		shelf: &shelf{dir: dir, sample: sample, data: dir}, panel: &testDisplay{}}
	afterRestart.restoreLibrary()
	if !afterRestart.reading || afterRestart.current != 1 || afterRestart.bookPath != other {
		t.Fatalf("retomada após reinício: leitura=%t, página=%d, livro=%q", afterRestart.reading, afterRestart.current, afterRestart.bookPath)
	}
	if got, err := os.ReadFile(position); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("a retomada alterou a âncora %s para %s, erro %v", original, got, err)
	}
}

func TestBibliotecaMantemSelecaoAposRenomearEPUBPorUSB(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	library, data := t.TempDir(), t.TempDir()
	other := filepath.Join(library, "primeiro.epub")
	original := filepath.Join(library, "selecionado.epub")
	renamed := filepath.Join(library, "renomeado.EPUB")
	const generate = `import sys; sys.path.insert(0, "teste"); import gerar_epub; gerar_epub.create_epub(sys.argv[1]); gerar_epub.TITLE = "A primeira história"; gerar_epub.create_epub(sys.argv[2])`
	if output, err := exec.Command("python3", "-B", "-c", generate, original, other).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUBs: %v: %s", err, output)
	}
	volume, err := openBook(original)
	if err != nil {
		t.Fatal(err)
	}
	position := filepath.Join(data, volume.key+".json")
	if err := storeAnchor(position, paginate(volume, style)[1].start); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(position)
	if err != nil {
		t.Fatal(err)
	}

	r := reader{style: style, labels: translations["pt"], data: data, shelf: &shelf{dir: library, data: data}}
	r.restoreLibrary()
	r.shelf.selected = 1
	r.shelf.loadSelectedProgress(&r.shelf.books[1], style, style.book, defaultReadingOptions)
	checkSelection := func(path string) {
		t.Helper()
		r.screenCanvas()
		selected := r.shelf.books[r.shelf.selected]
		if r.reading || selected.path != path || selected.key != volume.key || selected.savedPage != 1 {
			t.Fatalf("leitura=%t, livro selecionado=%q, página salva=%d", r.reading, selected.path, selected.savedPage)
		}
	}
	checkSelection(original)
	if err := os.Rename(original, renamed); err != nil {
		t.Fatal(err)
	}
	r.refreshAfterUSB()
	checkSelection(renamed)

	if err := os.Rename(renamed, filepath.Join(t.TempDir(), "removido.epub")); err != nil {
		t.Fatal(err)
	}
	r.refreshAfterUSB()
	if r.reading || r.shelf.books[r.shelf.selected].path != other {
		t.Fatal("se o livro saiu da Biblioteca, selecione o livro restante")
	}
	if got, err := os.ReadFile(position); err != nil || !bytes.Equal(got, saved) {
		t.Fatalf("posição alterada: %s, erro=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(data, "ultimo-livro.json")); !os.IsNotExist(err) {
		t.Fatalf("mudar a seleção gravou o último livro aberto: %v", err)
	}
}

func TestRetomadaDoUltimoLivroAposMudancaDeArquivo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name         string
		unchanged    bool
		replacement  bool
		outsideShelf bool
		retryWrite   bool
	}{
		{name: "sem_mudanca", unchanged: true},
		{name: "renomeado"},
		{name: "renomeado_com_falha_temporaria", retryWrite: true},
		{name: "nome_antigo_reutilizado", replacement: true},
		{name: "fora_da_biblioteca", replacement: true, outsideShelf: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir, data := t.TempDir(), t.TempDir()
			original := filepath.Join(dir, "original.epub")
			if output, err := exec.Command("python3", "teste/gerar_epub.py", original).CombinedOutput(); err != nil {
				t.Fatalf("gerar EPUB: %v: %s", err, output)
			}
			volume, err := openBook(original)
			if err != nil {
				t.Fatal(err)
			}
			position := filepath.Join(data, volume.key+".json")
			saved := paginate(volume, style)[1].start
			if err := storeAnchor(position, saved); err != nil {
				t.Fatal(err)
			}
			originalPosition, err := os.ReadFile(position)
			if err != nil {
				t.Fatal(err)
			}
			lastPath := filepath.Join(data, "ultimo-livro.json")
			previous, err := json.Marshal(lastBook{Path: original, Key: volume.key})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(lastPath, previous, 0600); err != nil {
				t.Fatal(err)
			}
			newReader := func() *reader {
				return &reader{style: style, labels: translations["pt"], data: data, shelf: &shelf{dir: dir, data: data}, automatic: true}
			}
			live := newReader()
			live.restoreLibrary()
			if !live.reading || live.current != 1 {
				t.Fatal("a prova precisa começar com o EPUB original aberto na segunda página")
			}
			openPage := &live.pages[live.current]
			renamed := filepath.Join(dir, "renomeado.EPUB")
			switch {
			case scenario.unchanged:
				renamed = original
			case scenario.outsideShelf:
				renamed = filepath.Join(t.TempDir(), "removido.epub")
			}
			if !scenario.unchanged {
				if err := os.Rename(original, renamed); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.replacement {
				const generate = `import sys; sys.path.insert(0, "teste"); import gerar_epub; gerar_epub.CHAPTERS = gerar_epub.CHAPTERS[::-1]; gerar_epub.create_epub(sys.argv[1])`
				if output, err := exec.Command("python3", "-B", "-c", generate, original).CombinedOutput(); err != nil {
					t.Fatalf("gerar o EPUB substituto: %v: %s", err, output)
				}
			}

			check := func(t *testing.T, r *reader) {
				t.Helper()
				lastData, err := os.ReadFile(lastPath)
				if err != nil {
					t.Fatal(err)
				}
				if scenario.outsideShelf {
					if r.reading || r.notice != r.labels.resumeFailed || !bytes.Equal(lastData, previous) {
						t.Fatalf("livro ausente: leitura=%t, aviso=%q, último livro=%s", r.reading, r.notice, lastData)
					}
				} else {
					if !r.reading || r.bookPath != renamed || r.current != 1 || r.shelf.books[r.shelf.selected].path != renamed {
						t.Fatalf("retomada: leitura=%t, livro=%q, página=%d", r.reading, r.bookPath, r.current)
					}
					var last lastBook
					if err := json.Unmarshal(lastData, &last); err != nil || last.Path != renamed || last.Key != volume.key {
						t.Fatalf("último livro atualizado = %+v, erro %v", last, err)
					}
					if scenario.unchanged && !bytes.Equal(lastData, previous) {
						t.Fatalf("o caminho original foi regravado: %s", lastData)
					}
				}
				if got, err := os.ReadFile(position); err != nil || !bytes.Equal(got, originalPosition) {
					t.Fatalf("posição depois da mudança de arquivo = %s, esperada %s, erro %v", got, originalPosition, err)
				}
			}
			t.Run("ao_reiniciar", func(t *testing.T) {
				r := newReader()
				r.restoreLibrary()
				check(t, r)
			})
			t.Run("ao_ejetar_USB", func(t *testing.T) {
				if scenario.retryWrite {
					if err := os.Remove(lastPath); err != nil {
						t.Fatal(err)
					}
					// Um diretório no destino faz a promoção do JSON falhar.
					if err := os.Mkdir(lastPath, 0700); err != nil {
						t.Fatal(err)
					}
					live.refreshAfterUSB()
					if !live.reading || live.bookPath != renamed || live.shelf.last.Path != original {
						t.Fatalf("falha de gravação: leitura=%t, caminho aberto=%q, caminho salvo=%q", live.reading, live.bookPath, live.shelf.last.Path)
					}
					if err := os.Remove(lastPath); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(lastPath, previous, 0600); err != nil {
					t.Fatal(err)
				}
				live.refreshAfterUSB()
				check(t, live)
				if live.reading && &live.pages[live.current] != openPage {
					t.Fatal("o retorno do USB deve reaproveitar a página em memória")
				}
			})
		})
	}
}

func TestBibliotecaConfirmaComandosSemAlterarPosicoes(t *testing.T) {
	dir := t.TempDir()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	library := &shelf{books: make([]shelfBook, 7)}
	for index := range library.books {
		library.books[index] = shelfBook{title: fmt.Sprintf("Livro %d", index+1), path: filepath.Join(dir, fmt.Sprintf("%d.epub", index)), savedPage: -1}
	}
	panel := &testDisplay{}
	r := reader{shelf: library, data: dir, style: style, labels: translations["pt"], panel: panel, automatic: true}
	ctx := context.Background()
	if err := r.turn(ctx, -1); err != nil || library.page != 0 || len(panel.renders) != 0 {
		t.Fatalf("início: %d, %v", library.page, err)
	}
	probe := pageNext.Min.Add(image.Pt(20, 20))
	panel.inspect = func(canvas *image.Gray) {
		if len(panel.renders) == 1 && (library.page != 0 || canvas.GrayAt(probe.X, probe.Y) != ink) {
			t.Error("Próximo deve escurecer na página de origem")
		}
		if len(panel.renders) == 2 && (library.page != 1 || canvas.GrayAt(probe.X, probe.Y) != white) {
			t.Error("a última página deve mostrar Próximo desativado, sem manter o estado pressionado")
		}
	}
	if _, err := r.touch(ctx, pageNext.Min); err != nil || library.page != 1 || len(panel.renders) != 2 {
		t.Fatalf("avanço: %d, %v", library.page, err)
	}
	panel.inspect = nil
	if err := r.turn(ctx, 1); err != nil || library.page != 1 || len(panel.renders) != 2 {
		t.Fatalf("fim: %d, %v", library.page, err)
	}
	if err := r.turn(ctx, -1); err != nil || library.page != 0 || len(panel.renders) != 4 {
		t.Fatalf("retorno: %d, %v", library.page, err)
	}
	if _, err := r.touch(ctx, shelfSlot(0).Min); err != nil {
		t.Fatal(err)
	}
	if len(panel.renders) != 6 || r.notice != r.labels.bookFailed || r.reading {
		t.Fatalf("abertura inválida: telas %d, aviso %q", len(panel.renders), r.notice)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("gravação inesperada: %v, %v", files, err)
	}
}

func TestBibliotecaMostraUltimaLeituraEListaTodosOsLivros(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	library := &shelf{selected: 5, books: make([]shelfBook, 7)}
	shades := make([]color.Gray, len(library.books))
	for i := range library.books {
		shades[i] = color.Gray{Y: uint8(35 + i*28)}
		art := image.NewGray(image.Rect(0, 0, 12, 12))
		for j := range art.Pix {
			art.Pix[j] = shades[i].Y
		}
		library.books[i] = shelfBook{title: fmt.Sprintf("Livro %d", i+1), panelCover: art, slotCover: art, savedPage: -1}
	}
	r := reader{shelf: library, style: style, labels: translations["pt"], panel: &testDisplay{}}
	assertTiles := func(indices ...int) {
		t.Helper()
		frame := r.shelfCanvas(shelfReady)
		for slot, book := range indices {
			area := shelfSlotCover(shelfSlot(slot))
			p := image.Pt((area.Min.X+area.Max.X)/2, area.Max.Y-6)
			if got := frame.GrayAt(p.X, p.Y); got != shades[book] {
				t.Fatalf("capa da posição %d: %v", slot, got)
			}
		}
	}
	assertTiles(0, 1, 2, 3, 4, 5)
	ctx := context.Background()
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	assertTiles(6)
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	assertTiles(0, 1, 2, 3, 4, 5)
	library.books[5].savedPage, library.books[5].pages = 0, 5
	library.continueView = true
	frame := r.shelfCanvas(shelfReady)
	if got := frame.GrayAt(width/2, shelfPanelCover.Max.Y-6); got != shades[5] {
		t.Fatalf("capa da leitura atual: %v", got)
	}
	if err := r.turn(ctx, 1); err != nil || library.continueView {
		t.Fatalf("botão deve abrir a coleção: %v", err)
	}
	assertTiles(0, 1, 2, 3, 4, 5)
}

func TestBotaoBibliotecaConfirmaToqueAntesDaTrocaDeTela(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	var fills []color.Gray
	inside := readingHomeArea.Min.Add(image.Pt(14, 14))
	panel := &testDisplay{inspect: func(canvas *image.Gray) {
		fills = append(fills, canvas.GrayAt(inside.X, inside.Y))
	}}
	dir := t.TempDir()
	r := reader{
		book: &book{}, pages: []page{{}}, reading: true, automatic: true,
		style: style, labels: translations["pt"], panel: panel, shelf: &shelf{dir: dir, data: dir},
	}
	r.labels.home = r.labels.library
	ctx := context.Background()
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	if exit, err := r.touch(ctx, inside); err != nil || exit {
		t.Fatalf("toque em Biblioteca: saída %t, erro %v", exit, err)
	}
	if len(fills) != 3 || fills[0] != white || fills[1] != ink || fills[2] != white ||
		panel.renders[1] || !panel.renders[2] || r.reading {
		t.Fatalf("transição para a Biblioteca: preenchimentos %v, refrescos %v, leitura %t", fills, panel.renders, r.reading)
	}
}

func TestBibliotecaTentaSalvarPosicaoPendente(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, persistFailure := range []bool{false, true} {
		name := "gravação_recuperada"
		if persistFailure {
			name = "falha_persistente"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			position := filepath.Join(dir, "posicao.json")
			if persistFailure {
				if err := os.Mkdir(position, 0700); err != nil {
					t.Fatal(err)
				}
			}
			want := anchor{Chapter: "capitulo.xhtml", Paragraph: 5, Byte: 12}
			r := reader{
				book: &book{}, pages: []page{{}, {start: want}}, current: 1, saved: 0,
				position: position, reading: true, readingPending: true, automatic: true,
				style: style, labels: translations["pt"], panel: &testDisplay{}, shelf: &shelf{dir: dir, data: dir},
			}
			r.notice = r.labels.saveFailed
			if exit, err := r.touch(context.Background(), readingHomeArea.Min); err != nil || exit || r.reading {
				t.Fatalf("Biblioteca: saída=%t, leitura=%t, erro=%v", exit, r.reading, err)
			}
			if persistFailure {
				if !r.readingPending || r.notice != r.labels.saveFailed || r.saved != 0 {
					t.Fatalf("falha de gravação: pendente=%t, aviso=%q, página salva=%d", r.readingPending, r.notice, r.saved)
				}
				return
			}
			if got, err := loadAnchor(position); err != nil || got != want || r.readingPending || r.notice != "" {
				t.Fatalf("posição salva=%+v, pendente=%t, aviso=%q, erro=%v", got, r.readingPending, r.notice, err)
			}
		})
	}
}

func TestBotaoPressionadoUsaContrasteDaPaleta(t *testing.T) {
	area := image.Rect(0, 0, 16, 16)
	for _, palette := range []buttonPalette{lightButtons, {foreground: white, background: ink}} {
		canvas := image.NewGray(area)
		if text := palette.paint(canvas, area, buttonReady); text != palette.foreground || canvas.GrayAt(8, 8) != palette.background {
			t.Fatalf("estado de repouso com paleta %+v", palette)
		}
		if text := palette.paint(canvas, area, buttonPressed); text != palette.background || canvas.GrayAt(8, 8) != palette.foreground {
			t.Fatalf("estado pressionado com paleta %+v", palette)
		}
	}
}
