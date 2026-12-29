package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	offlineQueueFormat = "flipkin-wing-fila-1"
	offlineQueueBytes  = 4 * 1024 * 1024
	offlineQueueCount  = 5000
	offlineCompactAt   = 4500
	offlineRecordBytes = 4096
	batchBytes         = 256 * 1024
	batchCount         = 100
)

var errOfflineFull = errors.New("fila offline cheia")

type offlineQueue struct {
	// Até a próxima consulta, a rejeição e a retirada do registro são atômicas.
	Rejected      map[string]localPosition   `json:"posicoes_fora,omitempty"`
	Format        string                     `json:"formato"`
	Account       string                     `json:"conta_ref"`
	Device        string                     `json:"aparelho_id"`
	LastSequence  uint64                     `json:"seq_max"`
	Records       []json.RawMessage          `json:"registros"`
	LastCapture   map[string]readingProgress `json:"ultima_captura,omitempty"`
	ProgressBoots map[string]progressBoot    `json:"boots_progresso,omitempty"`
	CaptureRefs   map[string]string          `json:"ultima_captura_vinculo,omitempty"`
	ProgressLinks map[uint64]string          `json:"vinculos_progresso,omitempty"`
	Notes         map[string]queuedNoteState `json:"notas_enfileiradas,omitempty"`
}

type offlineItem struct {
	device, sequenceText string
	bookKey              string
	isProgress           bool
	sequence             uint64
	raw                  json.RawMessage
}

func runOfflineQueue(output io.Writer, filename, account, add, sent, response string) error {
	if filename == "" || strings.TrimSpace(account) == "" {
		return fmt.Errorf("use -fila-offline e -conta-fila juntos")
	}
	if add != "" && (sent != "" || response != "") {
		return fmt.Errorf("adicione um lote ou aplique uma resposta por chamada")
	}
	if (sent == "") != (response == "") {
		return fmt.Errorf("use -conferir-lote e -resposta-lote juntos")
	}
	if add != "" {
		request, err := readBatch(add)
		if err != nil {
			return err
		}
		if err := updateOfflineQueue(filename, account, request, nil); err != nil {
			return err
		}
	}
	if sent != "" {
		request, err := readBatch(sent)
		if err != nil {
			return err
		}
		review, err := reviewBatch(request, response)
		if err != nil {
			return err
		}
		if err := updateOfflineQueue(filename, account, request, &review); err != nil {
			return err
		}
	}
	return writeOfflineBatch(output, filename, account)
}

func offlineItems(records []json.RawMessage) ([]offlineItem, error) {
	items := make([]offlineItem, 0, len(records))
	var previous uint64
	for _, raw := range records {
		var record struct {
			ID       string           `json:"id"`
			Type     string           `json:"tipo"`
			BookKey  string           `json:"chave_livro"`
			Created  time.Time        `json:"criado_em"`
			Progress *readingProgress `json:"pos_bp"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, err
		}
		if record.BookKey == "" || record.Created.IsZero() {
			return nil, fmt.Errorf("registro offline inválido")
		}
		device, seqText, _ := strings.Cut(record.ID, "-")
		if record.Type == "progresso" {
			if record.Progress == nil || *record.Progress < 0 || *record.Progress > fullReadingProgress {
				return nil, fmt.Errorf("registro de progresso inválido")
			}
		} else {
			var note noteRecord
			if err := json.Unmarshal(raw, &note); err != nil || !note.valid(device) {
				return nil, fmt.Errorf("registro de nota inválido")
			}
		}
		sequence, err := strconv.ParseUint(seqText, 10, 64)
		if device == "" || err != nil || sequence <= previous || len(items) > 0 && device != items[0].device {
			return nil, fmt.Errorf("os registros precisam pertencer ao mesmo aparelho e estar em ordem de sequência")
		}
		normalized, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}
		if len(normalized) > offlineRecordBytes {
			return nil, fmt.Errorf("registro da fila offline excede %d bytes", offlineRecordBytes)
		}
		items = append(items, offlineItem{device: device, sequenceText: seqText, sequence: sequence, bookKey: record.BookKey, isProgress: record.Type == "progresso", raw: normalized})
		previous = sequence
	}
	return items, nil
}

func loadOfflineQueue(filename, account string) (offlineQueue, []offlineItem, error) {
	queue, items, err := readOfflineQueue(filename, account)
	if err == nil && queue.Account != account {
		return queue, nil, fmt.Errorf("a fila offline pertence a outra conta")
	}
	return queue, items, err
}

func accountQueuePath(dir, account, device string) string {
	return filepath.Join(dir, "fila-"+account+"-"+device+".json")
}

func legacyProgressQueuePath(dir, device string) string {
	return filepath.Join(dir, "fila-"+device+".json")
}

func progressQueuePath(dir, account, device string) string {
	if deviceAccount.MatchString(account) {
		return accountQueuePath(dir, account, device)
	}
	return legacyProgressQueuePath(dir, device)
}

// adoptProgressQueue leva a vaga legada à fila da conta. Ilegível ou sequência
// antiga fica intacta. Cheia: carimba o adiamento e tenta de novo em writeOfflineQueue.
func adoptProgressQueue(dir, account, device string) error {
	slot := legacyProgressQueuePath(dir, device)
	if _, err := os.Stat(slot); errors.Is(err, os.ErrNotExist) {
		return clearSlotDeferred(dir, device)
	} else if err != nil {
		return err
	}
	pending, items, err := readOfflineQueue(slot, "")
	if err != nil {
		return nil
	}
	deferred, err := slotDeferredAccount(dir, device)
	if err != nil {
		return err
	}
	targetAccount := pending.Account
	if targetAccount == "" {
		if deferred != "" && deferred != account {
			return nil
		}
		if !deviceAccount.MatchString(account) {
			return nil
		}
		targetAccount = account
	} else if !deviceAccount.MatchString(targetAccount) {
		return nil
	}
	target := accountQueuePath(dir, targetAccount, device)
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if pending.Account == "" {
			pending.Account = targetAccount
			if err := storeOfflineQueueFile(slot, pending); err != nil {
				if errors.Is(err, errOfflineFull) {
					return markSlotDeferred(dir, device, targetAccount)
				}
				return err
			}
		}
		if err := os.Rename(slot, target); err != nil {
			return err
		}
		return clearSlotDeferred(dir, device)
	} else if err != nil {
		return err
	}
	current, _, err := loadOfflineQueue(target, targetAccount)
	if err != nil {
		return err
	}
	missing, ok := ownerlessMissingRecords(current, items, deferred == targetAccount)
	if !ok {
		return nil
	}
	if len(missing) == 0 {
		if err := os.Remove(slot); err != nil {
			return err
		}
		return clearSlotDeferred(dir, device)
	}
	current.Records, err = mergeOrderedRecords(current.Records, missing)
	if err != nil {
		return err
	}
	if pending.LastSequence > current.LastSequence {
		current.LastSequence = pending.LastSequence
	}
	current.LastCapture = mergeQueueMap(current.LastCapture, pending.LastCapture)
	current.Rejected = mergeQueueMap(current.Rejected, pending.Rejected)
	current.CaptureRefs = mergeQueueMap(current.CaptureRefs, pending.CaptureRefs)
	current.ProgressLinks = mergeQueueMap(current.ProgressLinks, pending.ProgressLinks)
	current.ProgressBoots = mergeQueueMap(current.ProgressBoots, pending.ProgressBoots)
	current.Notes = mergeQueueMap(current.Notes, pending.Notes)
	if err := storeOfflineQueueFile(target, current); err != nil {
		if errors.Is(err, errOfflineFull) {
			return markSlotDeferred(dir, device, targetAccount)
		}
		return err
	}
	if err := os.Remove(slot); err != nil {
		return err
	}
	return clearSlotDeferred(dir, device)
}

func deferredSlotPath(dir, device string) string { return filepath.Join(dir, "adiado-"+device) }

func slotDeferredAccount(dir, device string) (string, error) {
	data, err := os.ReadFile(deferredSlotPath(dir, device))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

func markSlotDeferred(dir, device, account string) error {
	return os.WriteFile(deferredSlotPath(dir, device), []byte(account+"\n"), 0600)
}

func clearSlotDeferred(dir, device string) error {
	if err := os.Remove(deferredSlotPath(dir, device)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func splitAccountQueue(filename string) (string, string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(filepath.Base(filename), ".json"), "fila-")
	account, device, cut := strings.Cut(rest, "-")
	return account, device, ok && cut && deviceAccount.MatchString(account) && device != ""
}

func slotOwnedBy(dir, device string) (string, bool, error) {
	slot := legacyProgressQueuePath(dir, device)
	if _, err := os.Stat(slot); errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	pending, _, err := readOfflineQueue(slot, "")
	if err != nil {
		return "", false, nil
	}
	if pending.Account == "" || !deviceAccount.MatchString(pending.Account) {
		return "", false, nil
	}
	return pending.Account, true, nil
}

func queueFits(queue offlineQueue) bool {
	queue.compactProgress()
	data, err := json.Marshal(queue)
	return err == nil && len(queue.Records) <= offlineQueueCount && len(data)+1 <= offlineQueueBytes
}

// ownerlessMissingRecords aceita registros novos ou já incorporados. Como a
// gravação da conta é atômica, uma repetição após queda encontra a cópia exata
// e remove a vaga; uma sequência antiga sem cópia impede a adoção.
func ownerlessMissingRecords(current offlineQueue, items []offlineItem, stamped bool) ([]json.RawMessage, bool) {
	currentItems, err := offlineItems(current.Records)
	if err != nil {
		return nil, false
	}
	bySequence := make(map[uint64]json.RawMessage, len(currentItems))
	var maxSeq uint64
	for _, item := range currentItems {
		bySequence[item.sequence] = item.raw
		if item.sequence > maxSeq {
			maxSeq = item.sequence
		}
	}
	missing := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		if existing, found := bySequence[item.sequence]; found {
			if !bytes.Equal(existing, item.raw) {
				return nil, false
			}
			continue
		}
		if item.sequence <= current.LastSequence && !stamped && !(len(current.Records) > 0 && item.sequence > maxSeq) {
			return nil, false
		}
		missing = append(missing, item.raw)
	}
	return missing, true
}

func mergeOrderedRecords(current, extra []json.RawMessage) ([]json.RawMessage, error) {
	left, err := offlineItems(current)
	if err != nil {
		return nil, err
	}
	right, err := offlineItems(extra)
	if err != nil {
		return nil, err
	}
	out := make([]json.RawMessage, 0, len(left)+len(right))
	for i, j := 0, 0; i < len(left) || j < len(right); {
		if j == len(right) || i < len(left) && left[i].sequence < right[j].sequence {
			out, i = append(out, left[i].raw), i+1
			continue
		}
		out, j = append(out, right[j].raw), j+1
	}
	return out, nil
}

func mergeQueueMap[K comparable, V any](dst, src map[K]V) map[K]V {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[K]V, len(src))
	}
	maps.Copy(dst, src)
	return dst
}

const deviceSequenceFormat = "flipkin-wing-seq-1"

type deviceSequence struct {
	Format string `json:"formato"`
	Device string `json:"aparelho_id"`
	Last   uint64 `json:"seq"`
}

func deviceSequencePath(dir, device string) string {
	return filepath.Join(dir, "seq-"+device+".json")
}

func readDeviceSequence(filename, device string) (deviceSequence, bool, error) {
	data, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return deviceSequence{}, false, nil
	}
	if err != nil {
		return deviceSequence{}, false, err
	}
	var sequence deviceSequence
	if len(data) > 4096 || json.Unmarshal(data, &sequence) != nil ||
		sequence.Format != deviceSequenceFormat || sequence.Device != device {
		return deviceSequence{}, false, fmt.Errorf("contador de sequência do aparelho inválido")
	}
	return sequence, true, nil
}

func sequenceState(dir, device string) (queues uint64, counter deviceSequence, err error) {
	counter, _, err = readDeviceSequence(deviceSequencePath(dir, device), device)
	if err != nil {
		return 0, counter, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "fila-*-"+device+".json"))
	if err != nil {
		return 0, counter, err
	}
	legacy := legacyProgressQueuePath(dir, device)
	files = append(files, legacy)
	for _, filename := range files {
		queue, _, readErr := readOfflineQueue(filename, "")
		if readErr != nil {
			// A vaga ilegível não bloqueia; uma fila permanente ilegível falha fechado.
			if filename != legacy {
				return 0, counter, fmt.Errorf("fila offline ilegível: %s", filepath.Base(filename))
			}
			continue
		}
		queues = max(queues, queue.LastSequence)
	}
	return queues, counter, nil
}

func reserveDeviceSequence(dir, device string, wanted uint64) error {
	if device == "" || wanted == 0 {
		return nil
	}
	queues, counter, err := sequenceState(dir, device)
	if err != nil {
		return err
	}
	highest := max(queues, counter.Last, wanted)
	if counter.Last >= highest {
		return nil
	}
	data, err := json.Marshal(deviceSequence{Format: deviceSequenceFormat, Device: device, Last: highest})
	if err != nil {
		return err
	}
	filename := deviceSequencePath(dir, device)
	return writeAtomic(dir, filename, func(file *os.File) error {
		_, err := file.Write(append(data, '\n'))
		return err
	})
}

func readOfflineQueue(filename, account string) (offlineQueue, []offlineItem, error) {
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Records: []json.RawMessage{}}
	file, err := os.Open(filename)
	if errors.Is(err, os.ErrNotExist) {
		return queue, nil, nil
	}
	if err != nil {
		return queue, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, offlineQueueBytes+1))
	if err != nil {
		return queue, nil, err
	}
	// Um arquivo existente precisa declarar seu próprio formato e conta.
	queue = offlineQueue{}
	if len(data) > offlineQueueBytes || json.Unmarshal(data, &queue) != nil ||
		queue.Format != offlineQueueFormat || queue.Records == nil || len(queue.Records) > offlineQueueCount {
		return queue, nil, fmt.Errorf("arquivo da fila offline inválido")
	}
	items, err := offlineItems(queue.Records)
	if err != nil {
		return queue, nil, err
	}
	// Versões antigas gravavam apenas versões de notas apagadas antes de receberem ID.
	if queue.Device == "" && queue.LastSequence == 0 && len(items) == 0 &&
		len(queue.LastCapture) == 0 && len(queue.Notes) > 0 {
		for _, note := range queue.Notes {
			if note.RemoteID != "" || note.Version == 0 {
				return queue, nil, fmt.Errorf("identidade ou sequência da fila offline inválida")
			}
		}
		return queue, nil, nil
	}
	if queue.Device == "" || queue.LastSequence == 0 ||
		len(items) > 0 && (items[0].device != queue.Device || items[len(items)-1].sequence > queue.LastSequence) {
		return queue, nil, fmt.Errorf("identidade ou sequência da fila offline inválida")
	}
	return queue, items, nil
}

func writeOfflineBatch(output io.Writer, filename, account string) error {
	batch, err := nextOfflineBatch(filename, account)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(batch)
}

func nextOfflineBatch(filename, account string) (batchPayload, error) {
	_, items, err := loadOfflineQueue(filename, account)
	if err != nil {
		return batchPayload{}, err
	}
	batch, _ := selectOfflineBatch(items, nil)
	return batch, nil
}

func selectOfflineBatch(items []offlineItem, skip func(offlineItem) bool) (batchPayload, int) {
	batch := batchPayload{Records: make([]json.RawMessage, 0, min(len(items), batchCount))}
	size := len("{\"registros\":[]}") + 1
	for i, item := range items {
		if len(batch.Records) == batchCount {
			return batch, i
		}
		if skip != nil && skip(item) {
			continue
		}
		recordSize := len(item.raw)
		if len(batch.Records) == 0 {
			batch.ID = item.device + "-b-" + item.sequenceText
			// The next batch ID contains the device and the sequence of its
			// first selected record, even when earlier records stay queued.
			encodedID, _ := json.Marshal(batch.ID)
			size += len("\"lote_id\":,") + len(encodedID)
		} else {
			recordSize++
		}
		if size+recordSize > batchBytes {
			return batch, i
		}
		batch.Records = append(batch.Records, item.raw)
		size += recordSize
	}
	return batch, len(items)
}

func updateOfflineQueue(filename, account string, request batchPayload, review *batchReview) error {
	items, err := offlineItems(request.Records)
	if err != nil {
		return err
	}
	device := items[0].device
	if request.ID != device+"-b-"+items[0].sequenceText {
		return fmt.Errorf("o lote_id não corresponde ao primeiro registro")
	}
	dir := filepath.Dir(filename)
	if review == nil {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	queue, pending, err := loadOfflineQueue(filename, account)
	if err != nil {
		return err
	}
	if queue.Device != device && (queue.Device != "" || review != nil) {
		return fmt.Errorf("o lote pertence a outro aparelho")
	}
	queue.Device = device
	bySequence := make(map[uint64]json.RawMessage, len(pending))
	for _, item := range pending {
		bySequence[item.sequence] = item.raw
	}
	changed := false
	var retired map[uint64]recordReview
	if review != nil {
		retired = make(map[uint64]recordReview)
	}
	for i, item := range items {
		existing, found := bySequence[item.sequence]
		if found && !bytes.Equal(existing, item.raw) {
			return fmt.Errorf("o conteúdo do registro %d diverge da fila offline", item.sequence)
		}
		if review != nil {
			if item.sequence > queue.LastSequence {
				return fmt.Errorf("a resposta se refere a um registro que ainda não entrou na fila")
			}
			if found && review.Records[i].Action != "manter_na_fila" {
				retired[item.sequence] = review.Records[i]
				changed = true
			}
		} else if !found {
			if item.sequence <= queue.LastSequence {
				return fmt.Errorf("a sequência %d já foi usada pela fila offline", item.sequence)
			}
			queue.LastSequence = item.sequence
			queue.Records = append(queue.Records, item.raw)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if len(retired) != 0 {
		queue.Records = queue.Records[:0]
		// A resposta pode chegar depois de outra captura. Só a rejeição
		// da última posição libera a recaptura do mesmo ponto.
		retry := make(map[string]localPosition)
		for _, item := range pending {
			outcome, done := retired[item.sequence]
			if item.isProgress {
				if done && outcome.Status == "rejeitado" && outcome.Reason == "alvo_inexistente" {
					var rec progressRecord
					if err := json.Unmarshal(item.raw, &rec); err != nil {
						return err
					}
					pos := localPosition{Key: rec.BookKey, Progress: rec.Progress, Created: rec.Created, Uncertain: rec.ClockUncertain}
					if sample, ok := queue.ProgressBoots[rec.ID]; ok {
						pos.Boot = &sample
					}
					retry[item.bookKey] = pos
				} else {
					delete(retry, item.bookKey)
				}
			}
			if done {
				delete(queue.ProgressLinks, item.sequence)
				delete(queue.ProgressBoots, item.device+"-"+item.sequenceText)
			} else {
				queue.Records = append(queue.Records, item.raw)
			}
		}
		for key, pos := range retry {
			if queue.Rejected == nil {
				queue.Rejected = make(map[string]localPosition)
			}
			queue.Rejected[key] = pos
			delete(queue.LastCapture, key)
			delete(queue.CaptureRefs, key)
		}
	}
	return storeOfflineQueue(filename, queue)
}

type progressLinkRun struct {
	link  string
	start uint64
}

type progressDay struct {
	run            uint64
	localDate      string
	clockUncertain bool
}

type progressSamples struct {
	first, peak, last uint64
	highest           readingProgress
}

// Capture IDs, order, timestamps and clock confidence stay intact. Records
// from before link metadata was persisted are kept verbatim.
func (queue *offlineQueue) compactProgress() {
	if len(queue.Records) < offlineCompactAt || len(queue.ProgressLinks) == 0 {
		return
	}
	items, err := offlineItems(queue.Records)
	if err != nil {
		return
	}
	runs := make(map[string]progressLinkRun)
	days := make(map[progressDay]progressSamples)
	samples := make(map[uint64]bool)
	for _, item := range items {
		var record progressRecord
		if json.Unmarshal(item.raw, &record) != nil || record.Type != "progresso" {
			continue
		}
		link, known := queue.ProgressLinks[item.sequence]
		if !known {
			delete(runs, record.BookKey)
			continue
		}
		run, exists := runs[record.BookKey]
		if !exists || run.link != link {
			run = progressLinkRun{link: link, start: item.sequence}
			runs[record.BookKey] = run
		}
		day := progressDay{run: run.start, localDate: record.Created.Local().Format(time.DateOnly), clockUncertain: record.ClockUncertain}
		group, exists := days[day]
		if !exists {
			group.first = item.sequence
		}
		if !exists || record.Progress > group.highest {
			group.peak, group.highest = item.sequence, record.Progress
		}
		group.last = item.sequence
		days[day] = group
		samples[item.sequence] = false
	}
	for _, group := range days {
		samples[group.first], samples[group.peak], samples[group.last] = true, true, true
	}
	kept := queue.Records[:0]
	for i, item := range items {
		if keep, found := samples[item.sequence]; found && !keep {
			delete(queue.ProgressLinks, item.sequence)
			delete(queue.ProgressBoots, item.device+"-"+item.sequenceText)
		} else {
			kept = append(kept, queue.Records[i])
		}
	}
	clear(queue.Records[len(kept):])
	queue.Records = kept
}

type queueUsage int

const (
	queueNormal queueUsage = iota
	queueNear
	queueFull
)

func offlineUsage(count, size int) queueUsage {
	switch {
	case count >= offlineQueueCount || size >= offlineQueueBytes:
		return queueFull
	case count*5 >= offlineQueueCount*4 || size*5 >= offlineQueueBytes*4:
		return queueNear
	}
	return queueNormal
}

func storeOfflineQueue(filename string, queue offlineQueue) error {
	_, err := writeOfflineQueue(filename, queue)
	return err
}

func storeOfflineQueueFile(filename string, queue offlineQueue) error {
	_, err := writeOfflineQueueFile(filename, queue)
	return err
}

func writeOfflineQueue(filename string, queue offlineQueue) (queueUsage, error) {
	if account, _, ok := splitAccountQueue(filename); ok {
		kept, err := keepAdoptedRecords(filename, account, queue)
		if err != nil {
			return queueNormal, err
		}
		queue = kept
	}
	usage, err := writeOfflineQueueFile(filename, queue)
	if err != nil {
		return usage, err
	}
	if account, device, ok := splitAccountQueue(filename); ok {
		err = adoptProgressQueue(filepath.Dir(filename), account, device)
	}
	return usage, err
}

func keepAdoptedRecords(filename, account string, queue offlineQueue) (offlineQueue, error) {
	if len(queue.Records) == 0 {
		return queue, nil
	}
	if _, device, ok := splitAccountQueue(filename); ok {
		if _, err := os.Stat(legacyProgressQueuePath(filepath.Dir(filename), device)); err == nil {
			return queue, nil
		}
	}
	disk, items, err := loadOfflineQueue(filename, account)
	if err != nil {
		return queue, nil
	}
	have, err := offlineItems(queue.Records)
	if err != nil {
		return queue, err
	}
	seen := make(map[uint64]bool, len(have))
	var maxSeq uint64
	for _, item := range have {
		seen[item.sequence] = true
		if item.sequence > maxSeq {
			maxSeq = item.sequence
		}
	}
	var extra []json.RawMessage
	for _, item := range items {
		if !seen[item.sequence] && item.sequence > maxSeq {
			extra = append(extra, item.raw)
		}
	}
	if len(extra) == 0 {
		return queue, nil
	}
	queue.Records, err = mergeOrderedRecords(queue.Records, extra)
	if err == nil && disk.LastSequence > queue.LastSequence {
		queue.LastSequence = disk.LastSequence
	}
	return queue, err
}

func writeOfflineQueueFile(filename string, queue offlineQueue) (queueUsage, error) {
	queue.compactProgress()
	data, err := json.Marshal(queue)
	if err != nil {
		return queueNormal, err
	}
	size := len(data) + 1
	if len(queue.Records) > offlineQueueCount || size > offlineQueueBytes {
		return queueFull, errOfflineFull
	}
	if err := reserveDeviceSequence(filepath.Dir(filename), queue.Device, queue.LastSequence); err != nil {
		return queueNormal, err
	}
	err = writeAtomic(filepath.Dir(filename), filename, func(file *os.File) error {
		_, err := file.Write(append(data, '\n'))
		return err
	})
	return offlineUsage(len(queue.Records), size), err
}
