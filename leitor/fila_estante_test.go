package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestFilaLimiares(t *testing.T) {
	for _, tt := range []struct {
		n, size int
		level   queueUsage
	}{
		{3999, offlineQueueBytes * 4 / 5, queueNormal}, {4000, 0, queueNear}, {0, offlineQueueBytes*4/5 + 1, queueNear},
		{4999, offlineQueueBytes - 1, queueNear}, {5000, 0, queueFull}, {0, offlineQueueBytes, queueFull},
	} {
		if level := offlineUsage(tt.n, tt.size); level != tt.level {
			t.Errorf("limiar %v: %v", tt, level)
		}
	}
	r := reader{}
	r.showQueueUsage(queueNear)
	near := r.notice
	r.showQueueUsage(queueFull)
	if near == "" || r.notice == "" || near == r.notice || r.readingWarning != r.notice {
		t.Fatal("avisos da fila indistintos")
	}
	r.readingWarning = "Nota salva"
	r.showQueueUsage(queueNormal)
	if r.notice != "" || r.readingWarning != "Nota salva" {
		t.Fatal("limpeza alterou outro aviso")
	}
}

func TestFilaRejeicoesDefinitivas(t *testing.T) {
	for _, reason := range []string{"anterior_ao_vinculo", "campo_desconhecido", "alvo_inexistente"} {
		if batchQueueAction("rejeitado", reason) != "descartar_rejeitado" || batchQueueAction("retido", reason) != "manter_na_fila" {
			t.Fatal(reason)
		}
	}
	for _, reason := range []string{"livro_sem_ficha", "futuro"} {
		if batchQueueAction("rejeitado", reason) != "manter_na_fila" {
			t.Fatal(reason)
		}
	}
}

func TestFilaNoLimiteAceitaUltimaCaptura(t *testing.T) {
	capture := progressCapture{filename: filepath.Join(t.TempDir(), "fila.json"), device: "ACDEFGHJK7", account: "c_1234567890abcdef"}
	q := offlineQueue{Format: offlineQueueFormat, Device: capture.device, Account: capture.account, LastSequence: offlineQueueCount - 1}
	now := time.Now()
	for i := uint64(1); i <= q.LastSequence; i++ {
		raw, err := json.Marshal(newProgressRecord(q.Device, i, fmt.Sprint(i), 10, now))
		if err != nil {
			t.Fatal(err)
		}
		q.Records = append(q.Records, raw)
	}
	if err := storeOfflineQueue(capture.filename, q); err != nil {
		t.Fatal(err)
	}
	if level, err := capture.storeProgress("vinculado", 200, now); err != nil || level != queueFull {
		t.Fatal(level, err)
	}
	if level, err := capture.storeProgress("vinculado", 300, now); err == nil || level != queueFull {
		t.Fatal(level, err)
	}
	saved, _, err := loadOfflineQueue(capture.filename, q.Account)
	if err != nil || len(saved.Records) != offlineQueueCount || saved.LastCapture["vinculado"] != 200 || saved.LastSequence != offlineQueueCount {
		t.Fatal("captura anterior alterada", err)
	}
}

func TestFilaForaDaEstanteDescartaSoProgressoDefinitivo(t *testing.T) {
	capture := progressCapture{filename: filepath.Join(t.TempDir(), "fila.json"), device: "ACDEFGHJK7", account: "c_1234567890abcdef"}
	now := time.Now().UTC()
	if err := capture.store("fora", 500, now); err != nil {
		t.Fatal(err)
	}
	q, _, err := loadOfflineQueue(capture.filename, capture.account)
	if err != nil {
		t.Fatal(err)
	}
	q.ProgressLinks = map[uint64]string{1: "ref"}
	q.LastSequence++
	pos := readingProgress(500)
	note := noteRecord{ID: q.Device + "-000002", Type: "nota", BookKey: "fora", Created: now, Comment: "manter", Position: &pos}
	raw, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	q.Records = append(q.Records, raw)
	if err := storeOfflineQueue(capture.filename, q); err != nil {
		t.Fatal(err)
	}
	batch, err := nextOfflineBatch(capture.filename, capture.account)
	if err != nil {
		t.Fatal(err)
	}
	review, err := reviewBatchResults(batch, true, []recordReview{
		{ID: note.ID, Status: "retido", Reason: "livro_sem_ficha"},
		{ID: q.Device + "-000001", Status: "rejeitado", Reason: "alvo_inexistente"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := updateOfflineQueue(capture.filename, capture.account, batch, &review); err != nil {
		t.Fatal(err)
	}
	q, _, err = loadOfflineQueue(capture.filename, capture.account)
	if err != nil || len(q.Records) != 1 || string(q.Records[0]) != string(raw) || len(q.ProgressLinks) != 0 || q.LastSequence != 2 {
		t.Fatal("nota ou sequência alterada", err)
	}
	if err := capture.store("fora", 500, now); err != nil {
		t.Fatal(err)
	}
	q, _, err = loadOfflineQueue(capture.filename, capture.account)
	if err != nil || q.LastSequence != 3 || len(q.Records) != 2 {
		t.Fatal("a rejeição impediu nova captura da mesma posição", err)
	}
}

func TestFilaRespostaAtrasadaPreservaCapturaMaisNova(t *testing.T) {
	c := progressCapture{filename: filepath.Join(t.TempDir(), "fila.json"), device: "ACDEFGHJK7", account: "c_1234567890abcdef"}
	now := time.Now()
	if err := c.store("a", 10, now); err != nil {
		t.Fatal(err)
	}
	batch, err := nextOfflineBatch(c.filename, c.account)
	if err != nil {
		t.Fatal(err)
	}
	for _, pos := range []readingProgress{20, 10} {
		if err := c.store("a", pos, now); err != nil {
			t.Fatal(err)
		}
	}
	review, err := reviewBatchResults(batch, true, []recordReview{{ID: c.device + "-000001", Status: "rejeitado", Reason: "alvo_inexistente"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := updateOfflineQueue(c.filename, c.account, batch, &review); err != nil {
		t.Fatal(err)
	}
	if err := c.store("a", 10, now); err != nil {
		t.Fatal(err)
	}
	q, _, err := loadOfflineQueue(c.filename, c.account)
	if err != nil || q.LastSequence != 3 || len(q.Records) != 2 || q.LastCapture["a"] != 10 {
		t.Fatal("repetiu ou perdeu captura recente", err)
	}
}
