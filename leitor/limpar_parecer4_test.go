package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Adoção que falha na revogação deixa itens sem conta, mas eles são da conta
// pendente: sem pareamento, ninguém pode vê-los.
func TestParecer4RevogacaoComAdocaoFalhaNaoMostraItensSemConta(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	for _, caso := range []string{"pendente", "estado de adoção ilegível"} {
		t.Run(caso, func(t *testing.T) {
			root := t.TempDir()
			books, data := filepath.Join(root, "livros"), filepath.Join(root, "posicoes")
			intDir := filepath.Join(root, "integracao-privada")
			device := parecer3Device()
			populatePersonalReadingTraces(t, books, data, intDir, device, false)
			state := filepath.Join(intDir, "estado.json")
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			// Itens sem conta que a adoção não consegue marcar.
			sec := chapter{href: "cap.xhtml", paragraphs: []string{"Deixei-me estar alguns instantes."}}
			b := &book{key: "sem-conta", length: 32, chapters: []chapter{sec}}
			if err := storeHighlights(data, b, []readingHighlight{{Start: anchor{sec.href, 0, 0}, End: anchor{sec.href, 0, 6}}}); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"grifos", "notas"} {
				dir := filepath.Join(data, name)
				if err := os.Chmod(dir, 0500); err != nil {
					t.Fatal(err)
				}
				defer os.Chmod(dir, 0700)
			}
			client, err := newIntegrationSyncWithData(nil, state, data)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.clearPairing(true); err != nil {
				t.Fatal(err)
			}
			if caso != "pendente" {
				if err := os.WriteFile(annotationAdoptionPath(state), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r := &reader{data: data, book: b, integrationSync: client, progressCapture: &client.queue, labels: translations["pt"]}
			viewer := r.annotationViewerAccount()
			highlights, err := loadHighlights(data, b)
			if err != nil || len(highlights) != 1 || highlights[0].Account != "" {
				t.Fatalf("preparo: grifo deveria continuar sem conta: %+v %v", highlights, err)
			}
			if highlights[0].visibleFor(viewer) {
				t.Fatalf("grifo sem conta apareceu sem conta (viewer %q)", viewer)
			}
			if entries := r.notebookEntries(viewer); len(entries) != 0 {
				t.Fatalf("Caderno mostrou itens sem conta: %+v", entries)
			}
		})
	}
}

// Marcador privado ausente, ilegível ou corrompido não prova que o pareamento
// atual é outro: a limpeza continua pendente e o pareamento, bloqueado.
func TestParecer4MarcadorPrivadoDuvidosoNaoCancelaALimpeza(t *testing.T) {
	casos := map[string]func(t *testing.T, private string){
		"truncado":        writeMarker(`{"pendente":tr`),
		"vazio":           writeMarker(""),
		"sem resumo":      writeMarker(`{"pendente":true}`),
		"resumo inválido": writeMarker(`{"pendente":true,"token_sha256":"abc"}`),
		"não pendente":    writeMarker(`{"pendente":false,"token_sha256":"` + strings.Repeat("0", 64) + `"}`),
		"ausente": func(t *testing.T, private string) {
			if err := os.Remove(private); err != nil {
				t.Fatal(err)
			}
		},
		"sem permissão de leitura": func(t *testing.T, private string) {
			if os.Geteuid() == 0 {
				t.Skip("root ignora permissão 0000")
			}
			if err := os.Chmod(private, 0); err != nil {
				t.Fatal(err)
			}
		},
	}
	for nome, estragar := range casos {
		t.Run(nome, func(t *testing.T) {
			root := t.TempDir()
			data, intDir := filepath.Join(root, "posicoes"), filepath.Join(root, "privado")
			state := filepath.Join(intDir, "estado.json")
			device := parecer3Device()
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			client, err := newIntegrationSyncWithData(nil, state, data)
			if err != nil {
				t.Fatal(err)
			}
			if err := writePendingWipeMarker(data, state); err != nil {
				t.Fatal(err)
			}
			estragar(t, filepath.Join(intDir, pendingWipeMarker))
			record := filepath.Join(data, "meu-ano.json")
			if err := os.WriteFile(record, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			r := &reader{data: data, integrationSync: client, labels: translations["pt"]}
			if err := r.resumePendingWipeOnStartup(); err != nil {
				t.Fatal(err)
			}
			if !hasPendingWipeMarker(data, state) || !r.wipeIncomplete {
				t.Fatal("a limpeza pendente foi cancelada")
			}
			if err := commitPairing(data, state, device, nil); !errors.Is(err, errPendingWipeBlocksPairing) {
				t.Fatalf("pareamento não bloqueado: %v", err)
			}
			// Na dúvida também não se apaga nem desfaz o pareamento atual.
			current, err := loadPairedDevice(state)
			if err != nil || current.Token != device.Token {
				t.Fatalf("pareamento atual mudou: %+v %v", current, err)
			}
			if _, err := os.Stat(record); err != nil {
				t.Fatalf("dados apagados sem certeza: %v", err)
			}
		})
	}
}

func writeMarker(content string) func(*testing.T, string) {
	return func(t *testing.T, private string) {
		if err := os.WriteFile(private, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
