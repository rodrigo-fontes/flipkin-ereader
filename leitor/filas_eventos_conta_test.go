package main

import (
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

func TestEventQueuesFollowAccountAcrossPairings(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	owner := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_antigo", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, owner); err != nil {
		t.Fatal(err)
	}
	key := "k1:" + strings.Repeat("a", 32)
	completion := pendingCompletion{ID: "123", BookKey: key, LinkRef: "vinculo-1", CompletedAt: time.Now().UTC()}
	legacy := pairingCachePath(state, owner, "conclusoes")
	if err := storeCompletions(legacy, map[string]pendingCompletion{"livro": completion}); err != nil {
		t.Fatal(err)
	}
	session := pendingReadingSession{ID: "456", BookKey: key, LinkRef: "vinculo-1"}
	if err := storePendingReadingSessions(pairingCachePath(state, owner, "sessoes"), []pendingReadingSession{session}); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("fila legada deveria ter sido migrada: %v", err)
	}
	if err := client.clearPairing(true); err != nil {
		t.Fatal(err)
	}

	other := owner
	other.Account, other.Token = "c_abcdef0123456789", "fkd_outra"
	if _, err := os.Stat(completionQueuePath(state, other)); !os.IsNotExist(err) {
		t.Fatal("a outra conta não deve acessar conclusões")
	}
	if _, err := os.Stat(readingSessionsPath(state, other)); !os.IsNotExist(err) {
		t.Fatal("a outra conta não deve acessar sessões")
	}

	owner.Token = "fkd_novo"
	if err := storePairedDevice(state, owner); err != nil {
		t.Fatal(err)
	}
	requests := make(chan struct{}, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Records []pendingCompletion `json:"registros"`
		}
		if req.URL.Path != "/livros/fim" || req.Header.Get("Authorization") != "Bearer "+owner.Token ||
			json.NewDecoder(req.Body).Decode(&body) != nil || len(body.Records) != 1 ||
			body.Records[0].ID != completion.ID || body.Records[0].LinkRef != completion.LinkRef {
			t.Error("conclusão com novo token deve manter ID e vínculo originais")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		requests <- struct{}{}
		json.NewEncoder(w).Encode(map[string]any{
			"hora_servidor": time.Now().UTC(),
			"resultados":    []completionResponse{{ID: completion.ID, Status: "aplicado", CompletionID: "recibo", State: "concluido"}},
		})
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client, err = newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	client.replaceEditionLinks(map[string]bool{key: false}, nil)
	sessions, err := loadPendingReadingSessions(readingSessionsPath(state, owner))
	if err != nil || len(sessions) != 1 || sessions[0] != session {
		t.Fatalf("a sessão original deveria permanecer após repareamento: %v, %v", sessions, err)
	}
	if err := client.sendCompletions(context.Background(), t.TempDir()); err != nil || len(requests) != 1 {
		t.Fatalf("a conclusão pendente deveria ser reenviada com o token novo: %v", err)
	}
}
