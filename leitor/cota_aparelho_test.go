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
	"unsafe"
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

func TestQuotaUntilUsesMinOfMonotonicAndWallClock(t *testing.T) {
	var sync integrationSync
	sync.setQuotaDelay(10 * time.Minute)
	if sync.quotaUntil.IsZero() {
		t.Fatal("quotaUntil deveria ser preenchido")
	}
	if !strings.Contains(sync.quotaUntil.String(), "m=") {
		t.Fatalf("quotaUntil deve manter leitura monotônica para limitar atraso do relógio: %s", sync.quotaUntil.String())
	}
	if wait := sync.quotaWaitAt(time.Now()); wait < 9*time.Minute || wait > 10*time.Minute {
		t.Fatalf("espera imediata fora da faixa: %v", wait)
	}

	// Direção 1 (suspensão no Linux): relógio de parede avança enquanto o monotônico para.
	if wait := quotaWaitFrom(50*time.Minute, -time.Second); wait != 0 {
		t.Fatalf("suspensão além do prazo de parede deveria zerar a espera; veio %v", wait)
	}
	if wait := quotaWaitFrom(50*time.Minute, 10*time.Minute); wait != 10*time.Minute {
		t.Fatalf("suspensão parcial deveria usar o menor (parede 10m); veio %v", wait)
	}
	base := time.Now()
	sync.quotaUntil = base.Add(time.Hour)
	if wait := sync.quotaWaitAt(base.Round(0).Add(time.Hour + time.Second)); wait != 0 {
		t.Fatalf("após suspensão além do prazo de parede, espera deveria ser 0; veio %v", wait)
	}
	if wait := sync.quotaWaitAt(base.Round(0).Add(30 * time.Minute)); wait != 30*time.Minute {
		t.Fatalf("antes do prazo de parede, espera esperada 30m; veio %v", wait)
	}

	// Direção 2 (relógio atrasado / passo para trás): monotônico limita a espera sem alongar.
	if wait := quotaWaitFrom(5*time.Minute, 24*time.Hour); wait != 5*time.Minute {
		t.Fatalf("relógio atrasado deveria usar o menor (monotônico 5m); veio %v", wait)
	}
	if wait := quotaWaitFrom(-time.Second, 24*time.Hour); wait != 0 {
		t.Fatalf("com monotônico vencido e parede atrasada, espera deveria ser 0; veio %v", wait)
	}

	// Prova direta em quotaWaitAt deslocando só a parede de um time.Now() que mantém o monotônico.
	passo := func(t time.Time, sec int64) time.Time {
		(*struct {
			wall uint64
			ext  int64
			loc  *time.Location
		})(unsafe.Pointer(&t)).wall += uint64(sec) << 30
		return t
	}
	sync.setQuotaDelay(10 * time.Minute)
	if wait := sync.quotaWaitAt(passo(time.Now(), 660)); wait != 0 {
		t.Fatalf("quotaWaitAt com parede +11m e monotônico parado deveria ser 0; veio %v", wait)
	}
	if wait := sync.quotaWaitAt(passo(time.Now(), 300)); wait < 4*time.Minute || wait > 5*time.Minute+time.Second {
		t.Fatalf("quotaWaitAt com parede +5m e monotônico parado deveria ficar perto de 5m; veio %v", wait)
	}
	if wait := sync.quotaWaitAt(passo(time.Now(), -86400)); wait <= 0 || wait > 10*time.Minute {
		t.Fatalf("quotaWaitAt com parede -24h não pode passar de 10m; veio %v", wait)
	}
}
