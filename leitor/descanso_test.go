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
			paintPetProgress(frame, style, "Teste", &bp, reading, art, source, 0)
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
		paintPetProgress(empty, style, "Teste", nil, reading, art, source, 0)
		for _, bp := range []int{-1, 10001} {
			frame := blank()
			paintPetProgress(frame, style, "Teste", &bp, reading, art, source, 0)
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

func TestDescansoQuadro1SemSobreposicao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	today, seq, folgas, progress := 42, 12, 2, 6200
	goalV, goalD := 30, 42
	goal := petGoal{Value: &goalV, Done: &goalD}
	base := petPresentation{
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
	type variant struct {
		name string
		data petPresentation
	}
	variants := []variant{{"completo", base}}
	noWeek := base
	noWeek.Week = nil
	variants = append(variants, variant{"sem semana", noWeek})
	noFolgas := base
	noFolgas.TimeOff = nil
	variants = append(variants, variant{"sem folgas", noFolgas})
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
	onlySeq := petPresentation{Name: "Traça", Date: "2027-01-02", Health: "bem", Progress: &progress, Sequence: &seq, Total: petReadingStats{Minutes: intPtr(120), Days: intPtr(18)}}
	variants = append(variants, variant{"so sequencia", onlySeq})

	for _, lang := range []string{"pt", "en", "es"} {
		for _, v := range variants {
			r := reader{style: style, language: lang, labels: translations[lang]}
			canvas := r.paintPetRest(art, &v.data, "", false)

			// Mesmo retângulo pintado por paintProgressPanel (moldura real).
			labels := petRestTranslations[lang]
			cards := petRestCards(labels, v.data.Total, v.data.Health, lang)
			panelTop, panelBottom := 1100, 1412
			if v.data.hasAccountProgress() {
				accountH := petAccountProgressHeight(&v.data)
				extra := 0
				if len(cards) > 0 {
					extra = 118
				}
				contentStart := 1282
				if contentStart+accountH+extra+16 > 1500 {
					contentStart = 1110
				}
				want := contentStart + accountH + 24
				if len(cards) > 0 {
					want = contentStart + accountH + extra + 16
				}
				if want > panelBottom {
					panelBottom = want
				}
				if panelBottom > 1420 {
					panelTop = 930
				}
			}
			panel := image.Rect(64, panelTop, 1188, panelBottom)

			// Conteúdo do bloco de conta deve ficar dentro da moldura pintada.
			content := darkBounds(canvas, image.Rect(96, 1244, 1160, panel.Max.Y-12))
			if content.Empty() {
				t.Fatalf("%s/%s: sem conteúdo de conta", lang, v.name)
			}
			if content.Min.X < panel.Min.X || content.Max.X > panel.Max.X {
				t.Fatalf("%s/%s: conteúdo fora da moldura horizontal: conteúdo=%v moldura=%v", lang, v.name, content, panel)
			}
			// Linha divisória não pode ter texto colado/por cima.
			contentStart := 1282
			if v.data.hasAccountProgress() {
				accountH := petAccountProgressHeight(&v.data)
				extra := 0
				if len(cards) > 0 {
					extra = 118
				}
				if 1268+accountH+extra+16 > 1500 {
					contentStart = 1110
				}
			}
			divY := 1244
			if v.data.hasAccountProgress() {
				divY = contentStart - 8
			}
			divider := darkBounds(canvas, image.Rect(96, divY, 1160, divY+8))
			if divider.Empty() {
				t.Fatalf("%s/%s: sem linha divisória", lang, v.name)
			}
			if divY >= 1240 && divY <= 1250 { // modo normal: garante folga entre divisor e texto
				tooClose := darkBounds(canvas, image.Rect(96, divider.Max.Y, 1160, divider.Max.Y+10))
				if !tooClose.Empty() {
					t.Fatalf("%s/%s: texto sobre a linha divisória: y=%d", lang, v.name, tooClose.Min.Y)
				}
			}
			date := darkBounds(canvas, image.Rect(64, panel.Max.Y+12, 1200, 1600))
			if date.Empty() {
				t.Fatalf("%s/%s: sem data", lang, v.name)
			}

			// Detecta a borda inferior real da moldura pintada (última linha escura larga acima da data).
			paintedBottom := 0
			for y := date.Min.Y - 2; y > 1200; y-- {
				dark := 0
				for x := 72; x < 1180; x++ {
					if canvas.GrayAt(x, y).Y < 50 {
						dark++
					}
				}
				if dark > 800 {
					paintedBottom = y + 1
					break
				}
			}
			if paintedBottom == 0 {
				t.Fatalf("%s/%s: borda inferior da moldura não encontrada", lang, v.name)
			}
			// O conteúdo não pode atravessar a borda inferior real da moldura.
			fullContent := darkBounds(canvas, image.Rect(96, 1244, 1160, date.Min.Y-2))
			if fullContent.Max.Y > paintedBottom {
				t.Fatalf("%s/%s: conteúdo cruza borda inferior da moldura: conteúdo até %d, moldura pintada até %d", lang, v.name, fullContent.Max.Y, paintedBottom)
			}
			if date.Min.X < 64 || date.Max.X > 1200 {
				t.Fatalf("%s/%s: data fora da moldura horizontal: %v", lang, v.name, date)
			}
			// Nada cruza a borda inferior da tela.
			all := darkBounds(canvas, image.Rect(0, 1244, width, height))
			if !all.Empty() && all.Max.Y > height-20 {
				t.Fatalf("%s/%s: conteúdo cruza borda inferior da tela: %v", lang, v.name, all)
			}
		}
	}
}
