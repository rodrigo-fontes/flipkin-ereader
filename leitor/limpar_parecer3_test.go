package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// assertNoneContains falha se algum arquivo regular sob dir contiver um dos textos.
func assertNoneContains(t *testing.T, dir string, forbidden ...string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, text := range forbidden {
			if bytes.Contains(raw, []byte(text)) {
				t.Errorf("%s contém %q: %s", path, text, raw)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func parecer3Device() pairedDevice {
	return pairedDevice{
		DeviceID:   "K7MQ3TW4XA",
		Account:    "c_1234567890abcdef",
		Token:      "fkd_sintetico",
		BookSecret: strings.Repeat("ab", 32),
	}
}

func TestParecer3MarcadorNuncaGravaTokenEmPosicoes(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	// privado reproduz o Oasis (/var/local); no-usb é o caminho padrão fora dele.
	for _, layout := range []string{"privado", "no-usb"} {
		t.Run(layout, func(t *testing.T) {
			root := t.TempDir()
			books, data := filepath.Join(root, "livros"), filepath.Join(root, "posicoes")
			intDir := filepath.Join(root, "integracao-privada")
			if layout == "no-usb" {
				intDir = filepath.Join(data, "integracao")
			}
			device := parecer3Device()
			populatePersonalReadingTraces(t, books, data, intDir, device, false)
			state := filepath.Join(intDir, "estado.json")
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			client, err := newIntegrationSyncWithData(nil, state, data)
			if err != nil {
				t.Fatal(err)
			}
			grifos := filepath.Join(data, "grifos")
			if err := os.Chmod(grifos, 0500); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(grifos, 0700)

			res := client.disconnectAndMaybeWipe(context.Background(), errWiFiNotConfirmed, true, data)
			if res.after.Token != "" || res.wipeErr == nil {
				t.Fatalf("esperava falha parcial já sem token: token=%q err=%v", res.after.Token, res.wipeErr)
			}
			if !hasPendingWipeMarker(data, state) {
				t.Fatal("falha parcial sem marcador")
			}
			assertNoneContains(t, data, device.Token)
			assertNoneContains(t, intDir, device.Token)
			raw, err := os.ReadFile(filepath.Join(data, pendingWipeMarker))
			if err != nil || strings.TrimSpace(string(raw)) != `{"pendente":true}` {
				t.Fatalf("marcador em posicoes/ leva mais que o aviso: %q %v", raw, err)
			}

			// Reinício ainda falhando e depois com a escrita de volta.
			again, err := newIntegrationSyncWithData(nil, state, data)
			if err != nil {
				t.Fatal(err)
			}
			r := &reader{data: data, integrationSync: again, labels: translations["pt"]}
			if err := r.resumePendingWipeOnStartup(); err == nil {
				t.Fatal("retomada deveria falhar com grifos/ somente leitura")
			}
			assertNoneContains(t, data, device.Token)
			if err := os.Chmod(grifos, 0700); err != nil {
				t.Fatal(err)
			}
			if err := r.resumePendingWipeOnStartup(); err != nil {
				t.Fatal(err)
			}
			if hasPendingWipeMarker(data, state) {
				t.Fatal("marcador sobrou depois do sucesso")
			}
			assertNoneContains(t, data, device.Token, "SEGREDO PESSOAL", "NOTA SEM CONTA")
		})
	}
}

// Queda entre gravar o marcador e apagar a credencial: a retomada reconhece o
// mesmo pareamento pelo resumo, sem que o token esteja no marcador.
func TestParecer3RetomadaReconheceOPareamentoPeloResumo(t *testing.T) {
	root := t.TempDir()
	books, data := filepath.Join(root, "livros"), filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	device := parecer3Device()
	populatePersonalReadingTraces(t, books, data, intDir, device, false)
	state := filepath.Join(intDir, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	if err := writePendingWipeMarker(data, state); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{data, intDir} {
		raw, err := os.ReadFile(filepath.Join(dir, pendingWipeMarker))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), device.Token) || strings.Contains(string(raw), device.Account) {
			t.Fatalf("marcador em %s leva segredo: %s", dir, raw)
		}
	}
	client, err := newIntegrationSyncWithData(nil, state, data)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{data: data, integrationSync: client, labels: translations["pt"]}
	if err := r.resumePendingWipeOnStartup(); err != nil {
		t.Fatal(err)
	}
	current, err := loadPairedDevice(state)
	if err != nil || current.Token != "" {
		t.Fatalf("retomada não desfez o próprio pareamento: %+v %v", current, err)
	}
	assertNoneContains(t, data, "SEGREDO PESSOAL")
}

// Sem o marcador privado, o pareado não teria como ser retomado: não começa.
func TestParecer3SemMarcadorPrivadoNaoDesparearNemApagar(t *testing.T) {
	root := t.TempDir()
	books, data := filepath.Join(root, "livros"), filepath.Join(root, "posicoes")
	intDir := filepath.Join(root, "integracao-privada")
	device := parecer3Device()
	populatePersonalReadingTraces(t, books, data, intDir, device, false)
	state := filepath.Join(intDir, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSyncWithData(nil, state, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(intDir, pendingWipeMarker), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(intDir, pendingWipeMarker, "x"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	res := client.disconnectAndMaybeWipe(context.Background(), errWiFiNotConfirmed, true, data)
	if res.localErr == nil || res.after.Token == "" {
		t.Fatalf("esperava desistir sem desparear: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(data, "meu-ano.json")); err != nil {
		t.Fatalf("apagou sem ter como retomar: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(data, pendingWipeMarker)); !os.IsNotExist(err) {
		t.Fatalf("sobrou marcador em posicoes/: %v", err)
	}
}

// Com a biblioteca sobre posicoes/, sobras de escrita e isolamentos também saem.
func TestParecer3LimpezaRemoveTemporariosECorrompidosJuntoDaBiblioteca(t *testing.T) {
	data := t.TempDir()
	intDir := filepath.Join(data, "integracao")
	if err := os.MkdirAll(intDir, 0700); err != nil {
		t.Fatal(err)
	}
	const secret = "TEXTO PESSOAL fkd_sintetico"
	leftovers := []string{
		".escrevendo-123",
		"ultimo-livro.json.corrompido",
		"abc.json.recuperacao-9",
		"abc.terminado.corrompido",
		filepath.Join("integracao", ".escrevendo-456"),
		filepath.Join("integracao", "estado.json.corrompido"),
	}
	for _, name := range leftovers {
		if err := os.WriteFile(filepath.Join(data, name), []byte(secret), 0600); err != nil {
			t.Fatal(err)
		}
	}
	epub := filepath.Join(data, "livro.epub")
	if err := os.WriteFile(epub, []byte("livro"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := wipeDeviceReadingData(data, filepath.Join(intDir, "estado.json"), data); err != nil {
		t.Fatal(err)
	}
	assertNoneContains(t, data, "TEXTO PESSOAL")
	if _, err := os.Stat(epub); err != nil {
		t.Fatalf("livro apagado: %v", err)
	}
}

// estado.json já ilegível na abertura: a integração nem chega a existir.
func TestParecer3PareamentoIlegivelComReaderAindaNaoAberto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes, olhando o café com açúcar na varanda."
	sec := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "fechado-na-abertura", length: len(paragraph), chapters: []chapter{sec}}
	mark := readingHighlight{
		Start: anchor{sec.href, 0, strings.Index(paragraph, "café")},
		End:   anchor{sec.href, 0, strings.Index(paragraph, " na varanda")},
	}
	paired := `{"aparelho_id":"K7MQ3TW4XA","token":"fkd_sintetico","conta_ref":"c_1234567890abcdef","segredo_chave":"` + strings.Repeat("ab", 32) + `"}`

	for name, content := range map[string]string{"corrompido": "{corrompido", "pareado sem integração": paired} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			data, intDir := filepath.Join(root, "posicoes"), filepath.Join(root, "integracao-privada")
			if err := os.MkdirAll(intDir, 0700); err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(intDir, "estado.json")
			if err := os.WriteFile(state, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			if err := storeHighlights(data, b, []readingHighlight{mark}); err != nil {
				t.Fatal(err)
			}
			r := &reader{data: data, pairingStatePath: state, style: style, labels: translations["pt"], panel: &testDisplay{}, reading: true}
			r.useBookPages("livro.epub", b, paginate(b, style))
			shown := r.readingCanvas(false)
			r.highlights = nil
			if !bytes.Equal(shown.Pix, r.readingCanvas(false).Pix) {
				t.Fatal("grifo sem dono exposto com o pareamento ilegível")
			}
			if entries := r.notebookEntries(r.annotationViewerAccount()); len(entries) != 0 {
				t.Fatalf("Caderno expôs itens: %+v", entries)
			}
			if err := r.setHighlight(mark, true); err == nil {
				t.Fatal("gravou grifo sem dono sem saber quem está pareado")
			}

			// A limpeza alcança o diretório privado mesmo sem a integração.
			if err := r.finishLocalWipe(context.Background(), accountWipeResult{err: wipeDeviceReadingData(data, r.statePathForWipe())}, false); err != nil {
				t.Fatal(err)
			}
			assertNoneContains(t, intDir, "fkd_sintetico", "{corrompido")
			if _, failed := r.readingNotePairing(); failed {
				t.Fatal("depois da limpeza o Reader continua bloqueado")
			}
		})
	}
}

func TestParecer3CaminhoDoPareamentoNaoDependeDaIntegracaoAbrir(t *testing.T) {
	for _, c := range []struct {
		oasis                     bool
		explicit, data, lib, want string
	}{
		{true, "", "posicoes", "livros", filepath.Join(oasisIntegrationDir, integrationState)},
		{false, "x/estado.json", "posicoes", "livros", "x/estado.json"},
		{false, "", "posicoes", "livros", filepath.Join("posicoes", "integracao", integrationState)},
		{false, "", "posicoes", "", ""},
	} {
		if got := readerPairingStatePath(c.oasis, c.explicit, c.data, c.lib); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
