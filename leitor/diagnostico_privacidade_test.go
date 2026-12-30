package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportarDiagnosticoPelosAjustes(t *testing.T) {
	dir := t.TempDir()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{data: filepath.Join(dir, "posicoes"), settings: settingsAbout, style: style, labels: translations["pt"], panel: &testDisplay{}, started: true}
	path := filepath.Join(dir, "diagnostico-reader.txt")
	if err := os.WriteFile(path, []byte("histórico antigo"), 0600); err != nil {
		t.Fatal(err)
	}
	r.recordProof("primeira tela: %s", "estante")
	r.recordProof("primeira tela: %s", "livro privado.epub")
	r.recordProof("falha: %v", os.ErrPermission)
	r.recordProof("API do aparelho configurada: %t", true)
	r.recordProof("EPUB preparado em segundo plano: %d ms", int64(12))
	if err := r.touchSettings(context.Background(), settingsRow(r.aboutStorageRow()+3).Min); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "primeira tela: estante\nAPI do aparelho configurada: true\nEPUB preparado em segundo plano: 12 ms\n"
	if string(raw) != want {
		t.Fatal("a exportação deve conter só os marcos técnicos desta execução, sem datas, horas ou texto externo")
	}
}

func TestDiagnosticoGiraEmLinhaInteira(t *testing.T) {
	r := reader{}
	for i := 0; i < 15000; i++ {
		r.recordProof("EPUB preparado em segundo plano: %d ms", i)
		if len(r.diagnostics) > diagnosticLimit {
			t.Fatal("excedeu o limite")
		}
	}
	got := string(r.diagnostics)
	if !strings.HasPrefix(got, "EPUB preparado em segundo plano: ") || !strings.HasSuffix(got, "14999 ms\n") || strings.Contains(got, ": 0 ms\n") {
		t.Fatal("rotação incorreta")
	}
}
