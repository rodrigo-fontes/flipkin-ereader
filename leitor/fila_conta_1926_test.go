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

func state1926(t *testing.T, device pairedDevice) string {
	t.Helper()
	state := filepath.Join(t.TempDir(), "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	return state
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
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}

func capture1926(t *testing.T, sync *integrationSync, key string) {
	t.Helper()
	if err := sync.queue.store(key, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func sequences1926(t *testing.T, filename string) ([]uint64, offlineQueue) {
	t.Helper()
	queue, items, err := readOfflineQueue(filename, "")
	if err != nil {
		t.Fatal(err)
	}
	sequences := make([]uint64, 0, len(items))
	for _, item := range items {
		sequences = append(sequences, item.sequence)
	}
	return sequences, queue
}

func sameSequences1926(got, want []uint64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func checkSequences1926(t *testing.T, filename string, want []uint64, account string) {
	t.Helper()
	got, queue := sequences1926(t, filename)
	if queue.Account != account || !sameSequences1926(got, want) {
		t.Fatalf("%s: conta %q sequências %v, queria conta %q sequências %v", filepath.Base(filename), queue.Account, got, account, want)
	}
}

func TestDeviceQueueAccountsABAWithReopen(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "a1")
	if err := storePairedDevice(state, pairedDevice{DeviceID: device1926}); err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "sem-conta")
	if err := storePairedDevice(state, device1926With(accountB26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "b1")
	reopened, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, reopened, "b2")
	if err := storePairedDevice(state, device1926With(accountA26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, reopened, "a2")
	reopened, err = newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, reopened, "a3")
	if err := storePairedDevice(state, device1926With(accountB26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, reopened, "b3")

	fileA := accountQueuePath(dir, accountA26, device1926)
	fileB := accountQueuePath(dir, accountB26, device1926)
	checkSequences1926(t, fileA, []uint64{1, 5, 6}, accountA26)
	checkSequences1926(t, fileB, []uint64{2, 3, 4, 7}, accountB26)
	if _, err := os.Stat(legacyProgressQueuePath(dir, device1926)); !os.IsNotExist(err) {
		t.Fatal("a vaga adotada continuou existindo")
	}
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
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	if sync.queue.filename != accountQueuePath(dir, accountA26, device1926) {
		t.Fatal("a abertura não ligou a fila permanente da conta")
	}
	capture1926(t, sync, "novo")
	checkSequences1926(t, sync.queue.filename, []uint64{7, 8}, accountA26)
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("a fila legada não saiu da vaga")
	}
	if err := adoptProgressQueue(dir, accountA26, device1926); err != nil {
		t.Fatal("adoção repetida:", err)
	}
	checkSequences1926(t, sync.queue.filename, []uint64{7, 8}, accountA26)
}

func TestDeviceQueueCrashDuringAdoptionIsIdempotent(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	target := accountQueuePath(dir, accountA26, device1926)
	writeQueue1926(t, target, queue1926(accountA26, 1, 2, 3))
	writeQueue1926(t, legacyProgressQueuePath(dir, device1926), queue1926("", 2, 3))
	if err := adoptProgressQueue(dir, accountA26, device1926); err != nil {
		t.Fatal(err)
	}
	checkSequences1926(t, target, []uint64{1, 2, 3}, accountA26)
	if _, err := os.Stat(legacyProgressQueuePath(dir, device1926)); !os.IsNotExist(err) {
		t.Fatal("a vaga já incorporada não foi removida")
	}

	writeQueue1926(t, target, queue1926(accountA26, 5))
	writeQueue1926(t, legacyProgressQueuePath(dir, device1926), queue1926("", 2))
	if err := adoptProgressQueue(dir, accountA26, device1926); err != nil {
		t.Fatal("sequência antiga não pode bloquear:", err)
	}
	if _, err := os.Stat(legacyProgressQueuePath(dir, device1926)); err != nil {
		t.Fatal("a vaga de sequência antiga não ficou intacta")
	}
	checkSequences1926(t, target, []uint64{5}, accountA26)
}

func TestDeviceSequenceMissingCounterAndOldInstance(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	writeQueue1926(t, accountQueuePath(dir, accountA26, device1926), queue1926(accountA26, 10))
	writeQueue1926(t, accountQueuePath(dir, accountB26, device1926), queue1926(accountB26, 12))
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "depois-do-contador")
	checkSequences1926(t, sync.queue.filename, []uint64{10, 13}, accountA26)

	writeQueue1926(t, sync.queue.filename, queue1926(accountA26, 10, 14))
	if err := storePairedDevice(state, device1926With(accountB26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "instancia-velha")
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{12, 15}, accountB26)
}

func TestDeviceQueueUnreadableSlotDoesNotBlock(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	legacy := legacyProgressQueuePath(dir, device1926)
	if err := os.WriteFile(legacy, []byte("não-json"), 0600); err != nil {
		t.Fatal(err)
	}
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "captura")
	checkSequences1926(t, accountQueuePath(dir, accountA26, device1926), []uint64{1}, accountA26)
	data, err := os.ReadFile(legacy)
	if err != nil || string(data) != "não-json" {
		t.Fatal("a vaga ilegível foi alterada")
	}
}

func TestDeviceQueuePermanentUnreadableFailsClosed(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	if err := os.WriteFile(accountQueuePath(dir, accountA26, device1926), []byte("não-json"), 0600); err != nil {
		t.Fatal(err)
	}
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := sync.queue.store("captura", 1, time.Now()); err == nil {
		t.Fatal("fila permanente ilegível não pode receber captura")
	}
}

func TestDeviceQueueUnpairCaptureReturnSendReopenSwitch(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	sync, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "antes-de-sair")
	if err := sync.clearPairing(false); err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "sem-conta")
	if err := storePairedDevice(state, device1926With(accountA26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, sync, "depois-da-volta")
	fileA := accountQueuePath(dir, accountA26, device1926)
	checkSequences1926(t, fileA, []uint64{1, 2, 3}, accountA26)

	batch, err := nextOfflineBatch(fileA, accountA26)
	if err != nil || len(batch.Records) != 3 {
		t.Fatalf("lote da conta A: %d registros, %v", len(batch.Records), err)
	}
	_, items, err := loadOfflineQueue(fileA, accountA26)
	if err != nil {
		t.Fatal(err)
	}
	results := make([]recordReview, 0, len(items))
	for _, item := range items {
		results = append(results, recordReview{ID: item.device + "-" + item.sequenceText, Status: "aplicado"})
	}
	review, err := reviewBatchResults(batch, true, results)
	if err != nil {
		t.Fatal(err)
	}
	if err := updateOfflineQueue(fileA, accountA26, batch, &review); err != nil {
		t.Fatal(err)
	}
	reopened, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	checkSequences1926(t, reopened.queue.filename, nil, accountA26)
	if err := storePairedDevice(state, device1926With(accountB26)); err != nil {
		t.Fatal(err)
	}
	capture1926(t, reopened, "outra-conta")
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{4}, accountB26)
	checkSequences1926(t, fileA, nil, accountA26)
}

func TestDeviceQueueFixedSeedShuffle(t *testing.T) {
	for _, seed := range []int64{3, 17} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			state := state1926(t, device1926With(accountA26))
			dir := filepath.Dir(state)
			sync, err := newIntegrationSync(nil, state)
			if err != nil {
				t.Fatal(err)
			}
			accounts := []string{accountA26, accountB26, ""}
			chooser, captures := rand.New(rand.NewSource(seed)), 0
			for step := 0; step < 30; step++ {
				switch chooser.Intn(5) {
				case 0:
					account := accounts[chooser.Intn(len(accounts))]
					device := device1926With(account)
					if account == "" {
						device = pairedDevice{DeviceID: device1926}
					}
					if err := storePairedDevice(state, device); err != nil {
						t.Fatal(err)
					}
				case 1:
					if sync, err = newIntegrationSync(nil, state); err != nil {
						t.Fatal(err)
					}
				default:
					capture1926(t, sync, fmt.Sprintf("livro-%d", step))
					captures++
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			seen, total, highest := make(map[string]string), 0, uint64(0)
			suffix := "-" + device1926 + ".json"
			for _, entry := range entries {
				name := entry.Name()
				if !strings.HasPrefix(name, "fila-") || !strings.HasSuffix(name, suffix) {
					continue
				}
				queue, items, err := readOfflineQueue(filepath.Join(dir, name), "")
				if err != nil {
					t.Fatal(err)
				}
				if name == "fila-"+device1926+".json" && queue.Account != "" {
					t.Fatal("a vaga ficou com dono depois das operações")
				}
				for i, item := range items {
					if i > 0 && item.sequence <= items[i-1].sequence {
						t.Fatal("sequência fora de ordem em", name)
					}
					var record struct{ ID string }
					if err := json.Unmarshal(item.raw, &record); err != nil {
						t.Fatal(err)
					}
					if other, repeated := seen[record.ID]; repeated {
						t.Fatalf("id repetido em %s e %s", other, name)
					}
					seen[record.ID], total = name, total+1
					if item.sequence > highest {
						highest = item.sequence
					}
				}
			}
			if total != captures {
				t.Fatalf("registros preservados %d, capturas %d", total, captures)
			}
			counter, exists, err := readDeviceSequence(deviceSequencePath(dir, device1926), device1926)
			if err != nil || !exists || counter.Last < highest {
				t.Fatalf("contador %+v existe=%t maior seq=%d erro=%v", counter, exists, highest, err)
			}
		})
	}
}
