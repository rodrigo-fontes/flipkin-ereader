package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompletionTransportRetriesSameIntentAndAppliesReceipts(t *testing.T) {
	const token = "fkd_teste"
	now := time.Date(2026, 12, 18, 19, 20, 21, 123000000, time.UTC)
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
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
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
			if item.ID == "" || item.CompletedAt.Nanosecond() != 123000000 {
				t.Error("a conclusão deve ter identificador e preservar milissegundos")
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
	}
	if err := storeCompletions(queue, entries); err != nil {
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
	if receipt := readCompletionReceipt(filepath.Join(data, "epub-00.terminado")); receipt.CompletionID == "" || receipt.IntentID == "" {
		t.Fatal("o recibo não ficou no marcador")
	}
	if raw, err := os.ReadFile(filepath.Join(data, "epub-02.terminado")); err != nil || string(raw) != "1\n" {
		t.Fatalf("a rejeição deve preservar a conclusão local: %v", err)
	}
}
