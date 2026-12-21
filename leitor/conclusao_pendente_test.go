package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLinkedCompletionPersistsSeparatelyFromProgress(t *testing.T) {
	local := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, statePath)
	if err != nil {
		t.Fatal(err)
	}
	volume := &book{key: "livro", partialKey: strings.Repeat("cd", 16)}
	link, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	path := completionQueuePath(statePath, device)
	now := time.Date(2026, 12, 18, 19, 4, 0, 0, time.UTC)
	withoutLink := reader{book: &book{key: "sem-vinculo", partialKey: strings.Repeat("ef", 16)}, data: local, integrationSync: client}
	if err := withoutLink.saveBookCompletion(now); err != nil || !withoutLink.bookCompletionSaved() {
		t.Fatalf("livro de conta pareada sem vínculo deve aceitar o término local: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("livro sem vínculo entrou na fila")
	}

	r := reader{book: volume, data: local, integrationSync: client}
	client.replaceEditionLinks(map[string]bool{link: true}, map[string]string{link: "vinculo-a"})
	if err := r.saveBookCompletion(now); err != nil {
		t.Fatal(err)
	}
	if err := r.saveBookCompletion(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	records, err := loadPendingCompletions(path)
	if err != nil || len(records) != 1 || records[volume.key].BookKey != link || records[volume.key].LinkRef != "vinculo-a" || records[volume.key].ID == "" || !records[volume.key].CompletedAt.Equal(now) {
		t.Fatalf("a conclusão deve preservar a confirmação original: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("a fila deve ficar em arquivo privado: %v", err)
	}
	batch, err := nextOfflineBatch(client.queue.filename, device.Account)
	if err != nil || len(batch.Records) != 0 {
		t.Fatalf("o lote de progresso v1 deve continuar vazio: %v", err)
	}
	if err := os.Remove(r.completionPath()); err != nil {
		t.Fatal(err)
	}
	if !r.bookCompletionSaved() {
		t.Fatal("a fila privada precisa preservar a confirmação se o marcador local se perder")
	}
	if _, err := os.Stat(r.completionPath()); err != nil {
		t.Fatal("a leitura da confirmação precisa recompor o marcador local")
	}

	// Uma nova conta não pode usar um vínculo que estava em memória.
	replacement := device
	replacement.Account = "c_abcdef0123456789"
	replacement.Token = "fkd_outra_conta"
	if err := storePairedDevice(statePath, replacement); err != nil {
		t.Fatal(err)
	}
	if err := client.queueCompletion(volume, now); !errors.Is(err, errDeviceStateChanged) {
		t.Fatalf("troca de conta deveria impedir gravação pela credencial antiga: %v", err)
	}
	if _, err := os.Stat(completionQueuePath(statePath, replacement)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("uma conta nova recebeu a conclusão anterior")
	}

	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	if err := client.clearPairing(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("desparear precisa remover a fila privada")
	}
	if !r.bookCompletionSaved() {
		t.Fatal("desparear deve preservar o término local")
	}
}
