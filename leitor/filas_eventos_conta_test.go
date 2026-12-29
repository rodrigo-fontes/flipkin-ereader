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

func TestEventQueuesReconcileAfterRollback(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	sessions := []pendingReadingSession{{ID: "sessao-ativa"}, {ID: "sessao-repetida"}}
	moreSessions := []pendingReadingSession{{ID: "sessao-repetida"}, {ID: "sessao-do-retorno"}}
	ownerSessions := readingSessionsPath(state, device)
	oldSessions := pairingCachePath(state, device, "sessoes")
	if err := storePendingReadingSessions(ownerSessions, sessions); err != nil {
		t.Fatal(err)
	}
	if err := storePendingReadingSessions(oldSessions, moreSessions); err != nil {
		t.Fatal(err)
	}
	completions := map[string]pendingCompletion{
		"a": {ID: "ativa"}, "b": {ID: "repetida"},
	}
	moreCompletions := map[string]pendingCompletion{
		"a": {ID: "conflito"}, "b": {ID: "repetida"}, "c": {ID: "do-retorno"},
	}
	ownerCompletions := completionQueuePath(state, device)
	oldCompletions := pairingCachePath(state, device, "conclusoes")
	if err := storeCompletions(ownerCompletions, completions); err != nil {
		t.Fatal(err)
	}
	if err := storeCompletions(oldCompletions, moreCompletions); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := newIntegrationSync(nil, state); err != nil {
			t.Fatalf("inicialização %d com filas após retorno: %v", i, err)
		}
	}
	gotSessions, err := loadPendingReadingSessions(ownerSessions)
	if err != nil || len(gotSessions) != 3 || gotSessions[2].ID != "sessao-do-retorno" {
		t.Fatalf("fila de sessões reconciliada: %v (%v)", gotSessions, err)
	}
	gotCompletions, err := loadPendingCompletions(ownerCompletions)
	if err != nil || len(gotCompletions) != 3 || gotCompletions["a"].ID != "ativa" || gotCompletions["c"].ID != "do-retorno" {
		t.Fatalf("fila de conclusões reconciliada: %v (%v)", gotCompletions, err)
	}
	for _, path := range []string{oldSessions, oldCompletions} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("fila legada ainda ativa: %v", err)
		}
	}
	backups, err := filepath.Glob(ownerCompletions + "-conclusoes-retorno-*.json")
	if err != nil || len(backups) != 1 {
		t.Fatalf("deveria haver uma cópia privada do conflito: %v (%v)", backups, err)
	}
	backup, err := loadPendingCompletions(backups[0])
	if err != nil || backup["a"].ID != "conflito" {
		t.Fatalf("o registro conflitante não foi preservado: %v (%v)", backup, err)
	}
}

// deferred1926 deixa a fila de A cheia e a vaga sem conta carimbada.
func deferred1926(t *testing.T) (dir, target, slot string) {
	dir = t.TempDir()
	target, slot = accountQueuePath(dir, accountA26, device1926), legacyProgressQueuePath(dir, device1926)
	writeQueue1926(t, target, fillCount1926(accountA26, offlineQueueCount, 1))
	writeQueue1926(t, slot, queue1926("", offlineQueueCount+1))
	must1926(t, adoptProgressQueue(dir, accountA26, device1926))
	return dir, target, slot
}

func TestDeferredOwnerlessSlotAdoptsWhenRoomOpens(t *testing.T) {
	dir, target, slot := deferred1926(t)
	checkSequences1926(t, slot, []uint64{offlineQueueCount + 1}, "")
	queue, _, _ := loadOfflineQueue(target, accountA26)
	queue.Records = queue.Records[:offlineQueueCount-2]
	must1926(t, storeOfflineQueue(target, queue))
	must1926(t, adoptProgressQueue(dir, accountA26, device1926))
	got, adopted := sequences1926(t, target)
	if len(got) != offlineQueueCount-1 || got[len(got)-1] != offlineQueueCount+1 || adopted.Account != accountA26 {
		t.Fatalf("adoção depois da folga: %d", len(got))
	}
	missing1926(t, slot)
}

func TestOwnerlessSlotExactCapAdoptsWithoutStamp(t *testing.T) {
	dir := t.TempDir()
	writeQueue1926(t, accountQueuePath(dir, accountA26, device1926), fillCount1926(accountA26, offlineQueueCount-1, 1))
	writeQueue1926(t, legacyProgressQueuePath(dir, device1926), queue1926("", offlineQueueCount))
	must1926(t, adoptProgressQueue(dir, accountA26, device1926))
	missing1926(t, legacyProgressQueuePath(dir, device1926))
	missing1926(t, deferredSlotPath(dir, device1926))
}

func TestDeferredSlotKeepsAccountIsolation(t *testing.T) {
	dir, target, slot := deferred1926(t)
	queue, _, _ := loadOfflineQueue(target, accountA26)
	queue.Records = queue.Records[:10]
	must1926(t, storeOfflineQueue(target, queue))
	must1926(t, adoptProgressQueue(dir, accountB26, device1926))
	must1926(t, adoptProgressQueue(dir, "", device1926))
	missing1926(t, accountQueuePath(dir, accountB26, device1926))
	checkSequences1926(t, slot, []uint64{offlineQueueCount + 1}, "")
}

// A escrita não adota: fila velha (ou esvaziada) gravada duas vezes e repetição
// após queda deixam a adoção para a rodada seguinte, sem perda nem cópia.
func TestDeferredSlotAdoptsOnlyOnNextRound(t *testing.T) {
	for _, kept := range []int{10, 0} {
		dir, target, slot := deferred1926(t)
		saved, err := os.ReadFile(slot)
		must1926(t, err)
		queue, _, _ := loadOfflineQueue(target, accountA26)
		queue.Records = queue.Records[:kept]
		must1926(t, storeOfflineQueue(target, queue))
		must1926(t, storeOfflineQueue(target, queue))
		checkSequences1926(t, slot, []uint64{offlineQueueCount + 1}, "")
		for range 2 {
			must1926(t, adoptProgressQueue(dir, accountA26, device1926))
			got, _ := sequences1926(t, target)
			if len(got) != kept+1 || got[kept] != offlineQueueCount+1 {
				t.Fatalf("rodada seguinte com %d: %v", kept, got)
			}
			missing1926(t, slot)
			missing1926(t, deferredSlotPath(dir, device1926))
			// queda antes de remover a vaga e o carimbo
			must1926(t, os.WriteFile(slot, saved, 0600))
			must1926(t, markSlotDeferred(dir, device1926, accountA26))
		}
	}
}

// Fluxo real: o lote confirmado abre folga e queueForDevice adota.
func TestConfirmedBatchThenNextRoundAdopts(t *testing.T) {
	_, target, slot := deferred1926(t)
	queue := fillCount1926(accountA26, 3, 1)
	items, err := offlineItems(queue.Records)
	must1926(t, err)
	batch := batchPayload{ID: device1926 + "-b-" + items[1].sequenceText, Records: queue.Records[1:]}
	writeQueue1926(t, target, queue)
	done := recordReview{Action: "confirmar"}
	must1926(t, updateOfflineQueue(target, accountA26, batch, &batchReview{Records: []recordReview{done, done}}))
	checkSequences1926(t, target, []uint64{1}, accountA26)
	capture := &progressCapture{filename: target, device: device1926}
	_, err = capture.queueForDevice(device1926With(accountA26))
	must1926(t, err)
	checkSequences1926(t, target, []uint64{1, offlineQueueCount + 1}, accountA26)
	missing1926(t, slot)
}

func TestRaisedSequenceStillAdoptsDeferredSlot(t *testing.T) {
	dir, target, slot := deferred1926(t)
	queue, _, _ := loadOfflineQueue(target, accountA26)
	queue.Records = queue.Records[:10]
	queue.LastSequence = offlineQueueCount + 1
	raw, err := json.Marshal(newProgressRecord(device1926, offlineQueueCount+2, "livro", 1, time.Unix(int64(offlineQueueCount+2), 0)))
	must1926(t, err)
	queue.Records, queue.LastSequence = append(queue.Records, raw), offlineQueueCount+2
	must1926(t, storeOfflineQueue(target, queue))
	must1926(t, adoptProgressQueue(dir, accountA26, device1926))
	got, adopted := sequences1926(t, target)
	if len(got) != 12 || got[10] != offlineQueueCount+1 || adopted.LastSequence != offlineQueueCount+2 {
		t.Fatalf("vaga com seq_max alto não adotou: %v", got)
	}
	missing1926(t, slot)
	missing1926(t, deferredSlotPath(dir, device1926))
}

func TestWriteOfflineQueueFailureKeepsPreviousFile(t *testing.T) {
	dir := t.TempDir()
	target := accountQueuePath(dir, accountA26, device1926)
	writeQueue1926(t, target, queue1926(accountA26, 1))
	before, _ := os.ReadFile(target)
	must1926(t, os.Chmod(dir, 0500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	queue, _, _ := loadOfflineQueue(target, accountA26)
	queue.LastSequence = 2
	if _, err := writeOfflineQueue(target, queue); err == nil {
		t.Fatal("gravação em pasta só leitura deveria falhar")
	}
	_ = os.Chmod(dir, 0700)
	if after, err := os.ReadFile(target); err != nil || string(before) != string(after) {
		t.Fatal("falha de gravação alterou o arquivo anterior")
	}
}
