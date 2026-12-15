package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

type progressRecord struct {
	ID       string          `json:"id"`
	Type     string          `json:"tipo"`
	BookKey  string          `json:"chave_livro"`
	Created  time.Time       `json:"criado_em"`
	Progress readingProgress `json:"pos_bp"`
}

func validDeviceID(device string) bool {
	const alphabet = "ACDEFGHJKMNPQRTUWXY23456789"
	return len(device) == 10 && strings.IndexFunc(device, func(character rune) bool {
		return !strings.ContainsRune(alphabet, character)
	}) < 0
}

func newProgressRecord(device string, sequence uint64, key string, progress readingProgress, created time.Time) progressRecord {
	return progressRecord{
		ID: fmt.Sprintf("%s-%06d", device, sequence), Type: "progresso",
		BookKey: key, Created: created.UTC(), Progress: progress,
	}
}

func writeProgressBatch(output io.Writer, filename, key string, progress readingProgress) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("ler contexto do lote de teste: %w", err)
	}
	var context struct {
		DeviceID string    `json:"aparelho_id"`
		Sequence uint64    `json:"seq"`
		Created  time.Time `json:"criado_em"`
	}
	if err := json.Unmarshal(data, &context); err != nil {
		return fmt.Errorf("contexto do lote de teste: %w", err)
	}
	if !validDeviceID(context.DeviceID) {
		return fmt.Errorf("o aparelho_id de teste deve ter 10 caracteres do alfabeto de pareamento")
	}
	if context.Sequence == 0 || context.Created.IsZero() {
		return fmt.Errorf("o lote de teste requer seq positiva e criado_em em RFC 3339")
	}
	batch := struct {
		ID      string            `json:"lote_id"`
		Records [1]progressRecord `json:"registros"`
	}{
		ID:      fmt.Sprintf("%s-b-%06d", context.DeviceID, context.Sequence),
		Records: [1]progressRecord{newProgressRecord(context.DeviceID, context.Sequence, key, progress, context.Created)},
	}
	return json.NewEncoder(output).Encode(batch)
}

type recordReview struct {
	ID     string `json:"id"`
	Status string `json:"situacao,omitempty"`
	Reason string `json:"motivo,omitempty"`
	Action string `json:"acao_fila"`
}

type batchPayload struct {
	ID      string            `json:"lote_id,omitempty"`
	Records []json.RawMessage `json:"registros"`
}

type batchReview struct {
	ID      string         `json:"lote_id"`
	OK      bool           `json:"resposta_ok"`
	Records []recordReview `json:"registros"`
}

func readBatch(requestFile string) (batchPayload, error) {
	var request batchPayload
	requestData, err := os.ReadFile(requestFile)
	if err != nil {
		return request, fmt.Errorf("ler lote de teste: %w", err)
	}
	if err := json.Unmarshal(requestData, &request); err != nil {
		return request, fmt.Errorf("lote de teste inválido: %w", err)
	}
	if request.ID == "" || len(request.Records) == 0 {
		return request, fmt.Errorf("o lote de teste precisa de lote_id e registros")
	}
	return request, nil
}

func reviewBatch(request batchPayload, responseFile string) (batchReview, error) {
	responseData, err := os.ReadFile(responseFile)
	if err != nil {
		return batchReview{}, fmt.Errorf("ler resposta do lote de teste: %w", err)
	}
	return parseBatchReview(request, responseData)
}

func parseBatchReview(request batchPayload, responseData []byte) (batchReview, error) {
	var review batchReview
	// Contrato api_aparelho.md 2: sem envelope; erro vem como { erro, mensagem }.
	// Resposta sem erro e sem hora_servidor é falha de rede, não sucesso.
	var response struct {
		Error      string `json:"erro"`
		ServerTime string `json:"hora_servidor"`
		Results    []struct {
			ID     string `json:"id"`
			Status string `json:"situacao"`
			Reason string `json:"motivo"`
		} `json:"resultados"`
	}
	if err := json.Unmarshal(responseData, &response); err != nil {
		return review, fmt.Errorf("resposta do lote de teste inválida: %w", err)
	}
	if response.Error == "" && response.ServerTime == "" {
		return review, fmt.Errorf("a resposta do lote precisa informar hora_servidor ou erro")
	}

	review = batchReview{ID: request.ID, OK: response.Error == "", Records: make([]recordReview, len(request.Records))}
	index := make(map[string]int, len(request.Records))
	for i, raw := range request.Records {
		var record struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return review, fmt.Errorf("registro %d do lote de teste inválido: %w", i+1, err)
		}
		if _, repeated := index[record.ID]; record.ID == "" || repeated {
			return review, fmt.Errorf("o lote de teste contém um id vazio ou repetido")
		}
		index[record.ID] = i
		review.Records[i] = recordReview{ID: record.ID, Action: "manter_na_fila"}
	}
	if review.OK {
		for _, result := range response.Results {
			i, exists := index[result.ID]
			if !exists {
				return review, fmt.Errorf("a resposta contém um id alheio ao lote ou repetido")
			}
			delete(index, result.ID)
			review.Records[i] = recordReview{
				ID: result.ID, Status: result.Status, Reason: result.Reason,
				Action: batchQueueAction(result.Status, result.Reason),
			}
		}
	}
	return review, nil
}

func writeBatchReview(output io.Writer, requestFile, responseFile string, retry bool) error {
	request, err := readBatch(requestFile)
	if err != nil {
		return err
	}
	review, err := reviewBatch(request, responseFile)
	if err != nil {
		return err
	}
	if retry {
		return writeRetryBatch(output, request.ID, request.Records, review.Records)
	}
	return json.NewEncoder(output).Encode(review)
}

func writeRetryBatch(output io.Writer, requestID string, original []json.RawMessage, records []recordReview) error {
	device, firstSeq, _ := strings.Cut(records[0].ID, "-")
	if requestID != device+"-b-"+firstSeq {
		return fmt.Errorf("o lote_id não corresponde ao primeiro registro")
	}
	result := struct {
		ID      string            `json:"lote_id,omitempty"`
		Records []json.RawMessage `json:"registros"`
	}{Records: make([]json.RawMessage, 0, len(records))}
	var previous uint64
	for i, record := range records {
		seqText, sameDevice := strings.CutPrefix(record.ID, device+"-")
		seq, err := strconv.ParseUint(seqText, 10, 64)
		if device == "" || !sameDevice || err != nil || seq <= previous {
			return fmt.Errorf("os registros precisam pertencer ao mesmo aparelho e estar em ordem de sequência")
		}
		previous = seq
		if record.Action != "manter_na_fila" {
			continue
		}
		if result.ID == "" {
			result.ID = device + "-b-" + seqText
		}
		result.Records = append(result.Records, original[i])
	}
	return json.NewEncoder(output).Encode(result)
}

func batchQueueAction(status, reason string) string {
	if reason == "livro_sem_ficha" {
		return "manter_na_fila"
	}
	switch status {
	case "aplicado", "confirmado", "ja_aplicado":
		return "confirmar"
	case "rejeitado":
		switch reason {
		case "formato_invalido", "campo_grande_demais", "tipo_desconhecido", "alvo_inexistente":
			return "descartar_rejeitado"
		}
	}
	return "manter_na_fila"
}
