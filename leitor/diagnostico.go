package main

import (
	"context"
	"os"
	"path/filepath"
)

const diagnosticLimit = 200000

// Só publica os eventos produzidos nesta execução. Arquivos antigos podem
// conter textos de erro, nomes de livros ou dados de outras contas.
func (r *reader) exportDiagnostics() {
	dir := filepath.Dir(r.data)
	err := writeAtomic(dir, filepath.Join(dir, "diagnostico-reader.txt"), func(f *os.File) error {
		_, err := f.Write(r.diagnostics)
		return err
	})
	if err != nil {
		r.settingsNotice = shelfText(r.labels, "Falha ao exportar o log.", "Could not export the log.", "No se pudo exportar el registro.")
		return
	}
	r.settingsNotice = shelfText(r.labels, "Salvo em flipkin-reader/diagnostico-reader.txt.", "Saved to flipkin-reader/diagnostico-reader.txt.", "Guardado en flipkin-reader/diagnostico-reader.txt.")
}

func (r *reader) updateMessage() string {
	return shelfText(r.labels, "Instale a versão mais recente para sincronizar. Você pode continuar lendo. Seu progresso está salvo.", "Install the latest version to sync. You can keep reading. Your progress is saved.", "Instala la última versión para sincronizar. Puedes seguir leyendo. Tu progreso está guardado.")
}

func (r *reader) showUpdate(ctx context.Context, redraw bool) error {
	r.updateRequired = true
	r.settings = settingsUpdate
	r.settingsNotice = ""
	if redraw {
		return r.show(ctx, true)
	}
	return nil
}
