package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAdotaGrifosENotasPrePareamentoParaPrimeiraConta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "pre-pareamento", length: len(paragraph), chapters: []chapter{section}}

	root := t.TempDir()
	data := filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao")
	if err := os.MkdirAll(filepath.Join(data, "grifos"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(intDir, "estado.json")
	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"
	const contaB = "c_fedcba9876543210"
	if err := storePairedDevice(state, pairedDevice{DeviceID: deviceID}); err != nil {
		t.Fatal(err)
	}

	// Grifo no formato JSON legado sem campo "conta", com caracteres UTF-8 multibyte.
	hStart, hEnd := strings.Index(paragraph, "café com açúcar"), strings.Index(paragraph, " na varanda")
	legacyHighlights := `[{"inicio":{"chapter":"cap.xhtml","paragraph":0,"byte":` +
		jsonInt(hStart) + `},"fim":{"chapter":"cap.xhtml","paragraph":0,"byte":` + jsonInt(hEnd) + `}}]`
	if err := os.WriteFile(highlightsPath(data, b), []byte(legacyHighlights), 0600); err != nil {
		t.Fatal(err)
	}

	// Nota criada antes do pareamento (sem conta).
	nStart, nEnd := strings.Index(paragraph, "Deixei-me"), strings.Index(paragraph, ", olhando")
	noteRange := readingHighlight{Start: anchor{section.href, 0, nStart}, End: anchor{section.href, 0, nEnd}}
	preNotes, err := changeReadingNote(nil, b, readingNote{Range: noteRange, Text: "Nota feita antes de parear"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeReadingNotes(data, b, preNotes); err != nil {
		t.Fatal(err)
	}

	client := &integrationSync{
		device:    pairedDevice{DeviceID: deviceID},
		statePath: state,
		queue:     progressCapture{filename: legacyProgressQueuePath(intDir, deviceID), device: deviceID, statePath: state},
	}
	r := &reader{
		data:            data,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		settings:        settingsPairing,
		pairingBack:     settingsAutoSync,
		integrationSync: client,
		progressCapture: &client.queue,
	}
	r.useBookPages("livro.epub", b, paginate(b, style))

	// Conclui o primeiro pareamento com a conta A.
	exchangeA := pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_a",
		BookSecret: strings.Repeat("a", 64),
		Account:    contaA,
	}
	if err := r.installReaderPairing(exchangeA); err != nil {
		t.Fatal(err)
	}

	// Confere adoção em disco com preservação exata dos offsets UTF-8.
	highlights, err := loadHighlights(data, b)
	if err != nil || len(highlights) != 1 || highlights[0].Account != contaA || selectionText(b, highlights[0]) != "café com açúcar" {
		t.Fatalf("grifo legado não foi adotado corretamente pela conta A: %+v (%v)", highlights, err)
	}
	notes, err := loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].Account != contaA || notes[0].Sync != nil || notes[0].Text != "Nota feita antes de parear" {
		t.Fatalf("nota sem dono não foi adotada localmente pela conta A: %+v (%v)", notes, err)
	}

	// Conta A enxerga grifo e nota no Caderno.
	if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 2 {
		t.Fatalf("conta A deveria ver 2 itens adotados no Caderno, viu %+v", entries)
	}

	// Despareia ("Só desparear") e pareia uma segunda conta B: B não vê nada de A.
	if err := client.clearPairing(false); err != nil {
		t.Fatal(err)
	}
	exchangeB := pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_b",
		BookSecret: strings.Repeat("b", 64),
		Account:    contaB,
	}
	if err := r.installReaderPairing(exchangeB); err != nil {
		t.Fatal(err)
	}
	if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 0 {
		t.Fatalf("segunda conta B não pode roubar nem ver itens adotados por A: %+v", entries)
	}
	highlights, err = loadHighlights(data, b)
	if err != nil || len(highlights) != 1 || highlights[0].Account != contaA {
		t.Fatalf("segunda conta B alterou dono do grifo de A: %+v (%v)", highlights, err)
	}
	notes, err = loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].Account != contaA {
		t.Fatalf("segunda conta B alterou dono da nota de A: %+v (%v)", notes, err)
	}
}

func jsonInt(v int) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func populatePersonalReadingTraces(t *testing.T, booksDir, dataDir, intDir string, device pairedDevice, withPending bool) (epubPath string, bookKey string) {
	t.Helper()
	if err := os.MkdirAll(booksDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "grifos"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "notas"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "miniaturas"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}

	epubPath = filepath.Join(booksDir, "dom-casmurro.epub")
	writeIntegrationEPUB(t, epubPath, "Dom Casmurro")
	secondEPUB := filepath.Join(booksDir, "memorias-postumas.epub")
	writeIntegrationEPUB(t, secondEPUB, "Memórias Póstumas")

	vol, err := openBook(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	bookKey = vol.key

	// Grifos, notas (da conta e sem conta), posição, terminado, lembrete, dobras, vocabulário, Meu ano, coleções, recentes, último livro.
	files := map[string]string{
		filepath.Join(dataDir, "grifos", bookKey+".json"):          `[{"inicio":{"chapter":"chapter.xhtml","paragraph":0,"byte":0},"fim":{"chapter":"chapter.xhtml","paragraph":0,"byte":5},"conta":"` + device.Account + `"}]`,
		filepath.Join(dataDir, "notas", bookKey+".json"):           `[{"id":"n1","trecho":{"inicio":{"chapter":"chapter.xhtml","paragraph":0,"byte":0},"fim":{"chapter":"chapter.xhtml","paragraph":0,"byte":5}},"texto":"SEGREDO PESSOAL DA CONTA","conta":"` + device.Account + `"},{"id":"n2","trecho":{"inicio":{"chapter":"chapter.xhtml","paragraph":0,"byte":0},"fim":{"chapter":"chapter.xhtml","paragraph":0,"byte":5}},"texto":"NOTA SEM CONTA SENSIVEL"}]`,
		filepath.Join(dataDir, bookKey+".json"):                    `{"chapter":"chapter.xhtml","paragraph":0,"byte":4}`,
		filepath.Join(dataDir, bookKey+".terminado"):               "concluído",
		filepath.Join(dataDir, bookKey+".lembrete.json"):           `"Voltar no capítulo da varanda"`,
		filepath.Join(dataDir, bookKey+".pdf-posicao.json"):        `12`,
		filepath.Join(dataDir, "dobras.json"):                      `{"` + bookKey + `":[{"chapter":"chapter.xhtml","paragraph":0,"byte":0}]}`,
		filepath.Join(dataDir, "vocabulario.json"):                 `[{"Word":"parapeito","Source":"pt.tsv","Definition":"Peitoril da varanda"}]`,
		filepath.Join(dataDir, "meu-ano.json"):                     `{"Recording":true,"Days":{"2027-01-01":true},"Completed":{"2027/` + bookKey + `":2027}}`,
		filepath.Join(dataDir, "colecoes.json"):                    `[{"nome":"Favoritos Privados","livros":["abc"]}]`,
		filepath.Join(dataDir, "ultimo-livro.json"):                `{"path":"` + epubPath + `","key":"` + bookKey + `","title":"Dom Casmurro"}`,
		filepath.Join(dataDir, "leituras-recentes.json"):           `{"` + epubPath + `":{"progresso":4500}}`,
		filepath.Join(dataDir, "recentes.json"):                    `{"legado":true}`,
		filepath.Join(dataDir, "livros.json"):                      `{"` + bookKey + `":{"roteiros":["Roteiro Secreto"]}}`,
		filepath.Join(dataDir, "ultima-sessao.json"):               `{"livro":"` + bookKey + `","conta":"` + device.Account + `","minutos":25}`,
		filepath.Join(dataDir, "retomada-leitura.json"):            `{"referencia":"2027-01-01T10:00:00Z"}`,
		filepath.Join(dataDir, "miniaturas", "capa.png"):           "png-cache",
		filepath.Join(dataDir, booksMigratedMarker):                "",
		filepath.Join(intDir, "pet-cache.json"):                    `{"nome":"Bolinha"}`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := saveReaderPreferences(dataDir, readerPreferences{
		Language:        "pt",
		AutoSync:        true,
		AutoSyncAccount: device.Account,
		AutoSyncDevice:  device.DeviceID,
		Reading:         defaultReaderProfile,
	}); err != nil {
		t.Fatal(err)
	}

	if withPending {
		acct := device.Account
		if acct == "" {
			acct = "c_1234567890abcdef"
		}
		rawRec, err := json.Marshal(newProgressRecord(device.DeviceID, 1, "k1:"+strings.Repeat("a", 32), 2500, time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)))
		if err != nil {
			t.Fatal(err)
		}
		qPath := accountQueuePath(intDir, acct, device.DeviceID)
		if err := storeOfflineQueue(qPath, offlineQueue{
			Format:       offlineQueueFormat,
			Account:      acct,
			Device:       device.DeviceID,
			LastSequence: 1,
			Records:      []json.RawMessage{rawRec},
		}); err != nil {
			t.Fatal(err)
		}
		cPath := filepath.Join(intDir, "conclusoes-"+acct+".json")
		if err := storeCompletions(cPath, map[string]pendingCompletion{
			bookKey: {ID: "ev1", BookKey: "k1:" + strings.Repeat("a", 32), CompletedAt: time.Now().UTC()},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return epubPath, bookKey
}

func assertPosicoesCleanAndBooksIntact(t *testing.T, booksDir, dataDir, intDir, statePath string) {
	t.Helper()
	// Os dois EPUBs em livros/ devem continuar intactos.
	for _, name := range []string{"dom-casmurro.epub", "memorias-postumas.epub"} {
		info, err := os.Stat(filepath.Join(booksDir, name))
		if err != nil || info.Size() == 0 {
			t.Fatalf("livro %s foi apagado ou corrompido: %v", name, err)
		}
	}

	// Nenhum rastro de leitura ou texto sensível pode restar em posicoes/ nem na integração.
	forbiddenSubstrings := []string{
		"SEGREDO PESSOAL",
		"NOTA SEM CONTA",
		"parapeito",
		"Favoritos Privados",
		"Roteiro Secreto",
		"Dom Casmurro",
		"Voltar no capítulo",
		"Bolinha",
		"fkd_",
	}
	checkTree := func(root string) {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if path != root && filepath.Dir(path) == dataDir && info.Name() != "integracao" {
					t.Errorf("subdiretório de rastros permaneceu em posicoes: %s", path)
				}
				return nil
			}
			base := info.Name()
			allowed := base == booksMigratedMarker || base == settingsFilename || base == "fila.lock" || path == statePath
			if !allowed {
				t.Errorf("arquivo residual não apagado: %s", path)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range forbiddenSubstrings {
				if bytes.Contains(raw, []byte(secret)) {
					t.Errorf("dado residual %q permaneceu legível em %s", secret, path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	checkTree(dataDir)
	if filepath.Clean(intDir) != filepath.Clean(filepath.Join(dataDir, "integracao")) {
		checkTree(intDir)
	}
	prefs := loadReaderPreferences(dataDir)
	if prefs.AutoSync || prefs.AutoSyncAccount != "" || prefs.AutoSyncDevice != "" || prefs.Language != "pt" {
		t.Fatalf("preferências pós-limpeza inválidas (AutoSync deveria limpar e idioma ficar): %+v", prefs)
	}
}

func TestQuadroR1DesparearManterOuApagarMeusDadosEControleDePendencias(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("so desparear mantem dados ocultos e livros", func(t *testing.T) {
		root := t.TempDir()
		booksDir := filepath.Join(root, "livros")
		dataDir := filepath.Join(root, "posicoes")
		intDir := filepath.Join(dataDir, "integracao")
		device := pairedDevice{
			DeviceID:   "K7MQ3TW4XA",
			Account:    "c_1234567890abcdef",
			Token:      "fkd_marina",
			BookSecret: strings.Repeat("ab", 32),
		}
		_, bookKey := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, device, false)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"hora_servidor": "2027-01-02T12:00:00Z", "revogado": true})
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
		r := &reader{
			data:            dataDir,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			settings:        settingsAutoSync,
			network:         &deviceNetwork{state: [2]int{1, 1}, connected: 1},
		}
		if err := r.touchAccount(ctx, accountDisconnect.Min.Add(image.Pt(10, 10))); err != nil || r.settings != settingsDisconnectAccount {
			t.Fatalf("não abriu tela de desparear: %v (%v)", r.settings, err)
		}
		if r.unpairWipeData {
			t.Fatal("a opção padrão ao abrir Desparear deve ser Só desparear (manter no aparelho)")
		}
		if err := r.touchAccountDisconnect(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.accountDevice().Token != "" || r.settings != settingsAutoSync {
			t.Fatalf("não concluiu Só desparear: %+v", r.accountDevice())
		}
		if _, err := os.Stat(filepath.Join(dataDir, "notas", bookKey+".json")); err != nil {
			t.Fatalf("Só desparear apagou as notas do disco: %v", err)
		}
	})

	t.Run("desparear e apagar com pendencias alerta antes, cancelar preserva tudo, confirmar limpa posicoes e mantem livros", func(t *testing.T) {
		root := t.TempDir()
		booksDir := filepath.Join(root, "livros")
		dataDir := filepath.Join(root, "posicoes")
		intDir := filepath.Join(root, "integracao-privada")
		device := pairedDevice{
			DeviceID:   "K7MQ3TW4XA",
			Account:    "c_1234567890abcdef",
			Token:      "fkd_marina",
			BookSecret: strings.Repeat("ab", 32),
		}
		epubPath, bookKey := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, device, true)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"hora_servidor": "2027-01-02T12:00:00Z", "revogado": true})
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
		lib := &shelf{dir: booksDir, data: dataDir}
		if err := lib.refresh(); err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            dataDir,
			shelf:           lib,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			settings:        settingsAutoSync,
			network: &deviceNetwork{
				state:      [2]int{1, 1},
				connected:  1,
				read:       func(context.Context, networkRadio) (int, error) { return 1, nil },
				connection: func(context.Context) (bool, error) { return true, nil },
			},
		}
		if err := r.chooseBook(epubPath); err != nil {
			t.Fatal(err)
		}

		// Abre Desparear e seleciona "Desparear e apagar meus dados".
		if err := r.touchAccount(ctx, accountDisconnect.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		canvasKeep := r.accountCanvas(image.Rectangle{})
		if err := r.touchAccountDisconnect(ctx, accountUnpairWipeCard.Min.Add(image.Pt(20, 20))); err != nil {
			t.Fatal(err)
		}
		if !r.unpairWipeData || r.wipePending.count != 2 {
			t.Fatalf("esperava alerta com 2 registros pendentes, obteve wipe=%t pending=%+v", r.unpairWipeData, r.wipePending)
		}
		if warn := r.pendingWipeWarningText(r.wipePending); !strings.Contains(warn, "2 registros ainda não foram enviados") {
			t.Fatalf("texto de alerta de pendência inesperado: %q", warn)
		}
		canvasWipeWarn := r.accountCanvas(image.Rectangle{})
		if bytes.Equal(canvasKeep.Pix, canvasWipeWarn.Pix) {
			t.Fatal("a tela não pintou a seleção de apagar com o alerta de pendências")
		}

		// Cancelar preserva pareamento, fila e arquivos intactos.
		if err := r.touchAccountDisconnect(ctx, accountModalCancel.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.settings != settingsAutoSync || !r.accountDevice().samePairing(device) {
			t.Fatal("Cancelar alterou o pareamento ou não voltou para Conta FlipKin")
		}
		if _, err := os.Stat(filepath.Join(dataDir, "notas", bookKey+".json")); err != nil {
			t.Fatal("Cancelar apagou notas")
		}
		if summary := r.countAllPendingUploads(); summary.count != 2 {
			t.Fatalf("Cancelar alterou a fila pendente: %+v", summary)
		}

		// Abre de novo, escolhe "Desparear e apagar meus dados" e confirma ("Apagar mesmo assim").
		if err := r.touchAccount(ctx, accountDisconnect.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if err := r.touchAccountDisconnect(ctx, accountUnpairWipeCard.Min.Add(image.Pt(20, 20))); err != nil {
			t.Fatal(err)
		}
		if err := r.touchAccountDisconnect(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.accountDevice().Token != "" || r.settings != settingsAutoSync || !r.accountDataCleaned {
			t.Fatalf("desparear e apagar não concluiu: token=%q settings=%v cleaned=%t", r.accountDevice().Token, r.settings, r.accountDataCleaned)
		}
		if r.settingsNotice != "Dados de leitura apagados deste Reader. Os livros continuam na biblioteca." {
			t.Fatalf("aviso final inesperado: %q", r.settingsNotice)
		}
		assertPosicoesCleanAndBooksIntact(t, booksDir, dataDir, intDir, state)
		if len(r.highlights) != 0 || len(r.notes) != 0 || r.saved != -1 {
			t.Fatalf("memória do Reader manteve dados apagados: grifos=%d notas=%d saved=%d", len(r.highlights), len(r.notes), r.saved)
		}
	})
}

func TestQuadroR2ApagarAnotacoesELeiturasSemContaEmDoisPassos(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	root := t.TempDir()
	booksDir := filepath.Join(root, "livros")
	dataDir := filepath.Join(root, "posicoes")
	intDir := filepath.Join(dataDir, "integracao")
	unpaired := pairedDevice{DeviceID: "K7MQ3TW4XA"}
	_, bookKey := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, unpaired, true)
	state := filepath.Join(intDir, "estado.json")
	if err := storePairedDevice(state, unpaired); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	lib := &shelf{dir: booksDir, data: dataDir}
	if err := lib.refresh(); err != nil {
		t.Fatal(err)
	}
	lib.loadCollections()
	r := &reader{
		data:            dataDir,
		shelf:           lib,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		integrationSync: client,
		progressCapture: &client.queue,
		settings:        settingsAutoSync,
	}

	// Passo 1: em Conta FlipKin ("Não pareado"), toca em "Apagar anotações e leituras deste Reader".
	initialCanvas := r.accountCanvas(image.Rectangle{})
	if err := r.touchAccount(ctx, accountWipeButton.Min.Add(image.Pt(20, 20))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsWipeLocalData {
		t.Fatalf("esperava settingsWipeLocalData, obteve %v", r.settings)
	}
	if r.wipePending.count != 2 {
		t.Fatalf("esperava detectar 2 registros pendentes na fila de conta anterior, obteve %+v", r.wipePending)
	}
	confirmCanvas := r.accountCanvas(image.Rectangle{})
	if bytes.Equal(initialCanvas.Pix, confirmCanvas.Pix) {
		t.Fatal("tela de confirmação R2 não redesenhou")
	}

	// Toque em Cancelar volta sem apagar nada.
	if err := r.touchWipeLocalData(ctx, accountModalCancel.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsAutoSync {
		t.Fatalf("Cancelar não voltou para settingsAutoSync: %v", r.settings)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "grifos", bookKey+".json")); err != nil {
		t.Fatal("Cancelar removeu grifos")
	}

	// Passo 2: abre de novo e confirma a limpeza.
	if err := r.touchAccount(ctx, accountWipeButton.Min.Add(image.Pt(20, 20))); err != nil {
		t.Fatal(err)
	}
	if err := r.touchWipeLocalData(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsAutoSync || !r.accountDataCleaned {
		t.Fatalf("limpeza sem conta não voltou com aviso concluído: settings=%v cleaned=%t", r.settings, r.accountDataCleaned)
	}
	if r.settingsNotice != "Dados de leitura apagados deste Reader. Os livros continuam na biblioteca." {
		t.Fatalf("aviso final inesperado: %q", r.settingsNotice)
	}
	assertPosicoesCleanAndBooksIntact(t, booksDir, dataDir, intDir, state)
	if len(lib.collections) != 0 {
		t.Fatalf("coleções continuaram em memória após limpeza: %+v", lib.collections)
	}
}

func TestLimpezaTresIdiomasEEstadosDeEsperaDesabilitados(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt", "en", "es"} {
		dataDir := t.TempDir()
		state := filepath.Join(dataDir, "integracao", "estado.json")
		device := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_1234567890abcdef", Token: "fkd_ok", BookSecret: strings.Repeat("ab", 32)}
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            dataDir,
			style:           style,
			language:        lang,
			labels:          translations[lang],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
		}

		// Verifica avisos de pendência (1 e múltiplos) e de conclusão nos 3 idiomas, sem reticências nos textos curtos.
		one := r.pendingWipeWarningText(wipePendingSummary{count: 1})
		many := r.pendingWipeWarningText(wipePendingSummary{count: 3})
		done := r.wipeCleanedNoticeText()
		if one == "" || many == "" || one == many || done == "" {
			t.Fatalf("%s: textos vazios ou idênticos: one=%q many=%q done=%q", lang, one, many, done)
		}
		if slices.Contains([]string{one, many, done}, "→") {
			t.Fatalf("%s: glifo proibido em Inter", lang)
		}

		// Quadro R1 em espera ("Despareando…" e "Despareando e apagando…"): toques bloqueados.
		ch := make(chan accountDisconnectResult)
		r.settings = settingsDisconnectAccount
		r.disconnectWork = ch
		r.unpairWipeData = false
		c1 := r.accountCanvas(image.Rectangle{})
		r.unpairWipeData = true
		c2 := r.accountCanvas(image.Rectangle{})
		if bytes.Equal(c1.Pix, c2.Pix) {
			t.Fatalf("%s: estados Despareando… e Despareando e apagando… produziram o mesmo quadro", lang)
		}
		if err := r.touchAccountDisconnect(context.Background(), accountModalCancel.Min.Add(image.Pt(10, 10))); err != nil || r.settings != settingsDisconnectAccount {
			t.Fatalf("%s: Cancelar não ficou desabilitado durante disconnectWork", lang)
		}
		r.disconnectWork = nil

		// Quadro R2 sem conta, confirmação e estado "Apagando…" com botões desabilitados.
		if err := client.clearPairing(false); err != nil {
			t.Fatal(err)
		}
		r.settings = settingsAutoSync
		_ = r.accountCanvas(image.Rectangle{})
		r.settings = settingsWipeLocalData
		readyWipe := r.accountCanvas(image.Rectangle{})
		wch := make(chan accountWipeResult)
		r.wipeWork = wch
		busyWipe := r.accountCanvas(image.Rectangle{})
		if bytes.Equal(readyWipe.Pix, busyWipe.Pix) {
			t.Fatalf("%s: estado Apagando… não alterou os botões para desabilitado", lang)
		}
		if err := r.touchWipeLocalData(context.Background(), accountModalCancel.Min.Add(image.Pt(10, 10))); err != nil || r.settings != settingsWipeLocalData {
			t.Fatalf("%s: Cancelar não ficou desabilitado durante wipeWork", lang)
		}
		r.wipeWork = nil
	}
}

func TestRenderQuadrosEInkVisualQA(t *testing.T) {
	outDir := os.Getenv("FLIPKIN_QA_PNG_DIR")
	if outDir == "" {
		return
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	savePNG := func(name string, img *image.Gray) {
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	for _, lang := range []string{"pt", "en", "es"} {
		dataDir := t.TempDir()
		state := filepath.Join(dataDir, "integracao", "estado.json")
		device := pairedDevice{
			DeviceID:    "K7MQ3TW4XA",
			Account:     "c_1234567890abcdef",
			DisplayName: "Marina",
			Token:       "fkd_ok",
			BookSecret:  strings.Repeat("ab", 32),
		}
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            dataDir,
			style:           style,
			language:        lang,
			labels:          translations[lang],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			network:         &deviceNetwork{state: [2]int{1, 1}, connected: 1},
		}

		// R1: Desparear - Só desparear
		r.settings = settingsDisconnectAccount
		r.unpairWipeData = false
		r.wipePending = wipePendingSummary{}
		savePNG(lang+"-r1-keep", r.accountCanvas(image.Rectangle{}))

		// R1: Desparear e apagar - sem pendência
		r.unpairWipeData = true
		savePNG(lang+"-r1-wipe-clean", r.accountCanvas(image.Rectangle{}))

		// R1: Desparear e apagar - com 3 pendências
		r.wipePending = wipePendingSummary{count: 3}
		savePNG(lang+"-r1-wipe-pending", r.accountCanvas(image.Rectangle{}))

		// R1: Despareando e apagando...
		ch := make(chan accountDisconnectResult)
		r.disconnectWork = ch
		savePNG(lang+"-r1-wipe-busy", r.accountCanvas(image.Rectangle{}))
		r.disconnectWork = nil

		// R2: Não pareado - inicial
		_ = client.clearPairing(false)
		r.settings = settingsAutoSync
		r.accountDataCleaned = false
		r.settingsNotice = ""
		savePNG(lang+"-r2-initial", r.accountCanvas(image.Rectangle{}))

		// R2: Confirmação (sem pendência)
		r.settings = settingsWipeLocalData
		r.wipePending = wipePendingSummary{}
		savePNG(lang+"-r2-confirm", r.accountCanvas(image.Rectangle{}))

		// R2: Confirmação (com pendência)
		r.wipePending = wipePendingSummary{count: 3}
		savePNG(lang+"-r2-confirm-pending", r.accountCanvas(image.Rectangle{}))

		// R2: Apagando...
		wch := make(chan accountWipeResult)
		r.wipeWork = wch
		savePNG(lang+"-r2-busy", r.accountCanvas(image.Rectangle{}))
		r.wipeWork = nil

		// R2: Concluído
		r.settings = settingsAutoSync
		r.accountDataCleaned = true
		r.settingsNotice = r.wipeCleanedNoticeText()
		savePNG(lang+"-r2-done", r.accountCanvas(image.Rectangle{}))
	}
}
