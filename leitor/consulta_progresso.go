package main

import (
	"encoding/json"
	"fmt"
)

type progressConsultation struct {
	filename    string
	requestOnly bool
	useMD5Key   bool
}

// progressPreviewFromJSON interpreta o formato proposto para a consulta manual.
func progressPreviewFromJSON(data []byte, key string) (progressPreview, error) {
	var response struct {
		OK   bool `json:"ok"`
		Data struct {
			Books []struct {
				Key                 string           `json:"chave_livro"`
				Known               *bool            `json:"conhecido"`
				Progress            *readingProgress `json:"pos_bp"`
				ConsultedPosition   *readingProgress `json:"posicao_bp"`
				ConfirmationPending *bool            `json:"confirmacao_pendente"`
			} `json:"livros"`
		} `json:"dados"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return progressPreview{}, fmt.Errorf("JSON inválido: %w", err)
	}
	if !response.OK {
		return progressPreview{}, fmt.Errorf("a consulta não retornou sucesso")
	}
	index := -1
	for i, book := range response.Data.Books {
		if book.Key != key {
			continue
		}
		if index >= 0 {
			return progressPreview{}, fmt.Errorf("a consulta retornou mais de uma entrada para o EPUB")
		}
		index = i
	}
	if index < 0 {
		return progressPreview{}, fmt.Errorf("a consulta não contém a chave de teste deste EPUB")
	}
	book := response.Data.Books[index]
	if book.Known == nil {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar conhecido para este EPUB")
	}
	if !*book.Known {
		return progressPreview{unknownBook: true}, nil
	}
	// O protocolo usa pos_bp e a issue de consulta usa posicao_bp.
	progress := book.Progress
	if progress == nil {
		progress = book.ConsultedPosition
	} else if book.ConsultedPosition != nil && *progress != *book.ConsultedPosition {
		return progressPreview{}, fmt.Errorf("a consulta retornou valores diferentes em pos_bp e posicao_bp")
	}
	if progress == nil || *progress < 0 || *progress > fullReadingProgress {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar pos_bp ou posicao_bp entre 0 e %d", fullReadingProgress)
	}
	if book.ConfirmationPending == nil {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar confirmacao_pendente para este EPUB")
	}
	return progressPreview{target: progress, confirmationPending: *book.ConfirmationPending}, nil
}
