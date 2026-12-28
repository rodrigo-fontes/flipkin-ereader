package main

import (
	"encoding/json"
	"errors"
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
		if name == "fila-"+device1926+".json" && queue.Account != "" && len(items) == 0 {
			t.Fatal("a vaga vazia ficou com dono")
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

func fillCount1926(account string, n int, start uint64) offlineQueue {
	seqs := make([]uint64, n)
	for i := range seqs {
		seqs[i] = start + uint64(i)
	}
	return queue1926(account, seqs...)
}

func TestDeviceQueueCrashEachWriteThenOtherAccount(t *testing.T) {
	t.Run("carimbo", func(t *testing.T) {
		state := state1926(t, device1926With(accountA26))
		dir := filepath.Dir(state)
		legacy := legacyProgressQueuePath(dir, device1926)
		stamped := queue1926(accountA26, 1)
		writeQueue1926(t, legacy, stamped)
		sync := open1926(t, state)
		pair1926(t, state, accountB26)
		capture1926(t, sync, "b")
		checkSequences1926(t, accountQueuePath(dir, accountA26, device1926), []uint64{1}, accountA26)
		checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{2}, accountB26)
		missing1926(t, legacy)
		scanQueues1926(t, dir)
	})
	t.Run("juncao sem remover vaga", func(t *testing.T) {
		state, _ := boot1926(t, accountA26)
		dir := filepath.Dir(state)
		target := accountQueuePath(dir, accountA26, device1926)
		legacy := legacyProgressQueuePath(dir, device1926)
		writeQueue1926(t, target, queue1926(accountA26, 1, 2))
		writeQueue1926(t, legacy, queue1926("", 2))
		sync := open1926(t, state)
		pair1926(t, state, accountB26)
		capture1926(t, sync, "b")
		checkSequences1926(t, target, []uint64{1, 2}, accountA26)
		missing1926(t, legacy)
		scanQueues1926(t, dir)
	})
	t.Run("vaga com dono antes do rename", func(t *testing.T) {
		state := state1926(t, pairedDevice{DeviceID: device1926})
		dir := filepath.Dir(state)
		legacy := legacyProgressQueuePath(dir, device1926)
		writeQueue1926(t, legacy, queue1926(accountA26, 4))
		pair1926(t, state, accountB26)
		sync := open1926(t, state)
		capture1926(t, sync, "b")
		checkSequences1926(t, accountQueuePath(dir, accountA26, device1926), []uint64{4}, accountA26)
		checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{5}, accountB26)
		missing1926(t, legacy)
		scanQueues1926(t, dir)
	})
}

func TestDeviceQueuePendingWhenCountFull(t *testing.T) {
	for _, owner := range []string{"", accountA26, accountB26} {
		t.Run("dono="+owner, func(t *testing.T) {
			runResidualSlot1926(t, false, owner)
		})
	}
}

func nearByteCap1926(t *testing.T, account string, stampOverflow bool) offlineQueue {
	t.Helper()
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Device: device1926, Records: []json.RawMessage{}}
	for seq := uint64(1); seq < uint64(offlineQueueCount); seq++ {
		raw := mustMarshal1926(t, newProgressRecord(device1926, seq, strings.Repeat("b", 3900), 1, time.Unix(int64(seq), 0)))
		next := queue
		next.Records = append(append([]json.RawMessage{}, queue.Records...), raw)
		next.LastSequence = seq
		if len(mustMarshal1926(t, next))+1 > offlineQueueBytes-200 {
			break
		}
		queue = next
	}
	seq := queue.LastSequence + 1
	last := newProgressRecord(device1926, seq, "x", 1, time.Unix(int64(seq), 0))
	best := queue
	for pad := 1; pad < 3900; pad++ {
		last.BookKey = strings.Repeat("x", pad)
		raw := mustMarshal1926(t, last)
		if len(raw) > offlineRecordBytes {
			t.Fatal("registro do teto de bytes passou de 4 KB")
		}
		next := queue
		next.Records = append(append([]json.RawMessage{}, queue.Records...), raw)
		next.LastSequence = seq
		size := len(mustMarshal1926(t, next)) + 1
		if stampOverflow {
			stamped := next
			stamped.Account = accountA26
			if size <= offlineQueueBytes && !queueFits(stamped) {
				return next
			}
			if size > offlineQueueBytes {
				t.Fatal("não montou vaga cujo carimbo estoura bytes")
			}
			continue
		}
		if size > offlineQueueBytes {
			if len(best.Records) == 0 {
				t.Fatal("fila vazia no teto de bytes")
			}
			return best
		}
		best = next
	}
	t.Fatal("não alcançou o teto de bytes")
	return queue
}

func TestDeviceQueuePendingWhenBytesFull(t *testing.T) {
	for _, owner := range []string{"", accountA26, accountB26} {
		t.Run("dono="+owner, func(t *testing.T) {
			runResidualSlot1926(t, true, owner)
		})
	}
}

func runResidualSlot1926(t *testing.T, bytesFull bool, owner string) {
	t.Helper()
	state, sync := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	target := accountQueuePath(dir, accountA26, device1926)
	legacy := legacyProgressQueuePath(dir, device1926)
	var slotSeqs []uint64
	if bytesFull {
		queue := nearByteCap1926(t, accountA26, false)
		if len(queue.Records) < 4 {
			t.Fatal("fila curta no teto de bytes")
		}
		queue.Records = queue.Records[:len(queue.Records)-1]
		queue.LastSequence = uint64(len(queue.Records))
		writeQueue1926(t, target, queue)
		slotSeqs = []uint64{queue.LastSequence + 1, queue.LastSequence + 2}
		if owner == accountB26 {
			other := shiftQueueSeq1926(t, nearByteCap1926(t, accountB26, false), queue.LastSequence)
			writeQueue1926(t, accountQueuePath(dir, accountB26, device1926), other)
			slotSeqs = []uint64{other.LastSequence + 1}
		}
	} else if owner == accountB26 {
		writeQueue1926(t, target, fillCount1926(accountA26, offlineQueueCount-2, 1))
		writeQueue1926(t, accountQueuePath(dir, accountB26, device1926), fillCount1926(accountB26, offlineQueueCount, offlineQueueCount-1))
		slotSeqs = []uint64{2*offlineQueueCount - 1}
	} else {
		writeQueue1926(t, target, fillCount1926(accountA26, offlineQueueCount-2, 1))
		slotSeqs = []uint64{offlineQueueCount - 1, offlineQueueCount, offlineQueueCount + 1}
	}
	slot := queue1926(owner, slotSeqs...)
	if bytesFull {
		slot.Records = slot.Records[:0]
		for _, seq := range slotSeqs {
			slot.Records = append(slot.Records, mustMarshal1926(t, newProgressRecord(device1926, seq, strings.Repeat("s", 3900), 1, time.Unix(int64(seq), 0))))
			slot.LastSequence = seq
		}
	}
	writeQueue1926(t, legacy, slot)
	before, err := os.ReadFile(legacy)
	must1926(t, err)
	pair1926(t, state, accountA26)
	sync = open1926(t, state)
	must1926(t, sync.bindQueue())
	must1926(t, sync.bindQueue())
	capture1926(t, sync, "depois-da-vaga")
	sessionKey := "k1:" + strings.Repeat("a", 32)
	sync.replaceEditionLinks(map[string]bool{sessionKey: true}, map[string]string{sessionKey: "vinculo"})
	start := time.Now().UTC().Add(-2 * time.Minute)
	must1926(t, storePendingReadingSessions(readingSessionsPath(state, sync.device), []pendingReadingSession{{
		ID: "sessao", BookKey: sessionKey, LinkRef: "vinculo", Started: start, Ended: start.Add(2 * time.Minute), ReadingActivity: true,
	}}))
	if _, err := sync.prepareReadingSessionBatch(); err != nil {
		t.Fatal("envio de sessão:", err)
	}
	data := t.TempDir()
	must1926(t, storeReadingNotes(data, &book{key: "livro"}, []readingNote{{
		ID: "nota", Text: "Nota da conta", Sync: &readingNoteSync{
			Account: accountA26, BookKey: sessionKey, Position: 1, Version: 1, Changed: time.Now(),
		},
	}}))
	must1926(t, sync.stageReadingNotes(data))
	after, err := os.ReadFile(legacy)
	must1926(t, err)
	if string(before) != string(after) {
		t.Fatal("a vaga residual mudou")
	}
	scanQueues1926(t, dir)
	_, queue := sequences1926(t, target)
	highestSlot := slotSeqs[len(slotSeqs)-1]
	if queue.LastSequence <= highestSlot {
		t.Fatalf("seq_max %d não passou da vaga %d", queue.LastSequence, highestSlot)
	}
}

func TestDeviceQueueOwnerlessGoesToNextAccountIfFits(t *testing.T) {
	state, sync := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	writeQueue1926(t, accountQueuePath(dir, accountA26, device1926), fillCount1926(accountA26, offlineQueueCount, 1))
	writeQueue1926(t, legacyProgressQueuePath(dir, device1926), queue1926("", offlineQueueCount+1))
	pair1926(t, state, accountB26)
	sync = open1926(t, state)
	capture1926(t, sync, "b")
	missing1926(t, legacyProgressQueuePath(dir, device1926))
	checkSequences1926(t, accountQueuePath(dir, accountB26, device1926), []uint64{offlineQueueCount + 1, offlineQueueCount + 2}, accountB26)
	scanQueues1926(t, dir)
}

func TestDeviceQueueUnpairedOwnerlessCapturesUntilCap(t *testing.T) {
	state := state1926(t, pairedDevice{DeviceID: device1926})
	dir := filepath.Dir(state)
	legacy := legacyProgressQueuePath(dir, device1926)
	writeQueue1926(t, legacy, fillCount1926("", offlineQueueCount-1, 1))
	sync := open1926(t, state)
	capture1926(t, sync, "sem-conta")
	if err := sync.queue.store("teto", 1, time.Now()); !errors.Is(err, errOfflineFull) {
		t.Fatalf("captura sem conta no teto: %v", err)
	}
	checkSequences1926(t, legacy, append(seqRange1926(1, offlineQueueCount-1), offlineQueueCount), "")
}

func shiftQueueSeq1926(t *testing.T, queue offlineQueue, offset uint64) offlineQueue {
	t.Helper()
	out := queue
	out.Records = make([]json.RawMessage, 0, len(queue.Records))
	for _, raw := range queue.Records {
		var record progressRecord
		must1926(t, json.Unmarshal(raw, &record))
		_, seqText, _ := strings.Cut(record.ID, "-")
		var seq uint64
		_, err := fmt.Sscanf(seqText, "%d", &seq)
		must1926(t, err)
		seq += offset
		record.ID = fmt.Sprintf("%s-%06d", device1926, seq)
		out.Records = append(out.Records, mustMarshal1926(t, record))
		out.LastSequence = seq
	}
	return out
}

func mustMarshal1926(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	must1926(t, err)
	return data
}

func seqRange1926(start, end uint64) []uint64 {
	out := make([]uint64, 0, end-start+1)
	for seq := start; seq <= end; seq++ {
		out = append(out, seq)
	}
	return out
}

func TestDeviceQueueUnpairedOwnedSlotDoesNotBlock(t *testing.T) {
	state, _ := boot1926(t, accountA26)
	dir := filepath.Dir(state)
	target := accountQueuePath(dir, accountA26, device1926)
	legacy := legacyProgressQueuePath(dir, device1926)
	writeQueue1926(t, target, fillCount1926(accountA26, offlineQueueCount, 1))
	writeQueue1926(t, legacy, queue1926(accountA26, offlineQueueCount+1))
	pair1926(t, state, "")
	sync := open1926(t, state)
	must1926(t, sync.bindQueue())
	before, err := os.ReadFile(legacy)
	must1926(t, err)
	if err := sync.queue.store("nao-grava", 1, time.Now()); err == nil {
		t.Fatal("gravou na vaga de outra conta")
	}
	after, err := os.ReadFile(legacy)
	must1926(t, err)
	if string(before) != string(after) {
		t.Fatal("a vaga de outra conta foi alterada")
	}
	r := reader{integrationSync: sync}
	pair1926(t, state, "")
	must1926(t, storePairedDevice(state, pairedDevice{DeviceID: device1926}))
	sync.device = pairedDevice{DeviceID: device1926}
	if err := r.installReaderPairing(pairingExchange{Status: "pareado", Token: "token", BookSecret: strings.Repeat("ab", 32), Account: accountB26}); err != nil {
		t.Fatal("pareamento bloqueado pela vaga de outra conta:", err)
	}
}

func TestDeviceQueueStampOverflowLeavesSlot(t *testing.T) {
	state := state1926(t, device1926With(accountA26))
	dir := filepath.Dir(state)
	legacy := legacyProgressQueuePath(dir, device1926)
	queue := nearByteCap1926(t, "", true)
	writeQueue1926(t, legacy, queue)
	sync := open1926(t, state)
	must1926(t, sync.bindQueue())
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal("o carimbo que estoura bytes alterou a vaga")
	}
	if _, err := os.Stat(accountQueuePath(dir, accountA26, device1926)); !os.IsNotExist(err) {
		t.Fatal("criou arquivo da conta apesar do carimbo cheio")
	}
}

func TestDeviceQueueFixedSeedShuffleWithCrash(t *testing.T) {
	for _, seed := range []int64{3, 17} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			state, sync := boot1926(t, accountA26)
			dir := filepath.Dir(state)
			accounts := []string{accountA26, accountB26, ""}
			chooser, captures := rand.New(rand.NewSource(seed)), 0
			for step := 0; step < 30; step++ {
				switch chooser.Intn(6) {
				case 0:
					pair1926(t, state, accounts[chooser.Intn(len(accounts))])
				case 1:
					sync = open1926(t, state)
				case 2:
					legacy := legacyProgressQueuePath(dir, device1926)
					if _, err := os.Stat(legacy); err == nil {
						if pending, _, err := readOfflineQueue(legacy, ""); err == nil && pending.Account == "" && deviceAccount.MatchString(sync.device.Account) {
							pending.Account = sync.device.Account
							writeQueue1926(t, legacy, pending)
						}
					}
					sync = open1926(t, state)
				default:
					if err := sync.queue.store(fmt.Sprintf("livro-%d", step), 1, time.Now()); err == nil {
						captures++
					}
				}
			}
			sync = open1926(t, state)
			total, highest := scanQueues1926(t, dir)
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
