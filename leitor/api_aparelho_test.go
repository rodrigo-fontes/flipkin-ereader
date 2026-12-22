package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBookKeyCTOVector(t *testing.T) {
	const fingerprint = "0123456789abcdef0123456789abcdef"
	const secret = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	key, err := integrationBookKey(fingerprint, secret)
	if err != nil || key != "k1:66fc66f2575a06af5f464345a49885be" {
		t.Fatalf("chave do vetor = %q, erro = %v", key, err)
	}
}

func TestPairDeviceContract(t *testing.T) {
	const code = "ACDEFGHJ"
	waitSecret, bookSecret := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	const token, account = "fkd_teste", "c_1234567890abcdef"
	var id string
	var pairedAt string
	var exchanges int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-FK-Plugin") == "" || r.Header.Get("X-FK-Cliente") != "wing" {
			t.Error("cabeçalhos de pareamento inválidos")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		now := time.Now().UTC().Truncate(time.Second)
		data := map[string]any{"hora_servidor": now}
		switch r.URL.Path {
		case "/functions/v1/aparelho/v1/pareamento/iniciar":
			id = body["aparelho_id"]
			if len(body) != 2 || !validDeviceID(id) || body["nome_aparelho"] != "Reader teste" {
				t.Error("pedido de início inválido")
			}
			data["codigo"], data["segredo_espera"], data["expira_em"] = code, waitSecret, now.Add(10*time.Minute)
		case "/functions/v1/aparelho/v1/pareamento/trocar":
			if len(body) != 2 || body["aparelho_id"] != id || body["segredo_espera"] != waitSecret {
				t.Error("pedido de troca inválido")
			}
			exchanges++
			data["situacao"] = "aguardando"
			if exchanges == 2 {
				pairedAt = now.Format(time.RFC3339)
				data["situacao"], data["token"], data["conta_ref"], data["segredo_chave"] = "pareado", token, account, bookSecret
			}
		default:
			t.Errorf("rota inesperada: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(data)
	}))
	defer server.Close()

	api, err := newDeviceAPI(server.URL + "/functions/v1/aparelho/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	state := filepath.Join(t.TempDir(), "estado.json")
	var output bytes.Buffer
	if err := pairDevice(context.Background(), api, state, "Reader teste", strings.NewReader("\n\n"), &output); err != nil {
		t.Fatal(err)
	}
	saved, err := loadPairedDevice(state)
	if currentBootID() != "" && (saved.BootID != currentBootID() || saved.Offset == nil) {
		t.Fatal("o pareamento não registrou a medição deste boot")
	}
	saved.deviceClock = deviceClock{}
	if err != nil || saved != (pairedDevice{DeviceID: id, Token: token, BookSecret: bookSecret, Account: account, Name: "Reader teste", PairedAt: pairedAt}) || pairedAt == "" || exchanges != 2 {
		t.Fatal("pareamento não persistido")
	}
	info, err := os.Stat(state)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("estado de pareamento sem as permissões esperadas")
	}
	if !strings.Contains(output.String(), code) || !strings.Contains(output.String(), "Aguardando") ||
		strings.Contains(output.String(), waitSecret) || strings.Contains(output.String(), token) ||
		strings.Contains(output.String(), bookSecret) {
		t.Fatal("saída de pareamento inválida")
	}
}

func writeIntegrationEPUB(t *testing.T, epub, title string) {
	t.Helper()
	file, err := os.Create(epub)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf": `<package><metadata><title>` + title + `</title><creator>Autora teste</creator></metadata>
		<manifest><item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest>
		<spine><itemref idref="chapter"/></spine></package>`,
		"chapter.xhtml": `<html><body><p>` + strings.Repeat("á", 1300) + `</p></body></html>`,
	} {
		part, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationSendsCardAndRetriesSameProgress(t *testing.T) {
	dir := t.TempDir()
	epub := filepath.Join(dir, "local.epub")
	writeIntegrationEPUB(t, epub, "Livro teste")
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32), Account: "c_1234567890abcdef"}
	if err := storePairedDevice(state, pairedDevice{DeviceID: device.DeviceID}); err != nil {
		t.Fatal(err)
	}
	sent := 0
	var firstID, expectedKey string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+device.Token {
			t.Error("autorização ausente")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		data := map[string]any{"hora_servidor": "2026-12-14T16:00:00Z"}
		switch r.URL.Path {
		case "/aparelho/verificar":
			data["aparelho_id"] = device.DeviceID
		case "/pet":
			data["versao"], data["sem_pet"], data["png_bytes"] = "sem_pet", true, 0
		case "/vinculos/resumo":
			data["lista"] = "igual"
		case "/livros/ficha":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["chave_livro"] != expectedKey ||
				body["titulo"] != "Livro teste" || body["autor"] != "Autora teste" || body["formato"] != "epub" ||
				body["total_paginas_estimado"] != float64(1) || body["total_estimado"] != true {
				t.Error("ficha inválida")
			}
			data["ficha_id"], data["na_estante"] = "f_teste", true
		case "/lote":
			if got := r.Header.Get("X-FK-Cliente"); got != "wing" {
				t.Errorf("origem do lote autenticado = %q; esperada wing", got)
			}
			var batch struct {
				Records []progressRecord `json:"registros"`
			}
			if json.NewDecoder(r.Body).Decode(&batch) != nil || len(batch.Records) != 1 {
				t.Error("lote inválido")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			record := batch.Records[0]
			if record.BookKey != expectedKey || record.Progress != 4231 || record.Created.Nanosecond() != 987000000 || !record.ClockUncertain {
				t.Error("progresso inválido")
			}
			sent++
			if sent == 1 {
				firstID = record.ID
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if record.ID != firstID {
				t.Error("ID mudou no reenvio")
			}
			data["resultados"] = []recordReview{{ID: record.ID, Status: "ja_aplicado"}}
		default:
			t.Error("rota inesperada")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(data)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	sync, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	shelf := &shelf{books: []shelfBook{{path: epub}}}
	fp, err := os.Open(epub)
	if err != nil {
		t.Fatal(err)
	}
	stat, err := fp.Stat()
	if err != nil {
		t.Fatal(err)
	}
	partial, err := legacyBookKey(fp, stat.Size())
	fp.Close()
	if err != nil {
		t.Fatal(err)
	}
	expectedKey, err = integrationBookKey(partial, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 12, 14, 16, 0, 0, 987654321, time.UTC)
	if err := sync.queue.store(partial, 4231, created); err != nil {
		t.Fatal(err)
	}
	beforePairing, _, err := readOfflineQueue(sync.queue.filename, "")
	if err != nil || beforePairing.Account != "" || len(beforePairing.Records) != 1 {
		t.Fatal("captura anterior ao pareamento não foi gravada")
	}
	var local progressRecord
	if err := json.Unmarshal(beforePairing.Records[0], &local); err != nil || local.BookKey != partial {
		t.Fatal("a fila precisa guardar a impressão parcial antes do pareamento")
	}
	if _, err := sync.send(context.Background(), shelf); err == nil || sent != 0 {
		t.Fatal("envio sem pareamento deveria ficar na fila")
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	if _, err := sync.send(context.Background(), shelf); err == nil {
		t.Fatal("a primeira resposta deve falhar")
	}
	result, err := sync.send(context.Background(), shelf)
	if err != nil || result.confirmed != 1 || sent != 2 || firstID != local.ID {
		t.Fatalf("reenvio falhou: %+v, %v", result, err)
	}
	batch, err := nextOfflineBatch(sync.queue.filename, device.Account)
	if err != nil || len(batch.Records) != 0 {
		t.Fatal("o progresso confirmado permaneceu na fila")
	}
}

func TestProgressSyncSendsLaterBatchesWhenFirstRecordIsRetained(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32), Account: "c_1234567890abcdef"}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	const key = "k1:0123456789abcdef0123456789abcdef"
	const retainedID = "ACDEFGHJK7-000001"
	releaseRetained := false
	var sizes []int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Records []progressRecord `json:"registros"`
		}
		if r.URL.Path != "/lote" || json.NewDecoder(r.Body).Decode(&batch) != nil {
			t.Error("envio inválido")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		sizes = append(sizes, len(batch.Records))
		results := make([]recordReview, 0, len(batch.Records))
		for _, record := range batch.Records {
			result := recordReview{ID: record.ID, Status: "aplicado"}
			if record.ID == retainedID && !releaseRetained {
				result.Status, result.Reason = "retido", "livro_sem_ficha"
			}
			results = append(results, result)
		}
		json.NewEncoder(w).Encode(map[string]any{"resultados": results, "hora_servidor": "2026-12-18T21:00:00Z"})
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
	queue := offlineQueue{Format: offlineQueueFormat, Account: device.Account, Device: device.DeviceID, LastSequence: batchCount + 1}
	for i := 1; i <= batchCount+1; i++ {
		record, err := json.Marshal(newProgressRecord(device.DeviceID, uint64(i), key, readingProgress(i), time.Now()))
		if err != nil {
			t.Fatal(err)
		}
		queue.Records = append(queue.Records, record)
	}
	if err := storeOfflineQueue(client.queue.filename, queue); err != nil {
		t.Fatal(err)
	}
	result, err := client.sendProgress(context.Background(), &shelf{}, false)
	if err != nil || result.confirmed != batchCount || result.pending != 1 || result.waitingForCard != 1 ||
		len(sizes) != 2 || sizes[0] != batchCount || sizes[1] != 1 {
		t.Fatalf("a sincronização deveria enviar dois lotes e reter um registro: %+v, lotes %v, erro %v", result, sizes, err)
	}
	batch, err := nextOfflineBatch(client.queue.filename, device.Account)
	if err != nil || len(batch.Records) != 1 || string(batch.Records[0]) != string(queue.Records[0]) {
		t.Fatalf("a fila deve preservar só o registro retido com seu ID: %+v, erro %v", batch, err)
	}
	releaseRetained = true
	result, err = client.sendProgress(context.Background(), &shelf{}, false)
	if err != nil || result.confirmed != 1 || result.pending != 0 || len(sizes) != 3 || sizes[2] != 1 {
		t.Fatalf("o reenvio deveria confirmar só o registro retido: %+v, lotes %v, erro %v", result, sizes, err)
	}
}

func TestDeviceQueuePreservesOwnerAfterRevocation(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef"}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	const fingerprint = "md5p:0123456789abcdef0123456789abcdef"
	if err := sync.queue.store(fingerprint, 42, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: device.DeviceID}); err != nil {
		t.Fatal(err)
	}
	if err := sync.queue.store(fingerprint, 43, time.Now()); err != nil {
		t.Fatal("a revogação não deve impedir a captura local:", err)
	}
	other := pairedDevice{DeviceID: device.DeviceID, Account: "c_0000000000000002"}
	if err := storePairedDevice(state, other); err != nil {
		t.Fatal(err)
	}
	if err := sync.queue.store(fingerprint, 44, time.Now()); err == nil {
		t.Fatal("uma segunda conta não deve anexar registros à fila pendente")
	}
	queue, _, err := readOfflineQueue(sync.queue.filename, "")
	if err != nil || queue.Account != device.Account || len(queue.Records) != 2 {
		t.Fatal("os registros pendentes devem ficar com a conta anterior")
	}
}
