package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLotePulaLivroRetidoEEnviaOsSeguintesNaMesmaSessao(t *testing.T) {
	const deviceID = "ACDEFGHJK7"
	const account = "c_1234567890abcdef"
	blockedKey := "k1:" + strings.Repeat("a", 32)
	otherKey := "k1:" + strings.Repeat("b", 32)
	dir := t.TempDir()
	filename := filepath.Join(dir, "fila.json")
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Device: deviceID, LastSequence: 105}
	for i := 1; i <= 105; i++ {
		key := blockedKey
		if i > 103 {
			key = otherKey
		}
		record := newProgressRecord(deviceID, uint64(i), key, readingProgress(i), time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))
		raw, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		queue.Records = append(queue.Records, raw)
	}
	if err := storeOfflineQueue(filename, queue); err != nil {
		t.Fatal(err)
	}

	batches := make(chan string, 3)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var batch batchPayload
		if req.URL.Path != "/lote" || json.NewDecoder(req.Body).Decode(&batch) != nil || len(batch.Records) == 0 {
			t.Error("requisição de lote inválida")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var reviews []recordReview
		for _, raw := range batch.Records {
			var record progressRecord
			if err := json.Unmarshal(raw, &record); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			review := recordReview{ID: record.ID, Status: "aplicado"}
			if record.BookKey == blockedKey {
				review.Status, review.Reason = "retido", "livro_sem_ficha"
			}
			reviews = append(reviews, review)
		}
		batches <- fmt.Sprintf("%s:%d", batch.ID, len(reviews))
		json.NewEncoder(w).Encode(map[string]any{"hora_servidor": "2026-12-23T12:00:00Z", "resultados": reviews})
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := &integrationSync{api: api, device: pairedDevice{Account: account, DeviceID: deviceID}, queue: progressCapture{filename: filename}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := client.sendProgress(ctx, &shelf{}, false)
	if err != nil || result.confirmed != 2 || result.pending != 103 || result.waitingForCard != 103 {
		t.Fatalf("sincronização = %+v, %v", result, err)
	}
	if len(batches) != 2 {
		t.Fatalf("esperava dois lotes, recebeu %d", len(batches))
	}
	wantFirst, wantSecond := deviceID+"-b-000001:100", deviceID+"-b-000104:2"
	if first, second := <-batches, <-batches; first != wantFirst || second != wantSecond {
		t.Fatalf("lotes = %s, %s; esperava %s, %s", first, second, wantFirst, wantSecond)
	}
	persisted, _, err := readOfflineQueue(filename, account)
	if err != nil || len(persisted.Records) != 103 {
		t.Fatalf("registros retidos desapareceram: %d, %v", len(persisted.Records), err)
	}
	for i, raw := range persisted.Records {
		if string(raw) != string(queue.Records[i]) {
			t.Fatalf("registro retido %d mudou", i)
		}
	}
}
