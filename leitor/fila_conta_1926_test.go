package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	device1926 = "ACDEFGHJK7"
	accountA26 = "c_1234567890abcdef"
	accountB26 = "c_0000000000000002"
)

func device1926With(account string) pairedDevice {
	return pairedDevice{DeviceID: device1926, Account: account, Token: "token", BookSecret: strings.Repeat("ab", 32)}
}

func pair1926(t *testing.T, state, account string) {
	t.Helper()
	device := device1926With(account)
	if account == "" {
		device = pairedDevice{DeviceID: device1926}
	}
	must1926(t, storePairedDevice(state, device))
}

func state1926(t *testing.T, device pairedDevice) string {
	t.Helper()
	state := filepath.Join(t.TempDir(), "estado.json")
	must1926(t, storePairedDevice(state, device))
	return state
}

func open1926(t *testing.T, state string) *integrationSync {
	t.Helper()
	sync, err := newIntegrationSync(nil, state)
	must1926(t, err)
	return sync
}

func boot1926(t *testing.T, account string) (string, *integrationSync) {
	state := state1926(t, device1926With(account))
	return state, open1926(t, state)
}

func queue1926(account string, seqs ...uint64) offlineQueue {
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Device: device1926, Records: []json.RawMessage{}}
	for _, seq := range seqs {
		raw, err := json.Marshal(newProgressRecord(device1926, seq, fmt.Sprintf("livro-%d", seq), readingProgress(seq), time.Unix(int64(seq), 0)))
		if err != nil {
			panic(err)
		}
		queue.Records = append(queue.Records, raw)
		queue.LastSequence = seq
	}
	return queue
}

func writeQueue1926(t *testing.T, filename string, queue offlineQueue) {
	t.Helper()
	data, err := json.Marshal(queue)
	must1926(t, err)
	must1926(t, os.WriteFile(filename, append(data, '\n'), 0600))
}

func capture1926(t *testing.T, sync *integrationSync, key string) {
	t.Helper()
	must1926(t, sync.queue.store(key, 1, time.Now()))
}

func sequences1926(t *testing.T, filename string) ([]uint64, offlineQueue) {
	t.Helper()
	queue, items, err := readOfflineQueue(filename, "")
	must1926(t, err)
	sequences := make([]uint64, 0, len(items))
	for _, item := range items {
		sequences = append(sequences, item.sequence)
	}
	return sequences, queue
}

func checkSequences1926(t *testing.T, filename string, want []uint64, account string) {
	t.Helper()
	got, queue := sequences1926(t, filename)
	if queue.Account != account || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s: conta %q sequências %v; queria %q %v", filepath.Base(filename), queue.Account, got, account, want)
	}
}

func missing1926(t *testing.T, filename string) {
	t.Helper()
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatal(filename, "continuou existindo")
	}
}

func must1926(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func scanQueues1926(t *testing.T, dir string) (total int, highest uint64) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	must1926(t, err)
	seen := map[string]string{}
	suffix := "-" + device1926 + ".json"
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "fila-") || !strings.HasSuffix(name, suffix) {
			continue
		}
		queue, items, err := readOfflineQueue(filepath.Join(dir, name), "")
		must1926(t, err)
		if name == "fila-"+device1926+".json" && queue.Account != "" {
			t.Fatal("a vaga ficou com dono")
		}
		for i, item := range items {
			if i > 0 && item.sequence <= items[i-1].sequence {
				t.Fatal("sequência fora de ordem em", name)
			}
			var record struct{ ID string }
			must1926(t, json.Unmarshal(item.raw, &record))
			if other, repeated := seen[record.ID]; repeated {
				t.Fatalf("id repetido em %s e %s", other, name)
			}
			seen[record.ID], total = name, total+1
			highest = max(highest, item.sequence)
		}
	}
	return total, highest
}

func TestDeviceQueueAccountsABAWithReopen(t *testing.T) {
	state, sync := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	capture1926(t, sync, "a1")
	pair1926(t, state, "")
	capture1926(t, sync, "sem-conta")
	pair1926(t, state, accountB26)
	capture1926(t, sync, "b1")
	sync = open1926(t, state)
	capture1926(t, sync, "b2")
	pair1926(t, state, accountA26)
	capture1926(t, sync, "a2")
	sync = open1926(t, state)
	capture1926(t, sync, "a3")
	pair1926(t, state, accountB26)
	capture1926(t, sync, "b3")
	checkSequences1926(t, accountQueuePath(dir, accountA26, device1926), []uint64{1, 5, 6}, accountA26)
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{2, 3, 4, 7}, accountB26)
	missing1926(t, legacyProgressQueuePath(dir, device1926))
	counter, exists, err := readDeviceSequence(deviceSequencePath(dir, device1926), device1926)
	if err != nil || !exists || counter.Last != 7 {
		t.Fatalf("contador %+v existe=%t erro=%v", counter, exists, err)
	}
}

func TestDeviceQueueLegacyMainFileMovesOnce(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	legacy := legacyProgressQueuePath(dir, device1926)
	writeQueue1926(t, legacy, queue1926(accountA26, 7))
	sync := open1926(t, state)
	if sync.queue.filename != accountQueuePath(dir, accountA26, device1926) {
		t.Fatal("a abertura não ligou a fila permanente da conta")
	}
	capture1926(t, sync, "novo")
	checkSequences1926(t, sync.queue.filename, []uint64{7, 8}, accountA26)
	missing1926(t, legacy)
	if err := adoptProgressQueue(dir, accountA26, device1926); err != nil {
		t.Fatal("adoção repetida:", err)
	}
	checkSequences1926(t, sync.queue.filename, []uint64{7, 8}, accountA26)
}

func TestDeviceQueueCrashDuringAdoptionIsIdempotent(t *testing.T) {
	state, _ := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	target := accountQueuePath(dir, accountA26, device1926)
	legacy := legacyProgressQueuePath(dir, device1926)
	writeQueue1926(t, target, queue1926(accountA26, 1, 2, 3))
	writeQueue1926(t, legacy, queue1926("", 2, 3))
	must1926(t, adoptProgressQueue(dir, accountA26, device1926))
	checkSequences1926(t, target, []uint64{1, 2, 3}, accountA26)
	missing1926(t, legacy)
	writeQueue1926(t, target, queue1926(accountA26, 5))
	writeQueue1926(t, legacy, queue1926("", 2))
	if err := adoptProgressQueue(dir, accountA26, device1926); err != nil {
		t.Fatal("sequência antiga não pode bloquear:", err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal("a vaga de sequência antiga não ficou intacta")
	}
	checkSequences1926(t, target, []uint64{5}, accountA26)
}

func TestDeviceSequenceMissingCounterAndOldInstance(t *testing.T) {
	state, sync := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	writeQueue1926(t, accountQueuePath(dir, accountA26, device1926), queue1926(accountA26, 10))
	writeQueue1926(t, accountQueuePath(dir, accountB26, device1926), queue1926(accountB26, 12))
	capture1926(t, sync, "depois-do-contador")
	checkSequences1926(t, sync.queue.filename, []uint64{10, 13}, accountA26)
	writeQueue1926(t, sync.queue.filename, queue1926(accountA26, 10, 14))
	pair1926(t, state, accountB26)
	capture1926(t, sync, "instancia-velha")
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{12, 15}, accountB26)
}

func TestDeviceQueueUnreadableFiles(t *testing.T) {
	t.Run("vaga não bloqueia", func(t *testing.T) {
		state, sync := boot1926(t, accountA26)
		dir := filepath.Dir(state)
		legacy := legacyProgressQueuePath(dir, device1926)
		must1926(t, os.WriteFile(legacy, []byte("não-json"), 0600))
		capture1926(t, sync, "captura")
		checkSequences1926(t, accountQueuePath(dir, accountA26, device1926), []uint64{1}, accountA26)
		if data, err := os.ReadFile(legacy); err != nil || string(data) != "não-json" {
			t.Fatal("a vaga ilegível foi alterada")
		}
	})
	t.Run("fila permanente falha fechado", func(t *testing.T) {
		state, sync := boot1926(t, accountA26)
		must1926(t, os.WriteFile(accountQueuePath(filepath.Dir(state), accountA26, device1926), []byte("não-json"), 0600))
		if err := sync.queue.store("captura", 1, time.Now()); err == nil {
			t.Fatal("fila permanente ilegível recebeu captura")
		}
	})
}

func TestDeviceQueueUnpairCaptureReturnSendReopenSwitch(t *testing.T) {
	state, sync := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	capture1926(t, sync, "antes-de-sair")
	must1926(t, sync.clearPairing(false))
	capture1926(t, sync, "sem-conta")
	pair1926(t, state, accountA26)
	capture1926(t, sync, "depois-da-volta")
	fileA := accountQueuePath(dir, accountA26, device1926)
	checkSequences1926(t, fileA, []uint64{1, 2, 3}, accountA26)
	batch, err := nextOfflineBatch(fileA, accountA26)
	if err != nil || len(batch.Records) != 3 {
		t.Fatalf("lote da conta A: %d registros, %v", len(batch.Records), err)
	}
	_, items, err := loadOfflineQueue(fileA, accountA26)
	must1926(t, err)
	results := make([]recordReview, 0, len(items))
	for _, item := range items {
		results = append(results, recordReview{ID: item.device + "-" + item.sequenceText, Status: "aplicado"})
	}
	review, err := reviewBatchResults(batch, true, results)
	must1926(t, err)
	must1926(t, updateOfflineQueue(fileA, accountA26, batch, &review))
	sync = open1926(t, state)
	checkSequences1926(t, sync.queue.filename, nil, accountA26)
	pair1926(t, state, accountB26)
	capture1926(t, sync, "outra-conta")
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{4}, accountB26)
	checkSequences1926(t, fileA, nil, accountA26)
}

func TestDeviceQueueFixedSeedShuffle(t *testing.T) {
	for _, seed := range []int64{3, 17} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			state, sync := boot1926(t, accountA26)
			accounts := []string{accountA26, accountB26, ""}
			chooser, captures := rand.New(rand.NewSource(seed)), 0
			for step := 0; step < 30; step++ {
				switch chooser.Intn(5) {
				case 0:
					pair1926(t, state, accounts[chooser.Intn(len(accounts))])
				case 1:
					sync = open1926(t, state)
				default:
					capture1926(t, sync, fmt.Sprintf("livro-%d", step))
					captures++
				}
			}
			total, highest := scanQueues1926(t, filepath.Dir(state))
			if total != captures {
				t.Fatalf("registros preservados %d, capturas %d", total, captures)
			}
			counter, exists, err := readDeviceSequence(deviceSequencePath(filepath.Dir(state), device1926), device1926)
			if err != nil || !exists || counter.Last < highest {
				t.Fatalf("contador %+v existe=%t maior seq=%d erro=%v", counter, exists, highest, err)
			}
		})
	}
}
