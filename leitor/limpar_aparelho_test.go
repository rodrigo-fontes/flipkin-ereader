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

		// R3: Página do livro e Caderno (dona Marina vs. próximo leitor / sem conta),
		// incluindo grifo legado sem campo "conta" de um Reader já pareado antes da atualização.
		r3Data := t.TempDir()
		r3State := filepath.Join(r3Data, "integracao", "estado.json")
		if err := storePairedDevice(r3State, device); err != nil {
			t.Fatal(err)
		}
		const p1 = "Deixei-me estar alguns instantes encostado ao parapeito, olhando as laranjeiras do quintal e ouvindo ao longe o pregão da tarde."
		const p2 = "Há lembranças que só valem enquanto ninguém mais as lê por cima do nosso ombro; guardam o tom exato da hora em que foram vividas."
		const p3 = "Voltei devagar para a sala. José Dias dobrava o jornal com gravidade, como quem prepara um superlativo antes do café."
		sec := chapter{title: "Capítulo XII · Na varanda", href: "cap12.xhtml", paragraphs: []string{p1, p2, p3}}
		vol := &book{key: "dom-casmurro-r3", title: "Dom Casmurro", length: len(p1) + len(p2) + len(p3), chapters: []chapter{sec}}

		hl := readingHighlight{
			Start: anchor{sec.href, 0, strings.Index(p1, "olhando as laranjeiras")},
			End:   anchor{sec.href, 0, len(p1)},
		}
		if err := storeHighlights(r3Data, vol, []readingHighlight{hl}); err != nil {
			t.Fatal(err)
		}
		noteRange := readingHighlight{
			Start: anchor{sec.href, 1, strings.Index(p2, "só valem")},
			End:   anchor{sec.href, 1, strings.Index(p2, "; guardam")},
		}
		r3Notes, err := changeReadingNote(nil, vol, readingNote{
			Range: noteRange,
			Text:  "Lembrança da casa da avó em Campinas (nota salva só no Reader).",
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := storeReadingNotes(r3Data, vol, r3Notes); err != nil {
			t.Fatal(err)
		}
		r3Client, err := newIntegrationSync(nil, r3State)
		if err != nil {
			t.Fatal(err)
		}

		r3 := &reader{
			data:            r3Data,
			style:           style,
			language:        lang,
			labels:          translations[lang],
			panel:           &testDisplay{},
			integrationSync: r3Client,
			progressCapture: &r3Client.queue,
			reading:         true,
		}
		r3.useBookPages("dom-casmurro.epub", vol, paginate(vol, style))

		// R3 com Marina conectada (dona vê grifo na página, sublinhado de nota e 2 itens no Caderno)
		r3.settings = settingsClosed
		marinaPage := r3.readingCanvas(false)
		savePNG(lang+"-r3-owner-page", marinaPage)
		r3.loadNotebook(r3.readingNoteDestination())
		r3.settings = settingsNotebook
		marinaNb := r3.notebookCanvas(image.Rectangle{})
		savePNG(lang+"-r3-owner-notebook", marinaNb)

		// R3 para o próximo leitor / sem conta (página limpa e Caderno limpo)
		if err := r3Client.clearPairing(false); err != nil {
			t.Fatal(err)
		}
		if r3.book != nil {
			r3.highlights, _ = loadHighlights(r3.data, r3.book)
			r3.notes, _ = loadReadingNotes(r3.data, r3.book)
		}
		r3.settings = settingsClosed
		cleanPage := r3.readingCanvas(false)
		savePNG(lang+"-r3-clean-page", cleanPage)
		r3.loadNotebook(r3.readingNoteDestination())
		r3.settings = settingsNotebook
		cleanNb := r3.notebookCanvas(image.Rectangle{})
		savePNG(lang+"-r3-clean-notebook", cleanNb)

		if bytes.Equal(marinaPage.Pix, cleanPage.Pix) {
			t.Fatalf("%s: página R3 do próximo leitor não limpou as marcações da dona", lang)
		}
		if bytes.Equal(marinaNb.Pix, cleanNb.Pix) {
			t.Fatalf("%s: Caderno R3 do próximo leitor não limpou os itens da dona", lang)
		}
	}
}

func TestQuadroR3PaginaECadernoLimposParaProximoLeitor(t *testing.T) {
	outDir := t.TempDir()
	t.Setenv("FLIPKIN_QA_PNG_DIR", outDir)
	TestRenderQuadrosEInkVisualQA(t)
	for _, lang := range []string{"pt", "en", "es"} {
		for _, frame := range []string{"r3-owner-page", "r3-owner-notebook", "r3-clean-page", "r3-clean-notebook"} {
			info, err := os.Stat(filepath.Join(outDir, lang+"-"+frame+".png"))
			if err != nil || info.Size() == 0 {
				t.Fatalf("quadro R3 %s-%s.png não foi gerado: %v", lang, frame, err)
			}
		}
	}
}

func TestAchado1ReaderJaPareadoAdotaGrifosENotasLegadosNaAberturaDesparearERevogacao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "ja-pareado", length: len(paragraph), chapters: []chapter{sec}}

	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"
	const contaB = "c_fedcba9876543210"

	writeOwnerlessAnnotations := func(t *testing.T, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(data, "grifos"), 0700); err != nil {
			t.Fatal(err)
		}
		hStart, hEnd := strings.Index(paragraph, "café com açúcar"), strings.Index(paragraph, " na varanda")
		rawH := `[{"inicio":{"chapter":"cap.xhtml","paragraph":0,"byte":` + jsonInt(hStart) + `},"fim":{"chapter":"cap.xhtml","paragraph":0,"byte":` + jsonInt(hEnd) + `}}]`
		if err := os.WriteFile(highlightsPath(data, b), []byte(rawH), 0600); err != nil {
			t.Fatal(err)
		}
		nStart, nEnd := strings.Index(paragraph, "Deixei-me"), strings.Index(paragraph, ", olhando")
		noteRange := readingHighlight{Start: anchor{sec.href, 0, nStart}, End: anchor{sec.href, 0, nEnd}}
		preNotes, err := changeReadingNote(nil, b, readingNote{Range: noteRange, Text: "Nota anterior à atualização"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := storeReadingNotes(data, b, preNotes); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("abertura de Reader ja pareado adota legado e So desparear mais parear B nao entrega para B", func(t *testing.T) {
		data := filepath.Join(t.TempDir(), "posicoes")
		state := filepath.Join(data, "integracao", "estado.json")
		deviceA := pairedDevice{DeviceID: deviceID, Account: contaA, Token: "fkd_a", BookSecret: strings.Repeat("a", 64)}
		if err := storePairedDevice(state, deviceA); err != nil {
			t.Fatal(err)
		}
		writeOwnerlessAnnotations(t, data)

		// Reader já pareado com A abre após a atualização.
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            data,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
		}
		r.useBookPages("livro.epub", b, paginate(b, style))

		// Adotados para A na abertura, sem aguardar novo installReaderPairing.
		hl, err := loadHighlights(data, b)
		if err != nil || len(hl) != 1 || hl[0].Account != contaA {
			t.Fatalf("grifo legado não foi adotado na abertura para conta A: %+v (%v)", hl, err)
		}
		notes, err := loadReadingNotes(data, b)
		if err != nil || len(notes) != 1 || notes[0].Account != contaA {
			t.Fatalf("nota legada não foi adotada na abertura para conta A: %+v (%v)", notes, err)
		}

		// "Só desparear": sem conta o Caderno fica vazio, e ao parear B, B não vê nem adota nada de A.
		if err := client.clearPairing(false); err != nil {
			t.Fatal(err)
		}
		if r.book != nil {
			r.highlights, _ = loadHighlights(r.data, r.book)
			r.notes, _ = loadReadingNotes(r.data, r.book)
		}
		if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 0 {
			t.Fatalf("após Só desparear, itens anteriores à atualização ficaram visíveis sem conta: %+v", entries)
		}
		if err := r.installReaderPairing(pairingExchange{
			Status:     "pareado",
			Token:      "fkd_b",
			BookSecret: strings.Repeat("b", 64),
			Account:    contaB,
		}); err != nil {
			t.Fatal(err)
		}
		if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 0 {
			t.Fatalf("conta B enxergou itens de A anteriores à atualização: %+v", entries)
		}
		hl, _ = loadHighlights(data, b)
		notes, _ = loadReadingNotes(data, b)
		if hl[0].Account != contaA || notes[0].Account != contaA {
			t.Fatalf("conta B roubou anotações de A: grifos=%+v notas=%+v", hl, notes)
		}

		// Confere que um aparelho já pareado adota para a conta atual uma vez só:
		// se depois disso A despareia sem apagar, alguém cria nota/grifo sem conta e A reconecta,
		// nem A nem B adotam o novo item criado sem conta depois da migração inicial.
		data2 := filepath.Join(t.TempDir(), "posicoes")
		state2 := filepath.Join(data2, "integracao", "estado.json")
		if err := storePairedDevice(state2, deviceA); err != nil {
			t.Fatal(err)
		}
		writeOwnerlessAnnotations(t, data2)
		client2, err := newIntegrationSync(nil, state2)
		if err != nil {
			t.Fatal(err)
		}
		if err := client2.clearPairing(false); err != nil {
			t.Fatal(err)
		}
		// Cria outro livro com item sem conta depois que a 1ª adoção já ocorreu.
		b2 := &book{key: "pos-adocao", length: len(paragraph), chapters: []chapter{sec}}
		if err := storeHighlights(data2, b2, []readingHighlight{{
			Start: anchor{sec.href, 0, 0},
			End:   anchor{sec.href, 0, len("Deixei-me")},
		}}); err != nil {
			t.Fatal(err)
		}
		r2 := &reader{
			data:            data2,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client2,
			progressCapture: &client2.queue,
		}
		if err := r2.installReaderPairing(pairingExchange{
			Status:     "pareado",
			Token:      "fkd_a_novo",
			BookSecret: strings.Repeat("a", 64),
			Account:    contaA,
		}); err != nil {
			t.Fatal(err)
		}
		hl2, _ := loadHighlights(data2, b2)
		if len(hl2) != 1 || hl2[0].Account != "" {
			t.Fatalf("aparelho já pareado deveria adotar uma vez só, mas re-adotou item posterior: %+v", hl2)
		}
	})

	t.Run("clearPairing em desparear e revogacao adota sem dono", func(t *testing.T) {
		for _, revoked := range []bool{false, true} {
			root := t.TempDir()
			data := filepath.Join(root, "posicoes")
			state := filepath.Join(root, "integracao-privada", "estado.json")
			deviceA := pairedDevice{DeviceID: deviceID, Account: contaA, Token: "fkd_a", BookSecret: strings.Repeat("a", 64)}
			if err := storePairedDevice(state, deviceA); err != nil {
				t.Fatal(err)
			}
			// Simula newIntegrationSync chamado em -integracao-oasis antes de dataDir estar vinculado,
			// ou clearPairing direto com estado privado separado de posicoes/.
			client, err := newIntegrationSync(nil, state)
			if err != nil {
				t.Fatal(err)
			}
			writeOwnerlessAnnotations(t, data)
			r := &reader{
				data:            data,
				style:           style,
				labels:          translations["pt"],
				panel:           &testDisplay{},
				integrationSync: client,
				progressCapture: &client.queue,
			}
			if revoked {
				if err := r.finishAccountProfile(context.Background(), accountProfileResult{pairing: client.device, err: errDeviceToken}, false); err != nil {
					t.Fatalf("revoked=%t: finishAccountProfile falhou: %v", revoked, err)
				}
			} else {
				res := client.disconnectAndMaybeWipe(context.Background(), errWiFiNotConfirmed, false, data)
				if res.localErr != nil {
					t.Fatalf("revoked=%t: disconnectAndMaybeWipe falhou: %v", revoked, res.localErr)
				}
			}
			hl, err := loadHighlights(data, b)
			if err != nil || len(hl) != 1 || hl[0].Account != contaA {
				t.Fatalf("revoked=%t: clearPairing não adotou grifo para A antes de limpar credencial: %+v (%v)", revoked, hl, err)
			}
			notes, err := loadReadingNotes(data, b)
			if err != nil || len(notes) != 1 || notes[0].Account != contaA {
				t.Fatalf("revoked=%t: clearPairing não adotou nota para A antes de limpar credencial: %+v (%v)", revoked, notes, err)
			}
		}
	})

	t.Run("JSON ilegivel e isolado sem ser pulado calado e falha de escrita e tentada de novo", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignora permissão 0500 de diretório")
		}
		data := filepath.Join(t.TempDir(), "posicoes")
		state := filepath.Join(data, "integracao", "estado.json")
		deviceA := pairedDevice{DeviceID: deviceID, Account: contaA, Token: "fkd_a", BookSecret: strings.Repeat("a", 64)}
		if err := storePairedDevice(state, deviceA); err != nil {
			t.Fatal(err)
		}
		writeOwnerlessAnnotations(t, data)
		corruptHighlight := filepath.Join(data, "grifos", "corrompido.json")
		corruptNote := filepath.Join(data, "notas", "corrompido.json")
		if err := os.WriteFile(corruptHighlight, []byte("{invalido"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(corruptNote, []byte("{invalido"), 0600); err != nil {
			t.Fatal(err)
		}

		// Em diretório somente leitura, nem isolar o JSON corrompido nem gravar adoção funcionam: retorna erro.
		grifosDir := filepath.Join(data, "grifos")
		notasDir := filepath.Join(data, "notas")
		if err := os.Chmod(grifosDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(grifosDir, 0700)
		if err := os.Chmod(notasDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(notasDir, 0700)

		if err := adoptOwnerlessHighlights(data, contaA); err == nil {
			t.Fatal("adoptOwnerlessHighlights não devolveu erro quando isolar/gravar falhou")
		}
		if err := adoptOwnerlessNotes(data, contaA); err == nil {
			t.Fatal("adoptOwnerlessNotes não devolveu erro quando isolar/gravar falhou")
		}

		// Ao inicializar com erro de escrita, fica pendente de nova tentativa e bloqueia Só desparear até a escrita voltar.
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		if err := client.clearPairing(false); err == nil {
			t.Fatal("clearPairing(false) deveria recusar limpar credencial enquanto a escrita de adoção falhar")
		}
		if client.device.Token == "" {
			t.Fatal("credencial foi apagada apesar de falha de escrita na adoção")
		}

		// Quando a escrita volta, os JSONs ilegíveis são isolados em *.corrompido e a adoção conclui para A.
		if err := os.Chmod(grifosDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(notasDir, 0700); err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            data,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
		}
		r.useBookPages("livro.epub", b, paginate(b, style))
		hl, _ := loadHighlights(data, b)
		if len(hl) != 1 || hl[0].Account != contaA {
			t.Fatalf("grifo não adotado na nova tentativa: %+v", hl)
		}
		if _, err := os.Stat(corruptHighlight + ".corrompido"); err != nil {
			t.Fatalf("grifo ilegível não foi isolado em .corrompido: %v", err)
		}
		if _, err := os.Stat(corruptNote + ".corrompido"); err != nil {
			t.Fatalf("nota ilegível não foi isolada em .corrompido: %v", err)
		}
	})
}

func TestAchado2SessaoECapturaAbertasContamAntesDeApagarOuRecontamComAlerta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("abrir Desparear com leitura e sessao abertas ja fecha e mostra pendencias antes de confirmar", func(t *testing.T) {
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
		epubPath, _ := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, device, false)
		state := filepath.Join(intDir, "estado.json")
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
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			network:         &deviceNetwork{},
		}
		if err := r.chooseBook(epubPath); err != nil {
			t.Fatal(err)
		}
		wireKey, err := integrationBookKey(r.book.partialKey, device.BookSecret)
		if err != nil {
			t.Fatal(err)
		}
		client.replaceEditionLinks(map[string]bool{wireKey: true}, map[string]string{wireKey: "ed_1"})

		// Pessoa está no meio da leitura com progresso não capturado (em página > 0) e sessão ativa de 5 min.
		if len(r.pages) < 2 {
			r.pages = append(r.pages, page{chapter: 0, start: anchor{Chapter: r.book.chapters[0].href, Paragraph: 0, Byte: 4}, progress: 5000})
		}
		r.reading = true
		r.current = 1
		r.saved = -1
		r.readingPending = true
		started := time.Now().Add(-5 * time.Minute)
		r.session.started = started
		r.session.activity = time.Now()
		r.session.book = r.book.key
		r.session.link = r.currentSessionLink()
		r.session.pages = 3
		r.session.first = 0
		r.session.latest = 1200

		if before := r.countAllPendingUploads(); before.count != 0 {
			t.Fatalf("fila deveria começar vazia antes de fechar sessão/captura, tinha %+v", before)
		}

		// Abre Conta FlipKin → Desparear → marca "Desparear e apagar meus dados".
		r.settings = settingsAutoSync
		if err := r.touchAccount(ctx, accountDisconnect.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if err := r.touchAccountDisconnect(ctx, accountUnpairWipeCard.Min.Add(image.Pt(20, 20))); err != nil {
			t.Fatal(err)
		}
		if r.wipePending.count < 2 {
			t.Fatalf("esperava contar progresso e sessão recém-fechados (>=2), obteve %+v", r.wipePending)
		}

		// Além disso, se surgir novo progresso/sessão entre marcar o cartão e tocar Confirmar,
		// o toque em Confirmar reconta, exibe o alerta atualizado e NÃO apaga sem segundo toque em "Apagar mesmo assim".
		seenCount := r.wipePending.count
		r.session.started = time.Now().Add(-3 * time.Minute)
		r.session.activity = time.Now()
		r.session.book = r.book.key
		r.session.link = r.currentSessionLink()
		r.session.pages = 2
		r.session.first = 1200
		r.session.latest = 2400

		if err := r.touchAccountDisconnect(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.settings != settingsDisconnectAccount || r.accountDevice().Token == "" {
			t.Fatalf("deveria ter parado na confirmação para avisar da nova pendência antes de apagar: settings=%v token=%q", r.settings, r.accountDevice().Token)
		}
		if r.wipePending.count <= seenCount {
			t.Fatalf("contagem não subiu na recontagem: antes=%d depois=%d", seenCount, r.wipePending.count)
		}
	})
}

func TestAchado3MarcadorDeLimpezaPendenteRetomaNaAberturaEZeraMemoriaEmFalhaParcial(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("disconnectAndMaybeWipe grava marcador antes de limpar e limpa posicoes; se falha parcial, mantem marcador e zera memoria", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignora permissão 0500 de diretório")
		}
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
		epubPath, _ := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, device, false)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}

		// Trava um subdiretório em posicoes/ para simular falha/interrupção no meio da limpeza após clearPairing.
		lockedDir := filepath.Join(dataDir, "bloqueado")
		if err := os.MkdirAll(lockedDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lockedDir, "resto.json"), []byte(`{"x":1}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(lockedDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(lockedDir, 0700)

		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            dataDir,
			shelf:           &shelf{dir: booksDir, data: dataDir},
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			settings:        settingsDisconnectAccount,
			unpairWipeData:  true,
			network:         &deviceNetwork{},
		}
		r.readingJournal.load(dataDir)
		if err := r.chooseBook(epubPath); err != nil {
			t.Fatal(err)
		}
		if !r.readingJournal.recording() || len(r.notes) == 0 {
			t.Fatal("Meu ano e notas deveriam estar carregados antes do despareamento")
		}

		// Confirma "Desparear e apagar meus dados" offline com falha parcial em posicoes/.
		if err := r.touchAccountDisconnect(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.accountDevice().Token != "" {
			t.Fatal("credencial deveria ter sido apagada")
		}
		if r.readingJournal.recording() || len(r.readingJournal.data.Days) != 0 || len(r.highlights) != 0 || len(r.notes) != 0 || r.saved != -1 {
			t.Fatalf("memória não foi zerada na falha parcial de Desparear e apagar: journal=%+v grifos=%d notas=%d saved=%d",
				r.readingJournal, len(r.highlights), len(r.notes), r.saved)
		}
		// Confere que o marcador em disco existe em intDir ou dataDir.
		if _, err := os.Lstat(filepath.Join(intDir, "limpeza-pendente.json")); err != nil {
			t.Fatalf("marcador limpeza-pendente.json não ficou gravado após limpeza interrompida: %v", err)
		}

		// Libera a permissão, recria um arquivo residual simulando queda no meio e reabre o Reader.
		if err := os.Chmod(lockedDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, "meu-ano.json"), []byte(`{"Recording":true,"Days":{"2027-01-01":true}}`), 0600); err != nil {
			t.Fatal(err)
		}
		reopened := &reader{
			data:            dataDir,
			shelf:           &shelf{dir: booksDir, data: dataDir},
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
		}
		reopened.syncAutoSyncState()
		reopened.readingJournal.load(dataDir)
		reopened.restoreLibrary()
		if reopened.readingJournal.recording() {
			t.Fatal("memória do Meu ano permaneceu ativa após reabertura com marcador de limpeza pendente")
		}
		if _, err := os.Lstat(filepath.Join(intDir, "limpeza-pendente.json")); !os.IsNotExist(err) {
			t.Fatalf("marcador não foi removido após retomada concluída: %v", err)
		}
		assertPosicoesCleanAndBooksIntact(t, booksDir, dataDir, intDir, state)
	})

	t.Run("falha parcial em R2 sem conta tambem zera memoria carregada como Meu ano", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignora permissão 0500 de diretório")
		}
		root := t.TempDir()
		booksDir := filepath.Join(root, "livros")
		dataDir := filepath.Join(root, "posicoes")
		intDir := filepath.Join(root, "integracao-privada")
		unpaired := pairedDevice{DeviceID: "K7MQ3TW4XA"}
		epubPath, _ := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, unpaired, false)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, unpaired); err != nil {
			t.Fatal(err)
		}
		lockedDir := filepath.Join(dataDir, "bloqueado")
		if err := os.MkdirAll(lockedDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lockedDir, "resto.json"), []byte(`{"x":1}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(lockedDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(lockedDir, 0700)

		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            dataDir,
			shelf:           &shelf{dir: booksDir, data: dataDir},
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			settings:        settingsWipeLocalData,
		}
		r.readingJournal.load(dataDir)
		if err := r.chooseBook(epubPath); err != nil {
			t.Fatal(err)
		}
		if err := r.touchWipeLocalData(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		if r.readingJournal.recording() || len(r.readingJournal.data.Days) != 0 || len(r.highlights) != 0 || len(r.notes) != 0 || r.saved != -1 {
			t.Fatalf("falha parcial em R2 não zerou estado em memória: journal=%+v grifos=%d notas=%d saved=%d",
				r.readingJournal, len(r.highlights), len(r.notes), r.saved)
		}
	})
}

func TestLimpezaRemoveSymlinksSemApagarAlvosExternos(t *testing.T) {
	root := t.TempDir()
	outsideDir := filepath.Join(root, "fora")
	if err := os.MkdirAll(filepath.Join(outsideDir, "pasta-externa"), 0700); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "intacto.txt")
	nestedOutsideFile := filepath.Join(outsideDir, "pasta-externa", "livro-externo.epub")
	if err := os.WriteFile(outsideFile, []byte("nao-apagar-arquivo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedOutsideFile, []byte("nao-apagar-pasta"), 0600); err != nil {
		t.Fatal(err)
	}

	dataDir := filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(intDir, "estado.json")
	if err := storePairedDevice(state, pairedDevice{DeviceID: "K7MQ3TW4XA"}); err != nil {
		t.Fatal(err)
	}

	symlinkTarget := filepath.Join(outsideDir, "pasta-externa")
	links := map[string]string{
		filepath.Join(dataDir, "grifos"):      symlinkTarget,
		filepath.Join(dataDir, "integracao"):  symlinkTarget,
		filepath.Join(dataDir, "solto.json"):  outsideFile,
		filepath.Join(intDir, "externo-link"): symlinkTarget,
		filepath.Join(intDir, "arquivo.json"): outsideFile,
	}
	for linkPath, target := range links {
		if err := os.Symlink(target, linkPath); err != nil {
			t.Fatal(err)
		}
	}

	// Mesmo se a remoção do symlink posicoes/integracao falhar na 1ª passada (ou se cleanIntegrationDirectory
	// for chamada diretamente sobre um caminho cujo diretório é symlink), nunca pode seguir o symlink para fora.
	if err := cleanIntegrationDirectory(filepath.Join(dataDir, "integracao", "estado.json")); err == nil {
		t.Fatal("cleanIntegrationDirectory seguiu symlink de diretório em vez de recusar")
	}
	if got, err := os.ReadFile(nestedOutsideFile); err != nil || string(got) != "nao-apagar-pasta" {
		t.Fatalf("cleanIntegrationDirectory apagou conteúdo fora de posicoes via symlink: %q (%v)", got, err)
	}

	if err := wipeDeviceReadingData(dataDir, state); err != nil {
		t.Fatalf("wipeDeviceReadingData não deve falhar quando posicoes/integracao é symlink: %v", err)
	}

	for linkPath := range links {
		if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
			t.Fatalf("symlink %s não foi removido: %v", linkPath, err)
		}
	}
	if got, err := os.ReadFile(outsideFile); err != nil || string(got) != "nao-apagar-arquivo" {
		t.Fatalf("alvo externo de arquivo foi alterado ou apagado: %q (%v)", got, err)
	}
	if got, err := os.ReadFile(nestedOutsideFile); err != nil || string(got) != "nao-apagar-pasta" {
		t.Fatalf("alvo externo de diretório foi alterado ou apagado: %q (%v)", got, err)
	}
}

func TestCopilotApenasPrimeiraContaAdotaENovoItemSemContaNaoVaiParaOutraConta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "apenas-primeira-conta", length: len(paragraph), chapters: []chapter{sec}}

	root := t.TempDir()
	data := filepath.Join(root, "posicoes")
	state := filepath.Join(data, "integracao", "estado.json")
	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"
	const contaB = "c_fedcba9876543210"
	if err := storePairedDevice(state, pairedDevice{DeviceID: deviceID}); err != nil {
		t.Fatal(err)
	}

	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{
		data:            data,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		reading:         true,
		integrationSync: client,
		progressCapture: &client.queue,
	}
	r.useBookPages("livro.epub", b, paginate(b, style))
	cleanPage := r.readingCanvas(false)

	// 1) Conta A pareia o aparelho pela primeira vez.
	if err := r.installReaderPairing(pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_a",
		BookSecret: strings.Repeat("a", 64),
		Account:    contaA,
	}); err != nil {
		t.Fatal(err)
	}

	// 2) A escolhe "Só desparear" (sem apagar).
	if err := client.clearPairing(false); err != nil {
		t.Fatal(err)
	}

	// 3) Com o Reader despareado (sem conta), alguém cria um grifo e uma nota sem conta.
	hRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "café com açúcar")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
	}
	if err := r.setHighlight(hRange, true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	nRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "Deixei-me")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, ", olhando")},
	}
	r.highlightDraft.value = nRange
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = "Nota feita sem conta depois do primeiro pareamento"
	if err := r.touchReadingNote(ctx, noteSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	r.readingWarning = ""

	// Sem conta, a nota e o grifo sem dono existem em disco com conta=="".
	hlDisk, err := loadHighlights(data, b)
	notesDisk, errN := loadReadingNotes(data, b)
	if err != nil || errN != nil || len(hlDisk) != 1 || hlDisk[0].Account != "" || len(notesDisk) != 1 || notesDisk[0].Account != "" {
		t.Fatalf("preparo: itens criados sem conta deveriam ter conta vazia: grifos=%+v notas=%+v", hlDisk, notesDisk)
	}

	// 4) Conta B pareia o aparelho: B NÃO vira dona nem enxerga os itens sem conta.
	if err := r.installReaderPairing(pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_b",
		BookSecret: strings.Repeat("b", 64),
		Account:    contaB,
	}); err != nil {
		t.Fatal(err)
	}
	if r.book != nil {
		r.highlights, _ = loadHighlights(r.data, r.book)
		r.notes, _ = loadReadingNotes(r.data, r.book)
	}

	hlAfter, err := loadHighlights(data, b)
	if err != nil || len(hlAfter) != 1 || hlAfter[0].Account != "" {
		t.Fatalf("conta B virou dona de grifo criado sem conta após o 1º pareamento: %+v (%v)", hlAfter, err)
	}
	notesAfter, err := loadReadingNotes(data, b)
	if err != nil || len(notesAfter) != 1 || notesAfter[0].ownerAccount() != "" {
		t.Fatalf("conta B virou dona de nota criada sem conta após o 1º pareamento: %+v (%v)", notesAfter, err)
	}
	if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 0 {
		t.Fatalf("Caderno mostrou itens sem dono para a conta B: %+v", entries)
	}
	if !bytes.Equal(r.readingCanvas(false).Pix, cleanPage.Pix) {
		t.Fatal("página mostrou grifo ou sublinhado sem dono para a conta B")
	}
	r.highlightDraft.value = nRange
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("editor abriu nota sem dono para a conta B: %+v", r.noteForm.note)
	}
}

func TestCopilotFalhaNaAdocaoFalhaFechadoETentaDeNovoQuandoEscritaVolta(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "falha-fechado-adocao", length: len(paragraph), chapters: []chapter{sec}}

	root := t.TempDir()
	data := filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	state := filepath.Join(intDir, "estado.json")
	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: deviceID}); err != nil {
		t.Fatal(err)
	}

	// Cria grifo e nota sem dono antes do primeiro pareamento.
	hRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "café com açúcar")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
	}
	if err := storeHighlights(data, b, []readingHighlight{hRange}); err != nil {
		t.Fatal(err)
	}
	nRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "Deixei-me")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, ", olhando")},
	}
	preNotes, err := changeReadingNote(nil, b, readingNote{Range: nRange, Text: "Nota pré-pareamento bloqueada na escrita"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeReadingNotes(data, b, preNotes); err != nil {
		t.Fatal(err)
	}

	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{
		data:            data,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		reading:         true,
		integrationSync: client,
		progressCapture: &client.queue,
	}
	// Quadro de referência da página sem marcações.
	emptyBook := &book{key: "vazio", length: len(paragraph), chapters: []chapter{sec}}
	r.useBookPages("vazio.epub", emptyBook, paginate(emptyBook, style))
	cleanPage := r.readingCanvas(false)

	r.useBookPages("livro.epub", b, paginate(b, style))

	// Bloqueia escrita em posicoes/grifos e posicoes/notas para forçar falha de writeAtomic na adoção.
	grifosDir := filepath.Join(data, "grifos")
	notasDir := filepath.Join(data, "notas")
	if err := os.Chmod(grifosDir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(grifosDir, 0700)
	if err := os.Chmod(notasDir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(notasDir, 0700)

	// Pareia conta A: estado.json grava, mas writeAtomic da adoção falha.
	if err := r.installReaderPairing(pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_a",
		BookSecret: strings.Repeat("a", 64),
		Account:    contaA,
	}); err != nil {
		t.Fatal(err)
	}
	if r.book != nil {
		r.highlights, _ = loadHighlights(r.data, r.book)
		r.notes, _ = loadReadingNotes(r.data, r.book)
	}

	// FALHA FECHADO: enquanto a adoção não concluiu (itens ainda sem dono em disco),
	// a conta pareada NÃO vê os itens antigos sem dono nem na página, nem no editor, nem no Caderno.
	if entries := r.notebookEntries(r.readingNoteDestination()); len(entries) != 0 {
		t.Fatalf("falhou aberto no Caderno durante erro de adoção: %+v", entries)
	}
	if !bytes.Equal(r.readingCanvas(false).Pix, cleanPage.Pix) {
		t.Fatal("falhou aberto na página durante erro de adoção")
	}
	ctx := context.Background()
	r.highlightDraft.value = nRange
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("falhou aberto no editor de nota durante erro de adoção: %+v", r.noteForm.note)
	}
	r.settings = settingsClosed

	// Restaura permissão de escrita e abre o Caderno/livro: a nova tentativa adota os itens para A,
	// que passam a ter conta==contaA e ficam visíveis para A.
	if err := os.Chmod(grifosDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(notasDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := r.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if len(r.notebook) != 2 {
		t.Fatalf("após escrita voltar, nova tentativa deveria adotar e mostrar os 2 itens para A, viu %+v", r.notebook)
	}
	hlAdopted, _ := loadHighlights(data, b)
	notesAdopted, _ := loadReadingNotes(data, b)
	if len(hlAdopted) != 1 || hlAdopted[0].Account != contaA || len(notesAdopted) != 1 || notesAdopted[0].Account != contaA {
		t.Fatalf("nova tentativa não gravou conta A em disco: grifos=%+v notas=%+v", hlAdopted, notesAdopted)
	}
}

func TestParecer2Achado1MarcadorEmUmSoDiretorioNaoSobraEmFalhaNemImpedeApagarEmDiscoCheio(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("se desparear e apagar falha ao limpar credencial, marcador nao sobra e pareamento nao e desfeito depois", func(t *testing.T) {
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
		epubPath, _ := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, device, false)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}

		// Caso A (reprodução exata do parecer-2 achado 1): intDir aceita escrita, mas posicoes/ está somente leitura
		// (disco USB cheio ou somente leitura). Em 7c3c00f1, writePendingWipeMarker gravava em intDir, falhava em posicoes/,
		// devolvia erro sem desparear e deixava o marcador sobrando em intDir — que depois desfazia o pareamento e apagava tudo!
		if err := os.Chmod(dataDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dataDir, 0700)

		res := client.disconnectAndMaybeWipe(ctx, errWiFiNotConfirmed, true, dataDir)
		if res.after.Token != "" {
			// Se não despareou, NENHUM marcador pode ter sobrado em intDir ou dataDir!
			if hasPendingWipeMarker(dataDir, state) {
				t.Fatal("despareamento não concluiu, mas deixou marcador pendente sobrando")
			}
			// Restaura escrita e abre livro: não pode desfazer pareamento nem apagar meu-ano.json sem pedido.
			if err := os.Chmod(dataDir, 0700); err != nil {
				t.Fatal(err)
			}
			r := &reader{
				data:            dataDir,
				shelf:           &shelf{dir: booksDir, data: dataDir},
				style:           style,
				labels:          translations["pt"],
				panel:           &testDisplay{},
				integrationSync: client,
				progressCapture: &client.queue,
			}
			if err := r.chooseBook(epubPath); err != nil {
				t.Fatal(err)
			}
			saved, err := loadPairedDevice(state)
			if err != nil || saved.Token != device.Token {
				t.Fatalf("marcador que sobrou desfez pareamento sem pedido: %+v (%v)", saved, err)
			}
			if _, err := os.Stat(filepath.Join(dataDir, "meu-ano.json")); err != nil {
				t.Fatalf("marcador que sobrou apagou meu-ano.json sem pedido: %v", err)
			}
		} else {
			// Com "um marcador gravado basta", intDir gravou o marcador, despareou como pedido pelo usuário,
			// falhou ao apagar posicoes/ somente leitura (mantendo o marcador para retomar) e conclui ao voltar a escrita.
			if !hasPendingWipeMarker(dataDir, state) {
				t.Fatal("despareou com posicoes/ somente leitura mas não manteve marcador em intDir para retomar")
			}
			if err := os.Chmod(dataDir, 0700); err != nil {
				t.Fatal(err)
			}
			reopened := &reader{
				data:            dataDir,
				shelf:           &shelf{dir: booksDir, data: dataDir},
				style:           style,
				labels:          translations["pt"],
				panel:           &testDisplay{},
				integrationSync: client,
				progressCapture: &client.queue,
			}
			reopened.restoreLibrary()
			assertPosicoesCleanAndBooksIntact(t, booksDir, dataDir, intDir, state)
		}

		// Caso B: quando AMBOS os diretórios falham ao gravar o marcador (ou quando writePendingWipeMarker falha),
		// nenhum marcador sobra e o pareamento permanece intacto mesmo após restaurar a escrita e abrir livro/biblioteca.
		root2 := t.TempDir()
		books2 := filepath.Join(root2, "livros")
		data2 := filepath.Join(root2, "posicoes")
		int2 := filepath.Join(root2, "integracao-privada")
		epub2, _ := populatePersonalReadingTraces(t, books2, data2, int2, device, false)
		state2 := filepath.Join(int2, "estado.json")
		if err := storePairedDevice(state2, device); err != nil {
			t.Fatal(err)
		}
		client2, err := newIntegrationSync(nil, state2)
		if err != nil {
			t.Fatal(err)
		}
		// Bloqueia criação de marcador em ambos (simulando falha na gravação do marcador).
		if err := os.MkdirAll(filepath.Join(data2, pendingWipeMarker), 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(filepath.Join(data2, pendingWipeMarker), 0700)
		// Primeiro deixa int2 gravar o marcador mas bloqueia clearPairing tornando estado.json um diretório ou int2 0500?
		// Vamos bloquear data2 (0500) E int2 (0500) para falha total do marcador:
		_ = os.Chmod(filepath.Join(data2, pendingWipeMarker), 0700)
		_ = os.RemoveAll(filepath.Join(data2, pendingWipeMarker))
		if err := os.Chmod(data2, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(data2, 0700)
		if err := os.Chmod(int2, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(int2, 0700)

		res2 := client2.disconnectAndMaybeWipe(ctx, errWiFiNotConfirmed, true, data2)
		if res2.localErr == nil || res2.after.Token == "" {
			t.Fatalf("falha ao gravar marcador não deveria prosseguir: %+v", res2)
		}
		_ = os.Chmod(data2, 0700)
		_ = os.Chmod(int2, 0700)
		if hasPendingWipeMarker(data2, state2) {
			t.Fatal("falha ao gravar marcador deixou arquivo residual")
		}
		r2 := &reader{
			data:            data2,
			shelf:           &shelf{dir: books2, data: data2},
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client2,
			progressCapture: &client2.queue,
		}
		if err := r2.chooseBook(epub2); err != nil {
			t.Fatal(err)
		}
		if cur, err := loadPairedDevice(state2); err != nil || cur.Token != device.Token {
			t.Fatalf("pareamento perdido após falha abortada: %+v (%v)", cur, err)
		}
		if _, err := os.Stat(filepath.Join(data2, "meu-ano.json")); err != nil {
			t.Fatalf("meu-ano.json apagado após falha abortada: %v", err)
		}

		// Caso C (rollback quando um marcador já foi escrito e um segundo falha em gravação estrita,
		// ou quando clearPairing falha após writePendingWipeMarkerForDevice):
		root3 := t.TempDir()
		books3 := filepath.Join(root3, "livros")
		data3 := filepath.Join(root3, "posicoes")
		int3 := filepath.Join(root3, "integracao-privada")
		epub3, _ := populatePersonalReadingTraces(t, books3, data3, int3, device, false)
		state3 := filepath.Join(int3, "estado.json")
		if err := storePairedDevice(state3, device); err != nil {
			t.Fatal(err)
		}
		client3, err := newIntegrationSync(nil, state3)
		if err != nil {
			t.Fatal(err)
		}
		// Altera estado.json em disco para outro token (forçando errDeviceStateChanged em clearPairing depois de gravar os marcadores).
		otherDevice := device
		otherDevice.Token = "fkd_outro"
		// Na verdade, disconnectAndMaybeWipe confere current.samePairing antes. Vamos tornar estado.json não-substituível?
		// Em Unix, writeAtomic cria temp em int3 e faz os.Rename(temp, estado.json). Se int3 permitir criar o marcador em data3 (gravável)
		// mas int3 estiver 0500: marcador grava em data3, e clearPairing falha ao adquirir lockOfflineQueue(int3)!
		// Então disconnectAndMaybeWipe DEVE remover o marcador já escrito em data3 e não seguir!
		if err := os.Chmod(int3, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(int3, 0700)
		res3 := client3.disconnectAndMaybeWipe(ctx, errWiFiNotConfirmed, true, data3)
		_ = os.Chmod(int3, 0700)
		if res3.after.Token == "" {
			t.Fatal("esperava manter token quando int3 estava somente leitura")
		}
		if hasPendingWipeMarker(data3, state3) {
			t.Fatal("marcador gravado em posicoes/ sobrou após falha de clearPairing em int3")
		}
		r3 := &reader{
			data:            data3,
			shelf:           &shelf{dir: books3, data: data3},
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client3,
			progressCapture: &client3.queue,
		}
		if err := r3.chooseBook(epub3); err != nil {
			t.Fatal(err)
		}
		if cur, err := loadPairedDevice(state3); err != nil || cur.Token != device.Token {
			t.Fatalf("pareamento desfeito após falha parcial entre data3 e int3: %+v (%v)", cur, err)
		}
		if _, err := os.Stat(filepath.Join(data3, "meu-ano.json")); err != nil {
			t.Fatalf("meu-ano.json apagado sem pedido após falha parcial: %v", err)
		}
	})

	t.Run("R2 com disco cheio em posicoes prossegue quando um marcador e gravado no diretorio privado", func(t *testing.T) {
		root := t.TempDir()
		booksDir := filepath.Join(root, "livros")
		dataDir := filepath.Join(root, "posicoes")
		intDir := filepath.Join(root, "integracao-privada")
		unpaired := pairedDevice{DeviceID: "K7MQ3TW4XA"}
		populatePersonalReadingTraces(t, booksDir, dataDir, intDir, unpaired, true)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, unpaired); err != nil {
			t.Fatal(err)
		}
		// Simula impossibilidade de criar arquivo novo limpeza-pendente.json em posicoes/
		// colocando um subdiretório bloqueado onde writeAtomic em posicoes/ para o marcador falha,
		// ou testando writePendingWipeMarker com posicoes/ 0500 (disco USB sem espaço para novo arquivo).
		if err := os.Chmod(dataDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dataDir, 0700)

		// Um marcador gravado em intDir basta para writePendingWipeMarker ter sucesso!
		if err := writePendingWipeMarker(dataDir, state); err != nil {
			t.Fatalf("writePendingWipeMarker falhou mesmo tendo gravado marcador no diretório privado: %v", err)
		}
		if _, err := os.Stat(filepath.Join(intDir, pendingWipeMarker)); err != nil {
			t.Fatalf("marcador no diretório privado não foi gravado: %v", err)
		}

		// Em R2, mesmo se writeAtomic em posicoes/ falhar por falta de espaço para criar temporário,
		// os os.Remove/os.RemoveAll dos arquivos existentes em posicoes/ (quando unlink é permitido) limpam tudo!
		if err := os.Chmod(dataDir, 0700); err != nil {
			t.Fatal(err)
		}
		// Bloqueia apenas a criação de limpeza-pendente.json em dataDir (ocupando o nome com diretório não-vazio somente leitura)
		// enquanto permite unlink dos demais arquivos existentes em dataDir (como em FAT32 100% cheio: criar falha, unlink funciona).
		fakeFullMarker := filepath.Join(dataDir, pendingWipeMarker)
		if err := os.MkdirAll(filepath.Join(fakeFullMarker, "bloco"), 0700); err != nil {
			t.Fatal(err)
		}
		_ = removePendingWipeMarkers("", state)
		if err := wipeDeviceReadingData(dataDir, state); err != nil {
			// A única pendência se fakeFullMarker não pôde ser removido no final seria removePendingWipeMarkers,
			// mas os arquivos pessoais de leitura em posicoes/ e intDir TÊM de ter sido apagados!
			t.Logf("wipe com obstáculo sintético retornou: %v", err)
		}
		for _, mustBeGone := range []string{
			filepath.Join(dataDir, "meu-ano.json"),
			filepath.Join(dataDir, "vocabulario.json"),
			filepath.Join(dataDir, "colecoes.json"),
			filepath.Join(intDir, "pet-cache.json"),
		} {
			if _, err := os.Stat(mustBeGone); !os.IsNotExist(err) {
				t.Fatalf("disco cheio ao criar marcador em posicoes impediu apagar %s", mustBeGone)
			}
		}
	})
}

func TestParecer2Achado2LimpezaPendenteBloqueiaNovoPareamentoENuncaDesconectaOutraConta(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	root := t.TempDir()
	booksDir := filepath.Join(root, "livros")
	dataDir := filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	const deviceID = "K7MQ3TW4XA"
	deviceA := pairedDevice{
		DeviceID:   deviceID,
		Account:    "c_1111111111111111",
		Token:      "fkd_conta_a",
		BookSecret: strings.Repeat("aa", 32),
	}
	epubPath, _ := populatePersonalReadingTraces(t, booksDir, dataDir, intDir, deviceA, false)
	state := filepath.Join(intDir, "estado.json")
	if err := storePairedDevice(state, deviceA); err != nil {
		t.Fatal(err)
	}

	// Força falha parcial na limpeza de A.
	lockedDir := filepath.Join(dataDir, "bloqueado")
	if err := os.MkdirAll(lockedDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockedDir, "resto.json"), []byte(`{"x":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lockedDir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(lockedDir, 0700)

	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{
		data:            dataDir,
		shelf:           &shelf{dir: booksDir, data: dataDir},
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		integrationSync: client,
		progressCapture: &client.queue,
		settings:        settingsDisconnectAccount,
		unpairWipeData:  true,
		network:         &deviceNetwork{},
	}
	if err := r.touchAccountDisconnect(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if !hasPendingWipeMarker(dataDir, state) {
		t.Fatal("preparo: marcador pendente deveria existir após falha parcial de A")
	}

	// 1) Com marcador pendente, installReaderPairing bloqueia parear B (e na UI o botão também não abre pareamento).
	exchangeB := pairingExchange{
		Status:     "pareado",
		Token:      "fkd_conta_b",
		BookSecret: strings.Repeat("bb", 32),
		Account:    "c_2222222222222222",
	}
	if err := r.installReaderPairing(exchangeB); err == nil {
		t.Fatal("installReaderPairing permitiu parear conta B com marcador de limpeza pendente")
	}
	pairSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hora_servidor":  "2027-01-02T12:00:00Z",
			"codigo":         "ACDEFGHJ",
			"segredo_espera": strings.Repeat("cd", 32),
			"expira_em":      "2027-01-02T12:10:00Z",
		})
	}))
	defer pairSrv.Close()
	pairAPI, err := newDeviceAPI(pairSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	pairAPI.client.Transport = pairSrv.Client().Transport
	client.api = pairAPI
	r.network = &deviceNetwork{state: [2]int{1, 1}, connected: 1}
	if err := r.touchAccount(ctx, accountPairButton.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if r.settings == settingsPairing {
		r.cancelReaderPairing()
		t.Fatal("permitiu abrir tela de pareamento com limpeza anterior pendente")
	}

	// 2) Defesa em profundidade: mesmo que estado.json já contenha um pareamento novo B e sobre um marcador
	// antigo de A (ou sem token), a retomada em chooseBook/restoreLibrary NUNCA desconecta nem apaga a conta B!
	if err := os.Chmod(lockedDir, 0700); err != nil {
		t.Fatal(err)
	}
	deviceB := pairedDevice{
		DeviceID:   deviceID,
		Account:    exchangeB.Account,
		Token:      exchangeB.Token,
		BookSecret: exchangeB.BookSecret,
	}
	if err := storePairedDevice(state, deviceB); err != nil {
		t.Fatal(err)
	}
	clientB, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	qB := accountQueuePath(intDir, deviceB.Account, deviceB.DeviceID)
	if err := storeOfflineQueue(qB, offlineQueue{Format: offlineQueueFormat, Account: deviceB.Account, Device: deviceB.DeviceID, LastSequence: 1}); err != nil {
		t.Fatal(err)
	}
	rB := &reader{
		data:            dataDir,
		shelf:           &shelf{dir: booksDir, data: dataDir},
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		integrationSync: clientB,
		progressCapture: &clientB.queue,
	}
	if err := rB.chooseBook(epubPath); err != nil {
		t.Fatal(err)
	}
	rB.restoreLibrary()
	savedB, err := loadPairedDevice(state)
	if err != nil || savedB.Token != deviceB.Token || clientB.device.Token != deviceB.Token {
		t.Fatalf("retomada de marcador antigo desconectou a nova conta B: saved=%+v mem=%+v (%v)", savedB, clientB.device, err)
	}
	if _, err := os.Stat(qB); err != nil {
		t.Fatalf("retomada apagou a fila da nova conta B: %v", err)
	}
}

func TestParecer2Achado3IgnoraAppleDoubleIsolaJSONTruncadoSemBloquearDesparearERevogacaoSempreRemoveToken(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "livro-valido", length: len(paragraph), chapters: []chapter{sec}}
	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"

	t.Run("AppleDouble ._* e JSON truncado nao bloqueiam So desparear e adotam arquivos validos", func(t *testing.T) {
		data := filepath.Join(t.TempDir(), "posicoes")
		intDir := filepath.Join(t.TempDir(), "integracao-privada")
		state := filepath.Join(intDir, "estado.json")
		deviceA := pairedDevice{DeviceID: deviceID, Account: contaA, Token: "fkd_a", BookSecret: strings.Repeat("a", 64)}
		if err := storePairedDevice(state, deviceA); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		client.dataDir = data

		// Grifo e nota válidos sem dono + arquivos AppleDouble ._*.json + arquivos truncados x.json.
		if err := storeHighlights(data, b, []readingHighlight{{
			Start: anchor{sec.href, 0, strings.Index(paragraph, "café")},
			End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
		}}); err != nil {
			t.Fatal(err)
		}
		notes, err := changeReadingNote(nil, b, readingNote{
			Range: readingHighlight{Start: anchor{sec.href, 0, 0}, End: anchor{sec.href, 0, len("Deixei-me")}},
			Text:  "Nota válida",
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := storeReadingNotes(data, b, notes); err != nil {
			t.Fatal(err)
		}

		appleDoubleH := filepath.Join(data, "grifos", "._livro-valido.json")
		appleDoubleN := filepath.Join(data, "notas", "._livro-valido.json")
		appleDoubleQ := filepath.Join(intDir, "._fila-K7MQ3TW4XA.json")
		truncH := filepath.Join(data, "grifos", "x.json")
		truncN := filepath.Join(data, "notas", "x.json")
		for _, p := range []string{appleDoubleH, appleDoubleN, appleDoubleQ} {
			if err := os.WriteFile(p, []byte("\x00\x05\x16\x07MacOSX"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []string{truncH, truncN} {
			if err := os.WriteFile(p, []byte(`[{"inicio":`), 0600); err != nil {
				t.Fatal(err)
			}
		}

		// AppleDouble ._* é ignorado na contagem de pendências (mesmo com binário MacOSX),
		// enquanto o JSON truncado x.json ainda não isolado avisa sobre arquivo ilegível até a adoção isolá-lo.
		r := &reader{data: data, style: style, labels: translations["pt"], integrationSync: client, progressCapture: &client.queue}

		// "Só desparear" deve ter sucesso: ignora ._*, isola x.json em x.json.corrompido e adota os válidos para A!
		res := client.disconnectAndMaybeWipe(context.Background(), errWiFiNotConfirmed, false, data)
		if res.localErr != nil || res.after.Token != "" {
			t.Fatalf("Só desparear falhou por causa de ._* ou JSON truncado: localErr=%v token=%q", res.localErr, res.after.Token)
		}
		// Com x.json isolado em x.json.corrompido e apenas ._*.json restantes, countAllPendingUploads não acusa erro!
		if summary := r.countAllPendingUploads(); summary.err != nil {
			t.Fatalf("arquivos AppleDouble ._* causaram erro na contagem de pendências: %+v", summary)
		}
		hl, err := loadHighlights(data, b)
		if err != nil || len(hl) != 1 || hl[0].Account != contaA {
			t.Fatalf("grifo válido não foi adotado para A: %+v (%v)", hl, err)
		}
		ns, err := loadReadingNotes(data, b)
		if err != nil || len(ns) != 1 || ns[0].Account != contaA {
			t.Fatalf("nota válida não foi adotada para A: %+v (%v)", ns, err)
		}
		for _, p := range []string{truncH, truncN} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatalf("JSON truncado %s não foi isolado", p)
			}
			if _, err := os.Stat(p + ".corrompido"); err != nil {
				t.Fatalf("cópia isolada %s.corrompido não encontrada: %v", p, err)
			}
		}
		// AppleDouble permaneceu ignorado (não renomeado como corrompido).
		if _, err := os.Stat(appleDoubleH); err != nil {
			t.Fatalf("arquivo AppleDouble foi alterado indevidamente: %v", err)
		}
	})

	t.Run("revogacao sempre remove o token mesmo quando a escrita de adocao em posicoes falha", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignora permissão 0500 de diretório")
		}
		data := filepath.Join(t.TempDir(), "posicoes")
		intDir := filepath.Join(t.TempDir(), "integracao-privada")
		state := filepath.Join(intDir, "estado.json")
		deviceA := pairedDevice{DeviceID: deviceID, Account: contaA, Token: "fkd_revogado", BookSecret: strings.Repeat("a", 64)}
		if err := storePairedDevice(state, deviceA); err != nil {
			t.Fatal(err)
		}
		if err := storeHighlights(data, b, []readingHighlight{{
			Start: anchor{sec.href, 0, strings.Index(paragraph, "café")},
			End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
		}}); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		client.dataDir = data

		// Bloqueia escrita em posicoes/grifos para que a adoção falhe durante a revogação.
		grifosDir := filepath.Join(data, "grifos")
		if err := os.Chmod(grifosDir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(grifosDir, 0700)

		if err := client.clearPairing(true); err != nil {
			t.Fatalf("clearPairing(true) falhou na revogação: %v", err)
		}
		saved, err := loadPairedDevice(state)
		if err != nil || saved.Token != "" || !saved.Revoked {
			t.Fatalf("revogação manteve o token ou não marcou Revoked: %+v (%v)", saved, err)
		}
		adoptSt, err := loadAnnotationAdoptionState(state)
		if err != nil || !adoptSt.FirstPairingDone || adoptSt.PendingAccount != contaA {
			t.Fatalf("PendingAccount não preservou a conta A após falha de escrita na revogação: %+v (%v)", adoptSt, err)
		}
	})
}

func TestCopilotPareamentoIlegivelFalhaFechadoParaItensSemDono(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "ilegivel-sem-dono", length: len(paragraph), chapters: []chapter{sec}}

	root := t.TempDir()
	data := filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	state := filepath.Join(intDir, "estado.json")
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}
	const deviceID = "K7MQ3TW4XA"
	const contaA = "c_0123456789abcdef"
	const contaB = "c_fedcba9876543210"
	if err := storePairedDevice(state, pairedDevice{DeviceID: deviceID}); err != nil {
		t.Fatal(err)
	}

	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{
		data:            data,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		reading:         true,
		integrationSync: client,
		progressCapture: &client.queue,
	}
	r.useBookPages("livro.epub", b, paginate(b, style))
	cleanPage := r.readingCanvas(false)

	// 1) Conclui primeiro pareamento com A e despareia sem apagar.
	if err := r.installReaderPairing(pairingExchange{
		Status: "pareado", Token: "fkd_a", BookSecret: strings.Repeat("a", 64), Account: contaA,
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.clearPairing(false); err != nil {
		t.Fatal(err)
	}

	// 2) Sem conta, cria um grifo e uma nota sem dono.
	hRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "café com açúcar")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
	}
	if err := r.setHighlight(hRange, true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	nRange := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "Deixei-me")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, ", olhando")},
	}
	r.highlightDraft.value = nRange
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = "Nota sem dono criada entre dois pareamentos"
	if err := r.touchReadingNote(ctx, noteSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	r.readingWarning = ""

	// 3) Pareia conta B (itens sem dono continuam ocultos para B).
	if err := r.installReaderPairing(pairingExchange{
		Status: "pareado", Token: "fkd_b", BookSecret: strings.Repeat("b", 64), Account: contaB,
	}); err != nil {
		t.Fatal(err)
	}
	if r.book != nil {
		r.highlights, _ = loadHighlights(r.data, r.book)
		r.notes, _ = loadReadingNotes(r.data, r.book)
	}

	// 4) Corrompe estado.json: leitura falha (failed == true), NÃO pode cair em account == "" e exibir itens sem dono!
	if err := os.WriteFile(state, []byte("{corrompido"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, failed := r.readingNotePairing(); !failed {
		t.Fatal("preparo: estado.json corrompido deveria falhar em readingNotePairing")
	}
	if !bytes.Equal(r.readingCanvas(false).Pix, cleanPage.Pix) {
		t.Fatal("estado.json ilegível expôs grifo ou sublinhado sem dono na página")
	}
	if err := r.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if len(r.notebook) != 0 {
		t.Fatalf("estado.json ilegível expôs itens sem dono no Caderno: %+v", r.notebook)
	}
	r.highlightDraft.value = nRange
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("estado.json ilegível expôs nota sem dono no editor: %+v", r.noteForm.note)
	}
}

func TestCopilotColisaoBibliotecaEDadosNuncaApagaEPUBs(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("library igual a data (-library X -data X)", func(t *testing.T) {
		sharedDir := filepath.Join(t.TempDir(), "compartilhado")
		intDir := filepath.Join(sharedDir, "integracao")
		unpaired := pairedDevice{DeviceID: "K7MQ3TW4XA"}
		epubPath, bookKey := populatePersonalReadingTraces(t, sharedDir, sharedDir, intDir, unpaired, true)
		subBooksDir := filepath.Join(sharedDir, "colecao-usuario")
		if err := os.MkdirAll(subBooksDir, 0755); err != nil {
			t.Fatal(err)
		}
		subEPUB := filepath.Join(subBooksDir, "quincas-borba.epub")
		writeIntegrationEPUB(t, subEPUB, "Quincas Borba")
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, unpaired); err != nil {
			t.Fatal(err)
		}

		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		lib := &shelf{dir: sharedDir, data: sharedDir}
		if err := lib.refresh(); err != nil {
			t.Fatal(err)
		}
		r := &reader{
			data:            sharedDir,
			shelf:           lib,
			style:           style,
			labels:          translations["pt"],
			panel:           &testDisplay{},
			integrationSync: client,
			progressCapture: &client.queue,
			settings:        settingsAutoSync,
		}
		if err := r.chooseBook(epubPath); err != nil {
			t.Fatal(err)
		}

		// Executa limpeza R2 confirmada.
		if err := r.touchAccount(ctx, accountWipeButton.Min.Add(image.Pt(20, 20))); err != nil {
			t.Fatal(err)
		}
		if err := r.touchWipeLocalData(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}

		// Todos os EPUBs (na raiz compartilhada e na subpasta do usuário) permanecem intactos!
		for _, p := range []string{
			filepath.Join(sharedDir, "dom-casmurro.epub"),
			filepath.Join(sharedDir, "memorias-postumas.epub"),
			subEPUB,
		} {
			if info, err := os.Stat(p); err != nil || info.Size() == 0 {
				t.Fatalf("limpeza apagou livro %s quando -library == -data: %v", p, err)
			}
		}
		// E todos os rastros pessoais (grifos, notas, meu-ano, posições) foram apagados!
		for _, gone := range []string{
			filepath.Join(sharedDir, "grifos", bookKey+".json"),
			filepath.Join(sharedDir, "notas", bookKey+".json"),
			filepath.Join(sharedDir, "meu-ano.json"),
			filepath.Join(sharedDir, bookKey+".json"),
			filepath.Join(sharedDir, bookKey+".terminado"),
		} {
			if _, err := os.Stat(gone); !os.IsNotExist(err) {
				t.Fatalf("rastro pessoal %s não foi apagado: %v", gone, err)
			}
		}
	})

	t.Run("library dentro de data (-data X -library X/livros)", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "dados")
		booksInsideData := filepath.Join(dataDir, "livros")
		intDir := filepath.Join(dataDir, "integracao")
		unpaired := pairedDevice{DeviceID: "K7MQ3TW4XA"}
		_, bookKey := populatePersonalReadingTraces(t, booksInsideData, dataDir, intDir, unpaired, false)
		state := filepath.Join(intDir, "estado.json")
		if err := storePairedDevice(state, unpaired); err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(nil, state)
		if err != nil {
			t.Fatal(err)
		}
		lib := &shelf{dir: booksInsideData, data: dataDir}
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
			settings:        settingsWipeLocalData,
		}
		if err := r.touchWipeLocalData(ctx, accountModalConfirm.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"dom-casmurro.epub", "memorias-postumas.epub"} {
			if info, err := os.Stat(filepath.Join(booksInsideData, name)); err != nil || info.Size() == 0 {
				t.Fatalf("limpeza apagou subpasta da biblioteca %s dentro de -data: %v", name, err)
			}
		}
		if _, err := os.Stat(filepath.Join(dataDir, "notas", bookKey+".json")); !os.IsNotExist(err) {
			t.Fatal("notas não foram apagadas")
		}
	})
}



