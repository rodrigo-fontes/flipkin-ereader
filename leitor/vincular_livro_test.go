package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBookLinkUsesExplicitConfirmationAndPreservesPosition(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, epub, "Livro de teste")
	info, err := os.Stat(epub)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{path: epub, info: info}
	var paths []string
	reply := `"situacao":"sugerido","candidato":{"ficha_id":"d157cb66-f4ae-41a7-8655-faaeb25038ba","titulo":"Livro de teste"}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		paths = append(paths, req.URL.Path)
		var body bookLinkRequest
		decoder := json.NewDecoder(req.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			t.Error(err)
		}
		wantCard := ""
		if req.URL.Path == "/v1/vinculos/confirmar" {
			wantCard = "d157cb66-f4ae-41a7-8655-faaeb25038ba"
		}
		if req.Method != http.MethodPost || req.Header.Get("Authorization") != "Bearer token-teste" ||
			body.Card != wantCard || body.Title != "Livro de teste" || body.Author != "Autora teste" ||
			body.Format != "epub" || !strings.HasPrefix(body.Key, "k1:") {
			t.Errorf("request inesperado: %s %+v", req.URL.Path, body)
		}
		fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T12:00:00Z",%s}`, reply)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := &integrationSync{api: api, statePath: filepath.Join(dir, "pareamento.json"),
		device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}}
	if err := storePairedDevice(client.statePath, client.device); err != nil {
		t.Fatal(err)
	}
	r := &reader{integrationSync: client, bookLink: &bookLinkView{}, current: 4, saved: 3}
	result := client.requestBookLink(ctx, entry, bookLinkRequest{})
	if result.err != nil || result.Status != "sugerido" || len(paths) != 1 || paths[0] != "/v1/vinculos/sugestao" {
		t.Fatalf("consulta deveria oferecer só a sugestão: %+v, rotas %v", result, paths)
	}
	if err := r.finishBookLink(ctx, result, false); err != nil || len(client.links.books) != 0 {
		t.Fatal("consulta não deve gravar vínculo", err)
	}
	confirmation := result.request
	confirmation.Card = result.Candidate.Card
	reply = `"situacao":"sugerido","repetido":false`
	result = client.requestBookLink(ctx, entry, confirmation)
	if result.err != nil || result.Status != "sugestao_alterada" {
		t.Fatalf("uma sugestão alterada deve pedir nova consulta: %+v", result)
	}
	reply = `"situacao":"confirmado","repetido":true,"vinculo_ref":"482b0cd4-b913-438b-b518-130f5cfa2a03"`
	result = client.requestBookLink(ctx, entry, confirmation)
	if result.err != nil || result.Status != "confirmado" {
		t.Fatalf("repetição idempotente deveria confirmar: %+v", result)
	}
	if err := r.finishBookLink(ctx, result, false); err != nil {
		t.Fatal(err)
	}
	if r.current != 4 || r.saved != 3 || loadEditionLinks(client.statePath, client.device).refs[confirmation.Key] != "482b0cd4-b913-438b-b518-130f5cfa2a03" {
		t.Fatal("confirmação deve gravar somente o vínculo e preservar a leitura")
	}
	writeIntegrationEPUB(t, epub, "Arquivo substituído por outra edição")
	before := len(paths)
	if result := client.requestBookLink(ctx, entry, confirmation); result.err == nil || len(paths) != before {
		t.Fatal("arquivo modificado não pode confirmar a sugestão antiga")
	}
}

func TestBookLinkQuickSettingsRecebeToquesSobreTelaDeVinculo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	view := &bookLinkView{entry: shelfBook{title: "Livro de teste"}}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, bookLink: view, shelf: &shelf{selected: -1}}
	start := image.Pt((quickHandle.Min.X+quickHandle.Max.X)/2, (quickHandle.Min.Y+quickHandle.Max.Y)/2)
	if consumed, err := r.settingsGesture(ctx, start, start.Add(image.Pt(0, 170))); !consumed || err != nil || r.settings != settingsQuick {
		t.Fatalf("o gesto deve abrir Ajustes rápidos sobre o vínculo: %t, %v", consumed, err)
	}
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != view || r.settings != settingsClosed {
		t.Fatalf("o toque deveria fechar apenas os Ajustes rápidos: %v", err)
	}
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != nil {
		t.Fatalf("com o painel fechado, Voltar deve fechar o vínculo: %v", err)
	}
}

func TestBookLinkOcultaAcaoParaLivroJaVinculado(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, epub, "Livro de teste")
	info, err := os.Stat(epub)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{title: "Livro de teste", path: epub, info: info}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client,
		shelf: &shelf{books: []shelfBook{entry}}}
	ctx := context.Background()
	if err := r.showBookLinkEntry(ctx, 0, false); err != nil || r.bookLink.key == "" {
		t.Fatalf("a entrada deve calcular a chave do EPUB uma vez: %v", err)
	}
	unlinked := r.bookLinkCanvas()
	r.bookLink.entry.panelCover = image.NewGray(image.Rectangle{Max: shelfPanelCover.Size()})
	withCover := r.bookLinkCanvas()
	if !bytes.Equal(unlinked.Pix[:420*width], withCover.Pix[:420*width]) {
		t.Fatal("a capa do Início cobriu o título ou o autor na entrada do livro")
	}
	r.bookLink.entry.panelCover = nil
	client.replaceEditionLinks(map[string]bool{r.bookLink.key: true}, map[string]string{r.bookLink.key: "ref"})
	linked := r.bookLinkCanvas()
	if r.bookLinkActionAvailable(r.bookLink) || bytes.Equal(unlinked.Pix, linked.Pix) {
		t.Fatal("a ficha vinculada deve ocultar a ação de vínculo")
	}
	if _, err := r.touch(ctx, bookLinkAction.Min); err != nil || r.bookLink.work != nil {
		t.Fatalf("uma ação oculta não pode enviar pedido: %v", err)
	}
	r.bookLink = nil
	r.deferManualResume = true
	defer r.cancelBookOpen()
	if err := r.touchShelf(ctx, r.shelf.coverArea(0).Min); err != nil || r.bookLink != nil || r.bookOpen == nil {
		t.Fatalf("toque na capa vinculada deve abrir o livro diretamente: %v", err)
	}
}

func TestBookLinkVoltarCancelaEsperaDoWorkGate(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	release, err := client.acquireSend(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client,
		bookLink: &bookLinkView{entry: shelfBook{title: "Livro de teste"}}, shelf: &shelf{selected: -1},
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1}}
	if err := r.requestBookLink(ctx, false); err != nil || r.bookLink.work == nil {
		t.Fatalf("a consulta deveria aguardar o sync: %v", err)
	}
	result := r.bookLink.work
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != nil {
		t.Fatalf("Voltar deveria fechar a consulta em andamento: %v", err)
	}
	select {
	case done := <-result:
		if done.err != context.Canceled {
			t.Fatalf("a consulta deveria sair da espera por cancelamento: %v", done.err)
		}
	case <-time.After(time.Second):
		t.Fatal("Voltar não cancelou a espera pelo sync")
	}
}

func TestVinculoContratoDoEPUB(t *testing.T) {
	const id = "d157cb66-f4ae-41a7-8655-faaeb25038ba"
	const ref = "482b0cd4-b913-438b-b518-130f5cfa2a03"
	dir := t.TempDir()
	file := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, file, "Livro")
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{path: file, info: info}
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}
	ctx := context.Background()
	for _, tc := range []struct {
		name                 string
		code                 int
		body, status, notice string
	}{
		{"ambiguo", 200, `"situacao":"ambiguo","candidato":null`, "ambiguo", ""},
		{"sem ficha", 200, `"situacao":"sem_ficha","candidato":null`, "sem_ficha", ""},
		{"já vinculado", 200, `"situacao":"ja_vinculado","candidato":{"ficha_id":"` + id + `","titulo":"Livro"},"vinculo_ref":"` + ref + `"`, "ja_vinculado", ""},
		{"indisponível", 404, `"erro":"nao_encontrado"`, "", "app"},
		{"registro inválido", 422, `"erro":"registro_invalido"`, "", "Corrija os dados de “Meu livro” no EPUB"},
		{"ficha inválida", 200, `"situacao":"sugerido","candidato":{"ficha_id":"f_1","titulo":"Livro"}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var body struct {
					Key    string `json:"chave_livro"`
					Title  string `json:"titulo"`
					Author string `json:"autor"`
					ISBN   string `json:"isbn"`
					Format string `json:"formato"`
				}
				decoder := json.NewDecoder(req.Body)
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&body); err != nil || body.Format != "epub" || body.Title != strings.Repeat("á", 280) || body.Author != strings.Repeat("é", 200) {
					t.Errorf("metadados fora do contrato em %s: %v", req.URL.Path, err)
				}
				w.WriteHeader(tc.code)
				fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T12:00:00Z",%s}`, tc.body)
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			client := &integrationSync{api: api, device: device, statePath: filepath.Join(t.TempDir(), "estado.json")}
			if err := storePairedDevice(client.statePath, device); err != nil {
				t.Fatal(err)
			}
			key, _, err := client.bookMetadata(entry, nil)
			if err != nil {
				t.Fatal(err)
			}
			cached := client.bookCache[file]
			cached.metadata.Title = "<>" + strings.Repeat("á", 281)
			cached.metadata.Creators = []string{"<>" + strings.Repeat("é", 201)}
			cached.counted = true
			client.cacheBook(file, cached)
			result := client.requestBookLink(ctx, entry, bookLinkRequest{})
			if tc.status == "" && result.err == nil || tc.status != "" && (result.err != nil || result.Status != tc.status) {
				t.Errorf("situação %q, erro %v", result.Status, result.err)
			}
			if tc.code != 200 && !errors.Is(result.err, deviceHTTPError(tc.code)) {
				t.Errorf("HTTP %d: %v", tc.code, result.err)
			}
			r := reader{integrationSync: client, bookLink: &bookLinkView{entry: shelfBook{title: "Meu livro"}}, labels: translations["pt"]}
			if err := r.finishBookLink(ctx, result, false); err != nil || !strings.Contains(r.bookLink.notice, tc.notice) {
				t.Errorf("aviso %q: %v", r.bookLink.notice, err)
			}
			if client.links.books[key] != (tc.status == "ja_vinculado") {
				t.Fatal("vínculo local indevido ou ausente")
			}
		})
	}
}

func TestFichaUsaLimitesDoVinculo(t *testing.T) {
	file := filepath.Join(t.TempDir(), "teste.epub")
	writeIntegrationEPUB(t, file, "&lt;&gt;"+strings.Repeat("á", 281))
	entry := shelfBook{path: file}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body bookLinkRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Title != strings.Repeat("á", 280) || body.Author != strings.Repeat("ê", 200) {
			t.Errorf("ficha fora do contrato: %v", err)
		}
		fmt.Fprint(w, `{"hora_servidor":"2026-12-23T12:00:00Z","ficha_id":"d157cb66-f4ae-41a7-8655-faaeb25038ba","na_estante":true}`)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := &integrationSync{api: api, device: pairedDevice{Token: "token", BookSecret: strings.Repeat("a", 64)}}
	key, _, err := client.bookMetadata(entry, nil)
	if err != nil {
		t.Fatal(err)
	}
	cached := client.bookCache[file]
	cached.metadata.Creators = []string{strings.Repeat("ê", 201)}
	client.cacheBook(file, cached)
	needed := map[string]bool{key: true}
	if err := client.ensureBookCards(context.Background(), &shelf{books: []shelfBook{entry}}, needed); err != nil || len(needed) != 0 {
		t.Fatalf("ficha: %v", err)
	}
}

func TestBookLinkNoticesFitAndIdentifyInvalidBook(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{labels: translations[lang], style: style}
		if measure(style.settingsDetail, r.bookLinkHint()) > right-margin {
			t.Errorf("aviso de estatísticas fora da margem em %s", lang)
		}
		title := "Livro " + strings.Repeat("W", 100)
		failure := errors.Join(&bookMetadataError{title: title}, deviceHTTPError(422))
		if strings.Contains(failure.Error(), "Livro") {
			t.Fatal("título no log")
		}
		if err := r.finishManualSync(context.Background(), manualSyncResult{err: failure}, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.settingsNotice, "Livro") || !strings.Contains(r.settingsNotice, "EPUB") ||
			len(wrap(style.detail, r.settingsNotice, right-margin)) > 2 {
			t.Errorf("aviso incompleto em %s: %q", lang, r.settingsNotice)
		}
	}
}

func TestBookLinkSemAgoraNaoQuandoJaVinculado(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paintReadButton := func(r *reader, label string) *image.Gray {
		ref := blank()
		shade := lightButtons.paintPrimary(ref, bookLinkRead, buttonReady)
		centeredText(ref, r.style.action, bookLinkRead, label, centeredBaseline(r.style.action, bookLinkRead), shade)
		return ref
	}
	sameRegion := func(a, b *image.Gray, box image.Rectangle) bool {
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if a.GrayAt(x, y) != b.GrayAt(x, y) {
					return false
				}
			}
		}
		return true
	}

	for _, lang := range []string{"pt", "en", "es"} {
		for _, tc := range []struct {
			name      string
			savedPage int
			status    string
			notice    string
			wantSkip  bool
		}{
			{"convite inicial", 3, "", "", true},
			{"sugestao pronta", 3, "sugerido", "", true},
			{"vinculo confirmado retomar", 3, "confirmado", "", false},
			{"vinculo confirmado comecar", -1, "confirmado", "", false},
			{"ja vinculado", 2, "ja_vinculado", "", false},
			{"erro de rede", 3, "", "Sem rede", false},
		} {
			r := reader{style: style, language: lang, labels: translations[lang], panel: &testDisplay{}, shelf: &shelf{selected: -1}}
			view := &bookLinkView{entry: shelfBook{title: "Livro", path: "/tmp/livro.epub", savedPage: tc.savedPage}, notice: tc.notice}
			view.suggestion.Status = tc.status
			if tc.status == "sugerido" {
				view.suggestion.Candidate = &bookLinkCandidate{Card: "d157cb66-f4ae-41a7-8655-faaeb25038ba", Title: "Livro"}
			}
			r.bookLink = view
			canvas := r.bookLinkCanvas()

			wantLabel := r.labels.resumeTitle
			if tc.savedPage < 0 {
				wantLabel = r.labels.start
			}
			if tc.wantSkip {
				wantLabel = r.bookLinkSkipLabel()
			}
			want := paintReadButton(&r, wantLabel)
			skip := paintReadButton(&r, r.bookLinkSkipLabel())

			if !sameRegion(canvas, want, bookLinkRead) {
				t.Fatalf("%s/%s: botão principal pintado no canvas não corresponde a %q", lang, tc.name, wantLabel)
			}
			if !tc.wantSkip && sameRegion(canvas, skip, bookLinkRead) {
				t.Fatalf("%s/%s: canvas pintou indevidamente %q", lang, tc.name, r.bookLinkSkipLabel())
			}
		}
	}
}

func TestConviteVinculoPNG(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	out := os.Getenv("CR900000023_PNG_OUT")
	if out == "" {
		out = t.TempDir()
	} else if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client := &integrationSync{
		api:    api,
		device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "fkd_sintetico"},
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{
			style: style, labels: translations[lang], language: lang,
			panel: &testDisplay{}, shelf: &shelf{selected: -1}, integrationSync: client,
		}
		r.bookLink = &bookLinkView{entry: shelfBook{title: "Dom Casmurro", author: "Machado de Assis", path: "/tmp/livro.epub"}}
		if !r.bookLinkActionAvailable(r.bookLink) {
			t.Fatalf("%s: ação Ligar à conta deveria estar disponível no convite", lang)
		}
		canvas := r.bookLinkCanvas()
		// Confere que os dois botões ("Agora não" e "Ligar à conta") foram pintados no canvas.
		if darkBounds(canvas, bookLinkRead.Inset(16)).Empty() {
			t.Fatalf("%s: botão Agora não ausente", lang)
		}
		if darkBounds(canvas, bookLinkAction.Inset(16)).Empty() {
			t.Fatalf("%s: botão Ligar à conta ausente no canvas", lang)
		}
		name := filepath.Join(out, "convite-vinculo-"+lang+".png")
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

func TestBookLinkAgoraNaoFechaConviteESemBloquear(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, epub, "Livro sem vínculo")
	info, err := os.Stat(epub)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "fkd_sintetico", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	var sessionPosts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/lote" {
			var body struct {
				Records []map[string]any `json:"registros"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			for _, record := range body.Records {
				if record["tipo"] == "sessao" {
					sessionPosts.Add(1)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"resultados":[]}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{title: "Livro sem vínculo", path: epub, info: info, savedPage: -1}
	r := reader{
		style: style, data: dir, labels: translations["pt"], language: "pt",
		panel: &testDisplay{}, integrationSync: client,
		shelf: &shelf{dir: dir, data: dir, selected: -1, books: []shelfBook{entry}},
	}
	if err := r.showBookLinkEntry(ctx, 0, false); err != nil || r.bookLink == nil {
		t.Fatalf("deveria abrir o convite de vínculo: %v", err)
	}
	if got := r.bookLinkCaption(); got != "Ligar à conta" {
		t.Fatalf("caption: %q", got)
	}
	if got := r.bookLinkSkipLabel(); got != "Agora não" {
		t.Fatalf("skip: %q", got)
	}
	// "Agora não" fecha o convite e abre a leitura do livro sem bloquear nem registrar vínculo.
	if err := r.touchBookLink(ctx, bookLinkRead.Min.Add(image.Pt(8, 8))); err != nil {
		t.Fatal(err)
	}
	if r.bookLink != nil {
		t.Fatal("convite deveria fechar")
	}
	if !r.reading || r.book == nil || len(r.pages) == 0 || r.bookPath != epub {
		t.Fatalf("Agora não deveria abrir a leitura do livro: reading=%v book=%v pages=%d path=%q", r.reading, r.book, len(r.pages), r.bookPath)
	}
	if r.sessionBookLinked() || len(client.links.books) != 0 {
		t.Fatal("livro aberto por Agora não deve continuar sem vínculo")
	}

	// Lê, vira páginas e encerra uma sessão >= 1 min.
	// A abertura já pode ter iniciado uma sessão com o relógio real; zera para controlar a duração.
	r.session.started, r.session.activity = time.Time{}, time.Time{}
	start := time.Now().Add(-2 * time.Minute)
	r.trackReadingSession(start)
	if r.session.started.IsZero() {
		t.Fatal("sessão deveria ter começado")
	}
	if len(r.pages) > 1 {
		r.current = 1
	}
	r.session.pages = 3
	r.session.latest = r.pages[r.current].progress
	r.finishReadingSession(start.Add(2 * time.Minute))

	if r.session.last.Minutes < 1 {
		t.Fatalf("sessão local deveria ter sido registrada: %+v", r.session.last)
	}
	if r.session.last.Account != "" {
		t.Fatalf("sessão sem vínculo não deveria ganhar conta: %+v", r.session.last)
	}
	if r.sessionBookLinked() {
		t.Fatal("sessão de livro sem vínculo não deve ser vinculada")
	}
	pending, err := loadPendingReadingSessions(readingSessionsPath(state, device))
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("sessão sem vínculo não deveria entrar na fila: %+v", pending)
	}
	history := readSessionHistory(dir)
	if history.Account != "" || !history.Ended.IsZero() {
		t.Fatalf("histórico não deveria registrar sessão remota sem vínculo: %+v", history)
	}
	if totals := r.accountReadingTotals(); totals != nil {
		t.Fatalf("totais locais não deveriam ganhar contribuição remota: %+v", totals)
	}

	// Sincronização não envia sessão.
	var result syncResult
	if err := client.sendReadingSessions(ctx, &result); err != nil {
		t.Fatal(err)
	}
	if got := sessionPosts.Load(); got != 0 || result.confirmed != 0 || result.pending != 0 || result.rejected != 0 {
		t.Fatalf("sincronização não deveria enviar sessão sem vínculo: posts=%d resultado=%+v", got, result)
	}
	pending, err = loadPendingReadingSessions(readingSessionsPath(state, device))
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("fila deveria continuar vazia após sincronizar: %+v", pending)
	}
}
