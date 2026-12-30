package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadingSessionQueueRequiresSameConfirmedLinkThroughout(t *testing.T) {
	data := t.TempDir()
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	volume := &book{key: "volume", partialKey: strings.Repeat("cd", 16)}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	epub := filepath.Join(data, "livro.epub")
	if err := os.WriteFile(epub, []byte("epub fictício"), 0600); err != nil {
		t.Fatal(err)
	}
	r := reader{data: data, book: volume, bookPath: epub, integrationSync: client, reading: true}
	now := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	queue := readingSessionsPath(path, device)
	r.trackReadingSession(now)
	client.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "vinculo-a"})
	r.finishReadingSession(now.Add(time.Minute))
	for _, file := range []string{queue, filepath.Join(data, sessionFile)} {
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("vínculo posterior exportaria ou persistiria leitura anterior: %v", err)
		}
	}
	if r.session.last.Minutes != 1 {
		t.Fatal("o relógio precisa medir tempo mesmo sem vínculo")
	}
	if err := os.Remove(epub); err != nil {
		t.Fatal(err)
	}
	r.forgetDeletedLocalSession()
	if !r.session.last.Ended.IsZero() {
		t.Fatal("a remoção do EPUB precisa apagar a sessão local sem vínculo")
	}

	r.trackReadingSession(now.Add(time.Minute))
	r.finishReadingSession(now.Add(2 * time.Minute))
	if _, err := os.Stat(queue); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("só abrir o EPUB não deve criar sessão para envio: %v", err)
	}
	r.trackReadingSession(now.Add(2 * time.Minute))
	r.session.pages++
	persist := r.prepareReadingSessionEnd(now.Add(3 * time.Minute))
	if persist == nil || r.session.last.Minutes != 1 || r.session.last.Account != device.Account {
		t.Fatal("o primeiro quadro precisa ter o resumo atual antes da gravação")
	}
	if _, err := os.Stat(queue); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preparar o quadro aguardou a gravação: %v", err)
	}
	persist()
	if got := readSessionSummary(data); got != r.session.last {
		t.Fatalf("o resumo salvo deve ser o mesmo exibido: %+v", got)
	}
	pending, err := loadPendingReadingSessions(queue)
	if err != nil || len(pending) != 1 || pending[0].BookKey != key || pending[0].LinkRef != "vinculo-a" {
		t.Fatalf("sessão de livro vinculado não foi preparada: %v", err)
	}
	if batch, err := nextOfflineBatch(client.queue.filename, device.Account); err != nil || len(batch.Records) != 0 {
		t.Fatalf("sessão entrou no lote que já é enviado: %v", err)
	}
	client.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "vinculo-b"})
	pending, err = loadPendingReadingSessions(queue)
	if err != nil || len(pending) != 0 {
		t.Fatalf("a troca de vínculo não descartou a sessão do vínculo anterior: %v", err)
	}
	r.trackReadingSession(now.Add(4 * time.Minute))
	r.finishReadingSession(now.Add(5 * time.Minute))
	if err := client.clearPairing(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(queue); err != nil {
		t.Fatalf("a revogação precisa preservar a fila local vinculada à conta: %v", err)
	}
}
