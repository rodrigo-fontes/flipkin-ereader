package main

import (
	"encoding/json"
	"fmt"
)

type progressConsultation struct {
	filename    string
	requestOnly bool
}

// progressPreviewFromJSON interpreta o formato proposto para a consulta manual.
func progressPreviewFromJSON(data []byte, key string) (progressPreview, error) {
	// Contrato api_aparelho.md 2: sem envelope; erro vem como { erro, mensagem }.
	var response struct {
		Error string `json:"erro"`
		Books []struct {
			Key                 string           `json:"chave_livro"`
			Known               *bool            `json:"conhecido"`
			Progress            *readingProgress `json:"pos_bp"`
			ConfirmationPending *bool            `json:"confirmacao_pendente"`
		} `json:"livros"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return progressPreview{}, fmt.Errorf("JSON inválido: %w", err)
	}
	if response.Error != "" {
		return progressPreview{}, fmt.Errorf("a consulta não retornou sucesso")
	}
	index := -1
	for i, book := range response.Books {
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
	book := response.Books[index]
	if book.Known == nil {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar conhecido para este EPUB")
	}
	if !*book.Known {
		return progressPreview{unknownBook: true}, nil
	}
	progress := book.Progress
	if progress == nil || *progress < 0 || *progress > fullReadingProgress {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar pos_bp entre 0 e %d", fullReadingProgress)
	}
	if book.ConfirmationPending == nil {
		return progressPreview{}, fmt.Errorf("a consulta precisa informar confirmacao_pendente para este EPUB")
	}
	return progressPreview{target: progress, confirmationPending: *book.ConfirmationPending}, nil
}
