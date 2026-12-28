package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSincronizacaoRecebeAvancoEMantemPendencia(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "livro.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", filename).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	library := &shelf{dir: dir, data: dir}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(filename)
	if err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pending := true
	remote := readingProgress(6200)
	var key, extra string
	known := true
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Keys []string `json:"chaves"`
		}
		if req.URL.Path != "/v1/progresso/consulta" || req.Header.Get("Authorization") != "Bearer token-ficticio" || json.NewDecoder(req.Body).Decode(&body) != nil || len(body.Keys) != 1 || body.Keys[0] != key {
			t.Error("requisição de progresso inválida")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !known {
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-17T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":false}]}`, key)
			return
		}
		fmt.Fprintf(w, `{"hora_servidor":"2026-12-17T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":true,%s"ficha_id":"ficha-teste","na_estante":true,"pos_bp":%d,"confirmacao_pendente":%t}]}`, key, extra, remote, pending)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := integrationSync{api: api, statePath: filepath.Join(dir, "estado.json"), device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-ficticio", BookSecret: strings.Repeat("a", 64)}}
	if err := storePairedDevice(client.statePath, client.device); err != nil {
		t.Fatal(err)
	}
	key, _, err = client.bookMetadata(library.books[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	r := reader{integrationSync: &client, shelf: library, style: style, data: dir, reading: true, labels: translations["pt"]}
	r.loadBook(filename, volume)
	if err := storeAnchor(r.position, r.pages[0].start); err != nil {
		t.Fatal(err)
	}
	r.saved = 0
	ctx := context.Background()
	sync := func(wantMoved, wantPending int) {
		t.Helper()
		moves, count, err := client.readProgress(ctx, library)
		if err != nil {
			t.Fatal(err)
		}
		if count == nil || known && *count != 1 || !known && *count != 0 {
			t.Fatalf("esperada uma ficha confirmada, recebido %v", count)
		}
		moved, pending, err := r.applyRemoteMoves(moves)
		if err != nil || moved != wantMoved || pending != wantPending {
			t.Fatalf("recebidos=%d pendentes=%d erro=%v", moved, pending, err)
		}
	}
	sync(0, 1)
	if got := r.editionLinkLines()[0]; got != "Vínculo ainda não confirmado" {
		t.Fatal("API anterior confundida com livro sem vínculo")
	}
	extra = `"vinculado":false,`
	if r.current != 0 || !hasPendingRemote(library.metadata[volume.key]) {
		t.Fatal("a confirmação deve preservar posição local")
	}
	pending = false
	for _, screen := range []settingsState{settingsHighlight, settingsReadingNote, settingsDictionary} {
		r.settings = screen
		sync(0, 0)
		if saved, err := loadAnchor(r.position); err != nil || r.current != 0 || saved != r.pages[0].start {
			t.Fatalf("um avanço recebido deve preservar o trecho em uso: %v", err)
		}
	}
	r.settings = settingsClosed
	r.applyDeferredRemoteMove()
	if r.current == 0 || r.deferredRemoteMove != nil {
		t.Fatal("ao voltar à leitura, o avanço pendente precisa ser aplicado")
	}
	if got := r.editionLinkLines()[0]; got != "Livro sem vínculo: não entra nas estatísticas" {
		t.Fatal("ficha na estante confundida com edição vinculada")
	}
	for _, language := range []string{"pt", "en", "es"} {
		r.labels = translations[language]
		for _, line := range r.editionLinkLines() {
			if measure(style.settingsDetail, line) > right-margin {
				t.Errorf("aviso fora da margem em %s", language)
			}
		}
		if len(wrap(style.settingsDetail, r.quickNotice(), right-136)) > 3 {
			t.Errorf("aviso cortado nos controles em %s", language)
		}
	}
	r.labels = translations["pt"]
	extra = `"vinculado":true,`
	local, err := loadAnchor(r.position)
	if err != nil || local != r.activeAnchor() || r.current == 0 || hasPendingRemote(library.metadata[volume.key]) {
		t.Fatalf("não aplicou o avanço: %v, %+v", err, local)
	}
	remote = 1200
	sync(0, 0)
	client.links = loadEditionLinks(client.statePath, client.device)
	if r.editionLinkLines()[0] != "Livro vinculado ao FlipKin" {
		t.Fatal("vínculo confirmado não persistiu")
	}
	original := client.device
	client.device.Account = "c_aaaaaaaaaaaaaaaa"
	if r.editionLinkLines()[0] != "Vínculo ainda não confirmado" {
		t.Fatal("mostrou vínculo de outra conta")
	}
	client.device = original
	previousKey := volume.partialKey
	volume.partialKey = strings.Repeat("b", 32)
	if r.editionLinkLines()[0] != "Vínculo ainda não confirmado" {
		t.Fatal("mostrou vínculo de outro arquivo")
	}
	volume.partialKey = previousKey
	known = false
	sync(0, 0)
	if notice := r.quickNotice(); !strings.Contains(notice, "Biblioteca → Livros do FlipKin Reader") ||
		!strings.Contains(notice, "Conta FlipKin → Sincronizar biblioteca") {
		t.Fatal("o aviso precisa indicar como vincular e como atualizar um vínculo já feito")
	}
	after, err := loadAnchor(r.position)
	if err != nil || after != local {
		t.Fatal("o app não deve retroceder a leitura automaticamente")
	}
}

func TestJanelaDeSincronizacaoComCota(t *testing.T) {
	for _, tc := range []struct {
		name      string
		petStatus int
		wantErr   error
	}{
		{"recebe o pet e a posição", http.StatusOK, nil},
		{"interrompe ao exigir atualização", http.StatusUpgradeRequired, errUpdateReader},
		{"interrompe ao revogar pareamento", http.StatusUnauthorized, errDeviceToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bookPath := filepath.Join(dir, "livro.epub")
			if output, err := exec.Command("python3", "teste/gerar_epub.py", bookPath).CombinedOutput(); err != nil {
				t.Fatalf("gerar EPUB: %v: %s", err, output)
			}
			library := &shelf{dir: dir, data: dir}
			if err := library.refresh(); err != nil {
				t.Fatal(err)
			}
			volume, err := openBook(bookPath)
			if err != nil {
				t.Fatal(err)
			}
			device := pairedDevice{
				DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef",
				Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32),
			}
			state := filepath.Join(dir, "estado.json")
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			key := petBookKey(bookPath, device.BookSecret)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch req.URL.Path {
				case "/aparelho/verificar":
					fmt.Fprintf(w, `{"aparelho_id":%q,"hora_servidor":"2026-12-15T03:00:00Z"}`, device.DeviceID)
				case "/livros/ficha":
					fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","ficha_id":"ficha-teste","na_estante":true}`)
				case "/lote":
					w.Header().Set("Retry-After", "120")
					w.WriteHeader(http.StatusTooManyRequests)
					fmt.Fprint(w, `{"erro":"cota_diaria"}`)
				case "/vinculos/resumo":
					fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","lista":"igual"}`)
				case "/pet":
					if req.Header.Get("X-FK-Descanso") != "1" || req.Header.Get("X-FK-Livro") != key {
						t.Error("a janela não pediu os dados de descanso do livro")
					}
					w.WriteHeader(tc.petStatus)
					if tc.petStatus == http.StatusOK {
						fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","versao":"sem_pet","sem_pet":true,"png_bytes":0}`)
					} else if tc.petStatus == http.StatusUnauthorized {
						fmt.Fprint(w, `{"erro":"token_invalido"}`)
					}
				case "/progresso/consulta":
					if tc.wantErr != nil {
						t.Error("a janela consultou a posição após um erro que exige interromper a sincronização")
					}
					fmt.Fprintf(w, `{"hora_servidor":"2026-12-15T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":true,"ficha_id":"ficha-teste","na_estante":true,"pos_bp":6200,"confirmacao_pendente":false}]}`, key)
				default:
					t.Errorf("rota inesperada: %s", req.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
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
			if err := client.queue.store(volume.partialKey, 100, time.Now()); err != nil {
				t.Fatal(err)
			}

			result, moves, err := client.sendManual(context.Background(), library)
			var quota *deviceQuotaError
			if !errors.As(err, &quota) || quota.Delay <= 0 {
				t.Fatalf("recuo da cota ausente: %v", err)
			}
			if tc.wantErr == nil {
				if len(moves) != 1 || moves[0].advance <= 100 || result.bookCount == nil || *result.bookCount != 1 {
					t.Fatalf("avanço remoto ausente durante o recuo: %+v, %+v", result, moves)
				}
			} else if !errors.Is(err, tc.wantErr) || len(moves) != 0 || result.bookCount != nil {
				t.Fatalf("sincronização deveria parar em %v: %+v, %+v, %v", tc.wantErr, result, moves, err)
			}
			batch, err := nextOfflineBatch(accountQueuePath(filepath.Dir(state), device.Account, device.DeviceID), device.Account)
			if err != nil || len(batch.Records) != 1 {
				t.Fatalf("registro pendente não foi preservado: %+v, %v", batch, err)
			}
			saved, err := loadPairedDevice(state)
			if err != nil || (tc.wantErr == errDeviceToken && (!saved.Revoked || saved.Token != "")) ||
				(tc.wantErr != errDeviceToken && !saved.samePairing(device)) {
				t.Fatalf("estado inesperado do pareamento: revogado=%t, %v", saved.Revoked, err)
			}
		})
	}
}

func TestAparelhoSalvaPareamentoSemPerderFila(t *testing.T) {
	dir := t.TempDir()
	client, err := newIntegrationSync(nil, filepath.Join(dir, "estado.json"))
	if err != nil {
		t.Fatal(err)
	}
	original := client.device.DeviceID
	record, err := json.Marshal(newProgressRecord(original, 1, "livro", 1, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	records := []json.RawMessage{record}
	if err := writeAtomic(dir, client.queue.filename, func(file *os.File) error {
		return json.NewEncoder(file).Encode(offlineQueue{Format: offlineQueueFormat, Device: original, LastSequence: 1, Records: records})
	}); err != nil {
		t.Fatal(err)
	}
	r := reader{integrationSync: client}
	if err := r.installReaderPairing(pairingExchange{Status: "pareado", Token: "token-ficticio", BookSecret: strings.Repeat("a", 64), Account: "c_0123456789abcdef"}); err != nil {
		t.Fatal(err)
	}
	if r.needsPairing() || client.device.DeviceID != original {
		t.Fatal("deve vincular o mesmo aparelho")
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.queue.queueForDevice(client.device); err != nil {
		unlock()
		t.Fatal(err)
	}
	unlock()
	file, err := os.Open(client.queue.filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || !strings.Contains(string(data), "livro") {
		t.Fatal("o vínculo alterou a fila")
	}
}
