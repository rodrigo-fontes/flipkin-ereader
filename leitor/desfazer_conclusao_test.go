package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteCompletionUndoRequiresReceiptAndCurrentLink(t *testing.T) {
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	if err := exec.Command("python3", "teste/gerar_epub.py", epub).Run(); err != nil {
		t.Fatal(err)
	}
	library := &shelf{dir: dir, data: dir}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(epub)
	if err != nil {
		t.Fatal(err)
	}
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	statePath := filepath.Join(dir, "estado.json")
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	remoteID, link, state := "outra-conclusao", "vinculo-a", "desfeito"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/progresso/consulta" {
			t.Error("rota incorreta")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hora_servidor": "2026-12-18T19:40:00Z",
			"livros": []any{map[string]any{
				"chave_livro": key, "conhecido": true, "vinculado": true,
				"vinculo_ref": link, "pos_bp": 6200, "confirmacao_pendente": false,
				"conclusao_reader": map[string]string{"conclusao_id": remoteID, "estado": state, "versao": "versao-1"},
			}},
		})
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client = server.Client()
	client, err := newIntegrationSync(api, statePath)
	if err != nil {
		t.Fatal(err)
	}
	r := reader{book: volume, data: dir, integrationSync: client}
	marker := r.completionPath()
	// Simula o recibo gravado antes de a fila mudar para o escopo da conta.
	queue := pairingCachePath(statePath, device, "conclusoes")
	intent := pendingCompletion{ID: "intencao", LinkRef: "vinculo-a"}
	if err := applyCompletionReceipt(marker, filepath.Base(queue), intent, completionResponse{
		Status: "aplicado", CompletionID: "conclusao-a", State: "concluido",
	}); err != nil {
		t.Fatal(err)
	}
	_, previous, _ := volume.anchorForProgress(100)
	position := filepath.Join(dir, volume.key+".json")
	if err := storeAnchor(position, previous); err != nil {
		t.Fatal(err)
	}
	read := func() []remoteMove {
		t.Helper()
		moves, _, err := client.readProgress(context.Background(), library)
		if err != nil {
			t.Fatal(err)
		}
		return moves
	}

	read()
	if !r.bookCompletionSaved() {
		t.Fatal("desfazer de outro recibo apagou a conclusão")
	}
	remoteID, link = "conclusao-a", "vinculo-b"
	read()
	if !r.bookCompletionSaved() {
		t.Fatal("desfazer de outro vínculo apagou a conclusão")
	}
	link = "vinculo-a"
	if moves := read(); len(moves) != 0 {
		t.Fatal("a consulta de Desfazer alteraria a posição local")
	}
	if r.bookCompletionSaved() {
		t.Fatal("a confirmação local deveria reabrir após o Desfazer")
	}
	if got, err := loadAnchor(position); err != nil || got != previous {
		t.Fatalf("posição mudou após Desfazer: %v", err)
	}
	state = "concluido"
	read()
	if r.bookCompletionSaved() {
		t.Fatal("resposta anterior recriou a conclusão revertida")
	}

	// O servidor aceitou a fila anterior sem referência e a consulta
	// provou o vínculo vigente pelo mesmo recibo.
	if err := applyCompletionReceipt(marker, filepath.Base(queue), pendingCompletion{ID: "intencao-legada"}, completionResponse{
		Status: "aplicado", CompletionID: "conclusao-legada", State: "concluido",
	}); err != nil {
		t.Fatal(err)
	}
	remoteID, state, link = "conclusao-legada", "desfeito", ""
	read()
	if !r.bookCompletionSaved() {
		t.Fatal("uma consulta sem referência vigente apagou o recibo legado")
	}
	link = "vinculo-a"
	if moves := read(); len(moves) != 0 || r.bookCompletionSaved() {
		t.Fatal("o recibo legado deve reabrir somente após a consulta comprovar o vínculo vigente")
	}

	t.Run("desfeito após novo pareamento", func(t *testing.T) {
		remoteID = "conclusao-nova"
		path := completionQueuePath(statePath, device)
		if err := storeCompletions(path, map[string]pendingCompletion{volume.key: intent}); err != nil {
			t.Fatal(err)
		}
		result := completionResponse{Status: "aplicado", CompletionID: remoteID, State: "concluido"}
		if err := client.applyCompletionResponse(path, dir, []string{volume.key}, []pendingCompletion{intent}, []completionResponse{result}); err != nil {
			t.Fatal(err)
		}
		if got := readCompletionReceipt(marker); got.CompletionID != remoteID || strings.Contains(got.Pairing, device.Account) {
			t.Fatal("recibo ausente ou com identificador da conta em claro")
		}
		reparear := func(conta, token string) {
			t.Helper()
			if err := client.clearPairing(true); err != nil {
				t.Fatal(err)
			}
			next := device
			next.Account, next.Token = conta, token
			if err := storePairedDevice(statePath, next); err != nil {
				t.Fatal(err)
			}
			client, err = newIntegrationSync(api, statePath)
			if err != nil {
				t.Fatal(err)
			}
		}
		reparear("c_abcdef1234567890", "fkd_outra")
		read()
		if !r.bookCompletionSaved() {
			t.Fatal("outra conta removeu o recibo")
		}
		reparear(device.Account, "fkd_novo")
		read()
		if r.bookCompletionSaved() {
			t.Fatal("Desfazer da mesma conta não reabriu o livro após reparear")
		}
	})
}
