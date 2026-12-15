package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQuotaPreservesProgressAndKeepsLinksAvailable(t *testing.T) {
	dir := t.TempDir()
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef",
		Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32),
	}
	state := filepath.Join(dir, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 2, 58, 0, 0, time.UTC)
	var lots, links int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		reply := map[string]any{"hora_servidor": now}
		switch request.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/vinculos/resumo":
			reply["lista"] = "igual"
			links++
		case "/pet":
			reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
		case "/lote":
			var lote struct {
				Records []progressRecord `json:"registros"`
			}
			if err := json.NewDecoder(request.Body).Decode(&lote); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			lots++
			switch lots {
			case 1:
				reply["erro"] = "cota_diaria"
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(http.StatusTooManyRequests)
			case 2:
				if len(lote.Records) != 2 {
					t.Error("o 429 deve preservar ambos os registros")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				reply["cota"] = map[string]string{"reinicia_em": now.Add(2 * time.Minute).Format(time.RFC3339)}
				reply["resultados"] = []recordReview{
					{ID: lote.Records[0].ID, Status: "aplicado"},
					{ID: lote.Records[1].ID, Status: "retido", Reason: "cota_cheia"},
				}
			case 3:
				if len(lote.Records) != 1 || lote.Records[0].ID != device.DeviceID+"-000002" {
					t.Error("só o registro retido deve ser reenviado com o mesmo ID")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				reply["cota"] = map[string]string{"aviso": "cota_proxima"}
				reply["resultados"] = []recordReview{{ID: lote.Records[0].ID, Status: "aplicado"}}
			default:
				t.Error("o aparelho reenviou um lote durante a espera")
			}
		default:
			t.Errorf("rota inesperada: %s", request.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(reply)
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
	for _, pos := range []readingProgress{100, 200} {
		if err := sync.queue.store("md5p:"+strings.Repeat("a", 32), pos, now); err != nil {
			t.Fatal(err)
		}
	}
	send := func(expectedLots, expectedLinks int) (syncResult, error) {
		t.Helper()
		result, err := sync.send(context.Background(), &shelf{})
		if lots != expectedLots || links != expectedLinks {
			t.Fatalf("requisições: %d lotes, %d vínculos", lots, links)
		}
		return result, err
	}
	expectWait := func(err error) {
		t.Helper()
		var quota *deviceQuotaError
		if !errors.As(err, &quota) || quota.Delay < time.Minute || quota.Delay > 2*time.Minute {
			t.Fatalf("espera do servidor não respeitada: %v", err)
		}
	}

	_, err = send(1, 1)
	expectWait(err)
	_, err = send(1, 2)
	expectWait(err)
	sync.quotaUntil = time.Now().Add(-time.Second)
	partial, err := send(2, 3)
	expectWait(err)
	if partial.confirmed != 1 || partial.pending != 1 {
		t.Fatalf("confirmação parcial incorreta: %+v", partial)
	}
	_, err = send(2, 4)
	expectWait(err)
	sync.quotaUntil = time.Now().Add(-time.Second)
	result, err := send(3, 5)
	if err != nil || result.confirmed != 1 || !result.quotaNear {
		t.Fatalf("reenvio após a cota: %+v, %v", result, err)
	}
}
