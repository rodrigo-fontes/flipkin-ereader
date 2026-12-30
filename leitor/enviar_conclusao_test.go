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
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestCompletionTransportRetriesSameIntentAndAppliesReceipts(t *testing.T) {
	const token = "fkd_teste"
	now := time.Date(2026, 12, 18, 19, 20, 21, 123000000, time.UTC)
	uuid := regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
	utc := regexp.MustCompile(`^2026-12-18T19:20:[0-5][0-9]\.123Z$`)
	firstIDs := make(map[string]string)
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/functions/v1/aparelho/v1/livros/fim" ||
			r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-FK-Cliente") != "wing" ||
			r.Header.Get("X-FK-Plugin") == "" {
			t.Error("pedido de conclusão fora do contrato")
		}
		var request struct {
			Records []pendingCompletion `json:"registros"`
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil || len(raw) > 8192 || json.Unmarshal(raw, &request) != nil {
			t.Error("corpo inválido ou maior que 8 KiB")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		limit := completionBatchLimit
		if requests == 5 {
			limit = 1
		}
		if len(request.Records) != limit {
			t.Errorf("pedido %d deveria ter %d conclusões", requests, limit)
		}
		results := make([]completionResponse, len(request.Records))
		for i, item := range request.Records {
			if !uuid.MatchString(item.ID) || !utc.MatchString(item.CompletedAt.Format(time.RFC3339Nano)) ||
				item.LinkRef != "" && !uuid.MatchString(item.LinkRef) {
				t.Error("o pedido deve usar UUIDs e milissegundos em UTC com Z")
			}
			if id := firstIDs[item.BookKey]; id != "" && id != item.ID {
				t.Error("reenvio trocou a chave idempotente")
			}
			firstIDs[item.BookKey] = item.ID
			results[i] = completionResponse{ID: item.ID, Status: "aplicado", CompletionID: "recibo-" + item.ID, State: "concluido"}
		}
		switch requests {
		case 1:
			w.WriteHeader(http.StatusNotFound)
			return
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case 3:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case 4:
			results[0].Status = "ja_aplicado"
			results[1].Status = "retido"
			results[2].Status = "rejeitado"
			results[3].Status, results[3].State = "ja_aplicado", "desfeito"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"resultados": results, "hora_servidor": now})
	}))
	defer server.Close()

	api, err := newDeviceAPI(server.URL + "/functions/v1/aparelho/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client = server.Client()
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: token, Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, path)
	if err != nil {
		t.Fatal(err)
	}
	queue := completionQueuePath(path, device)
	data := t.TempDir()
	entries := make(map[string]pendingCompletion)
	for i := range 21 {
		key := fmt.Sprintf("epub-%02d", i)
		entries[key] = pendingCompletion{BookKey: fmt.Sprintf("k1:%032x", i), CompletedAt: now.Add(time.Duration(i) * time.Second)}
		if i != 0 {
			entry := entries[key]
			entry.LinkRef = "9b1c4e8a-55f2-4d0e-8a51-3f0c2b7d6e11"
			entries[key] = entry
		}
	}
	if err := storeCompletions(queue, entries); err != nil {
		t.Fatal(err)
	}
	undone := filepath.Join(data, "epub-03.terminado")
	if err := ensureLocalCompletion(undone); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, want := range []error{nil, deviceHTTPError(429), deviceHTTPError(503), nil} {
		if err := client.sendCompletions(ctx, data); !errors.Is(err, want) {
			t.Fatalf("envio devolveu %v, esperado %v", err, want)
		}
	}
	left, err := loadPendingCompletions(queue)
	if err != nil || len(left) != 1 || left["epub-01"].ID == "" {
		t.Fatalf("somente o término retido deve continuar na fila: %v", err)
	}
	if _, err := os.Stat(undone); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("um recibo já desfeito não pode recriar o término: %v", err)
	}
	if receipt := readCompletionReceipt(filepath.Join(data, "epub-00.terminado")); receipt.CompletionID == "" || receipt.IntentID == "" {
		t.Fatal("o recibo não ficou no marcador")
	}
	if raw, err := os.ReadFile(filepath.Join(data, "epub-02.terminado")); err != nil || string(raw) != "1\n" {
		t.Fatalf("a rejeição deve preservar a conclusão local: %v", err)
	}
}

func TestRecompletionReplacesReceiptBeforeRemovingIntent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client := &integrationSync{statePath: path, device: device}
	queue := completionQueuePath(path, device)
	marker := filepath.Join(dir, "livro.terminado")
	confirmar := func(id string) {
		t.Helper()
		item := pendingCompletion{ID: id, LinkRef: "vinculo"}
		if err := storeCompletions(queue, map[string]pendingCompletion{"livro": item}); err != nil {
			t.Fatal(err)
		}
		result := completionResponse{ID: id, Status: "aplicado", State: "concluido", CompletionID: "recibo-" + id}
		if err := client.applyCompletionResponse(queue, dir, []string{"livro"}, []pendingCompletion{item}, []completionResponse{result}); err != nil {
			t.Fatal(err)
		}
		if got := readCompletionReceipt(marker); got.IntentID != id || got.CompletionID != result.CompletionID {
			t.Fatalf("recibo desatualizado após concluir: %q", got.CompletionID)
		}
		if pending, err := loadPendingCompletions(queue); err != nil || len(pending) != 0 {
			t.Fatalf("fila após confirmação: %d, erro %v", len(pending), err)
		}
	}
	confirmar("antiga")
	confirmar("nova")
	if err := applyCompletionReceipt(marker, completionReceiptOwner(path, device), pendingCompletion{ID: "antiga"}, completionResponse{Status: "ja_aplicado", State: "desfeito"}); err != nil {
		t.Fatal(err)
	}
	if readCompletionReceipt(marker).IntentID != "nova" {
		t.Fatal("Desfazer antigo removeu a reconclusão")
	}
	reversal := completionReversal{book: "livro", linkRef: "vinculo", id: "recibo-nova"}
	reopened, err := client.applyCompletionReversals(dir, []completionReversal{reversal})
	if err != nil || !reopened["livro"] {
		t.Fatalf("não reabriu a reconclusão: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marcador após Desfazer: %v", err)
	}
}
