package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const partial2346 = "md5p:0123456789abcdef0123456789abcdef"

func paired2346(t *testing.T) *integrationSync {
	t.Helper()
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_0123456789abcdef", Token: "token-ficticio", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	c, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProgresso2346Relogio(t *testing.T) {
	id, uptime := currentBootID, deviceUptime
	t.Cleanup(func() { currentBootID, deviceUptime = id, uptime })
	for _, tt := range []struct {
		name, boot string
		year       int
		correct    bool
	}{
		{"mesmo boot", "b", 1970, true}, {"hora local possível", "b", 2026, true}, {"reinício", "c", 1970, false}, {"hora preservada", "c", 2026, false}, {"sem amostra", "", 1970, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := paired2346(t)
			currentBootID = func() string { return "b" }
			deviceUptime = func() (time.Duration, bool) { return 2 * time.Minute, true }
			local := time.Date(tt.year, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := c.queue.store(partial2346, 3300, local); err != nil {
				t.Fatal(err)
			}
			q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(q.Records) != 1 || len(q.ProgressBoots) != 1 {
				t.Fatalf("fila sem amostra: %v", err)
			}
			if bytes.Contains(q.Records[0], []byte("boot")) {
				t.Fatal("boot no lote")
			}
			server := time.Date(2026, 12, 24, 3, 1, 0, 0, time.UTC)
			deviceUptime = func() (time.Duration, bool) { return 5 * time.Minute, true }
			currentBootID = func() string { return tt.boot }
			saveClockSample(c.statePath, server, local.Add(3*time.Minute), tt.boot)
			if err := c.bindQueue(); err != nil {
				t.Fatal(err)
			}
			q, items, err := loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(items) != 1 {
				t.Fatal("perdeu registro", err)
			}
			var got progressRecord
			if err := json.Unmarshal(items[0].raw, &got); err != nil {
				t.Fatal(err)
			}
			want := local
			if tt.correct {
				want = server.Add(-3 * time.Minute)
			}
			if !got.Created.Equal(want) || got.ClockUncertain == tt.correct || got.ID != "K7MQ3TW4XA-000001" || got.Progress != 3300 {
				t.Fatalf("registro inesperado: %+v", got)
			}
			if tt.correct && len(q.ProgressBoots) != 0 {
				t.Fatal("amostra resolvida ficou na fila")
			}
			batch, _ := selectOfflineBatch(items, nil)
			if err := updateOfflineQueue(c.queue.filename, c.device.Account, batch, &batchReview{Records: []recordReview{{Action: "confirmar"}}}); err != nil {
				t.Fatal(err)
			}
			q, _, err = loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(q.ProgressBoots) != 0 || len(q.Records) != 0 {
				t.Fatal("confirmação incompleta", err)
			}
		})
	}
}

func TestProgresso2346BasePorVinculo(t *testing.T) {
	c := paired2346(t)
	k, err := integrationBookKey(partial2346, c.device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := c.queue.store(partial2346, 2300, now); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"edicao1", "edicao2"} {
		c.replaceEditionLinks(map[string]bool{k: true}, map[string]string{k: ref})
		for _, pos := range []readingProgress{2300, 2300, 2800} {
			if _, err := c.queue.recordPosition(partial2346, pos, now, ref); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := c.queue.recordPosition(partial2346, 3000, now, "edicao1"); err == nil {
		t.Fatal("aceitou confirmação antiga")
	}
	if err := c.queue.store(partial2346, 3500, now); err != nil {
		t.Fatal(err)
	}
	q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
	if err != nil || len(q.Records) != 4 || q.ProgressLinks[2] != "edicao1" || q.ProgressLinks[3] != "edicao2" || q.LastCapture[partial2346] != 3500 {
		t.Fatal("base perdida ou duplicada", err)
	}
}

func TestProgresso2346AdotarNaoContaLeitura(t *testing.T) {
	c := paired2346(t)
	k, err := integrationBookKey(partial2346, c.device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	c.replaceEditionLinks(map[string]bool{k: true}, map[string]string{k: "edicao"})
	volume := &book{partialKey: partial2346, key: "volume"}
	dir := t.TempDir()
	if _, err := c.queue.captureLinkBase(volume, dir, "edicao"); err != nil {
		t.Fatal(err)
	}
	if err := c.queue.alignAdoptedPosition(partial2346, "edicao", 5000); err != nil {
		t.Fatal(err)
	}
	if _, err := c.queue.captureLinkBase(volume, dir, "edicao"); err != nil {
		t.Fatal(err)
	}
	for i, pos := range []readingProgress{5000, 6000} {
		if err := c.queue.store(partial2346, pos, time.Now()); err != nil {
			t.Fatal(err)
		}
		q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
		if err != nil || len(q.Records) != i+1 || q.LastCapture[partial2346] != pos {
			t.Fatal("adoção gerou movimento ou perdeu leitura", err)
		}
		var base progressRecord
		if err := json.Unmarshal(q.Records[0], &base); err != nil || base.Progress != 0 {
			t.Fatal("alterou a base anterior à adoção", err)
		}
	}
}
