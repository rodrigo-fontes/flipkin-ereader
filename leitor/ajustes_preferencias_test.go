package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPerfilDeLeituraPadraoEPreservacaoDasPreferencias(t *testing.T) {
	data := t.TempDir()
	fresh := loadReaderPreferences(data).Reading
	if fresh.Family != charisFamily || fresh.Size != 48 || fresh.Align != alignJustified ||
		fresh.margin() != 94 || fresh.lineSpacing() != 69 || fresh.gapAfterParagraph() != 13 ||
		fresh.firstLineIndent() != 48 || fresh.Intensity != 0 || fresh.WordSpacing != 0 || fresh.NoHyphenation {
		t.Fatalf("perfil de instalação nova: %+v", fresh)
	}
	file := filepath.Join(data, settingsFilename)
	if err := os.WriteFile(file, []byte(`{"idioma":"es","sincronizacao_automatica":true,"leitura":{"fonte":2,"tamanho":53,"alinhamento":1},"aparelho":{"modo_escuro":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	saved := loadReaderPreferences(data)
	if saved.Reading != (readingOptions{Family: 2, Size: 53, Align: alignRight, Spacing: 1, Margins: 1}) ||
		saved.Language != "es" || !saved.AutoSync || !saved.Device.Dark {
		t.Fatalf("preferências antigas alteradas: %+v", saved)
	}
	saved.Reading = fresh
	if err := saveReaderPreferences(data, saved); err != nil {
		t.Fatal(err)
	}
	if got := loadReaderPreferences(data); got != saved {
		t.Fatalf("preferências alteradas ao gravar e recarregar: %+v", got)
	}
}
