package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
)

func TestDescansoSemPet(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"]}
	shelf := r.sleepCanvas()
	r.reading = true
	r.book = &book{title: "Dom Casmurro", author: "Machado de Assis"}
	r.pages = make([]page, 472)
	r.current = 13
	reading := r.sleepCanvas()
	if bytes.Equal(shelf.Pix, reading.Pix) {
		t.Fatal("leitura não mostrou o livro")
	}
	r.current++
	if bytes.Equal(reading.Pix, r.sleepCanvas().Pix) {
		t.Fatal("página não atualizada")
	}
	r.settings = settingsQuick
	if bytes.Equal(shelf.Pix, r.sleepCanvas().Pix) {
		t.Fatal("ajustes abertos sobre o livro ocultaram a leitura atual")
	}
	r.settings = settingsClosed
	r.pages = nil
	if !bytes.Equal(shelf.Pix, r.sleepCanvas().Pix) {
		t.Fatal("posição indisponível mostrou detalhes de leitura")
	}
}

func TestDescansoNaBibliotecaUsaUltimaPosicaoConfirmada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		style: style, language: "pt", labels: translations["pt"],
		book: &book{title: "Dom Casmurro", key: "casmurro"}, bookPath: "casmurro.epub",
		pages: []page{{}, {progress: 2000}, {progress: 3000}}, current: 1, reading: true,
	}
	want := r.sleepCanvas()
	r.reading, r.current = false, 2
	r.shelf = &shelf{
		last:  lastBook{Path: r.bookPath, Key: r.book.key},
		books: []shelfBook{{path: r.bookPath, key: r.book.key, pages: 3, savedPage: 1}},
	}
	if !bytes.Equal(r.sleepCanvas().Pix, want.Pix) {
		t.Fatal("navegar pela biblioteca não deve ocultar a última posição confirmada")
	}
	r.shelf.books[0].positionKnown = true
	r.shelf.books[0].progress = 2550
	if got := r.restProgress(1); got != 2550 {
		t.Fatalf("a Biblioteca deveria usar a posição confirmada, obteve %d", got)
	}
	r.shelf.last.Key = "outro-livro"
	fallback := r.sleepCanvas()
	art := style.sleepArt
	origin := image.Pt((width-art.Bounds().Dx())/2, 430)
	for y := 0; y < art.Bounds().Dy(); y++ {
		for x := 0; x < art.Bounds().Dx(); x++ {
			if fallback.GrayAt(origin.X+x, origin.Y+y) != color.GrayModel.Convert(art.At(x, y)) {
				t.Fatal("sem posição correspondente deve aparecer a arte de descanso sem livro")
			}
		}
	}
}

func TestDescansoComPet(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"], book: &book{title: "Dom Casmurro"}, pages: []page{{progress: 4300}}}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	minutes, days, progress := 45, 2, 2300
	data := petPresentation{
		Name: "Pipo", Date: "2026-12-16", Health: "bem", Progress: &progress, BookKey: "livro-atual",
		Total: petReadingStats{Minutes: &minutes, Days: &days},
		Book:  petReadingStats{Minutes: &minutes, Days: &days},
	}
	shelf := r.paintPetRest(art, &data, "", false)
	reading := r.paintPetRest(art, &data, data.BookKey, true)
	otherBook := r.paintPetRest(art, &data, "outro-livro", true)
	if bytes.Equal(shelf.Pix, reading.Pix) || bytes.Equal(reading.Pix, otherBook.Pix) {
		t.Fatal("os estados do pet ou as estatísticas por livro não foram diferenciados")
	}
	noStats := data
	noStats.Book = petReadingStats{}
	if want := r.paintPetRest(art, &noStats, data.BookKey, true); !bytes.Equal(want.Pix, otherBook.Pix) {
		t.Fatal("dados de outro livro devem aparecer como indisponíveis")
	}
}

func TestCartoesDeDescansoSomenteComDadosDisponiveis(t *testing.T) {
	zero, invalid := 0, -1
	for lang, labels := range petRestTranslations {
		if cards := petRestCards(labels, petReadingStats{Days: &invalid}, "", lang); len(cards) != 0 {
			t.Fatal(cards)
		}
		if cards := petRestCards(labels, petReadingStats{Days: &zero}, "bem", lang); len(cards) != 2 || cards[0].value != "0" || cards[1].value != labels.states["bem"] {
			t.Fatal(cards)
		}
	}
}

func TestDescansoRespeitaCapaEVinculo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	var petPNG bytes.Buffer
	if err := png.Encode(&petPNG, blank()); err != nil {
		t.Fatal(err)
	}
	if err := client.updatePetCache(petCachePath(state, device), petCache{
		Version: "0123456789ab", PNG: petPNG.Bytes(), Presentation: &petPresentation{Name: "Traça"},
	}); err != nil {
		t.Fatal(err)
	}

	r := reader{style: style, language: "pt", labels: translations["pt"], integrationSync: client,
		reading: true, bookPath: "casmurro.epub", book: &book{key: "casmurro", title: "Dom Casmurro", coverPath: "capa.png"}, pages: []page{{progress: 2000}},
	}
	r.session.last = sessionSummary{Book: r.book.key, Ended: time.Now(), Minutes: 2}
	cover := image.NewGray(image.Rect(0, 0, 440, 680))
	source := sleepCoverSource{r.bookPath, r.book.coverPath}
	r.idleSleepCover.result = sleepCoverResult{source: source, art: cover}
	if stale, ready := r.idleSleepCover.get(sleepCoverSource{"outro.epub", source.ref}); stale != nil || ready {
		t.Fatal("enquanto a nova capa carrega, a capa anterior não deve aparecer")
	}
	summary := r.sleepCanvas()
	r.deviceOptions.RestMode = restBook
	if !bytes.Equal(r.sleepCanvas().Pix, summary.Pix) {
		t.Fatal("livro sem vínculo deve usar a mesma tela de Livro e estatísticas")
	}
	if summary.GrayAt(width/2, 400).Y != 0 {
		t.Fatal("Livro e estatísticas deve mostrar a capa acima dos dados")
	}
	if cards := r.bookRestCards(time.Now()); len(cards) != 1 || cards[0].value != "2 min" {
		t.Fatalf("somente a sessão local está disponível: %+v", cards)
	}
	r.deviceOptions.RestMode = restCover
	frame := r.sleepCanvas()
	if frame.GrayAt(width/2, height/2).Y != 0 || frame.GrayAt(0, 0) != white {
		t.Fatal("o modo Capa deve exibir somente a capa centralizada")
	}
	first := r.paintSleepCanvas(func() *image.Gray { return nil })
	if !bytes.Equal(first.Pix, r.standardSleepCanvas().Pix) {
		t.Fatal("a primeira tela deve aparecer mesmo enquanto a capa está sendo carregada")
	}
	if late := r.paintSleepCanvas(func() *image.Gray { return cover }); !bytes.Equal(late.Pix, frame.Pix) {
		t.Fatal("a capa carregada em segundo plano deve produzir o mesmo quadro")
	}
	r.idleSleepCover.result.art = nil
	if !bytes.Equal(r.sleepCanvas().Pix, r.standardSleepCanvas().Pix) {
		t.Fatal("o modo Capa deve usar a tela neutra se o EPUB não tem capa")
	}
	r.idleSleepCover.result.art = cover
	r.reading = false
	r.shelf = &shelf{last: lastBook{Path: r.bookPath, Key: r.book.key},
		books: []shelfBook{{path: r.bookPath, key: r.book.key, pages: 1, savedPage: 0}}}
	if !bytes.Equal(r.sleepCanvas().Pix, frame.Pix) {
		t.Fatal("o modo Capa deve preservar o último livro confirmado na biblioteca")
	}
}

func TestSeletorPreservaModoDeDescansoAoReabrir(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], language: "pt", data: t.TempDir(),
		panel: &testDisplay{}, settings: settingsReading,
	}
	ctx := context.Background()
	if err := r.touchSettings(ctx, deviceControlArea(5).Min); err != nil || r.settings != settingsRestMode {
		t.Fatalf("o controle deve abrir as quatro opções: %v", err)
	}
	for index, choice := range r.restModeChoices() {
		if err := r.touchSettings(ctx, settingsRow(index).Min); err != nil {
			t.Fatal(err)
		}
		if got := loadReaderPreferences(r.data).Device.restMode(); got != choice.mode {
			t.Fatalf("preferência gravada: %q, esperava %q", got, choice.mode)
		}
	}
	if (deviceOptions{CoverSleep: true}).restMode() != restCover {
		t.Fatal("preferência Capa de versões antigas deve continuar funcionando")
	}
}

func TestDescansoSaudeBaixaNosTresIdiomas(t *testing.T) {
	for lang, want := range map[string]string{"pt": "Baixa", "en": "Low", "es": "Baja"} {
		labels := petRestTranslations[lang]
		cards := petRestCards(labels, petReadingStats{}, "doente", lang)
		if len(cards) != 1 || cards[0].title != labels.health || cards[0].value != want {
			t.Errorf("%s: cartão de saúde = %v, esperado %q", lang, cards, want)
		}
	}
}

func TestDescansoComLivroAjustaFonteDosEstadosDoPetSemCortar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const (
		cardX          = 64 + 2*1140/3
		cardRight      = 64 + 3*1140/3 - 22
		threeCardLimit = cardRight - cardX - 60
	)
	valueBox := image.Rect(cardX+20, 1350, cardRight-12, 1430)
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	minutes, days := 45, 2
	for lang, labels := range petRestTranslations {
		for health, value := range labels.states {
			face := restCardValueFace(style, value, threeCardLimit)
			if got := ellipsis(face, value, threeCardLimit); got != value {
				t.Fatalf("%s (%s): estado %q cortado para %q em %d px", lang, health, value, got, threeCardLimit)
			}
			r := reader{style: style, language: lang, labels: translations[lang], book: &book{title: "Exemplo"}, pages: []page{{progress: 4300}}}
			data := petPresentation{
				Name: "Pipo", Date: "2026-12-25", Health: health, BookKey: "livro",
				Book: petReadingStats{Minutes: &minutes, Days: &days},
			}
			canvas := r.paintPetRest(art, &data, "livro", true)
			if canvas == nil {
				t.Fatalf("%s (%s): descanso vazio", lang, health)
			}
			want := blank()
			write(want, face, cardX+30, 1408, value, ink)
			for y := valueBox.Min.Y; y < valueBox.Max.Y; y++ {
				for x := valueBox.Min.X; x < valueBox.Max.X; x++ {
					if canvas.GrayAt(x, y) != want.GrayAt(x, y) {
						t.Fatalf("%s (%s): paintPetRest divergiu em (%d,%d) ao desenhar %q", lang, health, x, y, value)
					}
				}
			}
		}
	}
}

func TestDescansoOfflineRecompoeEstadoSemLagrima(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, integrationSync: client}
	r.deviceOptions.RestMode = restPet
	encode := func(art image.Image) []byte {
		t.Helper()
		var buf bytes.Buffer
		if err := png.Encode(&buf, art); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	// A cor diferencia a pose neutra, a triste e a imagem de base.
	const version = "0123456789ab"
	phase := 1
	poses := poseCache{Version: version, Species: "sapo", Phase: phase, Poses: make(map[string]cachedPose)}
	for pose, shade := range map[string]uint8{"triste": 30, "parado": 110} {
		sprite := image.NewGray(image.Rect(0, 0, 600, 460))
		rect(sprite, sprite.Bounds(), color.Gray{Y: shade})
		poses.Poses[pose] = cachedPose{Version: version, PNG: encode(sprite)}
	}
	if err := client.writePoseCache(poseCachePath(state, device), poses); err != nil {
		t.Fatal(err)
	}
	base := blank()
	rect(base, image.Rect(390, 350, 820, 800), color.Gray{Y: 175})
	cache := petCache{Version: version, PNG: encode(base)}
	days := 4
	data := petPresentation{Name: "Pipo", Species: "sapo", Phase: &phase, Total: petReadingStats{Days: &days}}
	neutral := client.cachedPetArt(&data, "parado")
	if neutral == nil {
		t.Fatal("pose neutra ausente")
	}
	now := time.Now()
	for _, health := range []string{"doente", "fome"} {
		for _, date := range []string{now.Format(time.DateOnly), now.AddDate(0, 0, -1).Format(time.DateOnly), ""} {
			data.Date, data.Health = date, health
			cache.Presentation = &data
			if err := client.updatePetCache(petCachePath(state, device), cache); err != nil {
				t.Fatal(err)
			}
			client.preparedPet = loadPreparedRestPet(state, nil)
			if client.preparedPet == nil {
				t.Fatal("descanso não foi preparado")
			}
			want := data
			if date != now.Format(time.DateOnly) {
				want.Health = ""
			}
			for _, lang := range []string{"pt", "en", "es"} {
				r.language, r.labels = lang, translations[lang]
				got := r.sleepCanvas()
				expected := r.paintPetRest(neutral, &want, "", false)
				if !bytes.Equal(got.Pix, expected.Pix) {
					t.Errorf("%s %s %q: descanso deve usar a pose neutra e omitir alertas antigos", lang, health, date)
				}
			}
			if client.preparedPet.cache.Presentation.Health != health {
				t.Fatal("a tela mudou o estado sincronizado")
			}
		}
	}

	// Sem a pose neutra, use a arte de base mesmo se a triste ainda estiver no disco.
	delete(poses.Poses, "parado")
	if err := client.writePoseCache(poseCachePath(state, device), poses); err != nil {
		t.Fatal(err)
	}
	client.preparedPet = nil
	data.Health = ""
	if !bytes.Equal(r.sleepCanvas().Pix, r.paintPetRest(base, &data, "", false).Pix) {
		t.Fatal("a pose triste reapareceu sem a pose neutra")
	}
}

func TestDescansoUsaAncoraDoSaltoSemMudarRetomada(t *testing.T) {
	r := readerForPositionTest(t)
	path := filepath.Join(r.data, "salto.epub")
	writeIntegrationEPUB(t, path, "O salto")
	if err := r.chooseBook(path); err != nil {
		t.Fatal(err)
	}
	r.reading, r.language = true, "pt"
	r.settings = settingsJump
	r.readingJump = jumpForm{percent: true, value: "37.50"}
	if err := r.touchJump(context.Background(), jumpConfirm.Min); err != nil {
		t.Fatal(err)
	}
	at := r.activeAnchor()
	exact, ok := r.book.progressForAnchor(at)
	if !ok || exact.percent() != 37 || exact.percent() == r.pages[r.current].progress.percent() {
		t.Fatalf("salto sem diferença de percentual: %d / %d", exact, r.pages[r.current].progress)
	}
	// Referência visual: a mesma página começando exatamente na âncora escolhida.
	want := *r
	want.pages = append([]page(nil), r.pages...)
	want.pages[r.current].start = at
	want.pages[r.current].progress = exact
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), ink)
	data := &petPresentation{Name: "Pipo"}
	for name, render := range map[string]func(*reader) *image.Gray{
		"rodapé": func(a *reader) *image.Gray {
			return a.readingCanvas(false).SubImage(image.Rect(0, readingFooterTop, width, height)).(*image.Gray)
		},
		"livro":  func(a *reader) *image.Gray { return a.sleepCanvas() },
		"pet":    func(a *reader) *image.Gray { return a.paintPetRest(art, data, "", true) },
		"sessao": func(a *reader) *image.Gray { return a.paintSessionRest(art, data, sessionSummary{}) },
		"totais": func(a *reader) *image.Gray { return a.paintSessionRestWithTotals(art, "Pipo", "", &readingTotals{}) },
	} {
		if !bytes.Equal(render(r).Pix, render(&want).Pix) {
			t.Errorf("%s ignorou o progresso de 37%%", name)
		}
	}
	if saved, err := loadAnchor(r.position); err != nil || saved != at || r.activeAnchor() != at {
		t.Fatalf("retomada alterada: %+v, %v", saved, err)
	}
	r.loadReadingPosition()
	if r.viewAnchor != at || r.saved != r.current {
		t.Fatal("retomada perdeu a posição do salto")
	}
	for _, value := range []string{"0", "100"} {
		r.settings = settingsJump
		r.readingJump = jumpForm{percent: true, value: value}
		if err := r.touchJump(context.Background(), jumpConfirm.Min); err != nil {
			t.Fatal(err)
		}
		// O salto a 100% abre a última página sem marcar o livro como concluído.
		if got := r.restProgress(r.current); got != r.pages[r.current].progress {
			t.Fatalf("salto a %s%%: descanso=%d, página=%d", value, got, r.pages[r.current].progress)
		}
	}

}

func TestPercentualExibidoNosLimitesENaFaltaDeAncora(t *testing.T) {
	r := readerForPositionTest(t)
	r.reading = true
	r.pages[0].progress = 2300
	for _, at := range []anchor{{}, {Chapter: "ausente"}, {Chapter: "cap.xhtml", Byte: 999}} {
		r.viewAnchor = at
		if got := r.restProgress(0); got != 2300 {
			t.Errorf("sem âncora utilizável: %d", got)
		}
	}
	for value, want := range map[readingProgress]string{0: "0%", 1: "<1%", 99: "<1%", 100: "1%", 9999: "99%", 10000: "100%"} {
		if got := value.percentLabel(); got != want {
			t.Errorf("%d: %s, esperado %s", value, got, want)
		}
	}
}

func TestPetRestProgressMarkers(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	shade := color.Gray{Y: 112}
	rect(art, image.Rect(300, 400, 480, 580), shade)
	source := petRestArt(art)
	for _, reading := range []bool{false, true} {
		y := 1190
		if reading {
			y = 1184
		}
		for _, bp := range []int{0, 1, 99, 2500, 4999, 5000, 7500, 10000} {
			frame := blank()
			paintPetProgress(frame, style, "Teste", &bp, reading, art, source, 0, 0)
			x := 120 + (1016*bp+5000)/10000
			if frame.GrayAt(x, y+12) != shade {
				t.Fatalf("sem pet na posição %d, livro=%v", bp, reading)
			}
			for _, mark := range []int{374, 628, 882} {
				if frame.GrayAt(mark, y+37) != ink {
					t.Fatalf("marco %d coberto em %d", mark, bp)
				}
			}
			if bp == 0 && frame.GrayAt(628, y+12) != white || bp == 10000 && frame.GrayAt(628, y+12) != ink {
				t.Fatal("preenchimento nas extremidades")
			}
		}
		empty := blank()
		paintPetProgress(empty, style, "Teste", nil, reading, art, source, 0, 0)
		for _, bp := range []int{-1, 10001} {
			frame := blank()
			paintPetProgress(frame, style, "Teste", &bp, reading, art, source, 0, 0)
			if !bytes.Equal(frame.Pix, empty.Pix) || frame.GrayAt(628, y+37) != white {
				t.Fatal("marco sem progresso válido")
			}
		}
	}
}

func TestPetRestHalfway(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(321, 411, 551, 668), ink)
	for lang, labels := range petRestTranslations {
		r := reader{style: style, language: lang, labels: translations[lang], reading: true, book: &book{key: "a", title: strings.Repeat("gênero y página ", 20)}, pages: []page{{progress: 4999}}}
		bp := 4000
		data := petPresentation{Progress: &bp}
		render := func(reading bool) *image.Gray { return r.paintPetRest(art, &data, "", reading) }
		bubble := func(im *image.Gray) []byte { return im.Pix[240*im.Stride : 367*im.Stride] }
		general, book := render(false), render(true)
		bp = 5000
		r.pages[0].progress = 5100
		if got := r.paintPetRest(blank(), &data, "", true); !bytes.Equal(got.Pix, blank().Pix) {
			t.Fatal("arte vazia alterada")
		}
		notice := render(true)
		if labels.halfway == "" || measure(style.shelfHeading, labels.halfway) > width-2*margin ||
			bytes.Equal(bubble(notice), bubble(book)) || !bytes.Equal(bubble(book), bubble(render(true))) {
			t.Fatalf("%s: aviso do livro ausente, truncado ou repetido", lang)
		}
		if !bytes.Equal(bubble(notice), bubble(render(false))) || !bytes.Equal(bubble(general), bubble(render(false))) {
			t.Fatalf("%s: aviso geral não é independente", lang)
		}
		r.book.key = "outro"
		if !bytes.Equal(bubble(book), bubble(render(true))) {
			t.Fatal("livro novo já acima da metade")
		}
		// Um título truncado não pode apagar o percentual nem invadir a miniatura.
		r.pages[0].progress = 10000
		long := render(true)
		r.book.title = ""
		short := render(true)
		x := 1160 - measure(style.shelfHeading, "100%")
		for y := 1108; y < 1230; y++ {
			start := y*long.Stride + x
			if !bytes.Equal(long.Pix[start:start+1160-x], short.Pix[start:start+1160-x]) {
				t.Fatalf("%s: título sobre a porcentagem", lang)
			}
		}
	}
}

func linkedPetRestReader(t *testing.T) (*reader, string) {
	t.Helper()
	client := paired2346(t)
	key, err := integrationBookKey(partial2346, client.device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	client.links = editionLinks{path: pairingCachePath(client.statePath, client.device, "vinculos"), books: map[string]bool{key: true}, refs: map[string]string{key: "ref"}}
	return &reader{integrationSync: client, data: t.TempDir(), reading: true, book: &book{key: "livro", partialKey: partial2346}, pages: []page{{progress: 4900}, {progress: 5100}}}, key
}

func TestPetRestFirstSessionCrossing(t *testing.T) {
	r, key := linkedPetRestReader(t)
	r.trackReadingSession(time.Now())
	bp := 5000
	if !r.crossedRestHalf(&bp, true, key) || r.crossedRestHalf(&bp, true, key) {
		t.Fatal("cruzamento na primeira sessão")
	}
	r.integrationSync.device.Account = "c_0123456789abcdee"
	if r.crossedRestHalf(&bp, true, key) {
		t.Fatal("outra conta herdou o marco")
	}
}

func TestPetRestHalfAfterSessionSummary(t *testing.T) {
	r, key := linkedPetRestReader(t)
	start := time.Now()
	r.trackReadingSession(start)
	r.current = 1
	end := start.Add(time.Minute)
	r.trackReadingSession(end)
	if persist := r.prepareReadingSessionEnd(end); persist == nil {
		t.Fatal("faltou fechar a primeira sessão vinculada")
	}
	if _, show := r.sessionRest(end); !show {
		t.Fatal("o fecho deveria preceder o descanso Pet")
	}
	next := end.Add(sessionRestWindow + time.Second)
	r.trackReadingSession(next)
	if _, show := r.sessionRest(next); show || r.session.first != 5100 {
		t.Fatal("esperava nova sessão em 51% sem fecho visível")
	}
	bp := int(r.restProgress(r.current))
	if !r.crossedRestHalf(&bp, true, key) {
		t.Fatal("o fecho da sessão perdeu o aviso de metade")
	}
	if r.crossedRestHalf(&bp, true, key) {
		t.Fatal("aviso repetido sem novo cruzamento")
	}
}

// A entrada USB recria a sessão. Nem mesmo a preservação de last deve
// ser necessária para manter um aviso ainda não exibido.
func TestPetRestHalfAfterSessionReset(t *testing.T) {
	for _, tc := range []struct {
		name                string
		initialPage         int
		summary, wantNotice bool
	}{
		{name: "descanso em 49%", wantNotice: true},
		{name: "cruzamento pendente atrás do fecho", summary: true, wantNotice: true},
		{name: "livro iniciado em 51%", initialPage: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, key := linkedPetRestReader(t)
			r.current = tc.initialPage
			start := time.Now()
			r.trackReadingSession(start)
			if tc.summary {
				r.current = 1
				end := start.Add(time.Minute)
				r.trackReadingSession(end)
				r.prepareReadingSessionEnd(end)
				if _, show := r.sessionRest(end); !show {
					t.Fatal("sem fecho de sessão")
				}
			} else {
				bp := int(r.restProgress(r.current))
				if r.crossedRestHalf(&bp, true, key) {
					t.Fatal("aviso sem cruzamento")
				}
			}
			r.session = localReadingSession{}
			r.current = 1
			r.trackReadingSession(start.Add(time.Minute + sessionRestWindow + time.Second))
			bp := int(r.restProgress(r.current))
			if got := r.crossedRestHalf(&bp, true, key); got != tc.wantNotice {
				t.Fatalf("aviso após recriar a sessão: %t", got)
			}
			r.session = localReadingSession{}
			if r.crossedRestHalf(&bp, true, key) {
				t.Fatal("aviso repetido")
			}
		})
	}
}

func TestPetRestHalfIsolatedByReader(t *testing.T) {
	first, other := new(reader), new(reader)
	below, above := 4900, 5100
	first.crossedRestHalf(&below, false, "")
	if other.crossedRestHalf(&above, false, "") {
		t.Fatal("outro leitor recebeu o aviso geral")
	}
	first.session = localReadingSession{}
	// Duas consultas simultâneas ao mesmo descanso só podem consumir um aviso.
	results := make(chan bool, 2)
	for range 2 {
		go func() { results <- first.crossedRestHalf(&above, false, "") }()
	}
	if a, b := <-results, <-results; a == b {
		t.Fatalf("esperava um único aviso, recebi %v e %v", a, b)
	}
}

func fechoReader(t *testing.T, dir string, pair bool) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{style: style, language: "pt", labels: translations["pt"], data: dir,
		reading: true, bookPath: "livro.epub",
		book:  &book{key: "livro", partialKey: strings.Repeat("12", 16), title: "Dom Casmurro", author: "Machado de Assis"},
		pages: []page{{progress: 2000}},
	}
	if !pair {
		return r
	}
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_0123456789abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	state := filepath.Join(dir, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	key, err := integrationBookKey(r.book.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	client.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "ref"})
	r.integrationSync = client
	return r
}

func TestFechoSemVinculoConvidaVincular(t *testing.T) {
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)

	semConta := fechoReader(t, t.TempDir(), false)
	semConta.session.last = sessionSummary{Book: "livro", Ended: now.Add(-2 * time.Minute), Minutes: 12}
	if !semConta.restSessionVisible(now) {
		t.Fatal("o fecho deve aparecer dentro da janela para a sessão local sem vínculo")
	}
	if invite := semConta.restLinkInvite(); invite != "Pareie o Reader e vincule o livro para ter estatísticas." {
		t.Fatalf("sem conta o convite deve convidar a parear e vincular: %q", invite)
	}
	if cards := semConta.bookRestCards(now); len(cards) != 1 || cards[0].value != "12 min" {
		t.Fatalf("a versão neutra mantém só os minutos da sessão: %+v", cards)
	}

	semVinculo := fechoReader(t, t.TempDir(), true)
	semVinculo.book.partialKey = strings.Repeat("34", 16)
	semVinculo.session.last = sessionSummary{Book: "livro", Ended: now.Add(-2 * time.Minute), Minutes: 12}
	if invite := semVinculo.restLinkInvite(); invite != "Vincule o livro no app FlipKin para ter estatísticas." {
		t.Fatalf("com conta e livro sem vínculo o convite deve apontar o app: %q", invite)
	}

	vinculado := fechoReader(t, t.TempDir(), true)
	vinculado.session.last = sessionSummary{Book: "livro", Account: "c_0123456789abcdef", Ended: now.Add(-2 * time.Minute), Minutes: 12}
	if invite := vinculado.restLinkInvite(); invite != "" {
		t.Fatalf("com vínculo não há convite: %q", invite)
	}
}

func TestFechoJanelaLivroEConta(t *testing.T) {
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	r := fechoReader(t, t.TempDir(), false)
	r.session.last = sessionSummary{Book: "livro", Ended: now.Add(-sessionRestWindow), Minutes: 12}
	if !r.restSessionVisible(now) {
		t.Fatal("no limite exato da janela o fecho ainda aparece")
	}
	r.session.last.Ended = now.Add(-sessionRestWindow - time.Second)
	if r.restSessionVisible(now) {
		t.Fatal("fora da janela de 5 minutos o fecho não aparece")
	}
	r.session.last.Ended = now.Add(time.Minute)
	if r.restSessionVisible(now) {
		t.Fatal("sessão terminando no futuro não mostra fecho")
	}
	r.session.last.Ended = now.Add(-time.Minute)
	r.session.last.Book = "outro"
	if r.restSessionVisible(now) {
		t.Fatal("sessão de outro livro não mostra fecho")
	}
	r.session.last.Book = "livro"
	r.session.last.Minutes = 0
	if r.restSessionVisible(now) {
		t.Fatal("sessão sem minutos não mostra fecho")
	}

	trocada := fechoReader(t, t.TempDir(), true)
	trocada.session.last = sessionSummary{Book: "livro", Account: "c_f0f0f0f0f0f0f0f0", Ended: now.Add(-time.Minute), Minutes: 12}
	if trocada.restSessionVisible(now) {
		t.Fatal("conta trocada não mostra o fecho da conta anterior")
	}
}

func TestFechoDiscretaOmiteTudo(t *testing.T) {
	now := time.Now()
	r := fechoReader(t, t.TempDir(), true)
	r.session.last = sessionSummary{Book: "livro", Account: "c_0123456789abcdef", Ended: now.Add(-time.Minute), Minutes: 12}
	r.deviceOptions.RestMode = restDiscrete
	frame := r.paintSleepCanvas(func() *image.Gray { return nil })
	if !bytes.Equal(frame.Pix, r.standardSleepCanvas().Pix) {
		t.Fatal("Discreta dentro da janela do fecho deve omitir título, autor, posição e números")
	}
}

func TestFechoConviteCabeNosTresIdiomas(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const lineWidth = width - 96 - 96
	r := fechoReader(t, t.TempDir(), false)
	for _, lang := range []string{"pt", "en", "es"} {
		r.language = lang
		for _, invite := range []string{r.restLinkInvite(), r.pairingText("Vincule o livro no app FlipKin para ter estatísticas.", "Link the book in the FlipKin app for statistics.", "Vincula el libro en la app FlipKin para ver estadísticas.")} {
			lines := clippedLinesMax(style.detail, invite, lineWidth, 2)
			if len(lines) == 0 || len(lines) > 2 {
				t.Fatalf("%s: convite em %d linhas", lang, len(lines))
			}
			for _, line := range lines {
				if measure(style.detail, line) > lineWidth {
					t.Fatalf("%s: linha excede a largura: %q", lang, line)
				}
			}
		}
	}
}

func TestFechoSemCapaNaoQuebra(t *testing.T) {
	r := fechoReader(t, t.TempDir(), false)
	r.session.last = sessionSummary{Book: "livro", Ended: time.Now().Add(-time.Minute), Minutes: 12}
	frame := r.paintBookRest(0, time.Now(), nil)
	if frame == nil {
		t.Fatal("sem capa o fecho deve pintar a tela normalmente")
	}
}

func tintaNaFaixa(canvas *image.Gray, y0, y1 int) int {
	count := 0
	for y := y0; y < y1; y++ {
		for x := 96; x < width-96; x++ {
			if canvas.GrayAt(x, y).Y != white.Y {
				count++
			}
		}
	}
	return count
}

func TestFechoConvitePintadoNaTela(t *testing.T) {
	now := time.Now()
	semVinculo := fechoReader(t, t.TempDir(), false)
	semVinculo.session.last = sessionSummary{Book: "livro", Ended: now.Add(-time.Minute), Minutes: 12}
	frame := semVinculo.paintBookRest(0, now, nil)
	if tintaNaFaixa(frame, 1515, 1600) == 0 {
		t.Fatal("sem vínculo o convite deve aparecer pintado abaixo dos cartões")
	}

	vinculado := fechoReader(t, t.TempDir(), true)
	vinculado.session.last = sessionSummary{Book: "livro", Account: "c_0123456789abcdef", Ended: now.Add(-time.Minute), Minutes: 12}
	linked := vinculado.paintBookRest(0, now, nil)
	if tintaNaFaixa(linked, 1515, 1600) != 0 {
		t.Fatal("com vínculo não há convite na tela")
	}

	fora := fechoReader(t, t.TempDir(), false)
	fora.session.last = sessionSummary{Book: "livro", Ended: now.Add(-sessionRestWindow - time.Minute), Minutes: 12}
	expired := fora.paintBookRest(0, now, nil)
	if tintaNaFaixa(expired, 1515, 1600) != 0 {
		t.Fatal("fora da janela não há convite na tela")
	}
}

func TestDescansoQuadro1SemanaMetasFolgasPTENES(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	today, seq, folgas, progress := 42, 12, 2, 6200
	goalV, goalD := 30, 42
	goal := petGoal{Value: &goalV, Done: &goalD}
	data := petPresentation{
		Name: "Traça", Date: "2027-01-02", Health: "bem", Progress: &progress,
		Today: &today, Sequence: &seq, TimeOff: &folgas,
		Goals: &petGoals{Day: &goal},
		Week: []petDayPages{
			{Day: "2026-12-27", Pages: intPtr(10)},
			{Day: "2026-12-28", Pages: intPtr(8)},
			{Day: "2026-12-29", Pages: intPtr(5)},
			{Day: "2026-12-30", Pages: intPtr(12)},
			{Day: "2026-12-31", Pages: intPtr(0)},
			{Day: "2027-01-01", Pages: intPtr(7)},
			{Day: "2027-01-02", Pages: intPtr(42)},
		},
		Total: petReadingStats{Minutes: intPtr(120), Days: intPtr(18)},
	}
	out := os.Getenv("CR900000023_PNG_OUT")
	if out == "" {
		out = t.TempDir()
	} else if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{style: style, language: lang, labels: translations[lang]}
		canvas := r.paintPetRest(art, &data, "", false)
		if canvas == nil {
			t.Fatalf("%s: sem canvas", lang)
		}
		// Confirma que a composição mudou em relação ao caso sem campos novos.
		legacy := data
		legacy.Today, legacy.Sequence, legacy.TimeOff, legacy.Goals, legacy.Week = nil, nil, nil, nil, nil
		old := r.paintPetRest(art, &legacy, "", false)
		if bytes.Equal(canvas.Pix, old.Pix) {
			t.Fatalf("%s: quadro com semana/metas/folgas não deveria ser igual ao legado", lang)
		}
		name := filepath.Join(out, "quadro1-descanso-"+lang+".png")
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, canvas); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("png: %s", name)
	}
}

func darkBounds(canvas *image.Gray, area image.Rectangle) image.Rectangle {
	b := image.Rectangle{}
	for y := area.Min.Y; y < area.Max.Y && y < canvas.Bounds().Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X && x < canvas.Bounds().Max.X; x++ {
			if canvas.GrayAt(x, y).Y < 250 {
				p := image.Pt(x, y)
				r := image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}
				if b.Empty() {
					b = r
				} else {
					b = b.Union(r)
				}
			}
		}
	}
	return b
}

func TestDescansoCacheOutraDataOmiteProgressoDaConta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	var petPNG bytes.Buffer
	if err := png.Encode(&petPNG, art); err != nil {
		t.Fatal(err)
	}
	oldDate := time.Now().AddDate(0, 0, -5).Format(time.DateOnly)
	today, seq, folgas, progress := 42, 12, 2, 6200
	goalV, goalD := 30, 42
	week := []petDayPages{
		{Day: "2026-12-27", Pages: intPtr(10)},
		{Day: "2026-12-28", Pages: intPtr(8)},
		{Day: "2026-12-29", Pages: intPtr(5)},
		{Day: "2026-12-30", Pages: intPtr(12)},
		{Day: "2026-12-31", Pages: intPtr(0)},
		{Day: "2027-01-01", Pages: intPtr(7)},
		{Day: "2027-01-02", Pages: intPtr(42)},
	}
	cached := petPresentation{
		Name: "Traça", Date: oldDate, Health: "bem", Progress: &progress,
		Today: &today, Sequence: &seq, TimeOff: &folgas,
		Goals: &petGoals{Day: &petGoal{Value: &goalV, Done: &goalD}},
		Week:  week,
		Total: petReadingStats{Minutes: intPtr(120), Days: intPtr(18)},
	}
	if err := client.updatePetCache(petCachePath(state, device), petCache{
		Version: "0123456789ab", PNG: petPNG.Bytes(), Presentation: &cached,
	}); err != nil {
		t.Fatal(err)
	}
	client.preparedPet = loadPreparedRestPet(state, nil)

	want := cached
	want.Today, want.Goals, want.Week, want.Sequence, want.TimeOff = nil, nil, nil, nil, nil

	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{style: style, language: lang, labels: translations[lang], integrationSync: client}
		r.deviceOptions.RestMode = restPet
		got := r.sleepCanvas()
		expected := r.paintPetRest(art, &want, "", false)
		if !bytes.Equal(got.Pix, expected.Pix) {
			t.Fatalf("%s: cache de outra data (%s) não pode exibir hoje, meta, semana, sequência ou folgas como atuais", lang, oldDate)
		}
		withStale := r.paintPetRest(art, &cached, "", false)
		if bytes.Equal(got.Pix, withStale.Pix) {
			t.Fatalf("%s: sleepCanvas exibiu dados antigos da conta", lang)
		}
	}
	if client.preparedPet.cache.Presentation.Today == nil || len(client.preparedPet.cache.Presentation.Week) != 7 {
		t.Fatal("a sanitização da tela não deve mutar o cache em memória")
	}
}

func TestDescansoSingularPaginasMetasFolgasSequencia(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	one, two, progress := 1, 2, 5000
	data1 := petPresentation{
		Name: "Traça", Date: "2027-01-02", Progress: &progress,
		Today: &one, Sequence: &one, TimeOff: &one,
		Goals: &petGoals{Day: &petGoal{Value: &one, Done: &one}},
	}
	data2 := petPresentation{
		Name: "Traça", Date: "2027-01-02", Progress: &progress,
		Today: &two, Sequence: &two, TimeOff: &two,
		Goals: &petGoals{Day: &petGoal{Value: &two, Done: &two}},
	}
	findDivY := func(canvas *image.Gray) int {
		paintedTop := 0
		for y := 820; y < 1200; y++ {
			if canvas.GrayAt(100, y).Y < 50 && canvas.GrayAt(1150, y).Y < 50 && canvas.GrayAt(600, y).Y < 50 {
				paintedTop = y
				break
			}
		}
		if paintedTop == 0 {
			return 0
		}
		for y := paintedTop + 120; y < paintedTop+400; y++ {
			// A linha divisória tem x=96..1156 escuro com 4px maciços (y..y+3) e x=84 branco interno.
			if canvas.GrayAt(98, y).Y < 50 && canvas.GrayAt(1154, y).Y < 50 && canvas.GrayAt(98, y+2).Y < 50 && canvas.GrayAt(84, y).Y == white.Y {
				return y
			}
		}
		return 0
	}
	containsGlyphBox := func(canvas *image.Gray, face font.Face, text string, shade color.Gray, search image.Rectangle) bool {
		ref := blank()
		write(ref, face, 100, 100, text, shade)
		gb := darkBounds(ref, image.Rect(0, 0, 1200, 200))
		if gb.Empty() {
			return false
		}
		w, h := gb.Dx(), gb.Dy()
		for sy := search.Min.Y; sy <= search.Max.Y-h; sy++ {
			for sx := search.Min.X; sx <= search.Max.X-w; sx++ {
				match := true
				for dy := 0; dy < h && match; dy++ {
					for dx := 0; dx < w; dx++ {
						if canvas.GrayAt(sx+dx, sy+dy) != ref.GrayAt(gb.Min.X+dx, gb.Min.Y+dy) {
							match = false
							break
						}
					}
				}
				if match {
					return true
				}
			}
		}
		return false
	}

	for _, tc := range []struct {
		lang                 string
		wantPage1, badPage1  string
		wantGoal1, badGoal1  string
		wantOff1, badOff1    string
		wantPage2, wantGoal2 string
	}{
		{"pt", "1 pág.", "", "meta de 1 pág.", "", "Folgas: 1 disponível", "Folgas: 1 disponíveis", "2 pág.", "meta de 2 pág."},
		{"en", "1 page", "1 pages", "goal 1 page", "goal 1 pages", "Time off: 1 available", "", "2 pages", "goal 2 pages"},
		{"es", "1 pág.", "1 págs.", "meta 1 pág.", "meta 1 págs.", "Días libres: 1 disponible", "Días libres: 1 disponibles", "2 págs.", "meta 2 págs."},
	} {
		r := reader{style: style, language: tc.lang, labels: translations[tc.lang]}
		c1 := r.paintPetRest(art, &data1, "", false)
		div1 := findDivY(c1)
		if div1 == 0 {
			t.Fatalf("%s: divisória não encontrada", tc.lang)
		}
		band1 := image.Rect(90, div1, 1164, div1+220)
		if !containsGlyphBox(c1, style.shelfHeading, tc.wantPage1, ink, band1) {
			t.Fatalf("%s: canvas não contém %q", tc.lang, tc.wantPage1)
		}
		if tc.badPage1 != "" && containsGlyphBox(c1, style.shelfHeading, tc.badPage1, ink, band1) {
			t.Fatalf("%s: canvas contém plural indevido %q", tc.lang, tc.badPage1)
		}
		if !containsGlyphBox(c1, style.detail, tc.wantGoal1, muted, band1) {
			t.Fatalf("%s: canvas não contém %q", tc.lang, tc.wantGoal1)
		}
		if tc.badGoal1 != "" && containsGlyphBox(c1, style.detail, tc.badGoal1, muted, band1) {
			t.Fatalf("%s: canvas contém meta plural indevida %q", tc.lang, tc.badGoal1)
		}
		if !containsGlyphBox(c1, style.detail, tc.wantOff1, ink, band1) {
			t.Fatalf("%s: canvas não contém %q", tc.lang, tc.wantOff1)
		}
		if tc.badOff1 != "" && containsGlyphBox(c1, style.detail, tc.badOff1, ink, band1) {
			t.Fatalf("%s: canvas contém folga plural indevida %q", tc.lang, tc.badOff1)
		}

		c2 := r.paintPetRest(art, &data2, "", false)
		div2 := findDivY(c2)
		band2 := image.Rect(90, div2+4, 1164, div2+200)
		if !containsGlyphBox(c2, style.shelfHeading, tc.wantPage2, ink, band2) {
			t.Fatalf("%s: canvas não contém %q", tc.lang, tc.wantPage2)
		}
		if !containsGlyphBox(c2, style.detail, tc.wantGoal2, muted, band2) {
			t.Fatalf("%s: canvas não contém %q", tc.lang, tc.wantGoal2)
		}
	}
}

func TestDescansoMetaSemValorFeitoOmiteHojeEBarra(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	goalV, seq, folgas, progress := 30, 1, 1, 6200
	data := petPresentation{
		Name: "Traça", Date: "2027-01-02", Health: "fome", Progress: &progress,
		Sequence: &seq, TimeOff: &folgas,
		Goals: &petGoals{Day: &petGoal{Value: &goalV}},
		Total: petReadingStats{Minutes: intPtr(120), Days: intPtr(18)},
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{style: style, language: lang, labels: translations[lang]}
		canvas := r.paintPetRest(art, &data, "", false)
		paintedTop, divY := 0, 0
		for y := 820; y < 1200; y++ {
			if canvas.GrayAt(100, y).Y < 50 && canvas.GrayAt(1150, y).Y < 50 && canvas.GrayAt(600, y).Y < 50 {
				paintedTop = y
				break
			}
		}
		for y := paintedTop + 120; y < paintedTop+400; y++ {
			if canvas.GrayAt(98, y).Y < 50 && canvas.GrayAt(1154, y).Y < 50 && canvas.GrayAt(98, y+2).Y < 50 && canvas.GrayAt(84, y).Y == white.Y {
				divY = y
				break
			}
		}
		if divY == 0 {
			t.Fatalf("%s: divisória não encontrada", lang)
		}
		// Na primeira faixa abaixo da divisória (onde ficaria "HOJE" e a barra da meta),
		// à esquerda (x=96..500) não pode haver tinta ("HOJE" nem barra vazia).
		leftSide := darkBounds(canvas, image.Rect(96, divY+6, 500, divY+45))
		if !leftSide.Empty() {
			t.Fatalf("%s: meta sem valor feito pintou HOJE ou barra vazia à esquerda: %v", lang, leftSide)
		}
		// À direita deve aparecer somente o texto da meta.
		rightSide := darkBounds(canvas, image.Rect(700, divY+6, 1160, divY+45))
		if rightSide.Empty() {
			t.Fatalf("%s: meta sem valor feito deveria exibir o texto da meta à direita", lang)
		}
	}
}

func TestDescansoQuadro1SemSobreposicao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	today, seq, folgas, progress, one := 42, 12, 2, 6200, 1
	goalV, goalD := 30, 42
	goal := petGoal{Value: &goalV, Done: &goalD}
	base := petPresentation{
		Name: "Traça", Date: "2027-01-02", Health: "fome", Progress: &progress,
		Today: &today, Sequence: &seq, TimeOff: &folgas,
		Goals: &petGoals{Day: &goal},
		Week: []petDayPages{
			{Day: "2026-12-27", Pages: intPtr(10)},
			{Day: "2026-12-28", Pages: intPtr(8)},
			{Day: "2026-12-29", Pages: intPtr(5)},
			{Day: "2026-12-30", Pages: intPtr(12)},
			{Day: "2026-12-31", Pages: intPtr(0)},
			{Day: "2027-01-01", Pages: intPtr(7)},
			{Day: "2027-01-02", Pages: intPtr(42)},
		},
		Total: petReadingStats{Minutes: intPtr(120), Days: intPtr(18)},
	}
	type variant struct {
		name string
		data petPresentation
	}
	variants := []variant{{"full", base}}

	singular := base
	singular.Today, singular.Sequence, singular.TimeOff = &one, &one, &one
	singular.Goals = &petGoals{Day: &petGoal{Value: &one, Done: &one}}
	variants = append(variants, variant{"singular", singular})

	noprog := base
	noprog.Progress = nil
	variants = append(variants, variant{"noprog", noprog})

	noWeek := base
	noWeek.Week = nil
	variants = append(variants, variant{"noweek", noWeek})

	noFolgas := base
	noFolgas.TimeOff = nil
	variants = append(variants, variant{"nofolgas", noFolgas})

	partial := base
	partial.Week, partial.TimeOff, partial.Goals = nil, nil, nil
	partial.Sequence = &one
	variants = append(variants, variant{"partial", partial})

	seqOnly := base
	seqOnly.Today, seqOnly.Goals, seqOnly.Week, seqOnly.TimeOff = nil, nil, nil, nil
	seqOnly.Sequence = &one
	variants = append(variants, variant{"seqonly", seqOnly})

	goalNoDone := base
	goalNoDone.Today = nil
	goalNoDone.Sequence, goalNoDone.TimeOff = &one, &one
	goalNoDone.Goals = &petGoals{Day: &petGoal{Value: &goalV}}
	variants = append(variants, variant{"goalnodone", goalNoDone})

	noCards := base
	noCards.Total = petReadingStats{}
	noCards.Health = ""
	noCards.Sequence, noCards.TimeOff = &one, &one
	variants = append(variants, variant{"nocards", noCards})

	legacy := base
	legacy.Today, legacy.Goals, legacy.Week, legacy.TimeOff, legacy.Sequence = nil, nil, nil, nil, nil
	variants = append(variants, variant{"legacy", legacy})

	empty := petPresentation{Name: "Traça", Date: "2027-01-02"}
	variants = append(variants, variant{"empty", empty})

	zero := 0
	zeroed := base
	zeroed.Today, zeroed.Sequence, zeroed.TimeOff = &zero, &zero, &zero
	zgV, zgD := 30, 0
	zeroGoal := petGoal{Value: &zgV, Done: &zgD}
	zeroed.Goals = &petGoals{Day: &zeroGoal}
	zeroWeek := make([]petDayPages, len(base.Week))
	copy(zeroWeek, base.Week)
	for i := range zeroWeek {
		v := 0
		zeroWeek[i].Pages = &v
	}
	zeroed.Week = zeroWeek
	variants = append(variants, variant{"zeros", zeroed})

	out := os.Getenv("CR900000023_PNG_OUT")
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, lang := range []string{"pt", "en", "es"} {
		for _, v := range variants {
			t.Run(lang+"/"+v.name, func(t *testing.T) {
				r := reader{style: style, language: lang, labels: translations[lang]}
				canvas := r.paintPetRest(art, &v.data, "", false)

				if out != "" {
					name := filepath.Join(out, v.name+"-"+lang+".png")
					f, err := os.Create(name)
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, canvas); err != nil {
						f.Close()
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}

				// 1. Detecta o topo real da moldura pintada (linha escura larga >= 800 px abaixo do pet).
				paintedTop := 0
				for y := 820; y < 1200; y++ {
					dark := 0
					for x := 72; x < 1180; x++ {
						if canvas.GrayAt(x, y).Y < 50 {
							dark++
						}
					}
					if dark > 800 {
						paintedTop = y
						break
					}
				}
				if paintedTop == 0 {
					t.Fatalf("%s/%s: borda superior da moldura não encontrada", lang, v.name)
				}

				// 2. O pet e o nome "Traça" devem estar visíveis e inteiramente acima da moldura, com folga, sem sobreposição (inclusive na faixa y=800..1100).
				spriteBottom := 0
				for y := 400; y < paintedTop; y++ {
					if canvas.GrayAt(width/2, y).Y == 140 {
						spriteBottom = y + 1
					}
				}
				if spriteBottom == 0 {
					t.Fatalf("%s/%s: sprite do pet não encontrado acima da moldura (topo=%d)", lang, v.name, paintedTop)
				}
				gapSpriteToName := darkBounds(canvas, image.Rect(200, spriteBottom, width-200, spriteBottom+10))
				if !gapSpriteToName.Empty() {
					t.Fatalf("%s/%s: nome ou moldura sobrepõe a arte do pet (spriteBottom=%d, topo moldura=%d): %v", lang, v.name, spriteBottom, paintedTop, gapSpriteToName)
				}
				nameY := 1060
				if paintedTop < 1000 {
					nameY = 850
				}
				nameRef := blank()
				write(nameRef, style.shelfHeading, (width-measure(style.shelfHeading, v.data.Name))/2, nameY, v.data.Name, ink)
				nameBounds := darkBounds(nameRef, image.Rect(200, spriteBottom+10, width-200, paintedTop-10))
				if nameBounds.Empty() {
					t.Fatalf("%s/%s: nome do pet fora da faixa entre sprite (%d) e moldura (%d)", lang, v.name, spriteBottom, paintedTop)
				}
				for py := nameBounds.Min.Y - 4; py < nameBounds.Max.Y+4; py++ {
					for px := nameBounds.Min.X - 4; px < nameBounds.Max.X+4; px++ {
						if canvas.GrayAt(px, py) != nameRef.GrayAt(px, py) {
							t.Fatalf("%s/%s: nome do pet coberto ou sobreposto em (%d,%d) (moldura topo=%d)", lang, v.name, px, py, paintedTop)
						}
					}
				}
				gapBeforePanel := darkBounds(canvas, image.Rect(64, paintedTop-12, 1188, paintedTop))
				if !gapBeforePanel.Empty() {
					t.Fatalf("%s/%s: pet ou nome encosta no topo da moldura (y=%d): %v", lang, v.name, paintedTop, gapBeforePanel)
				}

				// 3. Detecta a linha divisória horizontal pintada dentro da moldura (largura ~1060 px, abaixo do título/barra de progresso).
				divY := 0
				for y := paintedTop + 120; y < paintedTop+400; y++ {
					// A linha divisória começa em x=96..1156, com 4px maciços e x=84 branco dentro da moldura.
					if canvas.GrayAt(98, y).Y < 50 && canvas.GrayAt(1154, y).Y < 50 && canvas.GrayAt(98, y+2).Y < 50 && canvas.GrayAt(84, y).Y == white.Y {
						divY = y
						break
					}
				}
				if divY == 0 {
					t.Fatalf("%s/%s: linha divisória não encontrada abaixo do progresso (moldura topo=%d)", lang, v.name, paintedTop)
				}
				afterDivider := darkBounds(canvas, image.Rect(96, divY+4, 1156, divY+12))
				if !afterDivider.Empty() {
					t.Fatalf("%s/%s: texto encosta ou cruza a linha divisória (divY=%d): %v", lang, v.name, divY, afterDivider)
				}

				// 4. Se houver barra da meta (retângulo largo entre x=96 e x=1156 abaixo do texto HOJE), exige faixa branca contínua acima e abaixo dela.
				hasDone := v.data.Today != nil || (v.data.Goals != nil && v.data.Goals.Day != nil && v.data.Goals.Day.Done != nil)
				hasGoal := v.data.Goals != nil && v.data.Goals.Day != nil && v.data.Goals.Day.Value != nil
				if v.data.hasAccountProgress() && hasDone && hasGoal {
					barTop := 0
					for y := divY + 20; y < divY+100; y++ {
						if canvas.GrayAt(96, y).Y < 50 && canvas.GrayAt(1155, y).Y < 50 && canvas.GrayAt(600, y).Y < 50 {
							barTop = y
							break
						}
					}
					if barTop == 0 {
						t.Fatalf("%s/%s: barra da meta não encontrada abaixo de divY=%d", lang, v.name, divY)
					}
					aboveBar := darkBounds(canvas, image.Rect(96, barTop-6, 1156, barTop))
					if !aboveBar.Empty() {
						t.Fatalf("%s/%s: descendente do texto invade a barra da meta (barTop=%d): %v", lang, v.name, barTop, aboveBar)
					}
					belowBar := darkBounds(canvas, image.Rect(96, barTop+14, 1156, barTop+20))
					if !belowBar.Empty() {
						t.Fatalf("%s/%s: linha abaixo encosta na barra da meta (barBottom=%d): %v", lang, v.name, barTop+14, belowBar)
					}
				}

				// 5. Detecta a borda inferior real da sombra da moldura e a data logo abaixo.
				shadowBottom := 0
				for y := height - 1; y > divY+50; y-- {
					dark := 0
					for x := 76; x < 1188; x++ {
						if canvas.GrayAt(x, y).Y < 50 {
							dark++
						}
					}
					if dark > 800 {
						shadowBottom = y + 1
						break
					}
				}
				if shadowBottom == 0 {
					t.Fatalf("%s/%s: sombra inferior da moldura não encontrada", lang, v.name)
				}
				panelBottom := shadowBottom - 12
				date := darkBounds(canvas, image.Rect(64, shadowBottom, 1200, height))
				if date.Empty() {
					t.Fatalf("%s/%s: sem data abaixo da moldura (sombra=%d)", lang, v.name, shadowBottom)
				}
				if date.Min.Y-shadowBottom < 20 {
					t.Fatalf("%s/%s: data muito próxima da sombra da moldura: sombra=%d data.Min.Y=%d (folga=%d px)", lang, v.name, shadowBottom, date.Min.Y, date.Min.Y-shadowBottom)
				}
				if date.Max.Y > height-20 {
					t.Fatalf("%s/%s: data cruza a borda inferior da tela: %v", lang, v.name, date)
				}

				// 6. Conteúdo interno não vaza nem encosta na borda inferior interna da moldura (panelBottom-6).
				innerContent := darkBounds(canvas, image.Rect(96, divY+4, 1156, panelBottom-6))
				if innerContent.Empty() {
					t.Fatalf("%s/%s: sem conteúdo abaixo da divisória", lang, v.name)
				}
				if innerContent.Min.X < 76 || innerContent.Max.X > 1176 {
					t.Fatalf("%s/%s: conteúdo fora da moldura horizontal: %v", lang, v.name, innerContent)
				}
				beforeBottomBorder := darkBounds(canvas, image.Rect(96, panelBottom-12, 1156, panelBottom-6))
				if !beforeBottomBorder.Empty() {
					t.Fatalf("%s/%s: conteúdo encosta na borda inferior interna da moldura: %v", lang, v.name, beforeBottomBorder)
				}
			})
		}
	}
}
